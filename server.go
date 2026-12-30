package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed ui
var uiFiles embed.FS

// The window talks to this server on 127.0.0.1. A random token keeps web pages
// and other users' programs from calling it.
type server struct {
	store    *Store
	token    string
	host     string
	mu       sync.Mutex
	running  *scanner
	progress Progress
	removeMu sync.Mutex
	clients  int
	lastSeen time.Time
}

func startServer(store *Store) (*server, string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	b := make([]byte, 24)
	rand.Read(b)
	s := &server{store: store, token: hex.EncodeToString(b), host: ln.Addr().String(), lastSeen: time.Now()}
	mux := http.NewServeMux()
	for name, kind := range map[string]string{"app.css": "text/css", "app.js": "text/javascript", "bubbles.js": "text/javascript", "insights.js": "text/javascript", "icon.svg": "image/svg+xml", "font.woff2": "font/woff2", "font-ext.woff2": "font/woff2"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			body, _ := uiFiles.ReadFile("ui/" + name)
			w.Header().Set("Content-Type", kind+"; charset=utf-8")
			w.Write(body)
		})
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		body, _ := uiFiles.ReadFile("ui/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(body)
	})
	mux.HandleFunc("GET /api/events", s.auth(s.events))
	mux.HandleFunc("GET /api/state", s.auth(s.state))
	mux.HandleFunc("GET /api/progress", s.auth(s.getProgress))
	mux.HandleFunc("GET /api/folders", s.auth(s.folders))
	mux.HandleFunc("GET /api/inside", s.auth(s.inside))
	mux.HandleFunc("GET /api/docker", s.auth(s.docker))
	mux.HandleFunc("POST /api/docker/remove", s.auth(s.dockerRemove))
	mux.HandleFunc("POST /api/scan", s.auth(s.scan))
	mux.HandleFunc("POST /api/stop", s.auth(s.stop))
	mux.HandleFunc("POST /api/roots", s.auth(s.roots))
	mux.HandleFunc("POST /api/remove", s.auth(s.remove))
	mux.HandleFunc("POST /api/look", s.auth(s.look))
	mux.HandleFunc("POST /api/compare", s.auth(s.compare))
	mux.HandleFunc("POST /api/reveal", s.auth(s.reveal))
	go (&http.Server{Handler: s.guard(mux), ReadHeaderTimeout: 10 * time.Second}).Serve(ownListener{ln})
	return s, "http://" + s.host + "/#" + s.token, nil
}

// ownListener drops connections made by other users of this computer.
type ownListener struct{ net.Listener }

func (l ownListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil || sameUser(c) {
			return c, err
		}
		c.Close()
	}
}

func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.host { // stops DNS rebinding
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *server) auth(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(s.token)) != 1 {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		fn(w, r)
	}
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func body(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

// events stays open while the window is open, so we know when to quit.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.clients++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.clients--
		s.lastSeen = time.Now()
		s.mu.Unlock()
	}()
	for {
		fmt.Fprint(w, ".")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// waitClosed returns when no window has been connected for a while.
// If the app is started again meanwhile, it calls reopen.
func (s *server) waitClosed(grace time.Duration, reopen func()) {
	for {
		time.Sleep(time.Second)
		again := os.Remove(signalFile()) == nil
		if again {
			reopen()
		}
		s.mu.Lock()
		if again {
			s.lastSeen = time.Now()
		}
		done := s.clients == 0 && time.Since(s.lastSeen) > grace
		s.mu.Unlock()
		if done {
			return
		}
	}
}

type disk struct {
	Path  string `json:"path"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

func (s *server) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	scanning := s.running != nil
	s.mu.Unlock()
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	var disks []disk
	paths := drives()
	if len(paths) == 0 {
		paths = []string{homeDir()}
	}
	for _, d := range paths {
		if free, total := diskSpace(d); total > 0 {
			disks = append(disks, disk{d, free, total})
		}
	}
	removals := s.store.Removals
	if removals == nil {
		removals = []*Removal{}
	}
	send(w, map[string]any{"rev": s.store.rev, "scan": s.store.Scan, "roots": s.store.Roots, "snapshots": s.store.Snapshots, "removals": removals, "palette": s.store.Palette, "mode": s.store.Mode, "seen": s.store.Seen,
		"disks": disks, "home": homeDir(), "scanning": scanning, "windows": runtime.GOOS == "windows", "mac": runtime.GOOS == "darwin", "sep": string(filepath.Separator)})
}

func (s *server) getProgress(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	rev := s.store.rev
	s.store.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	send(w, map[string]any{"running": s.running != nil, "progress": s.progress, "rev": rev})
}

func (s *server) scan(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running == nil {
		sc := newScanner(func(p Progress) { s.mu.Lock(); s.progress = p; s.mu.Unlock() })
		s.running, s.progress = sc, Progress{Phase: "Starting"}
		s.store.mu.Lock()
		roots := append([]string{}, s.store.Roots...)
		s.store.mu.Unlock()
		go func() {
			result := fullScan(sc, roots)
			if !sc.stopFlag.Load() {
				s.store.finish(result)
			}
			s.mu.Lock()
			s.running = nil
			s.mu.Unlock()
		}()
	}
	send(w, map[string]bool{"ok": true})
}

// fullScan reads the disk, then Docker, which needs the project list.
func fullScan(sc *scanner, roots []string) *Scan {
	result := sc.run(roots)
	result.Docker = readDocker(result.Projects)
	return result
}

func (s *server) stop(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil {
		s.running.stopFlag.Store(true)
	}
	send(w, map[string]bool{"ok": true})
}

func (s *server) roots(w http.ResponseWriter, r *http.Request) {
	var in struct{ Add, Remove string } // one change, so two open windows can't undo each other's
	if err := body(r, &in); err != nil {
		fail(w, err)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	var clean []string
	for _, p := range s.store.Roots {
		if p != in.Remove && p != in.Add {
			clean = append(clean, p)
		}
	}
	if in.Add != "" {
		p := filepath.Clean(in.Add)
		if !filepath.IsAbs(p) || !isDir(p) {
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
	s.store.save()
	send(w, clean)
}

// look remembers the chosen colours, and that a message was closed.
func (s *server) look(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Palette, Mode string
		Seen          time.Time
	}
	if err := body(r, &in); err != nil || len(in.Palette) > 20 || len(in.Mode) > 20 {
		fail(w, errors.New("unknown request"))
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if in.Palette != "" {
		s.store.Palette = in.Palette
	}
	if in.Mode != "" {
		s.store.Mode = in.Mode
	}
	if !in.Seen.IsZero() {
		s.store.Seen = in.Seen
	}
	s.store.save()
	send(w, map[string]bool{"ok": true})
}

func (s *server) folders(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" || !filepath.IsAbs(p) {
		p = homeDir()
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
	send(w, map[string]any{"path": p, "parent": filepath.Dir(p), "names": names, "drives": drives()})
}

func (s *server) find(id string) (*Item, *Scan) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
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

func (s *server) busy() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.running != nil }

// remove takes an id from the last scan, never a path.
func (s *server) remove(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Mode string }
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
	rec, err := removeItem(it, scan, in.Mode)
	if err != nil && !errors.Is(err, errGone) {
		fail(w, err)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	items := scan.Items[:0:0]
	for _, x := range scan.Items {
		if x.ID != it.ID {
			items = append(items, x)
		}
	}
	scan.Items = items
	if rec != nil {
		s.store.Removals = append([]*Removal{rec}, s.store.Removals...)
	}
	s.store.save()
	send(w, map[string]any{"ok": true, "gone": rec == nil})
}

func (s *server) reveal(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Rel, Folder string }
	body(r, &in)
	if in.Folder != "" {
		if !s.knownFolder(in.Folder) {
			fail(w, errors.New("this folder is not in the last scan"))
		} else if fi, err := os.Stat(in.Folder); err != nil || !fi.IsDir() {
			fail(w, errors.New("this folder is not on this computer any more"))
		} else if err := reveal(in.Folder); err != nil {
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
	path, err := below(it.Path, in.Rel)
	if err != nil {
		fail(w, err)
		return
	}
	if err := reveal(path); err != nil {
		fail(w, err)
		return
	}
	send(w, map[string]bool{"ok": true})
}

// compare reads the copies of a duplicate in full. It takes an id from the
// last scan, never a path.
func (s *server) compare(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	body(r, &in)
	var paths []string
	s.store.mu.Lock()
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
	s.store.mu.Unlock()
	if len(paths) < 2 {
		fail(w, errors.New("these copies are not in the last scan"))
		return
	}
	same, err := identical(r.Context(), paths)
	if err != nil {
		fail(w, err)
		return
	}
	send(w, map[string]bool{"same": same})
}

// knownFolder reports whether a folder is a scanned project or belongs to a
// Docker container, so the window can't be used to open anything else.
func (s *server) knownFolder(path string) bool {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if s.store.Scan == nil || !localPath(path) {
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

// below joins a relative path to an item, following real folders only.
func below(base, rel string) (string, error) {
	path := base
	if rel == "" {
		return path, nil
	}
	if !filepath.IsLocal(rel) {
		return "", errors.New("this is outside the item")
	}
	for _, part := range strings.Split(filepath.Clean(rel), string(filepath.Separator)) {
		path = filepath.Join(path, part)
		fi, err := os.Lstat(path)
		if err != nil {
			return "", errors.New("this is no longer there; scan again")
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() && fi.Mode()&os.ModeIrregular != 0 { // a link or a Windows junction
			return "", errors.New("this is a link to another place")
		}
	}
	return path, nil
}

type entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Dir  bool   `json:"dir"`
}

// inside lists what one folder of an item holds, with sizes measured now.
func (s *server) inside(w http.ResponseWriter, r *http.Request) {
	it, scan := s.find(r.URL.Query().Get("id"))
	if it == nil {
		fail(w, errors.New("this item is not in the last scan"))
		return
	}
	path, err := below(it.Path, r.URL.Query().Get("rel"))
	if err != nil {
		fail(w, err)
		return
	}
	skip := map[string]bool{} // these have their own bubble somewhere else
	s.store.mu.Lock()
	for _, o := range scan.Items {
		if o.ID != it.ID && within(it.Path, o.Path) {
			skip[key(o.Path)] = true
		}
	}
	s.store.mu.Unlock()
	if it.App == "Ollama" {
		skip[key(filepath.Join(it.Path, "models"))] = true
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		fail(w, errors.New("this folder can't be opened"))
		return
	}
	size := newSizer(func() bool { return r.Context().Err() != nil })
	out := make([]entry, len(ents))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for i, e := range ents {
		p := filepath.Join(path, e.Name())
		if skip[key(p)] {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			n, _ := size.measure(p, skip)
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

func (s *server) refreshDocker() *Docker {
	s.store.mu.Lock()
	var projects []*Project
	if s.store.Scan != nil {
		projects = s.store.Scan.Projects
	}
	s.store.mu.Unlock()
	d := readDocker(projects)
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if s.store.Scan != nil && d.Running {
		s.store.Scan.Docker = d
		s.store.save()
	}
	return d
}

func (s *server) docker(w http.ResponseWriter, r *http.Request) { send(w, s.refreshDocker()) }

func (s *server) dockerRemove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind, ID, Name, Project string
		Tags                    []string
		Size                    int64
	}
	if err := body(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := removeDocker(in.Kind, in.ID, in.Tags); err != nil {
		fail(w, err)
		return
	}
	if in.Kind != "stop" {
		restore := map[string]string{"container": "Start it again with docker compose up or docker run", "image": "docker pull " + in.Name + ", or build it again", "volume": "Deleted for good", "cache": "Fills up again as you build"}[in.Kind]
		s.store.mu.Lock()
		s.store.Removals = append([]*Removal{{Time: time.Now(), Name: in.Name, Path: "", Project: in.Project, Source: "Docker " + in.Kind, Size: in.Size, Mode: "delete", Restore: restore, Packages: []string{}}}, s.store.Removals...)
		s.store.save()
		s.store.mu.Unlock()
	}
	send(w, map[string]bool{"ok": true})
}

// finishWork lets a removal that is under way complete before the app quits.
func (s *server) finishWork() { s.removeMu.Lock() }
