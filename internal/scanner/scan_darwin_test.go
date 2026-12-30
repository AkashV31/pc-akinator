package scanner

import (
	"path/filepath"
	"testing"

	"github.com/AkashV31/pc-akinator/internal/system"
	"github.com/AkashV31/pc-akinator/internal/testhome"
)

func TestMacPlaces(t *testing.T) {
	h := testhome.New(t)
	lib := filepath.Join(h, "Library")
	testhome.Put(t, 3*testhome.MB, lib, "Caches", "pip", "x")
	testhome.Put(t, 3*testhome.MB, lib, "Caches", "ms-playwright", "chromium", "x")
	testhome.Put(t, 3*testhome.MB, lib, "Application Support", "Claude", "vm_bundles", "x")
	testhome.Put(t, 3*testhome.MB, lib, "Developer", "Xcode", "DerivedData", "App-abc", "x")
	testhome.Put(t, 3*testhome.MB, h, "Applications", "Cursor.app", "Contents", "MacOS", "Cursor")
	testhome.Put(t, 60*testhome.MB, h, "Pictures", "Photos Library.photoslibrary", "model.safetensors")
	s := scanHome(h)
	want := map[string]string{"pip cache": "Python", "Playwright browsers": "Playwright browsers", "Cowork virtual machine": "Claude desktop", "App-abc": "Xcode and Swift", "The program itself": ""}
	for name, app := range want {
		if it := byName(s, name); it == nil || app != "" && it.App != app {
			t.Errorf("%s: %+v", name, it)
		}
	}
	seen := map[string]bool{}
	for _, it := range s.Items {
		if seen[system.Key(it.Path)] {
			t.Error("listed twice", it.Path)
		}
		seen[system.Key(it.Path)] = true
		if filepath.Ext(filepath.Dir(it.Path)) == ".photoslibrary" {
			t.Error("looked inside the photo library")
		}
	}
}
