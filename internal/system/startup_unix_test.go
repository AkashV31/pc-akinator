//go:build !windows

package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStartAtSignIn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	file, want := ".config/autostart/pc-akinator-watch.desktop", `Exec="/my \\"apps\\"/100%% \\$a & b" --watch`
	if runtime.GOOS == "darwin" {
		file, want = "Library/LaunchAgents/"+"io.github.akashv31.pc-akinator.watch.plist", `<string>/my &#34;apps&#34;/100% $a &amp; b</string>`
	}
	file = filepath.Join(home, file)
	if err := StartAtSignIn(`/my "apps"/100% $a & b`, true); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if !strings.Contains(string(raw), want) {
		t.Errorf("%s\nlacks %s", raw, want)
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("/usr/bin/plutil", "-lint", file).CombinedOutput(); err != nil {
			t.Errorf("%s", out)
		}
	} else if tool, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command(tool, file).CombinedOutput(); err != nil {
			t.Errorf("%s", out)
		}
	}
	for range 2 { // turning it off twice is fine
		if err := StartAtSignIn("", false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("still there")
	}
}
