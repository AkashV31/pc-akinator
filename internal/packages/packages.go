// Package packages shows what a Python environment or a node_modules folder
// holds, checks packages against public lists, and installs exact versions.
//
// Nothing is changed without a plan that the user has seen: Plan works out
// every package that would change and checks it, Apply installs exactly that.
package packages

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

const (
	Python = "python"
	Npm    = "npm"
)

// Env is one environment as it is on disk now.
type Env struct {
	ID       string      `json:"id"`
	Kind     string      `json:"kind"`
	Dir      string      `json:"dir"`     // the environment or node_modules folder
	Project  string      `json:"project"` // the folder that has to be trusted before a change
	Name     string      `json:"name"`
	Runtime  string      `json:"runtime"` // version of Python
	Blocked  string      `json:"blocked"` // why the app can't change it
	Command  string      `json:"command"` // how to change it by hand; ends where name and version go
	Joiner   string      `json:"joiner"`  // what stands between name and version in that command
	Packages []Installed `json:"packages"`

	site string
	home string // the folder of the Python this environment was made with
}

type Installed struct {
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Size     int64    `json:"size"`
	Summary  string   `json:"summary"`
	Direct   bool     `json:"direct"`   // asked for by name, not only needed by another package
	NeededBy []string `json:"neededBy"` // installed packages that need it
	Asked    string   `json:"asked"`    // what the project's own file asks for
	Script   bool     `json:"script"`   // wants to run its own setup program
	Folder   string   `json:"folder"`   // where it is, inside the environment
}

// Read looks at an environment without running anything in it.
func Read(it *model.Item) (*Env, error) {
	e := &Env{ID: it.ID, Dir: it.Path, Project: it.Project, Name: it.Name}
	if it.ProjectName != "" && it.ProjectName != it.Name {
		e.Name = it.ProjectName + " " + it.Name
	}
	if !system.IsDir(it.Path) {
		return nil, errors.New("this folder is no longer there; scan again")
	}
	if _, err := system.Below(filepath.Dir(it.Path), filepath.Base(it.Path)); err != nil {
		return nil, err
	}
	if e.Project == "" {
		e.Project = filepath.Dir(it.Path)
	}
	sizes := map[string]int64{}
	for _, p := range it.Packages {
		sizes[canon(p.Name)] += p.Size
	}
	switch it.Category {
	case model.CatEnvs:
		e.Kind = Python
		e.readPython()
	case model.CatNode:
		e.Kind = Npm
		e.Project = filepath.Dir(it.Path)
		e.readNode()
	default:
		return nil, errors.New("this is not a package folder")
	}
	for i := range e.Packages {
		p := &e.Packages[i]
		p.Size = sizes[canon(p.Name)]
		if p.NeededBy == nil {
			p.NeededBy = []string{}
		}
	}
	return e, nil
}

func (e *Env) find(name string) *Installed {
	for i := range e.Packages {
		if e.same(e.Packages[i].Name, name) {
			return &e.Packages[i]
		}
	}
	return nil
}

func (e *Env) same(a, b string) bool {
	if e.Kind == Python {
		return canon(a) == canon(b)
	}
	return a == b
}

var separators = regexp.MustCompile(`[-_.]+`)

// canon is how PyPI compares names: Foo_Bar and foo-bar are the same package.
func canon(name string) string { return strings.ToLower(separators.ReplaceAllString(name, "-")) }

// Names and versions end up in commands, so only the plain form is let
// through: no addresses, file paths or options.
var (
	pythonName  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,98}[A-Za-z0-9])?$`)
	npmName     = regexp.MustCompile(`^(@[a-z0-9~-][a-z0-9._~-]{0,98}/)?[A-Za-z0-9~][A-Za-z0-9._~-]{0,212}$`)
	versionForm = regexp.MustCompile(`^[0-9][0-9A-Za-z.!+_-]{0,98}$`)
)

func ValidName(kind, name string) bool {
	if kind == Python {
		return pythonName.MatchString(name)
	}
	return npmName.MatchString(name)
}

func ValidVersion(v string) bool { return versionForm.MatchString(v) }

// Want is one package at one exact version. An empty version removes it, which
// only going back does.
type Want struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (e *Env) check(wants []Want, undo bool) error {
	if e.Blocked != "" {
		return errors.New(e.Blocked)
	}
	if len(wants) == 0 || len(wants) > 200 {
		return errors.New("choose a package first")
	}
	for _, w := range wants {
		if !ValidName(e.Kind, w.Name) {
			return errors.New("that is not a package name. Type only the name, without a link, a command or a version")
		}
		if !ValidVersion(w.Version) && !(undo && w.Version == "") {
			return errors.New("that is not a version number")
		}
		if have := e.find(w.Name); e.Kind == Npm && have != nil && !have.Direct {
			return fmt.Errorf("%s is only here because another package needs it. Change that one instead", w.Name)
		}
	}
	return nil
}
