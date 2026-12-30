package packages

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/system"
)

type npmProject struct {
	Dependencies, DevDependencies, OptionalDependencies map[string]string
	Workspaces                                          any
}

type lockEntry struct {
	Name, Version, Resolved, Integrity string
	HasInstallScript, Link             bool
	Dependencies                       map[string]string
}

type lockFile struct{ Packages map[string]lockEntry }

func (e *Env) file(name string) ([]byte, error) {
	p, err := system.Below(e.Project, name)
	if err != nil {
		return nil, err
	}
	return system.ReadSmall(p)
}

func (e *Env) lock() (lockFile, []byte, error) {
	var l lockFile
	p, err := system.Below(e.Project, "package-lock.json")
	if err != nil {
		return l, nil, err
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() > 64<<20 {
		return l, nil, errors.New("package-lock.json is too large")
	}
	raw, err := os.ReadFile(p)
	if err == nil {
		err = json.Unmarshal(raw, &l)
	}
	return l, raw, err
}

func (e *Env) readNode() {
	e.Command, e.Joiner = "npm install ", "@"
	var own npmProject
	raw, err := e.file("package.json")
	if err != nil || json.Unmarshal(raw, &own) != nil {
		e.Blocked = "This project has no package.json that can be read."
	}
	e.Blocked = first(e.Blocked, e.nodeBlock(own))
	asked := map[string]string{}
	for _, m := range []map[string]string{own.OptionalDependencies, own.DevDependencies, own.Dependencies} {
		for k, v := range m {
			asked[k] = short(v, 80)
		}
	}
	lock, _, lockErr := e.lock()
	if e.Blocked == "" && lockErr != nil {
		e.Blocked = "This project has no package-lock.json that can be read, so npm would change everything at once. Run npm install in the project first."
	} else if e.Blocked == "" && len(lock.Packages) == 0 {
		e.Blocked = "The package-lock.json of this project is from an old npm. Run npm install in the project first."
	}
	at := map[string]int{}
	add := func(name, dir string) {
		var d struct {
			Version, Description string
			Dependencies         map[string]string
		}
		p, err := system.Below(e.Dir, filepath.Join(dir, "package.json"))
		if err != nil {
			return
		}
		raw, err := system.ReadSmall(p)
		if err != nil || json.Unmarshal(raw, &d) != nil {
			return
		}
		at[name] = len(e.Packages)
		e.Packages = append(e.Packages, Installed{Name: name, Folder: dir, Version: d.Version, Summary: short(d.Description, 300), Asked: asked[name], Direct: asked[name] != "", Script: lock.Packages["node_modules/"+name].HasInstallScript})
	}
	for _, d := range system.Subdirs(e.Dir) {
		n := filepath.Base(d)
		if strings.HasPrefix(n, "@") {
			for _, s := range system.Subdirs(d) {
				add(n+"/"+filepath.Base(s), filepath.Join(n, filepath.Base(s)))
			}
		} else if !strings.HasPrefix(n, ".") {
			add(n, n)
		}
	}
	for k, x := range lock.Packages {
		if !strings.Contains(k, "node_modules/") {
			continue
		}
		by := nameOf(k)
		for n := range x.Dependencies {
			if i, ok := at[n]; ok && !slices.Contains(e.Packages[i].NeededBy, by) {
				e.Packages[i].NeededBy = append(e.Packages[i].NeededBy, by)
			}
		}
	}
	for i := range e.Packages {
		sort.Strings(e.Packages[i].NeededBy)
	}
}

func first(l ...string) string {
	for _, s := range l {
		if s != "" {
			return s
		}
	}
	return ""
}

// Settings a project may have in its .npmrc. Others can change where packages
// come from or which programs run.
var harmless = []string{"save-exact", "save-prefix", "legacy-peer-deps", "strict-peer-deps", "fund", "audit", "engine-strict", "package-lock", "loglevel", "progress", "update-notifier", "min-release-age", "ignore-scripts", "allow-git", "allow-remote"}

// nodeBlock finds what makes a project too special to change here.
func (e *Env) nodeBlock(own npmProject) string {
	for _, m := range []struct{ file, tool, command string }{{"pnpm-lock.yaml", "pnpm", "pnpm add "}, {"yarn.lock", "Yarn", "yarn add "}, {"bun.lock", "Bun", "bun add "}, {"bun.lockb", "Bun", "bun add "}} {
		if system.IsFile(filepath.Join(e.Project, m.file)) {
			e.Command = m.command
			return m.tool + " looks after this project, so change it with " + m.tool + "."
		}
	}
	if own.Workspaces != nil {
		return "This project is made of several smaller ones (workspaces), so change it in the terminal."
	}
	for dir := filepath.Dir(e.Project); ; dir = filepath.Dir(dir) {
		var up npmProject
		if raw, err := system.ReadSmall(filepath.Join(dir, "package.json")); err == nil && json.Unmarshal(raw, &up) == nil && up.Workspaces != nil {
			return "This project is part of a larger one (a workspace), so change it in the terminal."
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	for _, m := range []map[string]string{own.Dependencies, own.DevDependencies, own.OptionalDependencies} {
		for name, v := range m {
			if strings.HasPrefix(v, "file:") || strings.HasPrefix(v, "link:") || strings.HasPrefix(v, "workspace:") || strings.HasPrefix(v, ".") {
				return "This project uses a package from a folder on this computer (" + short(name, 60) + "), so change it in the terminal."
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(e.Project, ".npmrc")); err == nil {
		raw, err := e.file(".npmrc")
		if err != nil {
			return "The .npmrc file of this project can't be read."
		}
		for _, l := range strings.Split(string(raw), "\n") {
			l = strings.TrimSpace(l)
			k, _, _ := strings.Cut(l, "=")
			if l != "" && l[0] != '#' && l[0] != ';' && !slices.Contains(harmless, strings.TrimSpace(k)) {
				return "This project has its own npm settings (" + short(k, 40) + " in .npmrc), so change it in the terminal."
			}
		}
	}
	return ""
}

// npm finds Node.js and npm's own script. Running the script directly avoids
// npm.cmd, where Windows would read special characters in arguments.
func npm() ([]string, error) {
	node, err := exec.LookPath("node")
	home := system.HomeDir()
	var dirs []string
	if runtime.GOOS != "windows" { // an app opened from Finder does not get the terminal's search path
		dirs = []string{"/opt/homebrew/bin", "/usr/local/bin", filepath.Join(home, ".volta", "bin")}
		nvm := system.Glob(home, ".nvm", "versions", "node", "v*", "bin")
		sort.Slice(nvm, func(i, j int) bool {
			v := func(p string) string { return strings.TrimPrefix(filepath.Base(filepath.Dir(p)), "v") }
			return compare(v(nvm[i]), v(nvm[j])) > 0
		})
		dirs = append(dirs, nvm...)
	}
	for _, d := range dirs {
		if p := filepath.Join(d, "node"); err != nil && system.IsFile(p) {
			node, err = p, nil
		}
	}
	if err != nil || !filepath.IsAbs(node) {
		return nil, errors.New("Node.js was not found on this computer. Install it from nodejs.org, then try again")
	}
	scripts := []string{filepath.Join(filepath.Dir(node), "node_modules", "npm", "bin", "npm-cli.js")}
	if runtime.GOOS == "windows" {
		scripts = append([]string{filepath.Join(system.EnvPath("APPDATA", filepath.Join(home, "AppData", "Roaming")), "npm", "node_modules", "npm", "bin", "npm-cli.js")}, scripts...)
	} else {
		scripts = append([]string{filepath.Join(filepath.Dir(node), "..", "lib", "node_modules", "npm", "bin", "npm-cli.js")}, scripts...)
		for _, n := range []string{filepath.Join(filepath.Dir(node), "npm"), "/usr/share/nodejs/npm/bin/npm-cli.js"} {
			if real, err := filepath.EvalSymlinks(n); err == nil && filepath.Base(real) == "npm-cli.js" {
				scripts = append(scripts, real)
			}
		}
	}
	for _, s := range scripts {
		if system.IsFile(s) {
			return []string{node, s}, nil
		}
	}
	return nil, errors.New("npm was not found next to Node.js. Install Node.js again from nodejs.org")
}

// npmInstall has to be started inside the project. With --prefix, npm on Windows
// adds the project to itself as a dependency.
func npmInstall(cmd []string, more ...string) []string {
	return slices.Concat(cmd, []string{"install", "--ignore-scripts", "--registry", NpmJS + "/", "--allow-git=root", "--allow-remote=root", "--no-audit", "--no-fund", "--no-update-notifier", "--no-color", "--loglevel=error"}, more)
}

// nameOf turns node_modules/a/node_modules/@b/c into @b/c.
func nameOf(k string) string { return k[strings.LastIndex(k, "node_modules/")+len("node_modules/"):] }

func (e *Env) planNode(ctx context.Context, p *Plan, wants []Want, undo *files, newest time.Time) error {
	cmd, err := npm()
	if err != nil {
		return err
	}
	old, oldLock, err := e.lock()
	if err != nil {
		return err
	}
	pkg, err := e.file("package.json")
	if err != nil {
		return err
	}
	p.was = files{pkg, oldLock}
	if undo != nil {
		p.now = *undo
	} else {
		if p.now, err = e.resolve(ctx, cmd, wants, newest); err != nil {
			return err
		}
	}
	var now lockFile
	if err := json.Unmarshal(p.now.Lock, &now); err != nil {
		return errors.New("the plan that npm made could not be read")
	}
	seen := map[string]bool{}
	for _, k := range sorted(old.Packages, now.Packages) {
		a, had := old.Packages[k]
		b, has := now.Packages[k]
		if k == "" || !strings.Contains(k, "node_modules/") || a.Link || b.Link || had && has && a.Version == b.Version && a.Resolved == b.Resolved && a.Integrity == b.Integrity {
			continue
		}
		c := Change{Name: nameOf(k), From: a.Version, To: b.Version, sum: b.Integrity, script: b.HasInstallScript}
		if has {
			if b.Name != "" && b.Name != c.Name { // installed under another name
				c.real = b.Name
			}
			if !strings.HasPrefix(b.Resolved, NpmJS+"/") || b.Integrity == "" || !ValidVersion(b.Version) || !ValidName(Npm, first(c.real, c.Name)) {
				return fmt.Errorf("%s would not come from npm but from %s, so this is not done here", c.Name, short(first(b.Resolved, "an unknown place"), 120))
			}
			if had && c.From == c.To {
				return fmt.Errorf("npm now offers a different file for %s %s than the one this project has. Published versions should never change, so nothing was done", c.Name, c.To)
			}
		}
		if id := c.Name + "\n" + c.From + "\n" + c.To; !seen[id] {
			seen[id] = true
			p.Changes = append(p.Changes, c)
		}
	}
	return nil
}

func sorted(maps ...map[string]lockEntry) []string {
	var out []string
	for i, m := range maps {
		for k := range m {
			if _, ok := maps[0][k]; i == 0 || !ok {
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}

// files are the two files that say what a Node project uses.
type files struct{ Package, Lock []byte }

// resolve lets npm work out the new files in an empty folder, so the project
// stays as it is until the user agrees.
func (e *Env) resolve(ctx context.Context, cmd []string, wants []Want, newest time.Time) (files, error) {
	var out files
	work, err := os.MkdirTemp("", "pc-akinator-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(work)
	for _, n := range []string{"package.json", "package-lock.json", ".npmrc"} {
		var raw []byte
		if n == "package-lock.json" {
			_, raw, err = e.lock()
		} else {
			raw, err = e.file(n)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(work, n), raw, 0o600)
		} else if n == ".npmrc" {
			err = nil
		}
		if err != nil {
			return out, err
		}
	}
	// Each package keeps the way its version is written: ^1.2.3, ~1.2.3 or 1.2.3.
	groups := map[string][]string{}
	for _, w := range wants {
		style := "--save-prefix=^"
		if have := e.find(w.Name); have != nil && have.Asked != "" {
			if strings.HasPrefix(have.Asked, "~") {
				style = "--save-prefix=~"
			} else if have.Asked[0] >= '0' && have.Asked[0] <= '9' {
				style = "--save-exact"
			}
		}
		groups[style] = append(groups[style], w.Name+"@"+w.Version)
	}
	for style, l := range groups {
		args := npmInstall(cmd, "--package-lock-only", style, "--before="+newest.UTC().Format(time.RFC3339), "--")
		if _, err := run(ctx, 10*time.Minute, work, "", append(args, l...)...); err != nil {
			return out, fmt.Errorf("npm can't make this change:\n%w", err)
		}
	}
	if out.Package, err = os.ReadFile(filepath.Join(work, "package.json")); err == nil {
		out.Lock, err = os.ReadFile(filepath.Join(work, "package-lock.json"))
	}
	return out, err
}

func (f files) mark() string {
	h := sha256.New()
	h.Write(f.Package)
	h.Write([]byte{0})
	h.Write(f.Lock)
	return hex.EncodeToString(h.Sum(nil))
}

func (e *Env) current() files {
	pkg, _ := e.file("package.json")
	_, lock, _ := e.lock()
	return files{pkg, lock}
}

func (e *Env) put(f files) error {
	for name, raw := range map[string][]byte{"package.json": f.Package, "package-lock.json": f.Lock} {
		p, err := system.Below(e.Project, name)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if fi, err := os.Stat(p); err == nil {
			mode = fi.Mode().Perm()
		}
		f, err := os.CreateTemp(e.Project, "."+name+"-") // a new file, so a link left there is not followed
		if err != nil {
			return err
		}
		_, err = f.Write(raw)
		if e := f.Close(); err == nil {
			err = e
		}
		if err == nil {
			err = os.Chmod(f.Name(), mode)
		}
		if err == nil {
			err = os.Rename(f.Name(), p)
		}
		if err != nil {
			os.Remove(f.Name())
			return err
		}
	}
	return nil
}

// applyNode puts the checked files in place and lets npm install what they
// name. npm refuses a download that doesn't match the checksum in the file.
func (e *Env) applyNode(ctx context.Context, p *Plan) error {
	cmd, err := npm()
	if err != nil {
		return err
	}
	if e.current().mark() != p.was.mark() {
		return errors.New("package.json or package-lock.json was changed meanwhile. Look at the plan again")
	}
	err = e.put(p.now)
	if err == nil {
		_, err = run(ctx, 30*time.Minute, e.Project, "", npmInstall(cmd)...)
	}
	if err == nil {
		return nil
	}
	if back := e.put(p.was); back != nil {
		return fmt.Errorf("%w\nThe old package.json could not be put back: %v", err, back)
	}
	if _, back := run(ctx, 30*time.Minute, e.Project, "", npmInstall(cmd)...); back != nil {
		return fmt.Errorf("%w\nYour package.json is as it was. Close programs that use this project, then run npm install in it", err)
	}
	return fmt.Errorf("%w\nEverything was put back as it was", err)
}
