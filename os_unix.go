//go:build !windows

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
)

type inode struct{ dev, ino uint64 }

func hardlinkKey(fi fs.FileInfo) (any, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink < 2 {
		return nil, false
	}
	return inode{uint64(st.Dev), uint64(st.Ino)}, true
}

// linkCount is how many names a file has. Copies made with hard links share their space.
func linkCount(path string) uint64 {
	var st syscall.Stat_t
	if syscall.Lstat(path, &st) != nil {
		return 0
	}
	return uint64(st.Nlink)
}

// diskSize uses allocated blocks when that is smaller, so sparse files are honest.
func diskSize(fi fs.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Blocks > 0 && int64(st.Blocks)*512 < fi.Size() {
		return int64(st.Blocks) * 512
	}
	return fi.Size()
}

func drives() []string            { return nil }
func quiet(c *exec.Cmd) *exec.Cmd { return c }

func diskSpace(path string) (free, all uint64) {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) == nil {
		return st.Bavail * uint64(st.Bsize), st.Blocks * uint64(st.Bsize)
	}
	return
}

// lockTaken locks the file, or reports that another copy of the app holds it.
func lockTaken(f *os.File) bool {
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

func tellBusy() {
	fmt.Fprintln(os.Stderr, "PC Akinator is already open, but its window did not answer. Close it, wait a minute and try again.")
}
