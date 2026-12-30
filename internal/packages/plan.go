package packages

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// Change is one package in a plan, with what the checks found.
type Change struct {
	Name      string    `json:"name"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Asked     bool      `json:"asked"` // chosen by the user, not only needed by it
	Published time.Time `json:"published"`
	Publisher string    `json:"publisher"` // the public code it was built from, when there is proof
	Downloads int       `json:"downloads"` // last week, npm only; -1 when unknown
	Summary   string    `json:"summary"`
	Problems  []Problem `json:"problems"`
	Notes     []string  `json:"notes"` // reasons to look twice

	sum    string // checksum the installer has to find
	script bool
	real   string // the package's own name, when it is installed under another
}

type Plan struct {
	ID        string   `json:"id"`
	Env       string   `json:"env"`
	Changes   []Change `json:"changes"`
	Stops     []string `json:"stops"`     // reasons why it can't be done
	Warnings  []string `json:"warnings"`  // about the change as a whole
	Conflicts []string `json:"conflicts"` // other packages that would no longer fit
	Undo      string   `json:"undo"`      // the change that this plan takes back

	made     time.Time
	was, now files
}

// Make works out what a change would do and checks every package in it.
func Make(ctx context.Context, e *Env, wants []Want) (*Plan, error) {
	if err := e.check(wants, false); err != nil {
		return nil, err
	}
	// Whatever else gets pulled in should be a week old, like the chosen versions.
	newest := time.Now().Add(-Cooldown)
	asked := map[string]*Info{}
	var mu sync.Mutex
	err := each(wants, func(w Want) error {
		info, err := Lookup(ctx, e.Kind, w.Name, e.Runtime)
		if err != nil {
			return err
		}
		r := info.release(w.Version)
		if r == nil {
			return fmt.Errorf("%s has no version %s", w.Name, w.Version)
		} else if r.NoFit != "" {
			return fmt.Errorf("%s %s can't be installed here: %s", w.Name, w.Version, r.NoFit)
		}
		mu.Lock()
		defer mu.Unlock()
		asked[canon(w.Name)] = info
		if t := r.Time.Add(time.Minute); t.After(newest) {
			newest = t
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	p := newPlan(e)
	if e.Kind == Python {
		err = e.planPython(ctx, p, wants, false, newest)
	} else {
		err = e.planNode(ctx, p, wants, nil, newest)
	}
	if err != nil {
		return nil, err
	}
	return p, p.review(ctx, e, wants, asked)
}

func newPlan(e *Env) *Plan {
	b := make([]byte, 12)
	rand.Read(b)
	return &Plan{ID: hex.EncodeToString(b), Env: e.ID, Changes: []Change{}, Stops: []string{}, Warnings: []string{}, Conflicts: []string{}, made: time.Now()}
}

// MakeUndo plans the way back from an earlier change.
func MakeUndo(ctx context.Context, e *Env, rec *model.PackageRecord) (*Plan, error) {
	if e.Blocked != "" {
		return nil, errors.New(e.Blocked)
	}
	p := newPlan(e)
	p.Undo = rec.ID
	var wants []Want
	for _, c := range rec.Changes {
		if e.Kind == Npm || e.find(c.Name) != nil || c.From != "" {
			wants = append(wants, Want{c.Name, c.From})
		}
	}
	var err error
	if e.Kind == Python {
		if err := e.check(wants, true); err != nil {
			return nil, err
		}
		err = e.planPython(ctx, p, wants, true, time.Now())
	} else {
		if e.current().mark() != rec.After {
			return nil, errors.New("package.json or package-lock.json was changed since, and going back would undo that too. Pick an older version of the package instead")
		}
		var f files
		if f, err = saved(rec.ID); err == nil {
			err = e.planNode(ctx, p, nil, &f, time.Now())
		}
	}
	if err != nil {
		return nil, err
	}
	return p, p.review(ctx, e, wants, map[string]*Info{})
}

// review checks each package of a plan. If the lists of harmful packages can't
// be reached, there is no plan.
func (p *Plan) review(ctx context.Context, e *Env, wants []Want, known map[string]*Info) error {
	var l []Want
	for _, c := range p.Changes {
		if c.To != "" {
			l = append(l, Want{first(c.real, c.Name), c.To})
		}
	}
	if len(l) == 0 {
		return nil
	}
	if len(l) > 400 {
		return errors.New("this would change more than 400 packages at once. Do it in the terminal")
	}
	bad, err := problems(ctx, e.Kind, l)
	if err != nil {
		return fmt.Errorf("the packages could not be checked, so nothing was planned: %w", err)
	}
	var mu sync.Mutex
	stop := func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		p.Stops = append(p.Stops, fmt.Sprintf(format, a...))
	}
	at := make([]int, len(p.Changes))
	for i := range at {
		at[i] = i
	}
	err = each(at, func(i int) error {
		c := &p.Changes[i]
		c.Problems, c.Notes, c.Downloads = []Problem{}, []string{}, -1
		c.Asked = slices.ContainsFunc(wants, func(w Want) bool { return e.same(w.Name, c.Name) })
		if c.To == "" {
			return nil
		}
		name := first(c.real, c.Name)
		c.Problems = append(c.Problems, bad[Want{name, c.To}]...)
		for _, x := range c.Problems {
			if x.Malware {
				stop("%s %s is on a public list of harmful packages (%s). Do not install it.", c.Name, c.To, x.ID)
			}
		}
		info := known[canon(name)]
		if info == nil {
			var err error
			if info, err = Lookup(ctx, e.Kind, name, e.Runtime); err != nil {
				return err
			}
		}
		r := info.release(c.To)
		if r == nil {
			stop("%s no longer has a version %s.", c.Name, c.To)
			return nil
		}
		c.Published, c.Summary = r.Time, info.Summary
		if e.Kind == Python && !slices.Contains(r.checksums, c.sum) {
			stop("The file of %s %s does not match the checksum on PyPI.", c.Name, c.To)
		} else if e.Kind == Npm {
			var doc struct{ Dist struct{ Integrity string } }
			if err := ask(ctx, NpmJS+"/"+strings.Replace(name, "/", "%2f", 1)+"/"+c.To, "", nil, &doc); err != nil {
				return err
			}
			if doc.Dist.Integrity != c.sum {
				stop("The file of %s %s does not match the checksum on npm.", c.Name, c.To)
			}
		}
		if r.Pulled != "" {
			c.Notes = append(c.Notes, "Its author advises against this version: "+short(r.Pulled, 200))
		}
		if !r.Time.IsZero() && time.Since(r.Time) < Cooldown {
			c.Notes = append(c.Notes, "This version is less than a week old. Harmful versions are mostly found in the first days.")
		}
		if c.script {
			c.Notes = append(c.Notes, "It wants to run its own setup program, which PC Akinator does not allow. If it doesn't work afterwards and you trust it, run: npm rebuild "+c.Name)
		}
		if c.From == "" && p.Undo == "" {
			if like := lookalike(e.Kind, name); like != "" {
				c.Notes = append(c.Notes, fmt.Sprintf("The name is very close to the popular package %s. Check that you mean this one.", like))
			}
			if !info.First.IsZero() && time.Since(info.First) < 60*24*time.Hour {
				c.Notes = append(c.Notes, "This package first appeared less than two months ago.")
			}
			if e.Kind == Npm {
				if c.Downloads = downloads(ctx, name); c.Downloads >= 0 && c.Downloads < 1000 {
					c.Notes = append(c.Notes, fmt.Sprintf("Rarely used: %d downloads last week.", c.Downloads))
				}
			}
		}
		if c.Asked {
			c.Publisher = publisher(ctx, e.Kind, name, r)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("the packages could not be checked, so nothing was planned: %w", err)
	}
	slices.Sort(p.Stops)
	slices.SortStableFunc(p.Changes, func(a, b Change) int {
		rank := func(c Change) int {
			if c.Asked {
				return 0
			} else if len(c.Problems)+len(c.Notes) > 0 {
				return 1
			}
			return 2
		}
		return rank(a) - rank(b)
	})
	for _, c := range p.Changes {
		if have := e.find(c.Name); e.Kind == Python && have != nil && strings.Contains(have.Asked, "=="+c.From) && c.From != "" {
			p.Warnings = append(p.Warnings, fmt.Sprintf("requirements.txt still says %s. Change that line too, or the old version comes back when you create the environment again.", have.Asked))
		}
	}
	return nil
}

// Apply installs a plan and returns a record to go back with.
func Apply(ctx context.Context, e *Env, p *Plan) (*model.PackageRecord, error) {
	if len(p.Stops) > 0 {
		return nil, errors.New(p.Stops[0])
	} else if len(p.Changes) == 0 {
		return nil, errors.New("there is nothing to change")
	} else if p.Env != e.ID || time.Since(p.made) > 30*time.Minute {
		return nil, errors.New("this plan is too old. Start again")
	} else if e.Blocked != "" {
		return nil, errors.New(e.Blocked)
	}
	for _, c := range p.Changes { // the environment must still be what the plan was made for
		if have := e.find(c.Name); e.Kind == Python && (have == nil && c.From != "" || have != nil && have.Version != c.From) {
			return nil, errors.New("this environment was changed meanwhile. Start again")
		}
	}
	rec := &model.PackageRecord{ID: p.ID, Time: time.Now(), Env: e.ID, EnvName: e.Name, Changes: []model.PackageChange{}}
	for _, c := range p.Changes {
		rec.Changes = append(rec.Changes, model.PackageChange{Name: c.Name, From: c.From, To: c.To})
	}
	if e.Kind == Python {
		rec.Before = e.freeze()
		return rec, e.applyPython(ctx, p)
	}
	if err := save(p.ID, p.was); err != nil {
		return nil, fmt.Errorf("the old versions could not be saved, so nothing was changed: %w", err)
	}
	err := e.applyNode(ctx, p)
	rec.After = e.current().mark()
	return rec, err
}

// Mark is the fingerprint of a Node project's files, empty for Python.
func (e *Env) Mark() string {
	if e.Kind == Python {
		return ""
	}
	return e.current().mark()
}

func keptIn(id string) string { return filepath.Join(system.DataDir(), "packages", id) }

func save(id string, f files) error {
	dir := keptIn(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), f.Package, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "package-lock.json"), f.Lock, 0o600)
}

func saved(id string) (files, error) {
	var f files
	if raw, err := hex.DecodeString(id); err != nil || len(raw) != 12 {
		return f, errors.New("unknown change")
	}
	var err error
	if f.Package, err = os.ReadFile(filepath.Join(keptIn(id), "package.json")); err == nil {
		f.Lock, err = os.ReadFile(filepath.Join(keptIn(id), "package-lock.json"))
	}
	if err != nil {
		return f, errors.New("the saved copy of the old versions is gone")
	}
	return f, nil
}

// Forget removes the saved copy of a change that can't be undone any more.
func Forget(id string) {
	if raw, err := hex.DecodeString(id); err == nil && len(raw) == 12 {
		os.RemoveAll(keptIn(id))
	}
}
