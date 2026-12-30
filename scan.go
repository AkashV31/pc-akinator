package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Progress is what the window shows while a scan runs.
type Progress struct {
	Phase   string `json:"phase"`
	Current string `json:"current"`
	Found   int    `json:"found"`
	Bytes   int64  `json:"bytes"`
	Folders int64  `json:"folders"`
}

type scanner struct {
	mu       sync.Mutex
	items    []*Item
	known    map[string]bool // paths that are already items
	visited  map[string]bool
	projects map[string]*Project
	noProj   map[string]bool // home, Desktop and so on are never projects
	stopFlag atomic.Bool
	report   func(Progress)
	last     time.Time
	folders  int64
	size     *sizer
	texts    chan textFile
	uses     map[string]map[string]bool // item path -> project paths
	named    []*Item
}

type textFile struct {
	path string
	proj *Project
}

func key(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS != "linux" { // Windows and macOS treat A and a as the same name
		return strings.ToLower(p)
	}
	return p
}

func idOf(p string) string { h := sha1.Sum([]byte(key(p))); return hex.EncodeToString(h[:8]) }

func newScanner(report func(Progress)) *scanner {
	s := &scanner{known: map[string]bool{}, visited: map[string]bool{}, projects: map[string]*Project{},
		noProj: map[string]bool{}, report: report, uses: map[string]map[string]bool{}, texts: make(chan textFile, 256)}
	s.size = newSizer(s.stopFlag.Load)
	h := homeDir()
	for _, p := range []string{h, filepath.Dir(h), "Desktop", "Documents", "Downloads", "OneDrive", "OneDrive/Desktop", "OneDrive/Documents", "Pictures", "Videos", "Music"} {
		if !filepath.IsAbs(p) {
			p = filepath.Join(h, p)
		}
		s.noProj[key(p)] = true
	}
	for _, d := range append(drives(), "/") {
		s.noProj[key(d)] = true
	}
	return s
}

func (s *scanner) tell(phase, current string) {
	if now := time.Now(); now.Sub(s.last) > 120*time.Millisecond {
		s.last = now
		s.report(Progress{Phase: phase, Current: current, Found: len(s.items), Bytes: s.size.bytes.Load(), Folders: s.folders})
	}
}

func (s *scanner) add(it *Item, p *Project) {
	if s.known[key(it.Path)] {
		return
	}
	s.known[key(it.Path)] = true
	it.ID = idOf(it.Path)
	if it.Via == "" {
		it.Via = viaFiles
	}
	if p != nil {
		it.Project, it.ProjectName = p.Path, p.Name
	}
	s.items = append(s.items, it)
}

func (s *scanner) run(roots []string) *Scan {
	start := time.Now()
	s.tell("Looking in shared download folders", "")
	known := append(knownCaches(), appData()...)
	for _, it := range append(known, otherFolders(known)...) {
		s.add(it, nil)
		if len(it.needle) > 0 {
			s.named = append(s.named, it)
		}
	}

	var readers sync.WaitGroup
	for i := 0; i < runtime.NumCPU(); i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for t := range s.texts {
				s.search(t)
			}
		}()
	}
	for _, r := range roots {
		s.walk(filepath.Clean(r), nil, 0)
	}
	close(s.texts)
	readers.Wait()

	s.finishLinks()

	// Measure several items at once; the shared semaphore limits disk load.
	var next atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				n := int(next.Add(1)) - 1
				if n >= len(s.items) || s.stopFlag.Load() {
					return
				}
				s.mu.Lock()
				s.tell(fmt.Sprintf("Measuring %d of %d", n+1, len(s.items)), s.items[n].Name)
				s.mu.Unlock()
				s.weigh(s.items[n])
			}
		}()
	}
	wg.Wait()

	out := &Scan{Version: scanVersion, Time: time.Now(), Took: time.Since(start).Seconds(), Roots: roots, Skipped: s.size.skipped.Load(), Items: []*Item{}, Projects: []*Project{}}
	for _, it := range s.items {
		if it.Size < max(it.min, 1<<20) {
			continue
		}
		it.UsedBy = []string{}
		for p := range s.uses[it.Path] {
			it.UsedBy = append(it.UsedBy, p)
		}
		sort.Strings(it.UsedBy)
		if it.Parts == nil {
			it.Parts = []Part{}
		}
		out.Items = append(out.Items, it)
	}
	sort.Slice(out.Items, func(i, j int) bool { return out.Items[i].Size > out.Items[j].Size })
	s.last = time.Time{}
	s.tell("Looking for duplicates", "")
	out.Dups = s.duplicates(out.Items)
	for _, pr := range s.projects { // all of them: removal refuses folders that hold one
		out.Projects = append(out.Projects, pr)
	}
	sort.Slice(out.Projects, func(i, j int) bool { return out.Projects[i].Path < out.Projects[j].Path })
	return out
}

// linkEncoded finds the project behind a folder name such as C--Users-me-app.
func (s *scanner) linkEncoded(it *Item) {
	path := decodePath(it.encoded)
	if path == "" { // the folder is gone, or it was a temporary copy of a known project
		for p := range s.projects {
			e := encodePath(p) + "-"
			if len(it.encoded) > len(e) && strings.EqualFold(it.encoded[:len(e)], e) && len(p) > len(path) {
				path = p
			}
		}
	}
	if path == "" {
		it.Name += " (folder not found)"
		return
	}
	if s.noProj[key(path)] { // the home folder or Desktop is not a project
		it.Name = filepath.Base(path)
		return
	}
	p := s.projects[path]
	if p == nil {
		p = &Project{Path: path, Name: filepath.Base(path)}
		s.projects[path] = p
	}
	it.Project, it.ProjectName, it.Name = p.Path, p.Name, p.Name
}

// finishLinks names the program behind each item, connects chat folders to
// projects, and stops a folder from counting items listed separately inside it.
func (s *scanner) finishLinks() {
	for _, it := range s.items {
		if it.App == "" {
			it.App, it.AI = programFor(it)
		}
		if it.encoded != "" {
			s.linkEncoded(it)
		} else if it.Project != "" && it.ProjectName == "" {
			for path, p := range s.projects {
				if within(path, it.Project) && len(path) > len(it.ProjectName) {
					it.ProjectName = p.Name
				}
			}
			if it.ProjectName == "" {
				it.ProjectName = filepath.Base(it.Project)
			}
		}
		if it.App == "Ollama" && it.Via == viaFiles {
			it.skip = append(it.skip, filepath.Join(it.Path, "models")) // counted from the manifests
		}
		for _, other := range s.items {
			if other != it && within(it.Path, other.Path) {
				it.skip = append(it.skip, other.Path)
			}
		}
	}
}

func (s *scanner) weigh(it *Item) {
	fi, err := os.Lstat(it.Path)
	if err != nil {
		return
	}
	it.Added = created(fi)
	it.Dir = fi.IsDir()
	if it.Marker != "" {
		if m, err := os.Lstat(filepath.Join(it.Path, it.Marker)); err == nil {
			it.Added = created(m)
		}
	}
	if it.Via == viaOllama {
		return // sizes come from the manifest
	}
	skip := map[string]bool{}
	for _, d := range it.skip {
		skip[key(d)] = true
	}
	if it.Category == CatApps && fi.IsDir() {
		it.Size, it.Files = s.size.measure(it.Path, skip)
		it.Parts = s.breakdown(it.Path, "", it.Size, skip, 0)
		return
	}
	if it.inside != "" {
		skip[key(it.inside)] = true
	}
	if it.inside != it.Path {
		it.Size, it.Files = s.size.measure(it.Path, skip)
	}
	if it.inside == "" {
		return
	}
	sums := map[string]int64{}
	ents, _ := os.ReadDir(it.inside)
	if it.Category != CatNode {
		it.Packages = pythonPackages(it.inside)
	}
	for _, e := range ents {
		dir := filepath.Join(it.inside, e.Name())
		if it.Category == CatNode && e.IsDir() && strings.HasPrefix(e.Name(), "@") { // a folder of packages from one publisher
			for _, d := range subdirs(dir) {
				n, f := s.size.measure(d, nil)
				it.Size += n
				it.Files += f
				sums[e.Name()] += n
				it.Packages = append(it.Packages, Package{Name: e.Name() + "/" + filepath.Base(d), Version: npmVersion(d), Size: n, dir: d})
			}
			continue
		}
		n, f := s.size.measure(dir, nil)
		if it.Category == CatNode && e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			it.Packages = append(it.Packages, Package{Name: e.Name(), Version: npmVersion(dir), Size: n, dir: dir})
		}
		it.Size += n
		it.Files += f
		name := strings.TrimSuffix(e.Name(), ".libs")
		if strings.HasSuffix(name, ".dist-info") || strings.HasPrefix(name, ".") || name == "__pycache__" {
			continue
		}
		sums[name] += n
	}
	it.Parts = biggest(sums)
}

func biggest(sums map[string]int64) []Part {
	parts := []Part{}
	for n, sz := range sums {
		if sz > 1<<20 {
			parts = append(parts, Part{n, sz})
		}
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Size > parts[j].Size })
	return parts[:min(len(parts), 12)]
}

// breakdown lists the biggest things inside an app's folder. A folder that
// holds most of the space is opened up, because its name alone explains little.
func (s *scanner) breakdown(dir, prefix string, size int64, skip map[string]bool, depth int) []Part {
	fresh := newSizer(s.stopFlag.Load) // its own totals, so nothing is counted twice
	sums := map[string]int64{}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if skip[key(p)] {
			continue
		}
		n, _ := fresh.measure(p, skip)
		if e.IsDir() && depth < 3 && n > size/2 && n > 200<<20 {
			for _, part := range s.breakdown(p, prefix+e.Name()+"/", n, skip, depth+1) {
				sums[part.Name] = part.Size
				n -= part.Size
			}
		}
		sums[prefix+e.Name()] = n
	}
	return biggest(sums)
}

// search records which shared models a source file mentions.
func (s *scanner) search(t textFile) {
	if len(s.named) == 0 || s.stopFlag.Load() {
		return
	}
	body, err := os.ReadFile(t.path)
	if err != nil {
		return
	}
	for _, it := range s.named {
		if it.weak && !bytes.Contains(bytes.ToLower(body), []byte(strings.ToLower(it.Source))) {
			continue
		}
		for _, n := range it.needle {
			if mentions(body, []byte(n)) {
				s.mu.Lock()
				if s.uses[it.Path] == nil {
					s.uses[it.Path] = map[string]bool{}
				}
				s.uses[it.Path][t.proj.Path] = true
				s.mu.Unlock()
				break
			}
		}
	}
}

// mentions looks for a whole name, so "org/llama" does not match "org/llama-2".
func mentions(body, name []byte) bool {
	word := func(c byte) bool {
		return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '-'
	}
	for from := 0; ; {
		i := bytes.Index(body[from:], name)
		if i < 0 {
			return false
		}
		a, b := from+i, from+i+len(name)
		before := a == 0 || !word(body[a-1])
		after := b == len(body) || !word(body[b]) && !(body[b] == '.' && b+1 < len(body) && body[b+1] >= '0' && body[b+1] <= '9')
		if before && after {
			return true
		}
		from = a + 1
	}
}
