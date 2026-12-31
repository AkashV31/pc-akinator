package packages

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// oldestPip is the first one that can write its plan to a file and work on
// another environment.
const oldestPip = "23.0"

var needs = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)`)

func (e *Env) readPython() {
	e.site, e.Command, e.Joiner = scanner.SitePackages(e.Dir), "pip install ", "=="
	if p, err := system.Below(e.Dir, "pyvenv.cfg"); err == nil {
		raw, _ := system.ReadSmall(p)
		for _, l := range strings.Split(string(raw), "\n") {
			k, v, _ := strings.Cut(l, "=")
			switch v = strings.TrimSpace(v); strings.TrimSpace(k) {
			case "home":
				e.home = v
			case "version", "version_info":
				e.Runtime = pythonVersion.FindString(strings.TrimSuffix(strings.Split(v, ".final")[0], "."))
			}
		}
	} else {
		e.Command, e.Joiner = "conda install ", "="
		e.Blocked = "Conda looks after this environment, so change it with Conda."
	}
	for _, m := range []struct{ file, tool, command string }{{"uv.lock", "uv", "uv add "}, {"poetry.lock", "Poetry", "poetry add "}, {"Pipfile.lock", "Pipenv", "pipenv install "}, {"pdm.lock", "PDM", "pdm add "}} {
		if e.Blocked == "" && system.IsFile(filepath.Join(e.Project, m.file)) {
			e.Command = m.command
			e.Blocked = m.tool + " looks after this project and would undo a change made here, so change it with " + m.tool + "."
		}
	}
	if e.site == "" {
		e.Blocked = "The package folder of this environment is missing."
		return
	}
	e.listPython()
}

func (e *Env) listPython() {
	asked := e.requirements()
	at := map[string]int{}
	wants := map[string][]string{}
	for _, d := range system.Glob(e.site, "*.dist-info") {
		name, ver, ok := strings.Cut(strings.TrimSuffix(filepath.Base(d), ".dist-info"), "-")
		if !ok {
			continue
		}
		p := Installed{Name: name, Version: ver}
		if f, err := system.Below(e.site, filepath.Join(filepath.Base(d), "METADATA")); err == nil {
			raw, _ := system.ReadSmall(f)
			s := bufio.NewScanner(bytes.NewReader(raw))
			s.Buffer(nil, 1<<20)
			for s.Scan() && s.Text() != "" {
				k, v, _ := strings.Cut(s.Text(), ":")
				switch v = strings.TrimSpace(v); k {
				case "Name":
					if canon(v) == canon(name) {
						p.Name = v
					}
				case "Summary":
					p.Summary = short(v, 300)
				case "Requires-Dist":
					if n := needs.FindString(v); n != "" && !strings.Contains(v, "extra ==") {
						wants[canon(n)] = append(wants[canon(n)], canon(name))
					}
				}
			}
		}
		_, err := os.Lstat(filepath.Join(d, "REQUESTED"))
		p.Folder = e.folder(d, name)
		p.Asked = asked[canon(name)]
		p.Direct = err == nil || p.Asked != ""
		at[canon(name)] = len(e.Packages)
		e.Packages = append(e.Packages, p)
	}
	for i := range e.Packages {
		for _, by := range wants[canon(e.Packages[i].Name)] {
			if n := e.Packages[at[by]].Name; !slices.Contains(e.Packages[i].NeededBy, n) {
				e.Packages[i].NeededBy = append(e.Packages[i].NeededBy, n)
			}
		}
		if len(e.Packages[i].NeededBy) == 0 {
			e.Packages[i].Direct = true
		}
	}
}

// folder finds where a library's own code is. Its name can differ from the
// library's: Pillow is in a folder called PIL.
func (e *Env) folder(info, name string) string {
	names := []string{name, strings.ReplaceAll(canon(name), "-", "_")}
	if p, err := system.Below(info, "top_level.txt"); err == nil {
		raw, _ := system.ReadSmall(p)
		names = append(strings.Fields(string(raw)), names...)
	}
	for _, n := range append(names, filepath.Base(info)) {
		if strings.HasPrefix(n, "_") {
			continue
		}
		if p, err := system.Below(e.site, n); err == nil && n != "." && system.IsDir(p) {
			if rel, err := filepath.Rel(e.Dir, p); err == nil {
				return rel
			}
		}
	}
	return ""
}

// requirements maps package names to their line in requirements.txt.
func (e *Env) requirements() map[string]string {
	out := map[string]string{}
	if p, err := system.Below(e.Project, "requirements.txt"); err == nil {
		raw, _ := system.ReadSmall(p)
		for _, l := range strings.Split(string(raw), "\n") {
			l, _, _ = strings.Cut(l, "#")
			if l = strings.TrimSpace(l); needs.MatchString(l) {
				out[canon(needs.FindString(l))] = short(l, 80)
			}
		}
	}
	return out
}

func (e *Env) python() (string, error) {
	p := filepath.Join(e.Dir, "bin", "python")
	if runtime.GOOS == "windows" {
		p = filepath.Join(e.Dir, "Scripts", "python.exe")
	}
	if !system.IsFile(p) {
		return "", errors.New("the Python of this environment no longer works. Create the environment again")
	}
	return p, nil
}

// pip finds an installer that is new enough: the environment's own, or else
// the one of the Python it was made with.
func (e *Env) pip(ctx context.Context) ([]string, error) {
	py, err := e.python()
	if err != nil {
		return nil, err
	}
	if own := e.find("pip"); own != nil && compare(own.Version, oldestPip) >= 0 {
		return []string{py, "-I", "-m", "pip"}, nil
	}
	if system.LocalPath(e.home) {
		for _, n := range []string{"python.exe", "python3", "python"} {
			base := filepath.Join(e.home, n)
			if (runtime.GOOS == "windows") != strings.HasSuffix(n, ".exe") || !system.IsFile(base) {
				continue
			}
			out, err := run(ctx, time.Minute, os.TempDir(), "", base, "-I", "-m", "pip", "--version")
			if f := strings.Fields(string(out)); err == nil && len(f) > 1 && compare(f[1], oldestPip) >= 0 {
				return []string{base, "-I", "-m", "pip", "--python", py}, nil
			}
		}
	}
	return nil, fmt.Errorf("this environment has no pip, or one that is too old. Open a terminal and run:\n\"%s\" -m ensurepip --upgrade\n\"%s\" -m pip install --upgrade pip", py, py)
}

var pipOptions = []string{"--isolated", "--disable-pip-version-check", "--no-input", "--no-color"}

func (e *Env) install(pip []string, more ...string) []string {
	return slices.Concat(pip, pipOptions, []string{"install", "--quiet", "--only-binary", ":all:", "--index-url", PyPI + "/simple"}, more)
}

type pipReport struct {
	Install []struct {
		Metadata struct {
			Name, Version string
			Needs         []string `json:"requires_dist"`
		}
		Download struct {
			URL     string
			Archive struct{ Hashes map[string]string } `json:"archive_info"`
		} `json:"download_info"`
	}
}

func (e *Env) planPython(ctx context.Context, p *Plan, wants []Want, undo bool, newest time.Time) error {
	pip, err := e.pip(ctx)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "pc-akinator-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	report := filepath.Join(work, "report.json")
	args := e.install(pip, "--dry-run", "--report", report)
	if undo {
		args = append(args, "--no-deps")
	} else if v := e.pipVersion(pip); compare(v, "26.0") >= 0 {
		args = append(args, "--uploaded-prior-to", newest.UTC().Format(time.RFC3339))
	}
	args = append(args, "--")
	needed := map[string][]string{}
	some := false
	for _, w := range wants {
		if w.Version != "" {
			args, some = append(args, w.Name+"=="+w.Version), true
		} else if have := e.find(w.Name); have != nil {
			p.Changes = append(p.Changes, Change{Name: have.Name, From: have.Version})
		}
	}
	if some {
		if _, err := run(ctx, 10*time.Minute, work, "", args...); err != nil {
			return explain(err)
		}
		raw, err := os.ReadFile(report)
		var got pipReport
		if err != nil || json.Unmarshal(raw, &got) != nil {
			return errors.New("the plan that pip made could not be read")
		}
		for _, x := range got.Install {
			m, sum := x.Metadata, x.Download.Archive.Hashes["sha256"]
			if !ValidName(Python, m.Name) || !ValidVersion(m.Version) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(sum) {
				return fmt.Errorf("pip answered with something unexpected for %s", short(m.Name, 80))
			}
			c := Change{Name: m.Name, To: m.Version, sum: sum}
			if have := e.find(m.Name); have != nil {
				c.From = have.Version
			}
			if c.From == c.To {
				continue
			}
			needed[canon(m.Name)] = m.Needs
			p.Changes = append(p.Changes, c)
		}
	}
	p.Conflicts, err = e.conflicts(ctx, pip, p.Changes, needed)
	if err != nil {
		p.Warnings = append(p.Warnings, "Could not check whether the other packages accept this change.")
	}
	return nil
}

func (e *Env) pipVersion(pip []string) string {
	if len(pip) == 4 {
		return e.find("pip").Version
	}
	return oldestPip
}

func explain(err error) error {
	s := err.Error()
	if strings.Contains(s, "No matching distribution") || strings.Contains(s, "Could not find a version") {
		return errors.New("there is no ready-made file of this version, or of something it needs, for this computer and Python version. Installing from source code would run the package's own program, so it is not done here")
	}
	return err
}

// The other packages in the environment may need a version that the change
// takes away. pip only says so afterwards, so this works it out before.
const conflictScript = `
import json, sys
from importlib import metadata
from pip._vendor.packaging.requirements import Requirement
from pip._vendor.packaging.utils import canonicalize_name as canon
site, changes = json.load(sys.stdin)
have, needs = {}, {}
for d in metadata.distributions(path=[site]):
    n = d.metadata["Name"]
    if n:
        have[canon(n)], needs[canon(n)] = d.version, (n, d.requires or [])
def clashes():
    out = set()
    for n, reqs in needs.values():
        for r in reqs:
            try:
                r = Requirement(r)
                if r.marker and not r.marker.evaluate({"extra": ""}):
                    continue
            except Exception:
                continue
            v = have.get(canon(r.name))
            if v is None or not r.specifier.contains(v, prereleases=True):
                out.add((n, r.name + str(r.specifier), v or ""))
    return out
before = clashes()
for n, v, reqs in changes:
    k = canon(n)
    if v:
        have[k], needs[k] = v, (n, reqs)
    else:
        have.pop(k, None); needs.pop(k, None)
print(json.dumps(sorted(clashes() - before)))
`

func (e *Env) conflicts(ctx context.Context, pip []string, l []Change, needed map[string][]string) ([]string, error) {
	changes := [][]any{}
	for _, c := range l {
		r := needed[canon(c.Name)]
		if r == nil {
			r = []string{}
		}
		changes = append(changes, []any{c.Name, c.To, r})
	}
	in, _ := json.Marshal([]any{e.site, changes})
	out, err := run(ctx, time.Minute, os.TempDir(), string(in), pip[0], "-I", "-c", conflictScript)
	if err != nil {
		return nil, err
	}
	var got [][3]string
	if err := json.Unmarshal(bytes.TrimSpace(out), &got); err != nil {
		return nil, err
	}
	text := []string{}
	for _, g := range got {
		s := fmt.Sprintf("%s needs %s", g[0], g[1])
		if g[2] != "" {
			s += ", but this would leave " + g[2]
		} else {
			s += ", which would be missing"
		}
		text = append(text, short(s, 200))
	}
	return text, nil
}

func (e *Env) freeze() []string {
	out := []string{}
	for _, p := range e.Packages {
		out = append(out, p.Name+"=="+p.Version)
	}
	sort.Strings(out)
	return out
}

// applyPython installs exactly the files that were checked: each one has to
// match its checksum, and nothing else may be added.
func (e *Env) applyPython(ctx context.Context, p *Plan) error {
	pip, err := e.pip(ctx)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "pc-akinator-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	var list strings.Builder
	var gone []string
	for _, c := range p.Changes {
		if c.To == "" {
			gone = append(gone, c.Name)
		} else {
			fmt.Fprintf(&list, "%s==%s --hash=sha256:%s\n", c.Name, c.To, c.sum)
		}
	}
	if list.Len() > 0 {
		file := filepath.Join(work, "exact.txt")
		if err := os.WriteFile(file, []byte(list.String()), 0o600); err != nil {
			return err
		}
		if _, err := run(ctx, 30*time.Minute, work, "", e.install(pip, "--no-deps", "--require-hashes", "-r", file)...); err != nil {
			return err
		}
	}
	if len(gone) > 0 {
		if _, err := run(ctx, 5*time.Minute, work, "", slices.Concat(pip, pipOptions, []string{"uninstall", "--quiet", "--yes", "--"}, gone)...); err != nil {
			return err
		}
	}
	return nil
}
