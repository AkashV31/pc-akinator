package scanner

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// vscodeWorkspace reads which project folder an editor storage folder is for.
func vscodeWorkspace(it *model.Item) {
	raw, err := system.ReadSmall(filepath.Join(it.Path, "workspace.json"))
	var w struct{ Folder, Workspace string }
	if err != nil || json.Unmarshal(raw, &w) != nil {
		it.Name = "Unknown project"
		return
	}
	if w.Folder == "" {
		w.Folder = w.Workspace
	}
	p, local := fileURI(w.Folder)
	it.Name = filepath.Base(p)
	if !local {
		return // a remote or WSL folder, which cannot be checked from here
	}
	if w.Folder == w.Workspace && w.Workspace != "" { // several folders opened together
		dirs := workspaceFolders(p)
		if len(dirs) == 0 {
			it.Name = "Several folders (workspace no longer exists)"
			return
		}
		var names []string
		for _, d := range dirs {
			names = append(names, filepath.Base(d))
		}
		it.Name = strings.Join(names, " + ")
		p = dirs[0]
	}
	if _, err := os.Stat(p); err == nil {
		it.Project = p
	} else if os.IsNotExist(err) {
		it.Name += " (project folder no longer exists)"
	}
}

func fileURI(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil {
		return uri, false
	}
	p := u.Path
	if runtime.GOOS == "windows" && u.Scheme == "file" {
		p = strings.TrimPrefix(p, "/")
		if len(p) > 1 && p[1] == ':' {
			p = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	p = filepath.FromSlash(p)
	return p, u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") && system.LocalPath(p)
}

// workspaceFolders reads the folder list of a multi-folder workspace file.
func workspaceFolders(file string) []string {
	raw, err := system.ReadSmall(file)
	var w struct{ Folders []struct{ Path, URI string } }
	if err != nil || json.Unmarshal(raw, &w) != nil {
		return nil
	}
	var out []string
	for _, f := range w.Folders {
		p := filepath.FromSlash(f.Path)
		if f.URI != "" {
			p, _ = fileURI(f.URI)
		}
		if p == "" || strings.HasPrefix(p, `\\`) {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(file), p)
		}
		if p = filepath.Clean(p); system.LocalPath(p) {
			out = append(out, p)
		}
	}
	return out
}

// decodePath finds the real folder whose encoded form is enc. Encoding loses
// which characters were replaced, so this follows the folders that exist.
func decodePath(enc string) string {
	roots := append(system.Drives(), "/")
	var follow func(dir, rest string, depth int) string
	follow = func(dir, rest string, depth int) string {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			n := encodePath(e.Name())
			if !e.IsDir() || len(rest) < len(n) || !sameName(rest[:len(n)], n) {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if len(rest) == len(n) {
				return p
			}
			if rest[len(n)] == '-' && depth < 20 {
				if found := follow(p, rest[len(n)+1:], depth+1); found != "" {
					return found
				}
			}
		}
		return ""
	}
	for _, r := range roots {
		e := encodePath(r)
		if runtime.GOOS == "windows" && r == "/" || len(enc) <= len(e) || !sameName(enc[:len(e)], e) {
			continue
		}
		if p := follow(r, enc[len(e):], 0); p != "" {
			return p
		}
	}
	return ""
}

func sameName(a, b string) bool {
	return a == b || runtime.GOOS != "linux" && strings.EqualFold(a, b)
}

var notAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// encodePath writes a path the way Claude Code names its project folders.
func encodePath(p string) string { return notAlnum.ReplaceAllString(p, "-") }
