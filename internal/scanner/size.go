package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/AkashV31/pc-akinator/internal/system"
)

// sizer measures folders in parallel. Links are never followed, so nothing
// outside a folder is counted. A file with several names counts once, for the
// first tally that is settled.
type sizer struct {
	sem     chan struct{}
	mu      sync.Mutex
	seen    map[system.Inode]bool
	skipped atomic.Int64
	bytes   atomic.Int64
	stop    func() bool
}

func NewSizer(stop func() bool) *sizer {
	return &sizer{sem: make(chan struct{}, runtime.NumCPU()*2), seen: map[system.Inode]bool{}, stop: stop}
}

// tally adds up files. Those with several names wait in links until settle.
type tally struct {
	mu          sync.Mutex
	size, files int64
	shared      int64 // counted for something else already, through another name of the same file
	top         int64 // size of the biggest file
	biggest     string
	links       []system.File
}

func (t *tally) add(dir, name string, f system.File) {
	if f.Size > t.top {
		t.top, t.biggest = f.Size, filepath.Join(dir, name)
	}
	if f.Linked {
		t.links = append(t.links, f)
		return
	}
	t.size += f.Size
	t.files++
}

func (t *tally) join(o *tally) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.size += o.size
	t.files += o.files
	t.links = append(t.links, o.links...)
	if o.top > t.top {
		t.top, t.biggest = o.top, o.biggest
	}
}

func (s *sizer) settle(t *tally) *tally {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range t.links {
		if s.seen[f.Node] {
			t.shared += f.Size
			continue
		}
		s.seen[f.Node] = true
		t.size += f.Size
		t.files++
		s.bytes.Add(f.Size)
	}
	t.links = nil
	return t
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
	t := s.settle(s.measure(path, toSkip(skip)))
	return t.size, t.files
}

// measure adds up a folder or a file. The result still has to be settled.
func (s *sizer) measure(path string, skip skips) *tally {
	t := &tally{}
	fi, err := os.Lstat(path)
	if err != nil {
		return t
	}
	if !fi.IsDir() {
		if f, ok := system.FileOf(fi); ok {
			t.add(filepath.Dir(path), fi.Name(), f)
			s.bytes.Add(t.size)
		}
		return t
	}
	var wg sync.WaitGroup
	s.dir(path, t, &wg, skip)
	wg.Wait()
	return t
}

func (s *sizer) dir(path string, t *tally, wg *sync.WaitGroup, skip skips) {
	if s.stop() {
		return
	}
	var dirs []string
	var own tally
	left := skip.inside(path)
	err := system.Folder(path, func(name string, dir bool, f system.File) {
		if left != nil && left(name) {
			return
		}
		if dir {
			dirs = append(dirs, name)
		} else {
			own.add(path, name, f)
		}
	})
	if err != nil {
		s.skipped.Add(1)
	}
	t.join(&own)
	s.bytes.Add(own.size)
	for _, name := range dirs {
		s.spread(wg, func() { s.dir(filepath.Join(path, name), t, wg, skip) })
	}
}

// branch is a measured folder that remembers what is inside, a few levels
// down. The sizes are there once it is settled.
type branch struct {
	name  string
	dir   bool
	tally *tally // the files that are in none of the kids
	kids  []*branch

	size, files, shared int64
}

func (s *sizer) tree(path string, skip skips, depth int) *branch {
	b := &branch{name: filepath.Base(path), dir: true, tally: &tally{}}
	if s.stop() {
		return b
	}
	var dirs []string
	left := skip.inside(path)
	err := system.Folder(path, func(name string, dir bool, f system.File) {
		if left != nil && left(name) {
			return
		}
		if dir {
			dirs = append(dirs, filepath.Join(path, name))
			return
		}
		t := b.tally
		if f.Size > shownPart {
			t = &tally{}
			b.kids = append(b.kids, &branch{name: name, tally: t})
		}
		t.add(path, name, f)
		if !f.Linked {
			s.bytes.Add(f.Size)
		}
	})
	if err != nil {
		s.skipped.Add(1)
	}
	subs := make([]*branch, len(dirs))
	s.each(len(dirs), func(i int) {
		if depth > 1 {
			subs[i] = s.tree(dirs[i], skip, depth-1)
		} else {
			subs[i] = &branch{name: filepath.Base(dirs[i]), dir: true, tally: s.measure(dirs[i], skip)}
		}
	})
	b.kids = append(b.kids, subs...)
	return b
}

// settleTree adds up a branch and leaves out kids that are too small to show.
func (s *sizer) settleTree(b *branch) {
	t := s.settle(b.tally)
	b.size, b.files, b.shared = t.size, t.files, t.shared
	var shown []*branch
	for _, k := range b.kids {
		s.settleTree(k)
		b.size += k.size
		b.files += k.files
		b.shared += k.shared
		if k.size > shownPart {
			shown = append(shown, k)
		}
	}
	b.kids = shown
}
