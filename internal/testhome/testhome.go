// Package testhome builds a home folder with one of everything, for tests.
package testhome

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func Put(t *testing.T, size int, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(strings.Repeat("x", size)), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func Write(t *testing.T, body string, parts ...string) string {
	p := Put(t, 0, parts...)
	os.WriteFile(p, []byte(body), 0o644)
	return p
}

const MB = 1 << 20

// New builds a home folder with one of everything.
func New(t *testing.T) string {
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
	Write(t, "torch\n", chat, "requirements.txt")
	Write(t, `m = load("org/llama-2")`, chat, "main.py")
	Write(t, "home = x", chat, ".venv", "pyvenv.cfg")
	Put(t, 3*MB, chat, ".venv", "Lib", "site-packages", "torch", "a.bin")
	Put(t, 10, chat, ".venv", "Lib", "site-packages", "torch-2.9.0.dist-info", "METADATA")
	Put(t, 25*MB, chat, "out", "mine.safetensors")
	web := filepath.Join(h, "Desktop", "Dev", "web")
	Write(t, "{}", web, "package.json")
	Put(t, 0, web, "pnpm-lock.yaml")
	Put(t, 2*MB, web, "node_modules", "next", "x.js")
	Put(t, 2*MB, web, ".next", "y.js")
	hub := filepath.Join(h, ".cache", "huggingface", "hub")
	Put(t, 4*MB, hub, "models--org--llama", "blobs", "a")
	Put(t, 5*MB, hub, "models--org--llama-2", "blobs", "b")
	Put(t, 2*MB, h, ".claude", "projects", regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(chat, "-"), "s.jsonl")
	Put(t, 2*MB, h, ".claude", "settings.json")
	layer := `{"config":{"digest":"sha256:c","size":10},"layers":[{"digest":"sha256:L","size":3000000}]}`
	Write(t, layer, h, ".ollama", "models", "manifests", "registry.ollama.ai", "library", "phi3", "latest")
	Put(t, 3000000, h, ".ollama", "models", "blobs", "sha256-L")
	Put(t, 30*MB, h, ".newtool", "blob")
	return h
}
