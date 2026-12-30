package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Snapshot remembers what was on disk at one scan, so later scans can show what is new.
type Snapshot struct {
	Time  time.Time        `json:"time"`
	Sizes map[string]int64 `json:"sizes"` // item id -> size
	Roots []string         `json:"roots"`
}

type State struct {
	Roots     []string   `json:"roots"`
	Scan      *Scan      `json:"scan"`
	Snapshots []Snapshot `json:"snapshots"`
	Removals  []*Removal `json:"removals"`
	Palette   string     `json:"palette"`
	Mode      string     `json:"mode"` // auto, light or dark
	Seen      time.Time  `json:"seen"` // the scan whose "new downloads" message was closed
}

type Store struct {
	mu  sync.Mutex
	rev int // goes up with every change, so a second browser tab knows it is out of date
	State
}

func openStore() *Store {
	s := &Store{}
	if raw, err := os.ReadFile(filepath.Join(dataDir(), "state.json")); err == nil {
		json.Unmarshal(raw, &s.State)
	}
	if s.Scan != nil && s.Scan.Version != scanVersion {
		s.Scan = nil // the window starts a fresh scan
	}
	if len(s.Roots) == 0 {
		s.Roots = []string{homeDir()}
	}
	return s
}

// save writes to a temporary file first, so a crash cannot leave half a file. Call with mu held.
func (s *Store) save() error {
	s.rev++
	raw, err := json.Marshal(s.State)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir(), 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(dataDir(), "state.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dataDir(), "state.json"))
}

func (s *Store) finish(scan *Scan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Scan = scan
	snap := Snapshot{Time: scan.Time, Sizes: map[string]int64{}, Roots: scan.Roots}
	for _, it := range scan.Items {
		snap.Sizes[it.ID] = it.Size
	}
	s.Snapshots = thin(append(s.Snapshots, snap))
	s.save()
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
