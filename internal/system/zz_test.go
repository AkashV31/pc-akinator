package system

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestZZAgree(t *testing.T) {
	n, files := 0, 0
	for _, root := range []string{"/Applications", "/usr/local", HomeDir()} {
		left := 25000
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if left--; left < 0 {
				return filepath.SkipAll
			}
			if f, err := readable(p); !f || err != nil {
				return nil
			}
			n++
			files += agree(t, p)
			return nil
		})
	}
	fmt.Println("SPEED agreed on", n, "folders", files, "entries")
}

func readable(p string) (bool, error) {
	err := readFolder(p, func(string, bool, File) {})
	return err == nil, err
}
