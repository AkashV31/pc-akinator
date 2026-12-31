package server

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/packages"
	"github.com/AkashV31/pc-akinator/internal/scanner"
)

// env reads an environment from the last scan as it is now. Like everything
// else here, the window names it by id and never by path.
func (s *Server) env(id string) (*packages.Env, *model.Item, error) {
	it, _ := s.find(id)
	if it == nil {
		return nil, nil, errors.New("this is not in the last scan")
	}
	e, err := packages.Read(it)
	return e, it, err
}

func (s *Server) packages(w http.ResponseWriter, r *http.Request) {
	e, _, err := s.env(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, err)
		return
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	changes := []*model.PackageRecord{}
	for _, c := range s.store.Changes {
		if c.Env == e.ID {
			changes = append(changes, c)
		}
	}
	if e.Packages == nil {
		e.Packages = []packages.Installed{}
	}
	send(w, map[string]any{"env": e, "trusted": slices.Contains(s.store.Trusted, e.Project), "changes": changes})
}

func (s *Server) packageInfo(w http.ResponseWriter, r *http.Request) {
	e, _, err := s.env(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, err)
		return
	}
	info, err := packages.Lookup(r.Context(), e.Kind, r.URL.Query().Get("name"), e.Runtime)
	if err != nil {
		fail(w, err)
		return
	}
	best := ""
	if b := info.Best(); b != nil {
		best = b.Version
	}
	send(w, map[string]any{"info": info, "best": best})
}

func (s *Server) packageCheck(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	body(r, &in)
	e, _, err := s.env(in.ID)
	if err != nil {
		fail(w, err)
		return
	}
	got, err := packages.Check(r.Context(), e)
	if err != nil {
		fail(w, err)
		return
	}
	send(w, got)
}

// packageAudit looks up everything that is installed anywhere.
func (s *Server) packageAudit(w http.ResponseWriter, r *http.Request) {
	s.store.Mu.Lock()
	var items []*model.Item
	if s.store.Scan != nil {
		for _, it := range s.store.Scan.Items {
			c := *it // an update may replace the original meanwhile
			items = append(items, &c)
		}
	}
	s.store.Mu.Unlock()
	a, err := packages.Audit(r.Context(), items)
	if err != nil {
		fail(w, err)
		return
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	s.store.Audit = a
	s.store.Save()
	send(w, a)
}

// packagePlan works out a change and keeps it, so that packageApply can only
// do what was shown.
func (s *Server) packagePlan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID, Undo string
		Wants    []packages.Want
		Trust    bool
	}
	if err := body(r, &in); err != nil {
		fail(w, errors.New("unknown request"))
		return
	}
	e, _, err := s.env(in.ID)
	if err != nil {
		fail(w, err)
		return
	}
	s.store.Mu.Lock()
	if in.Trust && !slices.Contains(s.store.Trusted, e.Project) {
		s.store.Trusted = append(s.store.Trusted, e.Project)
		s.store.Save()
	}
	trusted := slices.Contains(s.store.Trusted, e.Project)
	var last *model.PackageRecord // only the newest change can be taken back
	for _, c := range s.store.Changes {
		if c.Env == e.ID && !c.Undone {
			last = c
			break
		}
	}
	s.store.Mu.Unlock()
	if !trusted { // even planning starts the environment's own Python
		fail(w, errors.New("say first that you trust this project"))
		return
	}
	s.removeMu.Lock()
	defer s.removeMu.Unlock()
	var p *packages.Plan
	if in.Undo == "" {
		p, err = packages.Make(r.Context(), e, in.Wants)
	} else if last == nil || last.ID != in.Undo {
		err = errors.New("take back the newest change first")
	} else {
		p, err = packages.MakeUndo(r.Context(), e, last)
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.mu.Lock()
	s.plan = p
	s.mu.Unlock()
	send(w, p)
}

func (s *Server) packageApply(w http.ResponseWriter, r *http.Request) {
	var in struct{ Plan string }
	body(r, &in)
	s.removeMu.Lock()
	defer s.removeMu.Unlock()
	s.mu.Lock()
	p := s.plan
	s.plan = nil // each plan works once
	s.mu.Unlock()
	if p == nil || p.ID != in.Plan {
		fail(w, errors.New("this plan is no longer valid. Start again"))
		return
	}
	if s.busy() {
		fail(w, errors.New("wait for the scan to finish"))
		return
	}
	e, it, err := s.env(p.Env)
	if err != nil {
		fail(w, err)
		return
	}
	// Closing the window must not stop an installation half way.
	rec, err := packages.Apply(context.WithoutCancel(r.Context()), e, p)
	fresh := scanner.Refresh(it)
	after, readErr := packages.Read(&fresh)
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	*it = fresh
	if a := s.store.Audit; a != nil && readErr == nil {
		a.Findings = slices.DeleteFunc(a.Findings, func(f model.Finding) bool { return f.Item == e.ID && !after.Still(f) })
	}
	if err != nil && rec != nil && readErr == nil && !moved(e, after) {
		packages.Forget(rec.ID)
		rec = nil // nothing changed, so there is nothing to go back to
	}
	if rec != nil && p.Undo != "" && err == nil {
		packages.Forget(rec.ID)
		var prev *model.PackageRecord
		for _, c := range s.store.Changes {
			if c.ID == p.Undo {
				c.Undone = true
				packages.Forget(c.ID)
			} else if c.Env == e.ID && !c.Undone && prev == nil {
				prev = c
			}
		}
		if prev != nil && readErr == nil {
			prev.After = after.Mark()
		}
	} else if rec != nil {
		s.store.Changes = append([]*model.PackageRecord{rec}, s.store.Changes...)
		for len(s.store.Changes) > 200 {
			packages.Forget(s.store.Changes[len(s.store.Changes)-1].ID)
			s.store.Changes = s.store.Changes[:len(s.store.Changes)-1]
		}
	}
	s.store.Save()
	if err != nil {
		fail(w, err)
		return
	}
	send(w, map[string]any{"ok": true})
}

func moved(a, b *packages.Env) bool {
	name := func(p packages.Installed) string { return p.Name + "@" + p.Version }
	l := func(e *packages.Env) (out []string) {
		for _, p := range e.Packages {
			out = append(out, name(p))
		}
		slices.Sort(out)
		return
	}
	return !slices.Equal(l(a), l(b)) || a.Mark() != b.Mark()
}
