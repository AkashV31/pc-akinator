package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/AkashV31/pc-akinator/internal/cleanup"
	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// remove takes an id from the last scan, never a path.
func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID, Mode string
		Last     bool // the user was told that no other copy is left
	}
	if err := body(r, &in); err != nil || in.Mode != "trash" && in.Mode != "delete" {
		fail(w, errors.New("unknown request"))
		return
	}
	s.removeMu.Lock()
	defer s.removeMu.Unlock()
	if s.busy() {
		fail(w, errors.New("wait for the scan to finish"))
		return
	}
	it, scan := s.find(in.ID)
	if it == nil {
		fail(w, errors.New("this item is not in the last scan"))
		return
	}
	if name := s.lastCopy(it.ID, scan); name != "" && !in.Last {
		fail(w, fmt.Errorf("this is the last copy of %s, so it was kept. To remove it too, tick it again", name))
		return
	}
	rec, err := cleanup.Remove(it, scan, in.Mode)
	if err != nil && !errors.Is(err, cleanup.ErrGone) {
		fail(w, err)
		return
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	items := scan.Items[:0:0]
	for _, x := range scan.Items {
		if x.ID != it.ID {
			items = append(items, x)
		}
	}
	scan.Items = items
	if rec != nil {
		s.store.Removals = append([]*model.Removal{rec}, s.store.Removals...)
	}
	s.store.Save()
	send(w, map[string]any{"ok": true, "gone": rec == nil})
}

// lastCopy names a duplicated model file of which only this item's copy is left.
func (s *Server) lastCopy(id string, scan *model.Scan) string {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	left := map[string]bool{}
	for _, it := range scan.Items {
		left[it.ID] = true
	}
	for _, d := range scan.Dups {
		mine, others := false, false
		for _, c := range d.Copies {
			mine = mine || c.Item == id
			others = others || c.Item != id && left[c.Item]
		}
		if d.Kind == "model" && mine && !others {
			return d.Name
		}
	}
	return ""
}

func (s *Server) reveal(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Rel, Folder string }
	body(r, &in)
	if in.Folder != "" {
		if !s.knownFolder(in.Folder) {
			fail(w, errors.New("this folder is not in the last scan"))
		} else if fi, err := os.Stat(in.Folder); err != nil || !fi.IsDir() {
			fail(w, errors.New("this folder is not on this computer any more"))
		} else if err := system.Reveal(in.Folder); err != nil {
			fail(w, err)
		} else {
			send(w, map[string]bool{"ok": true})
		}
		return
	}
	it, _ := s.find(in.ID)
	if it == nil {
		fail(w, errors.New("this item is not in the last scan"))
		return
	}
	path, err := system.Below(it.Path, in.Rel)
	if err != nil {
		fail(w, err)
		return
	}
	if err := system.Reveal(path); err != nil {
		fail(w, err)
		return
	}
	send(w, map[string]bool{"ok": true})
}

// compare reads the copies of a duplicate in full. It takes an id from the
// last scan, never a path.
func (s *Server) compare(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	body(r, &in)
	var paths []string
	s.store.Mu.Lock()
	if scan := s.store.Scan; scan != nil {
		left := map[string]bool{}
		for _, it := range scan.Items {
			left[it.ID] = true
		}
		for _, d := range scan.Dups {
			for _, c := range d.Copies {
				if d.ID == in.ID && d.Kind == "model" && left[c.Item] {
					paths = append(paths, c.Path)
				}
			}
		}
	}
	s.store.Mu.Unlock()
	if len(paths) < 2 {
		fail(w, errors.New("these copies are not in the last scan"))
		return
	}
	same, err := scanner.Identical(r.Context(), paths)
	if err != nil {
		fail(w, err)
		return
	}
	send(w, map[string]bool{"same": same})
}

// knownFolder reports whether a folder is a scanned project or belongs to a
// Docker container, so the window can't be used to open anything else.
func (s *Server) knownFolder(path string) bool {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	if s.store.Scan == nil || !system.LocalPath(path) {
		return false
	}
	for _, p := range s.store.Scan.Projects {
		if p.Path == path {
			return true
		}
	}
	if d := s.store.Scan.Docker; d != nil {
		for _, c := range d.Containers {
			if c.Folder == path {
				return true
			}
		}
	}
	return false
}

type entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Dir  bool   `json:"dir"`
}

// inside lists what one folder of an item holds, with sizes measured now.
func (s *Server) inside(w http.ResponseWriter, r *http.Request) {
	it, scan := s.find(r.URL.Query().Get("id"))
	if it == nil {
		fail(w, errors.New("this item is not in the last scan"))
		return
	}
	path, err := system.Below(it.Path, r.URL.Query().Get("rel"))
	if err != nil {
		fail(w, err)
		return
	}
	skip := map[string]bool{} // these have their own bubble somewhere else
	s.store.Mu.Lock()
	for _, o := range scan.Items {
		if o.ID != it.ID && system.Within(it.Path, o.Path) {
			skip[system.Key(o.Path)] = true
		}
	}
	s.store.Mu.Unlock()
	if it.App == "Ollama" {
		skip[system.Key(filepath.Join(it.Path, "models"))] = true
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		fail(w, errors.New("this folder can't be opened"))
		return
	}
	size := scanner.NewSizer(func() bool { return r.Context().Err() != nil })
	out := make([]entry, len(ents))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for i, e := range ents {
		p := filepath.Join(path, e.Name())
		if skip[system.Key(p)] {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			n, _ := size.Measure(p, skip)
			out[i] = entry{e.Name(), n, e.IsDir()}
		}()
	}
	wg.Wait()
	kept := []entry{}
	for _, e := range out {
		if e.Size > 0 {
			kept = append(kept, e)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].Size > kept[j].Size })
	if len(kept) > 300 {
		rest := entry{Name: fmt.Sprintf("%d smaller things", len(kept)-299)}
		for _, e := range kept[299:] {
			rest.Size += e.Size
		}
		kept = append(kept[:299], rest)
	}
	send(w, kept)
}
