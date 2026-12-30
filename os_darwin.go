package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const dataless = 0x40000000 // SF_DATALESS: the content is only in iCloud

func cloudOnly(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Flags&dataless != 0
}

func created(fi fs.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Birthtimespec.Sec > 0 {
		return time.Unix(st.Birthtimespec.Unix())
	}
	return fi.ModTime()
}

func dataDir() string {
	return filepath.Join(homeDir(), "Library", "Application Support", "PC-Akinator")
}

// reveal opens a folder in Finder, or shows a file selected in its folder. A
// folder such as x.app would start as a program, so those are only shown.
func reveal(path string) error {
	args := []string{path}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() || filepath.Ext(path) != "" {
		args = []string{"-R", path}
	}
	c := exec.Command("/usr/bin/open", args...)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

// trash asks macOS to move a path to the Trash, so it works on every drive and
// needs no permission to control Finder.
func trash(path string) error {
	const script = `ObjC.import("Foundation");
function run(argv) {
  const err = Ref();
  const ok = $.NSFileManager.defaultManager.trashItemAtURLResultingItemURLError($.NSURL.fileURLWithPath(argv[0]), null, err);
  return ok ? "moved" : "failed: " + ObjC.unwrap(err[0].localizedDescription);
}`
	out, err := exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", script, path).CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil || msg != "moved" {
		return errors.New("macOS could not move this to the Trash: " + strings.TrimPrefix(msg, "failed: "))
	}
	if _, err := os.Lstat(path); err == nil {
		return errors.New("some files are still in place, probably because a program is using them")
	}
	return nil
}
