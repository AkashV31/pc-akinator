package cleanup

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/system"
	"github.com/AkashV31/pc-akinator/internal/testhome"
)

func TestRemoveSafety(t *testing.T) {
	h := testhome.New(t)
	s := scanHome(h)
	outside := testhome.Put(t, 10, t.TempDir(), "keep.txt")
	refuse := func(name string, it *model.Item) {
		if _, err := Remove(it, s, "delete"); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	refuse("home", &model.Item{ID: "x", Path: h, Safety: model.SafeEasy})
	refuse("above home", &model.Item{ID: "x", Path: filepath.Dir(h), Safety: model.SafeEasy})
	refuse("root", &model.Item{ID: "x", Path: filepath.VolumeName(h) + string(filepath.Separator), Safety: model.SafeEasy})
	refuse("project", &model.Item{ID: "x", Path: filepath.Join(h, "Desktop", "Dev", "chat app"), Safety: model.SafeEasy})
	refuse("holds projects", &model.Item{ID: "x", Path: filepath.Join(h, "Desktop"), Safety: model.SafeEasy})
	refuse("info", byName(s, "newtool"))
	if runtime.GOOS != "windows" {
		link := filepath.Join(h, "link")
		os.Symlink(filepath.Dir(outside), link)
		refuse("link", &model.Item{ID: "x", Path: link, Safety: model.SafeEasy})
		os.Symlink(filepath.Dir(outside), filepath.Join(h, "Desktop", "Dev", "web", "node_modules", "linked"))
	}

	v := byName(s, ".venv")
	os.Rename(filepath.Join(v.Path, "pyvenv.cfg"), filepath.Join(v.Path, "gone"))
	refuse("venv without its marker", v)
	os.Rename(filepath.Join(v.Path, "gone"), filepath.Join(v.Path, "pyvenv.cfg"))
	rec, err := Remove(v, s, "delete")
	if err != nil || !slices.Equal(rec.Packages, []string{"torch==2.9.0"}) {
		t.Fatal(err, rec)
	}
	if _, err := Remove(byName(s, "node_modules"), s, "delete"); err != nil {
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
	h := testhome.New(t)
	s := scanHome(h)
	it := byName(s, ".next")
	if _, err := Remove(it, s, "trash"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(it.Path); err == nil {
		t.Error("still in place")
	}
	if runtime.GOOS == "linux" {
		if !system.IsFile(filepath.Join(h, ".local", "share", "Trash", "files", ".next", "y.js")) || !system.IsFile(filepath.Join(h, ".local", "share", "Trash", "info", ".next.trashinfo")) {
			t.Error("not in the trash")
		}
	}
}

func TestReadOnlyFolders(t *testing.T) {
	d := filepath.Join(t.TempDir(), "mod")
	testhome.Put(t, 5, d, "a", "b")
	os.Chmod(filepath.Join(d, "a", "b"), 0o444)
	os.Chmod(filepath.Join(d, "a"), 0o555)
	if err := deleteForever(d); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveRefusesSystemAndSwappedFolders(t *testing.T) {
	h := testhome.New(t)
	proj, cache := filepath.Join(h, "work", "app"), filepath.Join(h, "cache")
	os.MkdirAll(proj, 0o755)
	os.MkdirAll(filepath.Join(cache, "app"), 0o755)
	scan := &model.Scan{Projects: []*model.Project{{Path: proj, Name: "app"}}}
	it := &model.Item{ID: "x", Path: filepath.Join(cache, "app"), Safety: model.SafeEasy}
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
	for _, d := range system.SystemDirs() {
		if _, err := os.Stat(d); err == nil && checkRemovable(&model.Item{ID: "y", Path: filepath.Join(d, "x"), Safety: model.SafeEasy}, scan) == nil {
			t.Error("system folder allowed", d)
		}
	}
}

// scanHome scans a test home folder.
func scanHome(h string) *model.Scan {
	s := scanner.New(func(scanner.Progress) {})
	s.HomeOnly = true // the computer that runs the tests can hold a lot
	return s.Run([]string{h})
}

func byName(s *model.Scan, name string) *model.Item {
	for _, i := range s.Items {
		if i.Name == name {
			return i
		}
	}
	return nil
}
