package packages

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/AkashV31/pc-akinator/internal/model"
)

func TestAudit(t *testing.T) {
	registry(t, sample)
	dir := t.TempDir()
	put := func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	module := func(at, name, version string) {
		put(at+"/node_modules/"+name+"/package.json", fmt.Sprintf(`{"name":"%s","version":"%s"}`, name, version))
	}
	for _, n := range []string{"demo-1.0.0", "helper-2.0.0"} {
		put("ai/.venv/lib/python3.12/site-packages/"+n+".dist-info/METADATA", "Name: x\n\n")
	}
	put("ai/.venv/pyvenv.cfg", "version = 3.12.1")
	put("global/site-packages/evil-1.0.0.dist-info/METADATA", "Name: evil\n\n")
	module("web", "strict", "1.0.0")
	module("web", "helper", "2.0.0")
	module("web/node_modules/strict", "helper", "1.0.0") // a copy inside another package
	module("web/node_modules/.pnpm/evil@1.0.0", "evil", "1.0.0")
	items := []*model.Item{
		{ID: "ai", Path: filepath.Join(dir, "ai", ".venv"), Project: filepath.Join(dir, "ai"), Category: model.CatEnvs},
		{ID: "web", Path: filepath.Join(dir, "web", "node_modules"), Project: filepath.Join(dir, "web"), Category: model.CatNode},
		{ID: "all", Path: filepath.Join(dir, "global", "site-packages"), Category: model.CatSystem, Source: "Python"},
		{ID: "disk", Path: dir, Category: model.CatSystem, Source: "Docker"},
		{ID: "gone", Path: filepath.Join(dir, "gone"), Category: model.CatNode},
	}
	a, err := Audit(context.Background(), items)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range a.Findings {
		for _, p := range f.Problems {
			got[f.Item+" "+f.Name+" "+p.ID] = fmt.Sprint(p.Malware, f.Inner, " ", p.Level, " ", p.Fixed)
		}
	}
	want := map[string]string{"ai demo CVE-1": "false false  2.0.0", "ai demo GHSA-only-here": "false false  ", "all evil MAL-2026-1": "true false critical ",
		"web evil MAL-2026-1": "true true critical ", "web helper GHSA-1": "false true high 1.5.0"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if a.Places != 3 || len(a.Unread) != 1 {
		t.Errorf("%d places, unread %v", a.Places, a.Unread)
	}
	e, _ := Read(items[1])
	for _, f := range a.Findings {
		if f.Item == "web" && !e.Still(f) {
			t.Error("this did not change:", f)
		}
	}
	OSV = "http://127.0.0.1:1"
	if _, err := Audit(context.Background(), items); err == nil {
		t.Error("nothing was checked, so it must not look fine")
	}
}
