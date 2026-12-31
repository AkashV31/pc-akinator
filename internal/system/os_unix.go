//go:build !windows

package system

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
)

func hardlink(fi fs.FileInfo) (Inode, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink < 2 {
		return Inode{}, false
	}
	return Inode{uint64(st.Dev), uint64(st.Ino)}, true
}

// LinkCount is how many names a file has. Copies made with hard links share their space.
func LinkCount(path string) uint64 {
	var st syscall.Stat_t
	if syscall.Lstat(path, &st) != nil {
		return 0
	}
	return uint64(st.Nlink)
}

// DiskSize uses allocated blocks when that is smaller, so sparse files are honest.
func DiskSize(fi fs.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return onDisk(fi.Size(), int64(st.Blocks))
	}
	return fi.Size()
}

func onDisk(size, blocks int64) int64 {
	if blocks > 0 && blocks*512 < size {
		return blocks * 512
	}
	return size
}

func Drives() []string { return nil }

func Quiet(c *exec.Cmd) *exec.Cmd { return c }

func DiskSpace(path string) (free, all uint64) {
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
