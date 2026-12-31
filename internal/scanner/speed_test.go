package scanner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

func TestFinder(t *testing.T) {
	llama := &model.Item{Path: "a", Needle: []string{"org/llama"}}
	phi := &model.Item{Path: "b", Needle: []string{"phi3"}, Weak: true, Source: "Ollama"}
	f := newFinder([]*model.Item{llama, phi})
	for text, want := range map[string][2]bool{
		`load("org/llama")`:              {true, false},
		`org/llama`:                      {true, false},
		`see org/llama.`:                 {true, false},
		`load("org/llama-2")`:            {},
		`load("org/llama.5")`:            {},
		`load("my-org/llama")`:           {},
		`run("phi3")`:                    {},
		`ollama.chat("phi3") org/llama `: {true, true},
		``:                               {},
	} {
		if got := f.in([]byte(text)); got[llama] != want[0] || got[phi] != want[1] {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestNpmVersions(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(text), 0o644)
	}
	put("a/package.json", `{"version":"1.0.0"}`)
	put("b/package.json", `{"version":"2.0.0"}`)
	put(".package-lock.json", `{"packages":{"node_modules/a":{"version":"1.0.0"},"node_modules/b":{"version":"1.9.0"}}}`)
	hour := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(dir, ".package-lock.json"), hour, hour)
	os.Chtimes(filepath.Join(dir, "b"), hour.Add(time.Hour), hour.Add(time.Hour)) // changed after npm wrote its list
	it := &model.Item{Path: dir, Inside: dir, Category: model.CatNode}
	New(func(Progress) {}).weigh(it)()
	if len(it.Packages) != 2 || it.Packages[0].Version != "1.0.0" || it.Packages[1].Version != "2.0.0" {
		t.Errorf("%+v", it.Packages)
	}
}

func TestTreeAgreesWithMeasure(t *testing.T) {
	dir := t.TempDir()
	for i, name := range []string{"a/b/c/d/e/f.bin", "a/b/x.bin", "a/y.bin", "left/z.bin", "top.bin"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, make([]byte, (i+2)<<20), 0o644)
	}
	never := func() bool { return false }
	skip := map[string]bool{system.Key(filepath.Join(dir, "left")): true}
	size, files := NewSizer(never).Measure(dir, skip)
	z := NewSizer(never)
	b := z.tree(dir, toSkip(skip), 3)
	z.settleTree(b)
	if size != b.size || files != b.files || files != 4 || len(b.kids) != 2 {
		t.Errorf("%d bytes in %d files, and as a tree %d in %d, %d parts", size, files, b.size, b.files, len(b.kids))
	}
}
