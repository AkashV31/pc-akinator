package system

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type seenFile struct {
	Dir bool
	File
}

func list(t *testing.T, dir string, read func(string, func(string, bool, File)) error) map[string]seenFile {
	t.Helper()
	out := map[string]seenFile{}
	if err := read(dir, func(name string, isDir bool, f File) {
		if _, twice := out[name]; twice {
			t.Errorf("%q was listed twice", name)
		}
		if !f.Linked {
			f.Node = Inode{}
		}
		out[name] = seenFile{isDir, f}
	}); err != nil {
		t.Errorf("%s: %v", dir, err)
	}
	return out
}

func agree(t *testing.T, dir string) int {
	t.Helper()
	fast, slow := list(t, dir, Folder), list(t, dir, readFolder)
	for name, want := range slow {
		if got, ok := fast[name]; !ok || got != want {
			t.Errorf("%s: %+v, but should be %+v", filepath.Join(dir, name), got, want)
		}
	}
	if len(fast) != len(slow) {
		t.Errorf("%s: %d entries, but should be %d", dir, len(fast), len(slow))
	}
	return len(fast)
}

// The fast way to read a folder has to agree with the plain one.
func TestFolder(t *testing.T) {
	dir := t.TempDir()
	for i := range 1500 { // more than fits in one answer
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d é %s", i, strings.Repeat("n", i%180))), make([]byte, i*7), 0o644)
	}
	os.Mkdir(filepath.Join(dir, "folder"), 0o755)
	os.WriteFile(filepath.Join(dir, "one"), make([]byte, 9000), 0o644)
	os.Link(filepath.Join(dir, "one"), filepath.Join(dir, "two"))
	os.Symlink("one", filepath.Join(dir, "link"))
	os.Symlink("folder", filepath.Join(dir, "link to folder"))
	if f, err := os.Create(filepath.Join(dir, "sparse")); err == nil {
		f.WriteAt([]byte("x"), 50<<20)
		f.Close()
	}
	if n := agree(t, dir); n != 1504 {
		t.Errorf("%d entries", n)
	}
	got := list(t, dir, Folder)
	if runtime.GOOS != "windows" && (!got["one"].Linked || got["one"] != got["two"]) {
		t.Errorf("one file with two names: %+v %+v", got["one"], got["two"])
	}
	if Folder(filepath.Join(dir, "missing"), func(string, bool, File) {}) == nil {
		t.Error("a missing folder gave no error")
	}
	agree(t, runtime.GOROOT())
	agree(t, filepath.Join(runtime.GOROOT(), "src", "runtime"))
	if runtime.GOOS == "darwin" { // compressed files, links and programs
		for _, d := range []string{"/", "/usr/bin", "/System/Library/CoreServices", "/Applications"} {
			agree(t, d)
		}
	}
}
