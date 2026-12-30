package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, size int, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(strings.Repeat("x", size)), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
func text(t *testing.T, body string, parts ...string) string {
	p := put(t, 0, parts...)
	os.WriteFile(p, []byte(body), 0o644)
	return p
}

const mb = 1 << 20

// fakeHome builds a home folder with one of everything.
func fakeHome(t *testing.T) string {
	h := t.TempDir()
	h, _ = filepath.EvalSymlinks(h)
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if strings.Contains(k, "CACHE") || strings.HasPrefix(k, "HF_") || strings.HasPrefix(k, "GO") || strings.Contains(k, "HOME") || strings.HasPrefix(k, "PLAYWRIGHT") {
			t.Setenv(k, "")
		}
	}
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	chat := filepath.Join(h, "Desktop", "Dev", "chat app")
	text(t, "torch\n", chat, "requirements.txt")
	text(t, `m = load("org/llama-2")`, chat, "main.py")
	text(t, "home = x", chat, ".venv", "pyvenv.cfg")
	put(t, 3*mb, chat, ".venv", "Lib", "site-packages", "torch", "a.bin")
	put(t, 10, chat, ".venv", "Lib", "site-packages", "torch-2.9.0.dist-info", "METADATA")
	put(t, 25*mb, chat, "out", "mine.safetensors")
	web := filepath.Join(h, "Desktop", "Dev", "web")
	text(t, "{}", web, "package.json")
	put(t, 0, web, "pnpm-lock.yaml")
	put(t, 2*mb, web, "node_modules", "next", "x.js")
	put(t, 2*mb, web, ".next", "y.js")
	hub := filepath.Join(h, ".cache", "huggingface", "hub")
	put(t, 4*mb, hub, "models--org--llama", "blobs", "a")
	put(t, 5*mb, hub, "models--org--llama-2", "blobs", "b")
	put(t, 2*mb, h, ".claude", "projects", encodePath(chat), "s.jsonl")
	put(t, 2*mb, h, ".claude", "settings.json")
	layer := `{"config":{"digest":"sha256:c","size":10},"layers":[{"digest":"sha256:L","size":3000000}]}`
	text(t, layer, h, ".ollama", "models", "manifests", "registry.ollama.ai", "library", "phi3", "latest")
	put(t, 3000000, h, ".ollama", "models", "blobs", "sha256-L")
	put(t, 30*mb, h, ".newtool", "blob")
	return h
}

// Problems found on a real Windows PC.
func TestRealWorldLayouts(t *testing.T) {
	h := fakeHome(t)
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if runtime.GOOS != "windows" {
		roaming = filepath.Join(h, ".config")
	}
	// A listed file inside an app folder, and a folder whose real name differs in case.
	put(t, 3*mb, local, "Docker", "wsl", "disk", "docker_data.vhdx")
	put(t, 2*mb, local, "Docker", "log2", "x")
	cache := "Cache"
	if runtime.GOOS == "windows" {
		cache = "cache"
	}
	put(t, 4*mb, h, ".codex", cache, "x")
	put(t, 2*mb, h, ".codex", "other")
	put(t, 5*mb, h, ".gemini", "antigravity-cli", "x")
	// Chats about folders that do not look like projects, or are gone.
	notes := filepath.Join(h, "Desktop", "Dev", "My notes (old)")
	put(t, 1, notes, "a.docx")
	put(t, 2*mb, h, ".claude", "projects", encodePath(notes), "s.jsonl")
	put(t, 2*mb, h, ".claude", "projects", encodePath(filepath.Join(h, "deleted")), "s.jsonl")
	// Several folders opened together in VS Code.
	uri := func(p string) string { return "file:///" + strings.TrimPrefix(filepath.ToSlash(p), "/") }
	ws := text(t, `{"folders":[{"path":"`+filepath.ToSlash(filepath.Join(h, "Desktop", "Dev", "web"))+`"},{"path":"../two"}]}`, h, "ws", "x.code-workspace")
	put(t, 2*mb, roaming, "Code", "User", "workspaceStorage", "a1", "state.vscdb")
	text(t, `{"workspace":"`+uri(ws)+`"}`, roaming, "Code", "User", "workspaceStorage", "a1", "workspace.json")

	s := scanHome(h)
	at := func(parts ...string) *Item {
		for _, i := range s.Items {
			if key(i.Path) == key(filepath.Join(parts...)) {
				return i
			}
		}
		t.Fatalf("%v not found", parts)
		return nil
	}
	if runtime.GOOS == "windows" {
		if i := at(local, "Docker"); i.Size != 2*mb {
			t.Errorf("Docker folder still counts its disk file: %d", i.Size)
		}
	}
	if i := at(h, ".codex"); i.Size != 2*mb || len(i.Parts) != 1 {
		t.Errorf("Codex: %d %v", i.Size, i.Parts)
	}
	if i := at(h, ".gemini", "antigravity-cli"); i.App != "Antigravity" {
		t.Error(i.App)
	}
	if i := at(h, ".claude", "projects", encodePath(notes)); i.Project != notes || i.Name != "My notes (old)" {
		t.Errorf("chat folder: %q %q", i.Project, i.Name)
	}
	if i := at(h, ".claude", "projects", encodePath(filepath.Join(h, "deleted"))); !strings.HasSuffix(i.Name, "(folder not found)") {
		t.Error(i.Name)
	}
	if i := at(roaming, "Code", "User", "workspaceStorage", "a1"); i.Name != "web + two" || i.ProjectName != "web" {
		t.Errorf("workspace: %q %q", i.Name, i.ProjectName)
	}
}

func scanHome(h string) *Scan { return newScanner(func(Progress) {}).run([]string{h}) }

func byName(s *Scan, name string) *Item {
	for _, i := range s.Items {
		if i.Name == name {
			return i
		}
	}
	return nil
}

func TestScan(t *testing.T) {
	h := fakeHome(t)
	s := scanHome(h)
	want := func(name, project, app, safety string, size int64) *Item {
		i := byName(s, name)
		if i == nil {
			t.Fatalf("%s not found", name)
		}
		if i.ProjectName != project || i.App != app || i.Safety != safety || size > 0 && (i.Size < size || i.Size > size+1000) {
			t.Errorf("%s: project %q app %q safety %q size %d", name, i.ProjectName, i.App, i.Safety, i.Size)
		}
		return i
	}
	v := want(".venv", "chat app", "Python", SafeEasy, 3*mb)
	if len(v.Parts) != 1 || v.Parts[0].Name != "torch" {
		t.Errorf("parts %v", v.Parts)
	}
	want("mine.safetensors", "chat app", "Files in your projects", SafeCareful, 25*mb)
	if n := want("node_modules", "web", "Node.js", SafeEasy, 2*mb); n.Restore != "pnpm install" {
		t.Error(n.Restore)
	}
	want(".next", "web", "Node.js", SafeEasy, 2*mb)
	if u := want("org/llama-2", "", "Hugging Face", SafeEasy, 5*mb).UsedBy; len(u) != 1 {
		t.Errorf("used by %v", u)
	}
	if u := want("org/llama", "", "Hugging Face", SafeEasy, 4*mb).UsedBy; len(u) != 0 {
		t.Errorf("org/llama wrongly used by %v", u)
	}
	if c := want("chat app", "chat app", "Claude Code", SafeCareful, 2*mb); !c.AI {
		t.Error("Claude Code should be an AI app")
	}
	want("phi3:latest", "", "Ollama", SafeEasy, 3000010)
	want("newtool", "", "Other tools", SafeInfo, 30*mb)
	var sum int64
	for _, i := range s.Items {
		if within(h, i.Path) {
			sum += i.Size
		}
	}
	if limit := int64(3+25+2+2+4+5+2+2+30)*mb + 3000010 + 2000; sum > limit {
		t.Errorf("something is counted twice: %d > %d", sum, limit)
	}
}

func TestRemoveSafety(t *testing.T) {
	h := fakeHome(t)
	s := scanHome(h)
	outside := put(t, 10, t.TempDir(), "keep.txt")
	refuse := func(name string, it *Item) {
		if _, err := removeItem(it, s, "delete"); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	refuse("home", &Item{ID: "x", Path: h, Safety: SafeEasy})
	refuse("above home", &Item{ID: "x", Path: filepath.Dir(h), Safety: SafeEasy})
	refuse("root", &Item{ID: "x", Path: filepath.VolumeName(h) + string(filepath.Separator), Safety: SafeEasy})
	refuse("project", &Item{ID: "x", Path: filepath.Join(h, "Desktop", "Dev", "chat app"), Safety: SafeEasy})
	refuse("holds projects", &Item{ID: "x", Path: filepath.Join(h, "Desktop"), Safety: SafeEasy})
	refuse("info", byName(s, "newtool"))
	if runtime.GOOS != "windows" {
		link := filepath.Join(h, "link")
		os.Symlink(filepath.Dir(outside), link)
		refuse("link", &Item{ID: "x", Path: link, Safety: SafeEasy})
		os.Symlink(filepath.Dir(outside), filepath.Join(h, "Desktop", "Dev", "web", "node_modules", "linked"))
	}

	v := byName(s, ".venv")
	os.Rename(filepath.Join(v.Path, "pyvenv.cfg"), filepath.Join(v.Path, "gone"))
	refuse("venv without its marker", v)
	os.Rename(filepath.Join(v.Path, "gone"), filepath.Join(v.Path, "pyvenv.cfg"))
	rec, err := removeItem(v, s, "delete")
	if err != nil || !slices.Equal(rec.Packages, []string{"torch==2.9.0"}) {
		t.Fatal(err, rec)
	}
	if _, err := removeItem(byName(s, "node_modules"), s, "delete"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{v.Path, byName(s, "node_modules").Path} {
		if _, err := os.Lstat(p); err == nil {
			t.Error("still there:", p)
		}
	}
	for _, p := range []string{outside, filepath.Join(h, "Desktop", "Dev", "chat app", "main.py"), filepath.Join(h, "Desktop", "Dev", "web", "package.json")} {
		if _, err := os.Lstat(p); err != nil {
			t.Error("must survive:", p)
		}
	}
	left, _ := filepath.Glob(filepath.Join(h, "Desktop", "Dev", "*", "*.deleting-*"))
	if len(left) > 0 {
		t.Error("left behind", left)
	}
}

func TestTrash(t *testing.T) {
	h := fakeHome(t)
	s := scanHome(h)
	it := byName(s, ".next")
	if _, err := removeItem(it, s, "trash"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(it.Path); err == nil {
		t.Error("still in place")
	}
	if runtime.GOOS == "linux" {
		if !isFile(filepath.Join(h, ".local", "share", "Trash", "files", ".next", "y.js")) || !isFile(filepath.Join(h, ".local", "share", "Trash", "info", ".next.trashinfo")) {
			t.Error("not in the trash")
		}
	}
}

func TestReadOnlyFolders(t *testing.T) {
	d := filepath.Join(t.TempDir(), "mod")
	put(t, 5, d, "a", "b")
	os.Chmod(filepath.Join(d, "a", "b"), 0o444)
	os.Chmod(filepath.Join(d, "a"), 0o555)
	if err := deleteForever(d); err != nil {
		t.Fatal(err)
	}
}

func TestServerNeedsToken(t *testing.T) {
	fakeHome(t)
	srv, addr, err := startServer(openStore())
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

func TestWindowsPath(t *testing.T) {
	for in, want := range map[string]string{
		"/run/desktop/mnt/host/c/Users/me/app": `C:\Users\me\app`, "/host_mnt/d/x": `D:\x`, "/mnt/c/a": `C:\a`, `C:\a\b`: `C:\a\b`, "/var/lib/x": "/var/lib/x",
	} {
		if got := windowsPath(in); got != want {
			t.Errorf("%s: got %s", in, got)
		}
	}
}

// TestDocker runs against a small stand-in for the Docker API.
func TestDocker(t *testing.T) {
	ln := fakeDocker(t)
	dockerVer = ""
	dockerClient.CloseIdleConnections()
	var calls []string
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.String())
		switch {
		case r.URL.Path == "/version":
			w.Write([]byte(`{"ApiVersion":"1.54","MinAPIVersion":"1.44"}`))
		case r.URL.Path == "/v1.44/system/df":
			w.Write([]byte(`{"LayersSize":900,"Images":[{"Id":"i1","RepoTags":["web-api:latest"],"Size":500},{"Id":"i2","RepoTags":["postgres:17"],"Size":400}],
			"Containers":[{"Id":"c1","Names":["/api"],"ImageID":"i1","Image":"web-api","SizeRw":10,"State":"running","Labels":{"com.docker.compose.project":"web","com.docker.compose.project.working_dir":"/proj/web"}},
			{"Id":"c2","Names":["/db"],"ImageID":"i2","Image":"postgres:17","SizeRw":5,"State":"exited","Labels":{"com.docker.compose.project":"web"},"Mounts":[{"Type":"volume","Name":"web_data"}]},
			{"Id":"c3","Names":["/solo"],"ImageID":"i2","Image":"postgres:17","SizeRw":1,"State":"exited","Mounts":[{"Type":"bind","Source":"/proj/chat/data"}]}],
			"Volumes":[{"Name":"web_data","UsageData":{"Size":2000}},{"Name":"old","UsageData":{"Size":-1}}],
			"BuildCache":[{"Size":70,"InUse":false},{"Size":30,"InUse":true},{"Size":99,"Shared":true}]}`))
		case r.Method == "DELETE" && r.URL.Path == "/v1.44/containers/c1":
			w.WriteHeader(409)
			w.Write([]byte(`{"message":"container is running"}`))
		default:
			w.WriteHeader(204)
		}
	}))
	d := readDocker([]*Project{{Path: "/proj/web", Name: "web"}, {Path: "/proj/chat", Name: "chat"}})
	if !d.Running || len(d.Containers) != 3 || d.Containers[0].Name != "db" || d.Containers[0].Total != 2405 {
		b, _ := json.Marshal(d)
		t.Fatal(string(b))
	}
	got := map[string]string{}
	for _, c := range d.Containers {
		got[c.Name] = c.Folder
	}
	if got["api"] != "/proj/web" || got["db"] != "/proj/web" || got["solo"] != "/proj/chat" {
		t.Error(got)
	}
	if d.Cache != 100 || d.CacheFree != 70 || d.Total != 900+2000+100+16 {
		t.Error(d.Cache, d.CacheFree, d.Total)
	}
	if err := removeDocker("container", "c1", nil); err == nil || err.Error() != "container is running" {
		t.Error("a running container must be refused", err)
	}
	if err := removeDocker("image", "i1", []string{"ghcr.io/me/x:1"}); err != nil || calls[len(calls)-1] != "DELETE /v1.44/images/ghcr.io/me/x:1" {
		t.Error(err, calls[len(calls)-1])
	}
	_ = time.Now
}

func TestInside(t *testing.T) {
	h := fakeHome(t)
	srv, _, err := startServer(openStore())
	if err != nil {
		t.Fatal(err)
	}
	srv.store.finish(scanHome(h))
	list := func(id, rel string) (int, []entry) {
		w := httptest.NewRecorder()
		srv.inside(w, httptest.NewRequest("GET", "/api/inside?id="+id+"&rel="+url.QueryEscape(rel), nil))
		var out []entry
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	rest := idOf(filepath.Join(h, ".claude"))
	if _, l := list(rest, ""); len(l) != 1 || l[0].Name != "settings.json" {
		t.Errorf("items listed elsewhere must be left out: %v", l)
	}
	venv := idOf(filepath.Join(h, "Desktop", "Dev", "chat app", ".venv"))
	if _, l := list(venv, filepath.Join("Lib", "site-packages")); len(l) != 2 || l[0].Name != "torch" || l[0].Size != 3*mb || !l[0].Dir {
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

func TestKnownFolder(t *testing.T) {
	h := fakeHome(t)
	st := openStore()
	app := filepath.Join(h, "app")
	box := filepath.Join(h, "box")
	st.Scan = &Scan{Projects: []*Project{{Path: app}}, Docker: &Docker{Containers: []Container{{Folder: box}, {}}}}
	s := &server{store: st}
	for path, want := range map[string]bool{app: true, box: true, h: false, "": false, "app": false, filepath.Join(app, ".."): false} {
		if s.knownFolder(path) != want {
			t.Error(path, !want)
		}
	}
}

func TestDriveLetter(t *testing.T) {
	for p, want := range map[string]bool{`C:\Users\me`: true, "d:/x": true, `\\evil\share`: false, "//evil/share": false, `\\?\UNC\evil\x`: false, `\x`: false, "C:x": false, "": false} {
		if driveLetter(p) != want {
			t.Error(p, !want)
		}
	}
}

func TestDockerLabelsAreNotTrusted(t *testing.T) {
	name, folder, _ := linkProject(map[string]string{"devcontainer.local_folder": "relative/share"}, nil, "", nil, nil)
	if name != "share" || folder != "" {
		t.Error(name, folder)
	}
	if _, ok := fileURI("file://evil.example/share/x"); ok {
		t.Error("a folder on another computer was accepted")
	}
}

func TestRemoveRefusesSystemAndSwappedFolders(t *testing.T) {
	h := fakeHome(t)
	proj, cache := filepath.Join(h, "work", "app"), filepath.Join(h, "cache")
	os.MkdirAll(proj, 0o755)
	os.MkdirAll(filepath.Join(cache, "app"), 0o755)
	scan := &Scan{Projects: []*Project{{Path: proj, Name: "app"}}}
	it := &Item{ID: "x", Path: filepath.Join(cache, "app"), Safety: SafeEasy}
	if err := checkRemovable(it, scan); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(cache)
	if err := os.Symlink(filepath.Join(h, "work"), cache); err != nil {
		t.Skip(err)
	}
	if checkRemovable(it, scan) == nil {
		t.Error("the folder above was swapped for a link to a project")
	}
	for _, d := range systemDirs() {
		if _, err := os.Stat(d); err == nil && checkRemovable(&Item{ID: "y", Path: filepath.Join(d, "x"), Safety: SafeEasy}, scan) == nil {
			t.Error("system folder allowed", d)
		}
	}
}

func TestOwnConnectionsAreAllowed(t *testing.T) {
	fakeHome(t)
	_, addr, err := startServer(openStore())
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(addr)
	if err != nil || res.StatusCode != 200 {
		t.Fatal(err)
	}
	res.Body.Close()
}

func TestOnlyOneCopyRuns(t *testing.T) {
	fakeHome(t)
	os.MkdirAll(dataDir(), 0o700)
	if !onlyOne() {
		t.Fatal("the first copy must start")
	}
	defer lockFile.Close()
	f, err := os.OpenFile(filepath.Join(dataDir(), "lock"), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if !lockTaken(f) {
		t.Error("a second copy could start")
	}
}

func TestDuplicates(t *testing.T) {
	h := fakeHome(t)
	dev := filepath.Join(h, "Desktop", "Dev")
	chat, bot := filepath.Join(dev, "chat app"), filepath.Join(dev, "bot")
	text(t, "x", bot, "main.py")
	text(t, "home = x", bot, "venv", "pyvenv.cfg")
	for _, site := range []string{filepath.Join(chat, ".venv", "Lib", "site-packages"), filepath.Join(bot, "venv", "Lib", "site-packages")} {
		put(t, 6*mb, site, "torch", "big.bin")
		text(t, "torch/big.bin,sha256=x,6291456\n\"../../a,b\",,9\nbroken\n", site, "torch-2.9.0.dist-info", "RECORD")
	}
	put(t, 25*mb, bot, "copy.safetensors") // the same content as mine.safetensors
	other := put(t, 25*mb, bot, "other.safetensors")
	f, _ := os.OpenFile(other, os.O_WRONLY, 0)
	f.WriteAt([]byte("different"), 0)
	f.Close()
	if err := os.Link(filepath.Join(bot, "copy.safetensors"), filepath.Join(bot, "link.safetensors")); err != nil {
		t.Skip(err)
	}
	s := scanHome(h)
	kinds := map[string]Dup{}
	for _, d := range s.Dups {
		kinds[d.Kind+" "+d.Name] = d
	}
	if d := kinds["python torch 2.9.0"]; len(d.Copies) != 2 || d.Extra != 6291465 {
		t.Errorf("torch: %+v", d)
	}
	models := 0
	for _, d := range s.Dups {
		if d.Kind == "model" {
			models++
			if len(d.Copies) != 2 || d.Extra != 25*mb {
				t.Errorf("model: %+v", d)
			}
			same, err := identical(t.Context(), []string{d.Copies[0].Path, d.Copies[1].Path})
			if !same || err != nil {
				t.Error("copies should be identical", err)
			}
		}
	}
	if models != 1 {
		t.Errorf("found %d duplicate models: %+v", models, s.Dups)
	}
	if same, _ := identical(t.Context(), []string{other, filepath.Join(bot, "copy.safetensors")}); same {
		t.Error("different files were called identical")
	}
	// Packages that share their space through hard links are not duplicates.
	big := filepath.Join(bot, "venv", "Lib", "site-packages", "torch", "big.bin")
	os.Remove(big)
	os.Link(filepath.Join(chat, ".venv", "Lib", "site-packages", "torch", "big.bin"), big)
	for _, d := range scanHome(h).Dups {
		if d.Kind == "python" {
			t.Errorf("hard links counted as a duplicate: %+v", d)
		}
	}
}

func TestPackageFilesBehindLinksAreNotRead(t *testing.T) {
	site, away := t.TempDir(), t.TempDir()
	text(t, "a,,99999999\n", away, "RECORD")
	if os.Symlink(away, filepath.Join(site, "evil-1.0.dist-info")) != nil {
		t.Skip("no links here")
	}
	if l := pythonPackages(site); len(l) != 1 || l[0].Size != 0 {
		t.Errorf("read through a link: %+v", l)
	}
	if blobPath("/m", "sha256:../../x") != "" || blobPath("/m", "sha256:ab12") == "" {
		t.Error("blobPath accepts the wrong digests")
	}
}

func TestThin(t *testing.T) {
	var l []Snapshot
	start := time.Now().Add(-1000 * 24 * time.Hour)
	for i := range 2000 {
		l = thin(append(l, Snapshot{Time: start.Add(time.Duration(i) * 12 * time.Hour)}))
	}
	if len(l) > 180 || !l[0].Time.Equal(start) || !l[len(l)-1].Time.Equal(start.Add(1999*12*time.Hour)) {
		t.Errorf("kept %d, from %v to %v", len(l), l[0].Time, l[len(l)-1].Time)
	}
	for i := 1; i < len(l); i++ {
		if !l[i].Time.After(l[i-1].Time) {
			t.Fatal("out of order")
		}
	}
}
