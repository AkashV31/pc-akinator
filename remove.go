package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Removal is one line of the cleanup history.
type Removal struct {
	Time     time.Time `json:"time"`
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Project  string    `json:"project"`
	Source   string    `json:"source"`
	Size     int64     `json:"size"`
	Mode     string    `json:"mode"`
	Restore  string    `json:"restore"`
	Packages []string  `json:"packages"` // name==version list for Python environments
}

func within(parent, child string) bool {
	p, c := key(parent), key(child)
	return c == p || strings.HasPrefix(c, strings.TrimSuffix(p, string(filepath.Separator))+string(filepath.Separator))
}

// checkRemovable is the last gate before anything is deleted.
func checkRemovable(it *Item, scan *Scan) error {
	if it.Safety == SafeInfo {
		return errors.New("this item is shown for information only")
	}
	if !filepath.IsAbs(it.Path) || filepath.Dir(it.Path) == it.Path {
		return errors.New("refusing to remove a whole drive")
	}
	// Check the place a link leads to as well, in case a folder on the way was swapped for one.
	covers := func(p string) bool { return within(it.Path, p) || within(realPath(it.Path), realPath(p)) }
	for _, p := range systemDirs() {
		if it.Via == viaOllama { // Ollama removes these itself
			break
		}
		if within(p, it.Path) || within(realPath(p), realPath(it.Path)) || covers(p) {
			return errors.New("refusing: this belongs to the operating system or to an installed program")
		}
	}
	for _, p := range append([]string{homeDir(), dataDir()}, scan.Roots...) {
		if covers(p) {
			return fmt.Errorf("refusing: %s is inside this folder", p)
		}
	}
	for _, p := range scan.Projects {
		if covers(p.Path) {
			return fmt.Errorf("refusing: your project %s is inside this folder", p.Name)
		}
	}
	for _, o := range scan.Items {
		if o.ID != it.ID && o.Safety != SafeEasy && within(it.Path, o.Path) {
			return fmt.Errorf("refusing: this folder also holds %s", o.Name)
		}
	}
	fi, err := os.Lstat(it.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return errGone
	} else if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSymlink != 0 || !fi.IsDir() && fi.Mode()&fs.ModeIrregular != 0 {
		return errors.New("this is now a link to another place, so it was left alone")
	}
	if it.Marker != "" {
		if _, err := os.Lstat(filepath.Join(it.Path, it.Marker)); err != nil {
			return errors.New("this folder has changed since the scan; scan again first")
		}
	}
	return nil
}

// realPath follows links in the folders above a path, but not the path itself.
func realPath(p string) string {
	if dir, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(dir, filepath.Base(p))
	}
	return p
}

var errGone = errors.New("already gone")

func removeItem(it *Item, scan *Scan, mode string) (*Removal, error) {
	if err := checkRemovable(it, scan); err != nil {
		return nil, err
	}
	rec := &Removal{Time: time.Now(), Name: it.Name, Path: it.Path, Project: it.ProjectName, Source: it.Source, Size: it.Size, Mode: mode, Restore: it.Restore, Packages: []string{}}
	if it.Category == CatEnvs {
		rec.Packages = packageList(it.Path)
	}
	if it.Via == viaOllama {
		rec.Mode = "delete"
		return rec, removeOllama(it.Name)
	}
	if mode == "trash" {
		if err := probe(it.Path); err != nil {
			return nil, err
		}
		return rec, trash(it.Path)
	}
	return rec, deleteForever(it.Path)
}

func inUse(err error) error {
	if runtime.GOOS == "windows" {
		return errors.New("a program is using these files. Close your editor, terminal or running app, then try again. Nothing was removed")
	}
	return err
}

// probe checks that nothing has the folder open, by renaming it and back.
// Windows refuses the rename when a file inside is in use.
func probe(path string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	tmp := fmt.Sprintf("%s.checking-%d", path, time.Now().UnixNano())
	if err := os.Rename(path, tmp); err != nil {
		return inUse(err)
	}
	var err error
	for i := 0; i < 20; i++ {
		if err = os.Rename(tmp, path); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("could not rename %s back: %w", tmp, err)
}

// deleteForever renames first, so a folder in use fails whole instead of half deleted.
func deleteForever(path string) error {
	tmp := fmt.Sprintf("%s.deleting-%d", path, time.Now().UnixNano())
	if err := os.Rename(path, tmp); err != nil {
		return inUse(err)
	}
	err := os.RemoveAll(tmp)
	if err != nil { // Go's module cache is read-only on purpose
		filepath.WalkDir(tmp, func(p string, d fs.DirEntry, e error) error {
			if d != nil && d.IsDir() {
				os.Chmod(p, 0o700)
			}
			return nil
		})
		err = os.RemoveAll(tmp)
	}
	if err != nil {
		return fmt.Errorf("partly removed; what is left is in %s: %w", tmp, err)
	}
	return nil
}

func removeOllama(name string) error {
	bin, err := exec.LookPath("ollama")
	if err != nil { // an app opened from Finder does not get the terminal's search path
		for _, p := range []string{"/Applications/Ollama.app/Contents/Resources/ollama", "/usr/local/bin/ollama", "/opt/homebrew/bin/ollama"} {
			if runtime.GOOS == "darwin" && isFile(p) {
				bin, err = p, nil
				break
			}
		}
	}
	if err != nil {
		return errors.New("Ollama was not found, and its models can only be removed safely through Ollama. Start Ollama and try again")
	}
	out, err := quiet(exec.Command(bin, "rm", "--", name)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("Ollama said: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// packageList reads installed packages from their folder names, without running Python.
func packageList(envDir string) []string {
	out := []string{}
	for _, d := range glob(sitePackages(envDir), "*.dist-info") {
		if name, ver, ok := strings.Cut(strings.TrimSuffix(filepath.Base(d), ".dist-info"), "-"); ok {
			out = append(out, name+"=="+ver)
		}
	}
	sort.Strings(out)
	return out
}
