package main

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// These run on a real Mac only, because they check what macOS itself answers.

func TestSocketOwnerIsKnown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	uid, found := socketOwner(c.LocalAddr().(*net.TCPAddr).Port)
	if !found || uid != strconv.Itoa(os.Geteuid()) {
		t.Errorf("owner %q, found %v", uid, found)
	}
	if _, found := socketOwner(1); found {
		t.Error("found an owner for a port that is not in use")
	}
	if _, found := ownerIn([]byte{255, 255, 255, 255, 1}, 1); found {
		t.Error("accepted a broken list")
	}
}

func TestCloudFilesAreNotDownloaded(t *testing.T) {
	harden()
	if v, err := cloudPolicy(policyGet, 0); err != nil || v != policyOff {
		t.Errorf("policy %d, %v", v, err)
	}
}

func TestMacPlaces(t *testing.T) {
	h := fakeHome(t)
	lib := filepath.Join(h, "Library")
	put(t, 3*mb, lib, "Caches", "pip", "x")
	put(t, 3*mb, lib, "Caches", "ms-playwright", "chromium", "x")
	put(t, 3*mb, lib, "Application Support", "Claude", "vm_bundles", "x")
	put(t, 3*mb, lib, "Developer", "Xcode", "DerivedData", "App-abc", "x")
	put(t, 3*mb, h, "Applications", "Cursor.app", "Contents", "MacOS", "Cursor")
	put(t, 60*mb, h, "Pictures", "Photos Library.photoslibrary", "model.safetensors")
	s := scanHome(h)
	want := map[string]string{"pip cache": "Python", "Playwright browsers": "Playwright browsers", "Cowork virtual machine": "Claude desktop", "App-abc": "Xcode and Swift", "The program itself": ""}
	for name, app := range want {
		if it := byName(s, name); it == nil || app != "" && it.App != app {
			t.Errorf("%s: %+v", name, it)
		}
	}
	seen := map[string]bool{}
	for _, it := range s.Items {
		if seen[key(it.Path)] {
			t.Error("listed twice", it.Path)
		}
		seen[key(it.Path)] = true
		if filepath.Ext(filepath.Dir(it.Path)) == ".photoslibrary" {
			t.Error("looked inside the photo library")
		}
	}
}
