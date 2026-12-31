package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Program is where this program is. It returns an error when that place is
// temporary, so nothing should be told to start it from there later.
func Program() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if strings.Contains(exe, "/AppTranslocation/") {
		return exe, errors.New("move PC Akinator to your Applications folder first, then open it from there")
	}
	if tmp, err := filepath.EvalSymlinks(os.TempDir()); err == nil && Within(tmp, exe) {
		return exe, errors.New("PC Akinator is running from a temporary folder; put it in a folder of your own first, then open it from there")
	}
	return exe, nil
}

// Launch starts this program again, on its own.
func Launch(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(exe, args...)
	c.Dir = HomeDir()
	detached(c)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
