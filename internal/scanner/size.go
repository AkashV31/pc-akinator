package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/AkashV31/pc-akinator/internal/system"
)

// sizer measures folders in parallel. Links are never followed, so nothing
// outside a folder is counted, and on Linux a hard-linked file counts once.
type sizer struct {
	sem     chan struct{}
	seen    sync.Map
	skipped atomic.Int64
	bytes   atomic.Int64
	stop    func() bool
}

func NewSizer(stop func() bool) *sizer {
	return &sizer{sem: make(chan struct{}, runtime.NumCPU()*2), stop: stop}
}

type tally struct{ size, files atomic.Int64 }

func (s *sizer) Measure(path string, skip map[string]bool) (int64, int64) {
	var t tally
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, 0
	}
	if !fi.IsDir() {
		s.file(fi, &t)
		return t.size.Load(), t.files.Load()
	}
	var wg sync.WaitGroup
	s.dir(path, &t, &wg, skip)
	wg.Wait()
	return t.size.Load(), t.files.Load()
}

func (s *sizer) file(fi fs.FileInfo, t *tally) {
	if fi.Mode()&(fs.ModeSymlink|fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) != 0 || system.CloudOnly(fi) {
		return
	}
	if key, ok := system.HardlinkKey(fi); ok {
		if _, dup := s.seen.LoadOrStore(key, true); dup {
			return
		}
	}
	t.size.Add(system.DiskSize(fi))
	t.files.Add(1)
	s.bytes.Add(system.DiskSize(fi))
}

func (s *sizer) dir(path string, t *tally, wg *sync.WaitGroup, skip map[string]bool) {
	if s.stop() {
		return
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		s.skipped.Add(1)
	}
	for _, e := range ents {
		if len(skip) > 0 && skip[system.Key(filepath.Join(path, e.Name()))] {
			continue
		}
		if e.IsDir() {
			sub := filepath.Join(path, e.Name())
			select {
			case s.sem <- struct{}{}:
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() { <-s.sem }()
					s.dir(sub, t, wg, skip)
				}()
			default:
				s.dir(sub, t, wg, skip)
			}
			continue
		}
		if fi, err := e.Info(); err == nil {
			s.file(fi, t)
		}
	}
}
