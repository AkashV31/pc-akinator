//go:build !windows && !darwin

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func cloudOnly(fs.FileInfo) bool       { return false }
func created(fi fs.FileInfo) time.Time { return fi.ModTime() }

func raiseWindow() bool { return false } // the running copy opens a window itself

// reveal opens a folder in the file manager, or the folder that holds a file.
func reveal(path string) error {
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		path = filepath.Dir(path)
	}
	c := exec.Command("xdg-open", path)
	if err := c.Start(); err != nil {
		return errors.New("no file manager was found (xdg-open is missing)")
	}
	go c.Wait()
	return nil
}

func xdg(env string, fallback ...string) string {
	if v := os.Getenv(env); filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(append([]string{homeDir()}, fallback...)...)
}

func dataDir() string { return filepath.Join(xdg("XDG_DATA_HOME", ".local", "share"), "pc-akinator") }

// trash follows the freedesktop.org trash spec for the home trash.
func trash(path string) error {
	base := filepath.Join(xdg("XDG_DATA_HOME", ".local", "share"), "Trash")
	files, info := filepath.Join(base, "files"), filepath.Join(base, "info")
	for _, d := range []string{files, info} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	for n := 0; n < 1000; n++ {
		name := filepath.Base(path)
		if n > 0 {
			name = fmt.Sprintf("%s.%d", name, n+1)
		}
		infoFile := filepath.Join(info, name+".trashinfo")
		f, err := os.OpenFile(infoFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		} else if err != nil {
			return err
		}
		fmt.Fprintf(f, "[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: path}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
		f.Close()
		dest := filepath.Join(files, name)
		if _, err := os.Lstat(dest); err == nil {
			os.Remove(infoFile)
			continue
		}
		if err := os.Rename(path, dest); err != nil {
			os.Remove(infoFile)
			if errors.Is(err, syscall.EXDEV) {
				return errors.New("this is on a different drive from your Trash; use permanent delete")
			}
			return err
		}
		return nil
	}
	return errors.New("could not find a free name in the Trash")
}
