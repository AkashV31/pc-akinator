package system

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestStartAtSignIn(t *testing.T) {
	real := runKey
	runKey = `Software\PC-Akinator-test`
	defer func() { registry.DeleteKey(registry.CURRENT_USER, runKey); runKey = real }()
	if err := StartAtSignIn(`C:\My Apps\PC-Akinator.exe`, true); err != nil {
		t.Fatal(err)
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if v, _, _ := k.GetStringValue(runName); v != `"C:\My Apps\PC-Akinator.exe" --watch` {
		t.Error(v)
	}
	for range 2 { // turning it off twice is fine
		if err := StartAtSignIn("", false); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := k.GetStringValue(runName); err != registry.ErrNotExist {
		t.Error("still there:", err)
	}
}
