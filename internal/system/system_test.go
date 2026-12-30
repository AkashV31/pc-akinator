package system

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AkashV31/pc-akinator/internal/testhome"
)

func TestDriveLetter(t *testing.T) {
	for p, want := range map[string]bool{`C:\Users\me`: true, "d:/x": true, `\\evil\share`: false, "//evil/share": false, `\\?\UNC\evil\x`: false, `\x`: false, "C:x": false, "": false} {
		if driveLetter(p) != want {
			t.Error(p, !want)
		}
	}
}

func TestOnlyOneCopyRuns(t *testing.T) {
	testhome.New(t)
	os.MkdirAll(DataDir(), 0o700)
	if !OnlyOne() {
		t.Fatal("the first copy must start")
	}
	defer lockFile.Close()
	f, err := os.OpenFile(filepath.Join(DataDir(), "lock"), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if !lockTaken(f) {
		t.Error("a second copy could start")
	}
}
