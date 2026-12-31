package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// expand finds the folders a rule stands for. On a Mac, $R and $L each stand
// for two places, because command line tools use the same folders as on Linux.
func expand(p string) []string {
	if runtime.GOOS == "darwin" {
		if rest, ok := strings.CutPrefix(p, "$R/"); ok {
			return append(system.Glob(system.HomeDir(), "Library", "Application Support", rest), expandIn("$R/"+rest)...)
		}
		if rest, ok := strings.CutPrefix(p, "$L/"); ok {
			return system.Glob(system.HomeDir(), "Library", "Caches", rest)
		}
		if strings.HasPrefix(p, "$P/") {
			return nil // see macApps
		}
	}
	return expandIn(p)
}

func expandIn(p string) []string {
	win := runtime.GOOS == "windows"
	home := system.HomeDir()
	roots := map[string]string{
		"~": home, "$S": system.EnvPath("XDG_DATA_HOME", filepath.Join(home, ".local", "share")),
		"$R": system.EnvPath("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "$L": "", "$P": "/opt", "$X": "", "$D": "",
	}
	if win {
		roots["$R"], roots["$L"] = os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
		roots["$P"], roots["$X"], roots["$D"] = os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData")
	} else if strings.HasPrefix(p, "/") {
		return system.Glob(p)
	}
	head, rest, _ := strings.Cut(p, "/")
	if roots[head] == "" {
		return nil
	}
	return system.Glob(roots[head], filepath.FromSlash(rest))
}

const installed = "Installed program" // the group of programs themselves

// appData lists what AI agents and development apps keep on disk.
func appData() []*model.Item {
	var out []*model.Item
	seen := map[string]bool{}
	mac := runtime.GOOS == "darwin"
	specs := appSpecs
	if mac {
		specs = append(append([]appSpec{}, appSpecs...), macSpecs...)
	}
	for _, a := range specs {
		parts := a.parts
		switch a.base {
		case "electron":
			parts = append(append([]appPart{}, parts...), electronParts...)
		case "vscode":
			parts = append(append([]appPart{}, parts...), vscodeParts...)
		}
		add := func(it *model.Item) {
			fi, err := os.Lstat(it.Path)
			if err != nil || fi.Mode()&os.ModeSymlink != 0 || seen[system.Key(it.Path)] {
				return
			}
			seen[system.Key(it.Path)] = true
			it.App, it.AI, it.Source, it.Category, it.Via = a.name, a.ai, a.name, model.CatApps, model.ViaFiles
			out = append(out, it)
		}
		dirs := a.dirs
		if mac {
			more := macApps[a.name]
			for _, n := range more.apps {
				for _, dir := range append(system.Glob("/Applications", n+".app"), system.Glob(system.HomeDir(), "Applications", n+".app")...) {
					add(&model.Item{Path: dir, Name: "The program itself", Group: installed, Safety: model.SafeInfo, Restore: "Drag it to the Trash in Finder if you no longer use it"})
				}
			}
			for _, n := range more.caches {
				for _, dir := range system.Glob(system.HomeDir(), "Library", "Caches", n) {
					add(&model.Item{Path: dir, Name: "App cache", Group: "App cache", Safety: model.SafeEasy, Restore: again})
				}
			}
			dirs = append(append([]string{}, dirs...), more.dirs...)
		}
		for _, d := range dirs {
			program := strings.HasPrefix(d, "$P") || strings.HasPrefix(d, "$X") || strings.HasPrefix(d, "$L/Programs/")
			for _, dir := range expand(d) {
				if program && a.name != "Python" {
					add(&model.Item{Path: dir, Name: "The program itself", Group: installed, Safety: model.SafeInfo, Restore: "Uninstall it from Windows Settings if you no longer use it"})
					continue
				}
				for _, p := range parts {
					for _, path := range system.Glob(dir, filepath.FromSlash(p.path)) {
						if p.split == "" {
							name := p.label
							if strings.Contains(p.path, "*") && !strings.HasPrefix(p.path, "Partitions") {
								name = filepath.Base(path)
							}
							add(&model.Item{Path: path, Name: name, Group: p.label, Safety: p.safety, Restore: p.what})
							continue
						}
						for _, child := range system.Subdirs(path) {
							it := &model.Item{Path: child, Name: filepath.Base(child), Group: p.label, Safety: p.safety, Restore: p.what}
							switch p.split {
							case "claude":
								it.Encoded = it.Name
							case "vscode":
								vscodeWorkspace(it)
							}
							add(it)
						}
					}
				}
				add(&model.Item{Path: dir, Name: "Everything else", Group: "Settings and other data", Safety: model.SafeInfo, Restore: "Settings, sign-ins, databases and files this app needs"})
			}
		}
	}
	return out
}

// otherFolders reports large hidden folders in the home folder that no rule
// describes, so a new tool never goes unnoticed.
func otherFolders(known []*model.Item) []*model.Item {
	home := system.HomeDir()
	var candidates []string
	for _, d := range system.Subdirs(home) {
		switch base := filepath.Base(d); {
		case base == ".cache" || base == ".config":
			candidates = append(candidates, system.Subdirs(d)...)
		case base == ".local" || base == ".Trash" || !strings.HasPrefix(base, "."):
		default:
			candidates = append(candidates, d)
		}
	}
	var out []*model.Item
next:
	for _, d := range candidates {
		for _, k := range known {
			if system.Within(k.Path, d) {
				continue next
			}
		}
		out = append(out, &model.Item{Path: d, Name: strings.TrimPrefix(filepath.Base(d), "."), Source: "Other tools", App: "Other tools", Group: "Hidden folders in your home folder",
			Category: model.CatApps, Safety: model.SafeInfo, Restore: "PC Akinator does not know this tool. Check what it is before removing it yourself", Via: model.ViaFiles, Min: 20 << 20})
	}
	return out
}
