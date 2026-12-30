// Package scanner looks through the disk, measures what it finds and links it to projects.
package scanner

import (
	"bytes"
	"fmt"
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
	report   func(Progress)
	last     time.Time
	folders  int64
	size     *sizer
	texts    chan textFile
	uses     map[string]map[string]bool // item path -> project paths
	named    []*model.Item
}

type textFile struct {
	path string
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

func (s *Scanner) tell(phase, current string) {
	if now := time.Now(); now.Sub(s.last) > 120*time.Millisecond {
		s.last = now
		s.report(Progress{Phase: phase, Current: current, Found: len(s.items), Bytes: s.size.bytes.Load(), Folders: s.folders})
	}
}

func (s *Scanner) add(it *model.Item, p *model.Project) {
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
		if s.HomeOnly && !system.Within(system.HomeDir(), it.Path) {
			continue
		}
		s.add(it, nil)
		if len(it.Needle) > 0 {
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
				if n >= len(s.items) || s.StopFlag.Load() {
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

	out := &model.Scan{Version: model.ScanVersion, Time: time.Now(), Took: time.Since(start).Seconds(), Roots: roots, Skipped: s.size.skipped.Load(), Items: []*model.Item{}, Projects: []*model.Project{}}
	for _, it := range s.items {
		if it.Size < max(it.Min, 1<<20) {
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
	for _, it := range s.items {
		if it.App == "" {
			it.App, it.AI = programFor(it)
		}
		if it.Encoded != "" {
			s.linkEncoded(it)
		} else if it.Project != "" && it.ProjectName == "" {
			for path, p := range s.projects {
				if system.Within(path, it.Project) && len(path) > len(it.ProjectName) {
					it.ProjectName = p.Name
				}
			}
			if it.ProjectName == "" {
				it.ProjectName = filepath.Base(it.Project)
			}
		}
		if it.App == "Ollama" && it.Via == model.ViaFiles {
			it.Skip = append(it.Skip, filepath.Join(it.Path, "models")) // counted from the manifests
		}
		for _, other := range s.items {
			if other != it && system.Within(it.Path, other.Path) {
				it.Skip = append(it.Skip, other.Path)
			}
		}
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
	New(func(Progress) {}).weigh(&fresh)
	return fresh
}

func (s *Scanner) weigh(it *model.Item) {
	fi, err := os.Lstat(it.Path)
	if err != nil {
		return
	}
	it.Added = system.Created(fi)
	it.Dir = fi.IsDir()
	if it.Marker != "" {
		if m, err := os.Lstat(filepath.Join(it.Path, it.Marker)); err == nil {
			it.Added = system.Created(m)
		}
	}
	if it.Via == model.ViaOllama {
		return // sizes come from the manifest
	}
	skip := map[string]bool{}
	for _, d := range it.Skip {
		skip[system.Key(d)] = true
	}
	if it.Category == model.CatApps && fi.IsDir() {
		it.Size, it.Files = s.size.Measure(it.Path, skip)
		it.Parts = s.breakdown(it.Path, "", it.Size, skip, 0)
		return
	}
	if it.Inside != "" {
		skip[system.Key(it.Inside)] = true
	}
	if it.Inside != it.Path {
		it.Size, it.Files = s.size.Measure(it.Path, skip)
	}
	if it.Inside == "" {
		return
	}
	sums := map[string]int64{}
	ents, _ := os.ReadDir(it.Inside)
	if it.Category != model.CatNode {
		it.Packages = pythonPackages(it.Inside)
	}
	for _, e := range ents {
		dir := filepath.Join(it.Inside, e.Name())
		if it.Category == model.CatNode && e.IsDir() && strings.HasPrefix(e.Name(), "@") { // a folder of packages from one publisher
			for _, d := range system.Subdirs(dir) {
				n, f := s.size.Measure(d, nil)
				it.Size += n
				it.Files += f
				sums[e.Name()] += n
				it.Packages = append(it.Packages, model.Package{Name: e.Name() + "/" + filepath.Base(d), Version: npmVersion(d), Size: n, Dir: d})
			}
			continue
		}
		n, f := s.size.Measure(dir, nil)
		if it.Category == model.CatNode && e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			it.Packages = append(it.Packages, model.Package{Name: e.Name(), Version: npmVersion(dir), Size: n, Dir: dir})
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

func biggest(sums map[string]int64) []model.Part {
	parts := []model.Part{}
	for n, sz := range sums {
		if sz > 1<<20 {
			parts = append(parts, model.Part{Name: n, Size: sz})
		}
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Size > parts[j].Size })
	return parts[:min(len(parts), 12)]
}

// breakdown lists the biggest things inside an app's folder. A folder that
// holds most of the space is opened up, because its name alone explains little.
func (s *Scanner) breakdown(dir, prefix string, size int64, skip map[string]bool, depth int) []model.Part {
	fresh := NewSizer(s.StopFlag.Load) // its own totals, so nothing is counted twice
	sums := map[string]int64{}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if skip[system.Key(p)] {
			continue
		}
		n, _ := fresh.Measure(p, skip)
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
func (s *Scanner) search(t textFile) {
	if len(s.named) == 0 || s.StopFlag.Load() {
		return
	}
	body, err := os.ReadFile(t.path)
	if err != nil {
		return
	}
	for _, it := range s.named {
		if it.Weak && !bytes.Contains(bytes.ToLower(body), []byte(strings.ToLower(it.Source))) {
			continue
		}
		for _, n := range it.Needle {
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

// Full reads the disk, then Docker, which needs the project list.
func Full(sc *Scanner, roots []string) *model.Scan {
	result := sc.Run(roots)
	result.Docker = docker.Read(result.Projects)
	return result
}
