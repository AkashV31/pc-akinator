package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/storage"
	"github.com/AkashV31/pc-akinator/internal/testhome"
)

func TestServerNeedsToken(t *testing.T) {
	testhome.New(t)
	srv, addr, err := Start(storage.Open())
	if err != nil {
		t.Fatal(err)
	}
	base, tok, _ := strings.Cut(addr, "#")
	get := func(tok, host string) int {
		r, _ := http.NewRequest("GET", base+"api/state", nil)
		r.Header.Set("X-Token", tok)
		if host != "" {
			r.Host = host
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if a, b, c := get("", ""), get(tok, ""), get(tok, "evil.example"); a != 403 || b != 200 || c != 403 {
		t.Error(a, b, c)
	}
	_ = srv
}

func TestInside(t *testing.T) {
	h := testhome.New(t)
	srv, _, err := Start(storage.Open())
	if err != nil {
		t.Fatal(err)
	}
	srv.store.Finish(scanHome(h))
	list := func(id, rel string) (int, []entry) {
		w := httptest.NewRecorder()
		srv.inside(w, httptest.NewRequest("GET", "/api/inside?id="+id+"&rel="+url.QueryEscape(rel), nil))
		var out []entry
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	rest := model.ItemID(filepath.Join(h, ".claude"))
	if _, l := list(rest, ""); len(l) != 1 || l[0].Name != "settings.json" {
		t.Errorf("items listed elsewhere must be left out: %v", l)
	}
	venv := model.ItemID(filepath.Join(h, "Desktop", "Dev", "chat app", ".venv"))
	if _, l := list(venv, filepath.Join("Lib", "site-packages")); len(l) != 2 || l[0].Name != "torch" || l[0].Size != 3*testhome.MB || !l[0].Dir {
		t.Error(l)
	}
	for _, bad := range []string{"..", filepath.Join("Lib", "..", "..", ".."), h} {
		if code, _ := list(venv, bad); code == 200 {
			t.Error("must be refused:", bad)
		}
	}
	if runtime.GOOS != "windows" {
		os.Symlink(h, filepath.Join(h, "Desktop", "Dev", "chat app", ".venv", "out"))
		if code, _ := list(venv, "out"); code == 200 {
			t.Error("links must not be followed")
		}
	}
}

func TestLastCopyNeedsAWord(t *testing.T) {
	h := testhome.New(t)
	srv := &Server{store: storage.Open()}
	scan := scanHome(h)
	a := model.ItemID(filepath.Join(h, "Desktop", "Dev", "chat app", ".venv"))
	b := model.ItemID(filepath.Join(h, "Desktop", "Dev", "web", ".next"))
	scan.Dups = []model.Dup{{Kind: "model", Name: "same.bin", Copies: []model.Copy{{Item: a}, {Item: b}}}}
	srv.store.Finish(scan)
	remove := func(id, more string) int {
		w := httptest.NewRecorder()
		srv.remove(w, httptest.NewRequest("POST", "/api/remove", strings.NewReader(`{"id":"`+id+`","mode":"delete"`+more+`}`)))
		return w.Code
	}
	if c := remove(b, ""); c != 200 {
		t.Fatal("another copy is left, so this one can go:", c)
	}
	if c := remove(a, ""); c == 200 {
		t.Error("the last copy went without a word")
	}
	if c := remove(a, `,"last":true`); c != 200 {
		t.Error("the user agreed:", c)
	}
}

func TestKnownFolder(t *testing.T) {
	h := testhome.New(t)
	st := storage.Open()
	app := filepath.Join(h, "app")
	box := filepath.Join(h, "box")
	st.Scan = &model.Scan{Projects: []*model.Project{{Path: app}}, Docker: &model.Docker{Containers: []model.Container{{Folder: box}, {}}}}
	s := &Server{store: st}
	for path, want := range map[string]bool{app: true, box: true, h: false, "": false, "app": false, filepath.Join(app, ".."): false} {
		if s.knownFolder(path) != want {
			t.Error(path, !want)
		}
	}
}

func TestOwnConnectionsAreAllowed(t *testing.T) {
	testhome.New(t)
	_, addr, err := Start(storage.Open())
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(addr)
	if err != nil || res.StatusCode != 200 {
		t.Fatal(err)
	}
	res.Body.Close()
}

// scanHome scans a test home folder.
func scanHome(h string) *model.Scan {
	s := scanner.New(func(scanner.Progress) {})
	s.HomeOnly = true // the computer that runs the tests can hold a lot
	return s.Run([]string{h})
}

func TestEarlierKeepsWhatIsCompared(t *testing.T) {
	now := time.Now()
	var l []storage.Snapshot
	for _, days := range []int{90, 40, 20, 10, 3, 1, 0} {
		l = append(l, storage.Snapshot{Time: now.Add(-time.Duration(days) * 24 * time.Hour), Roots: []string{"/"}, Sizes: map[string]int64{"a": 2, "b": 3}})
	}
	var kept []int
	for i, s := range earlier(l) {
		if s.Total != 5 {
			t.Error("total", s.Total)
		}
		if s.Sizes != nil {
			kept = append(kept, i)
		}
	}
	if fmt.Sprint(kept) != "[0 1 3 5]" { // the first, a month ago, a week ago, and the one before
		t.Error(kept)
	}
}

// Containers from an earlier read must not stay in the list when Docker is stopped.
func TestStoppedDockerIsRemembered(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Docker is found through its pipe there")
	}
	h := testhome.New(t)
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(h, "none.sock"))
	store := storage.Open()
	store.Finish(scanHome(h))
	store.Scan.Docker = &model.Docker{Running: true, Containers: []model.Container{{ID: "c1", State: "running"}}}
	s := &Server{store: store}
	s.scan(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/scan", nil))
	for s.busy() {
		time.Sleep(20 * time.Millisecond)
	}
	if d := store.Scan.Docker; d == nil || !d.Running || !d.Stale {
		t.Errorf("until Docker is read again, the earlier result is shown and marked as old: %+v", d)
	}
	s.refreshDocker()
	if d := storage.Open().Scan.Docker; d == nil || d.Running || d.Stale || len(d.Containers) != 0 {
		t.Errorf("%+v", d)
	}
}
