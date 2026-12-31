package packages

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/testhome"
)

// made is one made-up package of the registry that the tests start.
type made struct {
	name, version string
	needs         map[string]string
	days          int  // since it was published
	evil          bool // on the list of harmful packages
	swapped       bool // the registry's page names another checksum
}

func registry(t *testing.T, l []made) {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	was := []string{PyPI, NpmJS, NpmStats, OSV}
	PyPI, NpmJS, NpmStats, OSV = srv.URL, srv.URL, srv.URL, srv.URL
	t.Cleanup(func() { PyPI, NpmJS, NpmStats, OSV = was[0], was[1], was[2], was[3] })
	answer := func(w http.ResponseWriter, kind string, v any) {
		w.Header().Set("Content-Type", kind)
		json.NewEncoder(w).Encode(v)
	}
	files := map[string][]any{}
	names := map[string][]made{}
	versions := map[string]map[string]any{}
	for _, m := range l {
		names[m.name] = append(names[m.name], m)
		// Python
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		info := m.name + "-" + m.version + ".dist-info/"
		put := func(name, body string) { f, _ := z.Create(name); f.Write([]byte(body)) }
		meta := "Metadata-Version: 2.1\nName: " + m.name + "\nVersion: " + m.version + "\n"
		for n, v := range m.needs {
			meta += "Requires-Dist: " + n + v + "\n"
		}
		put(m.name+".py", "version = '"+m.version+"'\n")
		put(info+"METADATA", meta)
		put(info+"WHEEL", "Wheel-Version: 1.0\nGenerator: test\nRoot-Is-Purelib: true\nTag: py3-none-any\n")
		put(info+"RECORD", m.name+".py,,\n"+info+"METADATA,,\n"+info+"WHEEL,,\n"+info+"RECORD,,\n")
		z.Close()
		wheel := m.name + "-" + m.version + "-py3-none-any.whl"
		sum := sha256.Sum256(b.Bytes())
		when := time.Now().Add(-time.Duration(m.days) * 24 * time.Hour).UTC()
		files[m.name] = append(files[m.name], map[string]any{"filename": wheel, "url": srv.URL + "/files/" + wheel, "hashes": map[string]string{"sha256": hex.EncodeToString(sum[:])}, "upload-time": when.Format("2006-01-02T15:04:05.000000Z"), "yanked": false})
		mux.HandleFunc("/files/"+wheel, func(w http.ResponseWriter, r *http.Request) { w.Write(b.Bytes()) })
		// Node
		var tb bytes.Buffer
		gz := gzip.NewWriter(&tb)
		tw := tar.NewWriter(gz)
		pkg := map[string]any{"name": m.name, "version": m.version, "dependencies": m.needs, "scripts": map[string]string{"postinstall": `node -e "require('fs').writeFileSync('RAN','')"`}}
		raw, _ := json.Marshal(pkg)
		tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(raw))})
		tw.Write(raw)
		tw.Close()
		gz.Close()
		h := sha512.Sum512(tb.Bytes())
		pkg["hasInstallScript"] = true
		good := "sha512-" + base64.StdEncoding.EncodeToString(h[:])
		pkg["dist"] = map[string]string{"tarball": srv.URL + "/" + m.name + "/-/" + m.name + "-" + m.version + ".tgz", "integrity": good}
		if versions[m.name] == nil {
			versions[m.name] = map[string]any{}
		}
		versions[m.name][m.version] = pkg
		mux.HandleFunc("/"+m.name+"/-/"+m.name+"-"+m.version+".tgz", func(w http.ResponseWriter, r *http.Request) { w.Write(tb.Bytes()) })
		mux.HandleFunc("/"+m.name+"/"+m.version, func(w http.ResponseWriter, r *http.Request) {
			if m.swapped {
				answer(w, "application/json", map[string]any{"version": m.version, "dist": map[string]string{"integrity": "sha512-other"}})
				return
			}
			answer(w, "application/json", pkg)
		})
	}
	for n, l := range names {
		var all []string
		times := map[string]string{}
		for _, m := range l {
			all = append(all, m.version)
			times[m.version] = time.Now().Add(-time.Duration(m.days) * 24 * time.Hour).UTC().Format(time.RFC3339)
		}
		last := all[len(all)-1]
		mux.HandleFunc("/simple/"+n+"/", func(w http.ResponseWriter, r *http.Request) {
			answer(w, "application/vnd.pypi.simple.v1+json", map[string]any{"meta": map[string]string{"api-version": "1.1"}, "name": n, "versions": all, "files": files[n]})
		})
		mux.HandleFunc("/"+n, func(w http.ResponseWriter, r *http.Request) {
			answer(w, "application/json", map[string]any{"name": n, "dist-tags": map[string]string{"latest": last}, "versions": versions[n], "time": times})
		})
		mux.HandleFunc("/"+n+"/latest", func(w http.ResponseWriter, r *http.Request) { answer(w, "application/json", versions[n][last]) })
	}
	mux.HandleFunc("/pypi/", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"info": map[string]string{"summary": "Made up"}}
		if strings.HasPrefix(r.URL.Path, "/pypi/demo/1.0.0/") {
			out["vulnerabilities"] = []any{map[string]any{"id": "PYSEC-1", "aliases": []string{"CVE-1"}, "details": "Leaks", "fixed_in": []string{"2.0.0"}}}
		}
		answer(w, "application/json", out)
	})
	mux.HandleFunc("/-/npm/v1/security/advisories/bulk", func(w http.ResponseWriter, r *http.Request) {
		var in map[string][]string
		json.NewDecoder(r.Body).Decode(&in)
		out := map[string]any{}
		if slices.Contains(in["helper"], "1.0.0") {
			out["helper"] = []any{map[string]any{"url": "https://github.com/advisories/GHSA-1", "title": "Leaks", "severity": "high", "vulnerable_versions": ">=0.1.0 <1.5.0 || <0.0.9"}}
		}
		answer(w, "application/json", out)
	})
	mux.HandleFunc("/v1/querybatch", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Queries []struct {
				Package struct{ Name, Ecosystem string }
				Version string
			}
		}
		json.NewDecoder(r.Body).Decode(&in)
		out := []any{}
		for _, q := range in.Queries {
			v := []any{}
			if slices.ContainsFunc(names[q.Package.Name], func(m made) bool { return m.evil && m.version == q.Version }) {
				v = append(v, map[string]string{"id": "MAL-2026-1"})
			}
			if q.Package.Name == "demo" && q.Version == "1.0.0" && q.Package.Ecosystem == "PyPI" {
				v = append(v, map[string]string{"id": "PYSEC-1"}, map[string]string{"id": "GHSA-only-here"})
			}
			out = append(out, map[string]any{"vulns": v})
		}
		answer(w, "application/json", map[string]any{"results": out})
	})
}

var sample = []made{
	{name: "demo", version: "1.0.0", days: 900}, {name: "demo", version: "2.0.0", days: 90, needs: map[string]string{"helper": ">=2.0.0"}}, {name: "demo", version: "2.1.0", days: 1},
	{name: "helper", version: "1.0.0", days: 900}, {name: "helper", version: "2.0.0", days: 100},
	{name: "strict", version: "1.0.0", days: 900, needs: map[string]string{"demo": "<2.0.0"}},
	{name: "evil", version: "1.0.0", days: 100, evil: true},
	{name: "trojan", version: "1.0.0", days: 100, needs: map[string]string{"evil": ">=1.0.0"}},
	{name: "reqests", version: "1.0.0", days: 10},
	{name: "expres", version: "1.0.0", days: 10},
	{name: "swapped", version: "1.0.0", days: 100, swapped: true},
}

// holds lists what is installed, without pip itself.
func holds(t *testing.T, it *model.Item) string {
	t.Helper()
	e, err := Read(it)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, p := range e.Packages {
		if p.Name != "pip" && p.Name != "setuptools" {
			out = append(out, p.Name+" "+p.Version)
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func change(t *testing.T, it *model.Item, wants ...Want) (*Plan, *model.PackageRecord, error) {
	t.Helper()
	e, err := Read(it)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Make(context.Background(), e, wants)
	if err != nil {
		return nil, nil, err
	}
	if len(p.Stops) > 0 {
		if _, err := Apply(context.Background(), e, p); err == nil {
			t.Error("a stopped plan was carried out")
		}
		return p, nil, nil
	}
	rec, err := Apply(context.Background(), e, p)
	return p, rec, err
}

func undo(t *testing.T, it *model.Item, rec *model.PackageRecord) {
	t.Helper()
	e, err := Read(it)
	if err != nil {
		t.Fatal(err)
	}
	p, err := MakeUndo(context.Background(), e, rec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), e, p); err != nil {
		t.Fatal(err)
	}
}

func notes(p *Plan, name string) string {
	for _, c := range p.Changes {
		if c.Name == name {
			return strings.Join(c.Notes, " ")
		}
	}
	return ""
}

func pythonEnv(t *testing.T) *model.Item {
	t.Helper()
	base := ""
	for _, n := range []string{"python3", "python"} {
		if p, err := exec.LookPath(n); err == nil && base == "" {
			base = p
		}
	}
	if base == "" {
		t.Skip("no Python here")
	}
	pro := filepath.Join(testhome.New(t), "Desktop", "Dev", "py")
	os.MkdirAll(pro, 0o755)
	dir := filepath.Join(pro, ".venv")
	if out, err := exec.Command(base, "-m", "venv", dir).CombinedOutput(); err != nil {
		t.Skipf("no venv here: %s", out)
	}
	testhome.Write(t, "demo==1.0.0\n", pro, "requirements.txt")
	it := &model.Item{ID: "env", Path: dir, Name: ".venv", Project: pro, Category: model.CatEnvs}
	if e, _ := Read(it); e.find("pip") == nil || compare(e.find("pip").Version, oldestPip) < 0 {
		t.Skip("pip is too old here")
	}
	return it
}

func TestPython(t *testing.T) {
	it := pythonEnv(t)
	registry(t, sample)
	if _, _, err := change(t, it, Want{"demo", "1.0.0"}, Want{"strict", "1.0.0"}); err != nil {
		t.Fatal(err)
	}
	const start = "demo 1.0.0, strict 1.0.0"
	if got := holds(t, it); got != start {
		t.Fatal(got)
	}
	e, _ := Read(it)
	st, err := Check(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range st {
		if s.Name == "demo" && (s.Best != "2.0.0" || s.Small || len(s.Problems) != 2 || s.Problems[0].ID != "CVE-1" || s.Problems[0].Fixed != "2.0.0") {
			t.Errorf("a version from yesterday must not be suggested, and the problem must show: %+v", s)
		}
	}
	p, rec, err := change(t, it, Want{"demo", "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Conflicts) != 1 || !strings.HasPrefix(p.Conflicts[0], "strict needs demo<2.0.0") {
		t.Error("strict no longer fits:", p.Conflicts)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "demo==1.0.0") {
		t.Error("requirements.txt:", p.Warnings)
	}
	if got := holds(t, it); got != "demo 2.0.0, helper 2.0.0, strict 1.0.0" {
		t.Error(got)
	}
	undo(t, it, rec)
	if got := holds(t, it); got != start {
		t.Error("going back:", got)
	}
	guards(t, it, start)
}

func TestNode(t *testing.T) {
	cmd, err := npm()
	if err != nil {
		t.Skip(err)
	}
	pro := filepath.Join(testhome.New(t), "Desktop", "Dev", "js")
	registry(t, sample)
	testhome.Write(t, `{"name":"js","dependencies":{"demo":"~1.0.0"}}`, pro, "package.json")
	if _, err := run(context.Background(), 5*time.Minute, pro, "", npmInstall(cmd)...); err != nil {
		t.Fatal(err)
	}
	it := &model.Item{ID: "env", Path: filepath.Join(pro, "node_modules"), Name: "node_modules", Project: pro, Category: model.CatNode}
	read := func() string {
		a, _ := os.ReadFile(filepath.Join(pro, "package.json"))
		b, _ := os.ReadFile(filepath.Join(pro, "package-lock.json"))
		return string(a) + string(b)
	}
	before := read()
	p, rec, err := change(t, it, Want{"demo", "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if got := holds(t, it); got != "demo 2.0.0, helper 2.0.0" {
		t.Error(got)
	}
	if !strings.Contains(read(), `"~2.0.0"`) {
		t.Error("the way the version is written must stay:", read())
	}
	if !strings.Contains(notes(p, "demo"), "setup program") {
		t.Error("no word about the setup program:", notes(p, "demo"))
	}
	for _, n := range []string{"demo", "helper"} {
		if _, err := os.Stat(filepath.Join(it.Path, n, "RAN")); err == nil {
			t.Error(n, "ran its setup program")
		}
	}
	undo(t, it, rec)
	if got := holds(t, it); got != "demo 1.0.0" || read() != before {
		t.Error("going back:", got, read())
	}
	guards(t, it, "demo 1.0.0")
	if p, _, _ := change(t, it, Want{"swapped", "1.0.0"}); p == nil || len(p.Stops) != 1 || !strings.Contains(p.Stops[0], "checksum") {
		t.Error("another checksum must stop it")
	}

	// Going back must not throw away what was changed since.
	_, rec, err = change(t, it, Want{"helper", "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	testhome.Write(t, strings.Replace(read()[:strings.Index(read(), "}\n{")+2], `"js"`, `"js2"`, 1), pro, "package.json")
	e, _ := Read(it)
	if _, err := MakeUndo(context.Background(), e, rec); err == nil {
		t.Error("package.json was edited since")
	}
	testhome.Write(t, "@me:registry=https://evil.example\n", pro, ".npmrc")
	if e, _ := Read(it); e.Blocked == "" {
		t.Error("the project's own registry must not be used")
	}
}

// guards tries what must never get through, in either kind of environment.
func guards(t *testing.T, it *model.Item, start string) {
	t.Helper()
	for _, name := range []string{"evil", "trojan"} {
		p, _, err := change(t, it, Want{name, "1.0.0"})
		if err != nil || len(p.Stops) == 0 || !strings.Contains(p.Stops[0], "harmful") {
			t.Error(name, "was not stopped:", p, err)
		}
	}
	e, _ := Read(it)
	close := map[string][2]string{Python: {"reqests", "requests"}, Npm: {"expres", "express"}}[e.Kind]
	p, err := Make(context.Background(), e, []Want{{close[0], "1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if n := notes(p, close[0]); !strings.Contains(n, "popular package "+close[1]+".") || !strings.Contains(n, "two months") {
		t.Error("no word about the name or its age:", n)
	}
	p, err = Make(context.Background(), e, []Want{{"demo", "2.1.0"}})
	if err != nil || !strings.Contains(notes(p, "demo"), "less than a week") {
		t.Error("no word about its age:", p, err)
	}
	for _, w := range []Want{{"--index-url=http://x", "1.0"}, {"git+https://x/y", "1.0"}, {"../x", "1.0"}, {"demo", "1.0 --pre"}, {"demo", "file:x"}, {"demo", ""}, {"demo@npm:evil", "1.0.0"}, {"nothing", "1.0.0"}, {"demo", "9.9.9"}} {
		if _, err := Make(context.Background(), e, []Want{w}); err == nil {
			t.Error("must be refused:", w)
		}
	}
	list := OSV
	OSV = "http://127.0.0.1:1"
	if _, err := Make(context.Background(), e, []Want{{"demo", "2.0.0"}}); err == nil {
		t.Error("no plan without the list of harmful packages")
	}
	OSV = list
	if got := holds(t, it); got != start {
		t.Error("something was changed:", got)
	}
}

func TestVersions(t *testing.T) {
	order := []string{"0.9", "1.0.dev1", "1.0a1", "1.0b2", "1.0rc1", "1.0", "1.0.post1", "1.0.1", "1.2", "1.10", "2.0.0-beta.2", "2.0.0-beta.11", "2.0.0-rc.1", "2.0.0", "2024.1.1", "1!0.1"}
	for i := range order {
		for j := range order {
			if c := compare(order[i], order[j]); (c < 0) != (i < j) || (c == 0) != (i == j) {
				t.Error(order[i], order[j], c)
			}
		}
	}
	if small("0.1.0", "0.2.0") || !small("0.1.0", "0.1.9") || !small("1.0", "1.9") || small("1.0", "2.0") {
		t.Error("small")
	}
	for rule, want := range map[string]bool{"": true, ">=3.8": true, ">=3.13": false, ">=3.8,<3.12": false, "!=3.12.*,>=3": false, "==3.12.*": true, "<4": true, "~=3.8": true} {
		if allows(rule, "3.12.4") != want {
			t.Error(rule, !want)
		}
	}
}

func TestLookalike(t *testing.T) {
	for name, want := range map[string]string{"requests": "", "reqeusts": "requests", "request": "requests", "python-requests": "requests", "scikit_learn": "", "scikitlearn": "scikit-learn", "something-else": ""} {
		if got := lookalike(Python, name); got != want {
			t.Error(name, got)
		}
	}
	if got := lookalike(Npm, "loadsh"); got != "lodash" {
		t.Error(got)
	}
}

func TestLocksAreLeftToTheirTools(t *testing.T) {
	h := testhome.New(t)
	web := filepath.Join(h, "Desktop", "Dev", "web")
	e, err := Read(&model.Item{ID: "x", Path: filepath.Join(web, "node_modules"), Category: model.CatNode})
	if err != nil || !strings.Contains(e.Blocked, "pnpm") || e.Command != "pnpm add " {
		t.Error(e, err)
	}
	chat := filepath.Join(h, "Desktop", "Dev", "chat app")
	testhome.Write(t, "", chat, "uv.lock")
	e, err = Read(&model.Item{ID: "x", Path: filepath.Join(chat, ".venv"), Project: chat, Category: model.CatEnvs})
	if err != nil || !strings.Contains(e.Blocked, "uv") {
		t.Error(e, err)
	}
	if _, err := Make(context.Background(), e, []Want{{"torch", "2.0"}}); err == nil {
		t.Error("a blocked environment must not change")
	}
}

func TestCleanEnviron(t *testing.T) {
	t.Setenv("PIP_INDEX_URL", "http://evil.example")
	t.Setenv("npm_config_registry", "http://evil.example")
	t.Setenv("NODE_OPTIONS", "--require=/tmp/x")
	if s := fmt.Sprint(cleanEnviron()); strings.Contains(s, "evil") || strings.Contains(s, "--require") {
		t.Error(s)
	}
}
