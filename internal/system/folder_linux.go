package system

import (
	"bytes"
	"encoding/binary"
	"sync"

	"golang.org/x/sys/unix"
)

var buffers = sync.Pool{New: func() any { return new([64 << 10]byte) }}

// again repeats a call that a signal interrupted.
func again(call func() error) error {
	for {
		if err := call(); err != unix.EINTR {
			return err
		}
	}
}

// Folder calls entry for each folder and file directly in a folder. Looking
// files up from the open folder spares Linux the walk along the whole path.
func Folder(path string, entry func(name string, dir bool, f File)) error {
	var fd int
	err := again(func() (err error) {
		fd, err = unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		return err
	})
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	buf := buffers.Get().(*[64 << 10]byte)
	defer buffers.Put(buf)
	const length, kind, start = 16, 18, 19 // where struct linux_dirent64 has them
	for {
		var n int
		err := again(func() (err error) { n, err = unix.Getdents(fd, buf[:]); return err })
		if err != nil || n <= 0 {
			return err
		}
		for rest := buf[:n]; len(rest) > start; {
			size := int(binary.NativeEndian.Uint16(rest[length:]))
			if size <= start || size > len(rest) {
				return unix.EIO
			}
			raw, _, _ := bytes.Cut(rest[start:size], []byte{0})
			what := rest[kind]
			rest = rest[size:]
			if string(raw) == "." || string(raw) == ".." {
				continue
			}
			switch what {
			case unix.DT_DIR:
				entry(string(raw), true, File{})
			case unix.DT_REG, unix.DT_UNKNOWN: // some file systems don't say what it is
				var st unix.Stat_t
				name := string(raw)
				if again(func() error { return unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW) }) != nil {
					continue
				}
				switch st.Mode & unix.S_IFMT {
				case unix.S_IFDIR:
					entry(name, true, File{})
				case unix.S_IFREG:
					entry(name, false, File{onDisk(st.Size, int64(st.Blocks)), st.Nlink > 1, Inode{uint64(st.Dev), st.Ino}})
				}
			}
		}
	}
}
