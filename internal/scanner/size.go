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

type tally struct {
	size, files atomic.Int64
	shared      atomic.Int64 // counted for something else already, through another name of the same file
	top         atomic.Int64 // size of the biggest file
	mu          sync.Mutex
	biggest     string
}

// skips are paths to leave out. in holds the folders they are in, so that most
// folders need no further check.
type skips struct{ paths, in map[string]bool }

func toSkip(paths map[string]bool) skips {
	s := skips{paths, map[string]bool{}}
	for p := range paths {
		s.in[filepath.Dir(p)] = true
	}
	return s
}

// inside returns a check for the entries of one folder, or nil when none is left out.
func (s skips) inside(dir string) func(string) bool {
	if len(s.in) == 0 {
		return nil
	}
	if key := system.Key(dir); s.in[key] {
		return func(name string) bool { return s.paths[system.Key(filepath.Join(key, name))] }
	}
	return nil
}

// each calls fn for 0 to n-1, several at once while there is room.
func (s *sizer) each(n int, fn func(int)) {
	var wg sync.WaitGroup
	for i := range n {
		s.spread(&wg, func() { fn(i) })
	}
	wg.Wait()
}

func (s *sizer) spread(wg *sync.WaitGroup, fn func()) {
	select {
	case s.sem <- struct{}{}:
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-s.sem }()
			fn()
		}()
	default:
		fn()
	}
}

func (s *sizer) Measure(path string, skip map[string]bool) (int64, int64) {
	t := s.measure(path, toSkip(skip))
	return t.size.Load(), t.files.Load()
}

func (s *sizer) measure(path string, skip skips) *tally {
	t := &tally{}
	fi, err := os.Lstat(path)
	if err != nil {
		return t
	}
	if !fi.IsDir() {
		s.file(filepath.Dir(path), fi, t)
		return t
	}
	var wg sync.WaitGroup
	s.dir(path, t, &wg, skip)
	wg.Wait()
	return t
}

func (s *sizer) file(dir string, fi fs.FileInfo, t *tally) {
	if fi.Mode()&(fs.ModeSymlink|fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) != 0 || system.CloudOnly(fi) {
		return
	}
	size := system.DiskSize(fi)
	if size > t.top.Load() {
		t.mu.Lock()
		if size > t.top.Load() {
			t.top.Store(size)
			t.biggest = filepath.Join(dir, fi.Name())
		}
		t.mu.Unlock()
	}
	if key, ok := system.HardlinkKey(fi); ok {
		if _, dup := s.seen.LoadOrStore(key, true); dup {
			t.shared.Add(size)
			return
		}
	}
	t.size.Add(size)
	t.files.Add(1)
	s.bytes.Add(size)
}

func (s *sizer) dir(path string, t *tally, wg *sync.WaitGroup, skip skips) {
	if s.stop() {
		return
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		s.skipped.Add(1)
	}
	left := skip.inside(path)
	for _, e := range ents {
		if left != nil && left(e.Name()) {
			continue
		}
		if e.IsDir() {
			sub := filepath.Join(path, e.Name())
			s.spread(wg, func() { s.dir(sub, t, wg, skip) })
		} else if fi, err := e.Info(); err == nil {
			s.file(path, fi, t)
		}
	}
}

// branch is a measured folder that remembers the sizes of what is inside, a
// few levels down.
type branch struct {
	name        string
	dir         bool
	size, files int64
	shared      int64
	kids        []*branch
}

func (s *sizer) tree(path string, skip skips, depth int) *branch {
	b := &branch{name: filepath.Base(path), dir: true}
	if s.stop() {
		return b
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		s.skipped.Add(1)
	}
	var dirs []string
	left := skip.inside(path)
	for _, e := range ents {
		if left != nil && left(e.Name()) {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(path, e.Name()))
		} else if fi, err := e.Info(); err == nil {
			var t tally
			s.file(path, fi, &t)
			b.size += t.size.Load()
			b.files += t.files.Load()
			b.shared += t.shared.Load()
			if n := t.size.Load(); n > shownPart {
				b.kids = append(b.kids, &branch{name: e.Name(), size: n})
			}
		}
	}
	subs := make([]*branch, len(dirs))
	s.each(len(dirs), func(i int) {
		if depth > 1 {
			subs[i] = s.tree(dirs[i], skip, depth-1)
			return
		}
		t := s.measure(dirs[i], skip)
		subs[i] = &branch{name: filepath.Base(dirs[i]), dir: true, size: t.size.Load(), files: t.files.Load(), shared: t.shared.Load()}
	})
	for _, k := range subs {
		b.size += k.size
		b.files += k.files
		b.shared += k.shared
		if k.size > shownPart {
			b.kids = append(b.kids, k)
		}
	}
	return b
}
