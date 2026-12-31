package packages

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// Audited reports whether an item holds packages that Audit can look up. That
// includes those installed for the whole computer.
func Audited(it *model.Item) bool {
	return it.Category == model.CatEnvs || it.Category == model.CatNode || it.Category == model.CatSystem && (it.Source == "Python" || it.Source == "npm")
}

func readAny(it *model.Item) (*Env, error) {
	if it.Category != model.CatSystem {
		return Read(it)
	}
	if !system.IsDir(it.Path) {
		return nil, errors.New("this folder is no longer there; scan again")
	}
	e := &Env{ID: it.ID, Dir: it.Path, Project: filepath.Dir(it.Path), Name: it.Name, Kind: Npm}
	if it.Source == "Python" {
		e.Kind, e.site = Python, it.Path
		e.listPython()
	} else {
		e.readNode()
	}
	return e, nil
}

// inner lists the copies of packages that other packages keep for themselves,
// and the real folders behind pnpm's links.
func (e *Env) inner() []Installed {
	var out []Installed
	add := func(dir, name string) {
		if v := e.versionAt(dir); v != "" {
			out = append(out, Installed{Name: name, Version: v, Folder: dir})
		}
	}
	var modules func(rel string, depth int, list bool)
	modules = func(rel string, depth int, list bool) {
		if depth > 8 {
			return
		}
		for _, d := range system.Subdirs(filepath.Join(e.Dir, rel)) {
			n := filepath.Base(d)
			dirs := []string{n}
			if strings.HasPrefix(n, "@") {
				dirs = nil
				for _, s := range system.Subdirs(d) {
					dirs = append(dirs, filepath.Join(n, filepath.Base(s)))
				}
			} else if strings.HasPrefix(n, ".") {
				if n == ".pnpm" && rel == "" {
					for _, s := range system.Subdirs(d) {
						modules(filepath.Join(n, filepath.Base(s), "node_modules"), depth+1, true)
					}
				}
				continue
			}
			for _, p := range dirs {
				p = filepath.Join(rel, p)
				if list {
					name, _ := filepath.Rel(rel, p)
					if rel == "" {
						name = p
					}
					add(p, filepath.ToSlash(name))
				}
				if system.IsDir(filepath.Join(e.Dir, p, "node_modules")) {
					modules(filepath.Join(p, "node_modules"), depth+1, true)
				}
			}
		}
	}
	modules("", 0, false)
	return out
}

func (e *Env) versionAt(rel string) string {
	var d struct{ Version string }
	p, err := system.Below(e.Dir, filepath.Join(rel, "package.json"))
	if err != nil {
		return ""
	}
	raw, err := system.ReadSmall(p)
	if err != nil || json.Unmarshal(raw, &d) != nil {
		return ""
	}
	return d.Version
}

// Audit looks up every installed package in the lists of harmful packages and
// known security problems. It reads files and changes nothing.
func Audit(ctx context.Context, items []*model.Item) (*model.Audit, error) {
	out := &model.Audit{Unread: []string{}, Findings: []model.Finding{}}
	type place struct {
		env   *Env
		pack  Installed
		inner bool
	}
	at := map[string]map[Want][]place{Python: {}, Npm: {}}
	for _, it := range items {
		if !Audited(it) {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		e, err := readAny(it)
		if err != nil {
			out.Unread = append(out.Unread, it.Path)
			continue
		}
		out.Places++
		note := func(p Installed, inner bool) {
			if w := (Want{p.Name, p.Version}); ValidName(e.Kind, p.Name) && ValidVersion(p.Version) {
				at[e.Kind][w] = append(at[e.Kind][w], place{e, p, inner})
			}
		}
		for _, p := range e.Packages {
			note(p, false)
		}
		if e.Kind == Npm {
			for _, p := range e.inner() {
				note(p, true)
			}
		}
	}
	for kind, wants := range at {
		l := []Want{}
		for w := range wants {
			l = append(l, w)
		}
		if len(l) == 0 {
			continue
		}
		slices.SortFunc(l, func(a, b Want) int { return strings.Compare(a.Name+" "+a.Version, b.Name+" "+b.Version) })
		out.Packages += len(l)
		bad, err := problems(ctx, kind, l)
		if err != nil {
			return nil, err
		}
		for w, p := range bad {
			for _, x := range wants[w] {
				out.Findings = append(out.Findings, model.Finding{Item: x.env.ID, Kind: kind, Name: w.Name, Version: w.Version, Folder: x.pack.Folder, Inner: x.inner, Problems: p})
			}
		}
	}
	sort.Slice(out.Findings, func(i, j int) bool {
		a, b := out.Findings[i], out.Findings[j]
		return a.Name+a.Version+a.Item+a.Folder < b.Name+b.Version+b.Item+b.Folder
	})
	out.Time = time.Now()
	return out, nil
}

// Still reports whether a finding is still true for an environment that was
// changed after the check.
func (e *Env) Still(f model.Finding) bool {
	if f.Inner {
		return e.versionAt(f.Folder) == f.Version
	}
	p := e.find(f.Name)
	return p != nil && p.Version == f.Version
}
