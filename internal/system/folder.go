package system

import (
	"io/fs"
	"os"
)

// Inode names a file on disk, whatever its path is.
type Inode struct{ Dev, Ino uint64 }

// File is what measuring needs to know about one file.
type File struct {
	Size   int64 // what it takes on disk
	Linked bool  // it has other names too, and Node tells which file it is
	Node   Inode
}

const notFiles = fs.ModeSymlink | fs.ModeDevice | fs.ModeNamedPipe | fs.ModeSocket

// FileOf returns false for links, devices and files that are only in the cloud.
func FileOf(fi fs.FileInfo) (File, bool) {
	if fi.IsDir() || fi.Mode()&notFiles != 0 || CloudOnly(fi) {
		return File{}, false
	}
	node, linked := hardlink(fi)
	return File{DiskSize(fi), linked, node}, true
}

// readFolder works everywhere. Linux and macOS have faster ways.
func readFolder(path string, entry func(name string, dir bool, f File)) error {
	ents, err := os.ReadDir(path)
	for _, e := range ents {
		if e.IsDir() {
			entry(e.Name(), true, File{})
		} else if fi, err := e.Info(); err == nil {
			if f, ok := FileOf(fi); ok {
				entry(e.Name(), false, f)
			}
		}
	}
	return err
}
