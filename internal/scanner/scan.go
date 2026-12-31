// Package scanner looks through the disk, measures what it finds and links it to projects.
package scanner

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AkashV31/pc-akinator/internal/docker"
	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// Progress is what the window shows while a scan runs.
type Progress struct {
	Phase   string `json:"phase"`
	Current string `json:"current"`
	Found   int    `json:"found"`
	Bytes   int64  `json:"bytes"`
	Folders int64  `json:"folders"`
}

type Scanner struct {
	mu       sync.Mutex
	items    []*model.Item
	known    map[string]bool // paths that are already items
	visited  map[string]bool
	projects map[string]*model.Project
	noProj   map[string]bool // home, Desktop and so on are never projects
	StopFlag atomic.Bool
	HomeOnly bool // leave out programs and packages installed outside the home folder
	Light    bool // for the background watch: leave out installed programs, and don't look for duplicates
	report   func(Progress)
	last     time.Time
	folders  int64
	size     *sizer
	texts    chan textFile
	uses     map[string]map[string]bool // item path -> project paths
	named    []*model.Item
	finder   *finder
}

type textFile struct {
	path string
	size int64
	proj *model.Project
}

func New(report func(Progress)) *Scanner {
	s := &Scanner{known: map[string]bool{}, visited: map[string]bool{}, projects: map[string]*model.Project{},
		noProj: map[string]bool{}, report: report, uses: map[string]map[string]bool{}, texts: make(chan textFile, 256)}
	s.size = NewSizer(s.StopFlag.Load)
	h := system.HomeDir()
	for _, p := range []string{h, filepath.Dir(h), "Desktop", "Documents", "Downloads", "OneDrive", "OneDrive/Desktop", "OneDrive/Documents", "Pictures", "Videos", "Music"} {
		if !filepath.IsAbs(p) {
			p = filepath.Join(h, p)
		}
		s.noProj[system.Key(p)] = true
	}
	for _, d := range append(system.Drives(), "/") {
		s.noProj[system.Key(d)] = true
	}
	return s
}

// tell needs mu held once several goroutines are at work.
func (s *Scanner) tell(phase, current string) {
	if now := time.Now(); now.Sub(s.last) > 120*time.Millisecond {
		s.last = now
		s.report(Progress{Phase: phase, Current: current, Found: len(s.items), Bytes: s.size.bytes.Load(), Folders: s.folders})
	}
}

func (s *Scanner) add(it *model.Item, p *model.Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known[system.Key(it.Path)] {
		return
	}
	s.known[system.Key(it.Path)] = true
	it.ID = model.ItemID(it.Path)
	if it.Via == "" {
		it.Via = model.ViaFiles
	}
	if p != nil {
		it.Project, it.ProjectName = p.Path, p.Name
	}
	s.items = append(s.items, it)
}

func (s *Scanner) Run(roots []string) *model.Scan {
	start := time.Now()
	s.tell("Looking in shared download folders", "")
	known := append(knownCaches(), appData()...)
	for _, it := range append(known, otherFolders(known)...) {
		if s.HomeOnly && !system.Within(system.HomeDir(), it.Path) || s.Light && it.Group == installed {
			continue
		}
		s.add(it, nil)
		if len(it.Needle) > 0 {
			s.named = append(s.named, it)
		}
	}

	s.finder = newFinder(s.named)
	var readers sync.WaitGroup
	many := runtime.NumCPU()
	if runtime.GOOS == "windows" {
		many *= 2 // a virus scanner looks at each file that is opened, which is mostly waiting
	}
	for i := 0; i < many; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			var buf []byte
			for t := range s.texts {
				buf = s.search(t, buf)
			}
		}()
	}
	for _, r := range roots {
		var walkers sync.WaitGroup
		s.walk(filepath.Clean(r), nil, 0, &walkers)
		walkers.Wait()
	}
	close(s.texts)
	readers.Wait()

	s.finishLinks()

	// A file with several names counts for the oldest item that has it, so that
	// sizes stay the same from scan to scan, and a new item gets only what it added.
	for _, it := range s.items {
		it.Added = added(it)
	}
	sort.Slice(s.items, func(i, j int) bool {
		a, b := s.items[i], s.items[j]
		return a.Added.Before(b.Added) || a.Added.Equal(b.Added) && a.Path < b.Path
	})

	// Measure several items at once, and settle them in order, because that
	// decides which item has a file with several names.
	atOnce := max(4, runtime.NumCPU())
	settle := make([]func(), len(s.items))
	settled := 0
	var turn sync.Mutex
	var next atomic.Int64
	var wg sync.WaitGroup
	for range atOnce {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				n := int(next.Add(1)) - 1
				if n >= len(s.items) || s.StopFlag.Load() {
					return
				}
				s.mu.Lock()
				s.tell(fmt.Sprintf("Measuring %d of %d", n+1, len(s.items)), s.items[n].Name)
				s.mu.Unlock()
				done := s.weigh(s.items[n])
				turn.Lock()
				settle[n] = done
				for settled < len(settle) && settle[settled] != nil {
					settle[settled]()
					settle[settled] = nil
					settled++
				}
				turn.Unlock()
			}
		}()
	}
	wg.Wait()

	out := &model.Scan{Version: model.ScanVersion, Time: time.Now(), Took: time.Since(start).Seconds(), Roots: roots, Skipped: s.size.skipped.Load(), Items: []*model.Item{}, Projects: []*model.Project{}}
	for _, it := range s.items {
		if it.Size+it.Shared < max(it.Min, 1<<20) {
			continue
		}
		it.UsedBy = []string{}
		for p := range s.uses[it.Path] {
			it.UsedBy = append(it.UsedBy, p)
		}
		sort.Strings(it.UsedBy)
		if it.Parts == nil {
			it.Parts = []model.Part{}
		}
		out.Items = append(out.Items, it)
	}
	sort.Slice(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		return a.Size > b.Size || a.Size == b.Size && a.Path < b.Path
	})
	if !s.Light {
		s.last = time.Time{}
		s.tell("Looking for duplicates", "")
		out.Dups = s.duplicates(out.Items)
	}
	for _, pr := range s.projects { // all of them: removal refuses folders that hold one
		out.Projects = append(out.Projects, pr)
	}
	sort.Slice(out.Projects, func(i, j int) bool { return out.Projects[i].Path < out.Projects[j].Path })
	return out
}

// linkEncoded finds the project behind a folder name such as C--Users-me-app.
func (s *Scanner) linkEncoded(it *model.Item) {
	path := decodePath(it.Encoded)
	if path == "" { // the folder is gone, or it was a temporary copy of a known project
		for p := range s.projects {
			e := encodePath(p) + "-"
			if len(it.Encoded) > len(e) && strings.EqualFold(it.Encoded[:len(e)], e) && len(p) > len(path) {
				path = p
			}
		}
	}
	if path == "" {
		it.Name += " (folder not found)"
		return
	}
	if s.noProj[system.Key(path)] { // the home folder or Desktop is not a project
		it.Name = filepath.Base(path)
		return
	}
	p := s.projects[path]
	if p == nil {
		p = &model.Project{Path: path, Name: filepath.Base(path)}
		s.projects[path] = p
	}
	it.Project, it.ProjectName, it.Name = p.Path, p.Name, p.Name
}

// finishLinks names the program behind each item, connects chat folders to
// projects, and stops a folder from counting items listed separately inside it.
func (s *Scanner) finishLinks() {
	at := map[string]*model.Item{}
	for _, it := range s.items {
		at[system.Key(it.Path)] = it
	}
	projects := map[string]*model.Project{}
	for path, p := range s.projects {
		projects[system.Key(path)] = p
	}
	for _, it := range s.items {
		if it.App == "" {
			it.App, it.AI = programFor(it)
		}
		if it.Encoded != "" {
			s.linkEncoded(it)
		} else if it.Project != "" && it.ProjectName == "" {
			above(system.Key(it.Project), func(dir string) bool {
				if p := projects[dir]; p != nil {
					it.ProjectName = p.Name
				}
				return it.ProjectName == ""
			})
			if it.ProjectName == "" {
				it.ProjectName = filepath.Base(it.Project)
			}
		}
		if it.App == "Ollama" && it.Via == model.ViaFiles {
			it.Skip = append(it.Skip, filepath.Join(it.Path, "models")) // counted from the manifests
		}
		if key := system.Key(it.Path); filepath.Dir(key) != key {
			above(filepath.Dir(key), func(dir string) bool {
				if outer := at[dir]; outer != nil {
					outer.Skip = append(outer.Skip, it.Path)
				}
				return true
			})
		}
	}
}

// above calls fn with a folder and every folder that holds it, until fn says stop.
func above(dir string, fn func(string) bool) {
	for fn(dir) {
		up := filepath.Dir(dir)
		if up == dir {
			return
		}
		dir = up
	}
}

// Refresh measures one environment again after its packages were changed.
func Refresh(it *model.Item) model.Item {
	fresh := *it
	fresh.Size, fresh.Files, fresh.Packages, fresh.Parts = 0, 0, nil, []model.Part{}
	fresh.Inside = it.Path
	if it.Category == model.CatEnvs {
		fresh.Inside = SitePackages(it.Path)
	}
	fresh.Shared = 0
	New(func(Progress) {}).weigh(&fresh)()
	fresh.Shared = min(it.Shared, fresh.Size) // seen alone, every file looks like its own
	fresh.Size -= fresh.Shared
	return fresh
}

func added(it *model.Item) time.Time {
	if it.Marker != "" {
		if m, err := os.Lstat(filepath.Join(it.Path, it.Marker)); err == nil {
			return system.Created(m)
		}
	}
	if fi, err := os.Lstat(it.Path); err == nil {
		return system.Created(fi)
	}
	return time.Time{}
}

// weigh measures an item. The function it returns fills in the sizes.
func (s *Scanner) weigh(it *model.Item) func() {
	fi, err := os.Lstat(it.Path)
	if err != nil {
		return func() {}
	}
	it.Dir = fi.IsDir()
	if it.Via == model.ViaOllama {
		return func() {} // sizes come from the manifest
	}
	skip := map[string]bool{}
	for _, d := range it.Skip {
		skip[system.Key(d)] = true
	}
	if it.Category == model.CatApps && fi.IsDir() {
		b := s.size.tree(it.Path, toSkip(skip), 4)
		return func() {
			s.size.settleTree(b)
			it.Size, it.Files, it.Shared = b.size, b.files, b.shared
			it.Parts = breakdown(b, "", b.size, 0)
		}
	}
	if it.Inside != "" {
		skip[system.Key(it.Inside)] = true
	}
	outer := &tally{}
	if it.Inside != it.Path {
		outer = s.size.measure(it.Path, toSkip(skip))
	}
	count := func(t *tally) {
		s.size.settle(t)
		it.Size += t.size
		it.Files += t.files
		it.Shared += t.shared
	}
	if it.Inside == "" {
		return func() { count(outer) }
	}
	ents, _ := os.ReadDir(it.Inside)
	node := it.Category == model.CatNode
	var versions func(name string, fi fs.DirEntry) string
	if node {
		versions = npmVersions(it.Inside)
	} else {
		it.Packages = pythonPackages(it.Inside)
	}
	type part struct {
		dir, sum string // sum is the name it is counted under
		pkg      *model.Package
		t        *tally
	}
	var parts []*part
	for _, e := range ents {
		dir := filepath.Join(it.Inside, e.Name())
		if node && e.IsDir() && strings.HasPrefix(e.Name(), "@") { // a folder of packages from one publisher
			inner, _ := os.ReadDir(dir)
			for _, d := range inner {
				if d.IsDir() {
					name := e.Name() + "/" + d.Name()
					parts = append(parts, &part{dir: filepath.Join(dir, d.Name()), sum: e.Name(), pkg: &model.Package{Name: name, Version: versions(name, d)}})
				}
			}
			continue
		}
		p := &part{dir: dir, sum: strings.TrimSuffix(e.Name(), ".libs")}
		if strings.HasSuffix(p.sum, ".dist-info") || strings.HasPrefix(p.sum, ".") || p.sum == "__pycache__" {
			p.sum = ""
		}
		if node && e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			p.pkg = &model.Package{Name: e.Name(), Version: versions(e.Name(), e)}
		}
		parts = append(parts, p)
	}
	s.size.each(len(parts), func(i int) {
		p := parts[i]
		p.t = s.size.measure(p.dir, skips{})
		if p.pkg != nil && p.pkg.Version == "" {
			p.pkg.Version = npmVersion(p.dir)
		}
	})
	return func() {
		count(outer)
		sums := map[string]int64{}
		for _, p := range parts {
			count(p.t)
			if p.sum != "" {
				sums[p.sum] += p.t.size
			}
			if p.pkg != nil {
				p.pkg.Size, p.pkg.Dir = p.t.size, p.dir
				if rel, err := filepath.Rel(p.dir, p.t.biggest); err == nil && p.t.biggest != "" {
					p.pkg.Largest = rel
				}
				it.Packages = append(it.Packages, *p.pkg)
			}
		}
		it.Parts = biggest(sums)
	}
}

const shownPart = 1 << 20 // smaller parts of an item are not listed

func biggest(sums map[string]int64) []model.Part {
	parts := []model.Part{}
	for n, sz := range sums {
		if sz > shownPart {
			parts = append(parts, model.Part{Name: n, Size: sz})
		}
	}
	sort.Slice(parts, func(i, j int) bool {
		return parts[i].Size > parts[j].Size || parts[i].Size == parts[j].Size && parts[i].Name < parts[j].Name
	})
	return parts[:min(len(parts), 12)]
}

// breakdown lists the biggest things inside an app's folder. A folder that
// holds most of the space is opened up, because its name alone explains little.
func breakdown(b *branch, prefix string, size int64, depth int) []model.Part {
	sums := map[string]int64{}
	for _, k := range b.kids {
		n := k.size
		if k.dir && depth < 3 && n > size/2 && n > 200<<20 {
			for _, part := range breakdown(k, prefix+k.name+"/", n, depth+1) {
				sums[part.Name] = part.Size
				n -= part.Size
			}
		}
		sums[prefix+k.name] = n
	}
	return biggest(sums)
}

// search records which shared models a source file mentions. It returns its
// buffer, to use for the next file.
func (s *Scanner) search(t textFile, buf []byte) []byte {
	if len(s.named) == 0 || s.StopFlag.Load() {
		return buf
	}
	f, err := os.Open(t.path)
	if err != nil {
		return buf
	}
	defer f.Close()
	if int64(cap(buf)) < t.size {
		buf = make([]byte, t.size+t.size/2)
	}
	n, err := io.ReadFull(f, buf[:t.size])
	if err != nil && err != io.ErrUnexpectedEOF {
		return buf
	}
	for it := range s.finder.in(buf[:n]) {
		s.mu.Lock()
		if s.uses[it.Path] == nil {
			s.uses[it.Path] = map[string]bool{}
		}
		s.uses[it.Path][t.proj.Path] = true
		s.mu.Unlock()
	}
	return buf
}

// Full reads the disk, then Docker, which needs the project list.
func Full(sc *Scanner, roots []string) *model.Scan {
	result := sc.Run(roots)
	result.Docker = docker.Read(result.Projects)
	return result
}
