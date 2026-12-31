package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/storage"
	"github.com/AkashV31/pc-akinator/internal/system"
	"github.com/AkashV31/pc-akinator/internal/watch"
)

type disk struct {
	Path  string `json:"path"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	scanning := s.running != nil
	s.mu.Unlock()
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	var disks []disk
	paths := system.Drives()
	if len(paths) == 0 {
		paths = []string{system.HomeDir()}
	}
	for _, d := range paths {
		if free, total := system.DiskSpace(d); total > 0 {
			disks = append(disks, disk{d, free, total})
		}
	}
	removals := s.store.Removals
	if removals == nil {
		removals = []*model.Removal{}
	}
	send(w, map[string]any{"rev": s.store.Rev, "scan": s.store.Scan, "roots": s.store.Roots, "snapshots": earlier(s.store.Snapshots), "removals": removals, "palette": s.store.Palette, "mode": s.store.Mode, "seen": s.store.Seen, "audit": s.store.Audit, "watch": watch.Now(),
		"disks": disks, "home": system.HomeDir(), "scanning": scanning, "windows": runtime.GOOS == "windows", "mac": runtime.GOOS == "darwin", "sep": string(filepath.Separator)})
}

// past is a snapshot as the window gets it.
type past struct {
	Time  time.Time        `json:"time"`
	Roots []string         `json:"roots"`
	Apps  map[string]int64 `json:"apps"`
	Total int64            `json:"total"`
	Sizes map[string]int64 `json:"sizes,omitempty"`
}

// earlier leaves out the size of every single item, except in the scans that
// the window compares with: the one before, those of a week and a month ago,
// and the first.
func earlier(l []storage.Snapshot) []past {
	out := make([]past, len(l))
	first, week, month, before := -1, -1, -1, -1
	for i, s := range l {
		out[i] = past{Time: s.Time, Roots: s.Roots, Apps: s.Apps}
		for _, n := range s.Sizes {
			out[i].Total += n
		}
		if i == len(l)-1 || s.Roots == nil {
			continue
		}
		if first < 0 {
			first = i
		}
		if age := l[len(l)-1].Time.Sub(s.Time); age >= 30*24*time.Hour {
			week, month = i, i
		} else if age >= 7*24*time.Hour {
			week = i
		}
		before = i
	}
	for _, i := range []int{first, week, month, before} {
		if i >= 0 {
			out[i].Sizes = l[i].Sizes
		}
	}
	return out
}

func (s *Server) getProgress(w http.ResponseWriter, r *http.Request) {
	s.store.Mu.Lock()
	rev := s.store.Rev
	s.store.Mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	send(w, map[string]any{"running": s.running != nil, "progress": s.progress, "rev": rev})
}

func (s *Server) scan(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running == nil {
		sc := scanner.New(func(p scanner.Progress) { s.mu.Lock(); s.progress = p; s.mu.Unlock() })
		s.running, s.progress = sc, scanner.Progress{Phase: "Starting"}
		s.store.Mu.Lock()
		roots := append([]string{}, s.store.Roots...)
		s.store.Mu.Unlock()
		go func() {
			result := sc.Run(roots)
			s.store.Mu.Lock()
			if s.store.Scan != nil && s.store.Scan.Docker != nil {
				// Docker can take minutes to add up its sizes, so the window asks for it afterwards.
				before := *s.store.Scan.Docker
				before.Stale = true
				result.Docker = &before
			}
			s.store.Mu.Unlock()
			if !sc.StopFlag.Load() {
				s.store.Finish(result)
			}
			s.mu.Lock()
			s.running = nil
			s.mu.Unlock()
			debug.FreeOSMemory() // a scan needs far more than the open window
		}()
	}
	send(w, map[string]bool{"ok": true})
}

func (s *Server) stop(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil {
		s.running.StopFlag.Store(true)
	}
	send(w, map[string]bool{"ok": true})
}

func (s *Server) roots(w http.ResponseWriter, r *http.Request) {
	var in struct{ Add, Remove string } // one change, so two open windows can't undo each other's
	if err := body(r, &in); err != nil {
		fail(w, err)
		return
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	var clean []string
	for _, p := range s.store.Roots {
		if p != in.Remove && p != in.Add {
			clean = append(clean, p)
		}
	}
	if in.Add != "" {
		p := filepath.Clean(in.Add)
		if !filepath.IsAbs(p) || !system.IsDir(p) {
			fail(w, fmt.Errorf("%s is not a folder on this computer", p))
			return
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		fail(w, errors.New("keep at least one folder"))
		return
	}
	s.store.Roots = clean
	s.store.Save()
	send(w, clean)
}

// look remembers the chosen colours, and that a message was closed.
func (s *Server) look(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Palette, Mode string
		Seen          time.Time
	}
	if err := body(r, &in); err != nil || len(in.Palette) > 20 || len(in.Mode) > 20 {
		fail(w, errors.New("unknown request"))
		return
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	if in.Palette != "" {
		s.store.Palette = in.Palette
	}
	if in.Mode != "" {
		s.store.Mode = in.Mode
	}
	if !in.Seen.IsZero() {
		s.store.Seen = in.Seen
	}
	s.store.Save()
	send(w, map[string]bool{"ok": true})
}

// watch turns the background watch on or off.
func (s *Server) watch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On, SignIn bool
		Limit      int64
	}
	if err := body(r, &in); err != nil {
		fail(w, errors.New("unknown request"))
		return
	}
	if err := watch.Set(in.On, in.Limit, in.SignIn); err != nil {
		fail(w, err)
		return
	}
	send(w, watch.Now())
}

func (s *Server) folders(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" || !filepath.IsAbs(p) {
		p = system.HomeDir()
	}
	p = filepath.Clean(p)
	names := []string{}
	ents, err := os.ReadDir(p)
	if err != nil {
		fail(w, errors.New("this folder can't be opened"))
		return
	}
	for _, e := range ents {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(e.Name(), "$") {
			names = append(names, e.Name())
		}
	}
	send(w, map[string]any{"path": p, "parent": filepath.Dir(p), "names": names, "drives": system.Drives()})
}

func (s *Server) find(id string) (*model.Item, *model.Scan) {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	if s.store.Scan == nil {
		return nil, nil
	}
	for _, it := range s.store.Scan.Items {
		if it.ID == id {
			return it, s.store.Scan
		}
	}
	return nil, nil
}

func (s *Server) busy() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.running != nil }
