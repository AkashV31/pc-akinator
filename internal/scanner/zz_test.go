package scanner

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
)

func TestZZ(t *testing.T) {
	h := os.Getenv("BIG")
	if h == "" {
		t.Skip()
	}
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	last, at := "", time.Now()
	s := New(func(p Progress) {
		ph := p.Phase
		if len(ph) > 9 && ph[:9] == "Measuring" {
			ph = "Measuring"
		}
		if ph != last {
			fmt.Printf("SPEED %6.2fs %s\n", time.Since(at).Seconds(), ph)
			last = ph
		}
	})
	s.HomeOnly = true
	r := s.Run([]string{h})
	for _, it := range r.Items {
		slices.SortFunc(it.Packages, func(a, b model.Package) int { return strings.Compare(a.Name, b.Name) })
	}
	raw, _ := json.Marshal([]any{r.Items, r.Dups})
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Printf("SPEED result %x, %d MB\n", sha1.Sum(raw), m.Sys>>20)
	fmt.Printf("SPEED %6.2fs done, %d items %d dups on %s, %d cores\n", time.Since(at).Seconds(), len(r.Items), len(r.Dups), runtime.GOOS, runtime.NumCPU())
}

func TestZZMake(t *testing.T) {
	if h := os.Getenv("BIG"); h != "" {
		big(h)
	}
}

func big(h string) {
	w := func(b []byte, p ...string) {
		f := filepath.Join(append([]string{h}, p...)...)
		if os.WriteFile(f, b, 0o644) != nil {
			os.MkdirAll(filepath.Dir(f), 0o755)
			os.WriteFile(f, b, 0o644)
		}
	}
	src := make([]byte, 0, 9000)
	for len(src) < 8000 {
		src = append(src, "import os\n# some code that does things\nconst a = 1\n"...)
	}
	small, mb := make([]byte, 6000), make([]byte, 5<<20+1)
	for i := range 12 {
		p := filepath.Join("Desktop", "Dev", fmt.Sprint("web", i))
		w([]byte("{}"), p, "package.json")
		w(nil, p, ".git", "HEAD")
		for k := range 400 {
			w(src, p, "src", fmt.Sprint("part", k/20), fmt.Sprint("f", k, ".ts"))
		}
		lock := map[string]any{}
		for j := range 400 {
			n := fmt.Sprint("pkg", j)
			w([]byte(fmt.Sprintf(`{"name":"%s","version":"1.0.%d"}`, n, j)), p, "node_modules", n, "package.json")
			lock["node_modules/"+n] = map[string]string{"version": fmt.Sprint("1.0.", j)}
			for k := range 8 {
				w(small, p, "node_modules", n, "dist", fmt.Sprint("f", k, ".js"))
			}
			if j < 6 {
				w(mb, p, "node_modules", n, "big.node")
			}
		}
		raw, _ := json.Marshal(map[string]any{"packages": lock})
		w(raw, p, "node_modules", ".package-lock.json")
	}
	for i := range 20 {
		p := filepath.Join("Desktop", "Dev", fmt.Sprint("ai", i))
		w([]byte("torch"), p, "requirements.txt")
		for k := range 150 {
			w(src, p, fmt.Sprint("m", k, ".py"))
		}
		w(mb, ".cache", "huggingface", "hub", fmt.Sprint("models--org--model-", i), "blobs", "a")
		w([]byte("{}"), ".ollama", "models", "manifests", "registry.ollama.ai", "library", fmt.Sprint("llm", i), "latest")
	}
	for i := range 80 {
		for k := range 200 {
			w(small, ".vscode", "extensions", fmt.Sprint("ext", i), "out", fmt.Sprint(k/10), fmt.Sprint(k, ".js"))
		}
	}
	for i := range 300 {
		for k := range 40 {
			w(small, "Pictures", fmt.Sprint(i), fmt.Sprint(k, ".jpg"))
		}
	}
	for i := range 8 { // the same files under other names
		site := filepath.Join(h, "Desktop", "Dev", fmt.Sprint("uv", i), ".venv", "lib", "python3.12", "site-packages")
		w([]byte("x"), "Desktop", "Dev", fmt.Sprint("uv", i), ".venv", "pyvenv.cfg")
		for j := range 20 {
			os.MkdirAll(filepath.Join(site, fmt.Sprint("lib", j)), 0o755)
			for k := range 30 {
				c := filepath.Join(h, ".cache", "uv", fmt.Sprint("a", j), fmt.Sprint(k))
				if i == 0 {
					w(src, ".cache", "uv", fmt.Sprint("a", j), fmt.Sprint(k))
				}
				os.Link(c, filepath.Join(site, fmt.Sprint("lib", j), fmt.Sprint(k)))
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
}
