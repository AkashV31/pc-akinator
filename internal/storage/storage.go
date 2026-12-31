// Package storage keeps the last scan, the history and the settings on disk.
package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// Snapshot remembers what was on disk at one scan, so later scans can show what is new.
type Snapshot struct {
	Time  time.Time        `json:"time"`
	Sizes map[string]int64 `json:"sizes"` // item id -> size
	Roots []string         `json:"roots"`
	Apps  map[string]int64 `json:"apps"` // app -> size, also for things that are gone by now
}

type State struct {
	Roots     []string         `json:"roots"`
	Scan      *model.Scan      `json:"scan"`
	Snapshots []Snapshot       `json:"snapshots"`
	Removals  []*model.Removal `json:"removals"`
	Palette   string           `json:"palette"`
	Mode      string           `json:"mode"` // auto, light or dark
	Seen      time.Time        `json:"seen"` // the scan whose "new downloads" message was closed

	Changes []*model.PackageRecord `json:"changes"` // newest first
	Audit   *model.Audit           `json:"audit"`   // the last security check
	Trusted []string               `json:"trusted"` // projects whose own programs may run for a change
}

type Store struct {
	Mu  sync.Mutex
	Rev int // goes up with every change, so a second browser tab knows it is out of date
	State
}

func Open() *Store {
	s := &Store{}
	if raw, err := os.ReadFile(filepath.Join(system.DataDir(), "state.json")); err == nil {
		json.Unmarshal(raw, &s.State)
	}
	if s.Scan != nil && s.Scan.Version != model.ScanVersion {
		s.Scan = nil // the window starts a fresh scan
	}
	if len(s.Roots) == 0 {
		s.Roots = []string{system.HomeDir()}
	}
	return s
}

// Save writes to a temporary file first, so a crash cannot leave half a file. Call with mu held.
func (s *Store) Save() error {
	s.Rev++
	raw, err := json.Marshal(s.State)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(system.DataDir(), 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(system.DataDir(), "state.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(system.DataDir(), "state.json"))
}

func (s *Store) Finish(scan *model.Scan) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Scan = scan
	snap := Snapshot{Time: scan.Time, Sizes: map[string]int64{}, Apps: map[string]int64{}, Roots: scan.Roots}
	for _, it := range scan.Items {
		snap.Sizes[it.ID] = it.Size
		snap.Apps[it.App] += it.Size
	}
	s.Snapshots = thin(append(s.Snapshots, snap))
	s.Save()
}

// thin keeps the last 30 scans, and before that the first one and one a week.
func thin(l []Snapshot) []Snapshot {
	const recent, most = 30, 150
	if len(l) <= recent {
		return l
	}
	old := l[:len(l)-recent]
	out := []Snapshot{old[0]}
	for _, s := range old[1:] {
		if s.Time.Sub(out[len(out)-1].Time) >= 7*24*time.Hour {
			out = append(out, s)
		}
	}
	if len(out) > most {
		out = append(out[:1:1], out[len(out)-most+1:]...)
	}
	return append(out, l[len(l)-recent:]...)
}
