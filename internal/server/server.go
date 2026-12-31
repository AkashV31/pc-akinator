// Package server answers the window's requests on 127.0.0.1.
package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"sync"
	"time"

	"github.com/AkashV31/pc-akinator/ui"

	"github.com/AkashV31/pc-akinator/internal/packages"
	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/storage"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// The parts of the page that the window may load, by file ending.
var fileKinds = map[string]string{".css": "text/css", ".js": "text/javascript", ".svg": "image/svg+xml", ".woff2": "font/woff2"}

func page(w http.ResponseWriter, name, kind string) {
	body, _ := ui.Files.ReadFile(name)
	w.Header().Set("Content-Type", kind+"; charset=utf-8")
	w.Write(body)
}

// The window talks to this server on 127.0.0.1. A random token keeps web pages
// and other users' programs from calling it.
type Server struct {
	store    *storage.Store
	token    string
	host     string
	mu       sync.Mutex
	running  *scanner.Scanner
	progress scanner.Progress
	removeMu sync.Mutex // held while something is removed or installed
	plan     *packages.Plan
	clients  int
	lastSeen time.Time
}

func Start(store *storage.Store) (*Server, string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	b := make([]byte, 24)
	rand.Read(b)
	s := &Server{store: store, token: hex.EncodeToString(b), host: ln.Addr().String(), lastSeen: time.Now()}
	mux := http.NewServeMux()
	fs.WalkDir(ui.Files, ".", func(name string, d fs.DirEntry, _ error) error {
		if kind := fileKinds[path.Ext(name)]; kind != "" {
			mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) { page(w, name, kind) })
		}
		return nil
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { page(w, "index.html", "text/html") })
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
	mux.HandleFunc("POST /api/watch", s.auth(s.watch))
	mux.HandleFunc("GET /api/packages", s.auth(s.packages))
	mux.HandleFunc("GET /api/packages/info", s.auth(s.packageInfo))
	mux.HandleFunc("POST /api/packages/check", s.auth(s.packageCheck))
	mux.HandleFunc("POST /api/packages/audit", s.auth(s.packageAudit))
	mux.HandleFunc("POST /api/packages/plan", s.auth(s.packagePlan))
	mux.HandleFunc("POST /api/packages/apply", s.auth(s.packageApply))
	go (&http.Server{Handler: s.guard(mux), ReadHeaderTimeout: 10 * time.Second}).Serve(ownListener{ln})
	return s, "http://" + s.host + "/#" + s.token, nil
}

// ownListener drops connections made by other users of this computer.
type ownListener struct{ net.Listener }

func (l ownListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil || system.SameUser(c) {
			return c, err
		}
		c.Close()
	}
}

func (s *Server) guard(next http.Handler) http.Handler {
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

func (s *Server) auth(fn http.HandlerFunc) http.HandlerFunc {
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
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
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

// WaitClosed returns when no window has been connected for a while.
// If the app is started again meanwhile, it calls reopen.
func (s *Server) WaitClosed(grace time.Duration, reopen func()) {
	for {
		time.Sleep(time.Second)
		again := os.Remove(system.SignalFile()) == nil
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

// FinishWork lets a removal or an installation that is under way complete before the app quits.
func (s *Server) FinishWork() { s.removeMu.Lock() }
