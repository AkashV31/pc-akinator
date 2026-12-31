package system

import (
	"bytes"
	"encoding/binary"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

var (
	buffers = sync.Pool{New: func() any { return new([128 << 10]byte) }}

	listBulk = sync.OnceValue(func() uintptr {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
		if err != nil {
			return 0
		}
		fn, _ := purego.Dlsym(lib, "getattrlistbulk")
		return fn
	})
)

// The names of these are in sys/attr.h. Each value comes in this order.
const (
	cmnName, cmnDev, cmnType, cmnFlags, cmnID uint32 = 0x1, 0x2, 0x8, 0x40000, 0x2000000
	cmnError, cmnReturned                     uint32 = 0x20000000, 0x80000000
	fileLinks, fileAlloc, fileLength          uint32 = 0x1, 0x4, 0x200

	isFile, isFolder = 1, 2
)

type attrList struct {
	count, _                      uint16
	common, volume, dir, file, fk uint32
}

// Folder calls entry for each folder and file directly in a folder. macOS can
// tell about hundreds of files at once, which spares a call for each of them.
func Folder(path string, entry func(name string, dir bool, f File)) error {
	fn := listBulk()
	if fn == 0 {
		return readFolder(path, entry)
	}
	var fd int
	for {
		var err error
		if fd, err = unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0); err == nil {
			break
		} else if err != unix.EINTR {
			return err
		}
	}
	defer unix.Close(fd)
	buf := buffers.Get().(*[128 << 10]byte)
	defer buffers.Put(buf)
	want := &attrList{count: 5, common: cmnReturned | cmnError | cmnName | cmnDev | cmnType | cmnFlags | cmnID, file: fileLinks | fileAlloc | fileLength}
	for first := true; ; first = false {
		r, _, errno := purego.SyscallN(fn, uintptr(fd), uintptr(unsafe.Pointer(want)), uintptr(unsafe.Pointer(buf)), uintptr(len(buf)), 0)
		n := int32(r)
		switch {
		case n == 0:
			return nil
		case n < 0 && syscall.Errno(errno) == unix.EINTR:
			first = false
			continue
		case n < 0 && first: // a drive that can't do this
			return readFolder(path, entry)
		case n < 0:
			return syscall.Errno(errno)
		}
		rest := buf[:]
		for range n {
			size := int(binary.NativeEndian.Uint32(rest))
			if size < 24 || size > len(rest) {
				return unix.EIO
			}
			if name, dir, f, ok := bulkEntry(rest[4:size]); ok {
				entry(name, dir, f)
			}
			rest = rest[size:]
		}
	}
}

func bulkEntry(b []byte) (name string, dir bool, f File, ok bool) {
	common, file := binary.NativeEndian.Uint32(b), binary.NativeEndian.Uint32(b[12:])
	b = b[20:]
	short := false
	take := func(size int) []byte {
		if size > len(b) {
			short = true
			return make([]byte, 8)
		}
		out := b[:size]
		b = b[size:]
		return out
	}
	u32 := func(has uint32) uint32 {
		if has == 0 {
			return 0
		}
		return binary.NativeEndian.Uint32(take(4))
	}
	u64 := func(has uint32) uint64 {
		if has == 0 {
			return 0
		}
		return binary.NativeEndian.Uint64(take(8))
	}
	failed := u32(common & cmnError)
	if common&cmnName != 0 {
		at := b
		off, size := int(int32(u32(1))), int(u32(1))
		if short || off < 0 || size < 1 || off+size > len(at) {
			return
		}
		raw, _, _ := bytes.Cut(at[off:off+size], []byte{0})
		name = string(raw)
	}
	dev, kind, flags, id := u32(common&cmnDev), u32(common&cmnType), u32(common&cmnFlags), u64(common&cmnID)
	links, alloc, length := u32(file&fileLinks), u64(file&fileAlloc), u64(file&fileLength)
	if short || failed != 0 || name == "" || kind != isFile && kind != isFolder || kind == isFile && flags&dataless != 0 {
		return
	}
	if kind == isFolder {
		return name, true, f, true
	}
	return name, false, File{onDisk(int64(length), int64(alloc+511)/512), links > 1, Inode{uint64(dev), id}}, true
}
