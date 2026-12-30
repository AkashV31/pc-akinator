package system

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// iopolicy is macOS's struct _iopol_param_t.
type iopolicy struct{ scope, kind, policy int32 }

const (
	policyGet, policySet = 1, 2
	downloadCloudFiles   = 3 // IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES
	policyOff            = 1
)

// Harden makes sure that looking at a folder never downloads iCloud files.
func Harden() { cloudPolicy(policySet, policyOff) }

func cloudPolicy(cmd uintptr, value int32) (int32, error) {
	p := iopolicy{kind: downloadCloudFiles, policy: value}
	_, _, e := syscall.Syscall(unix.SYS_IOPOLICYSYS, cmd, uintptr(unsafe.Pointer(&p)), 0)
	if e != 0 {
		return 0, e
	}
	return p.policy, nil
}

func SystemDirs() []string {
	return []string{"/usr", "/bin", "/sbin", "/etc", "/dev", "/cores", "/System", "/Library", "/Applications", "/opt/homebrew", "/private/etc", "/private/var/db"}
}

// socketOwner finds the user behind a local connection in the list netstat
// uses. Each connection is a series of records: length, kind, then the data.
func socketOwner(port int) (uid string, found bool) {
	raw, err := unix.SysctlRaw("net.inet.tcp.pcblist_n")
	if err != nil {
		return "", false
	}
	return ownerIn(raw, port)
}

func ownerIn(raw []byte, port int) (string, bool) {
	const socket, connection = 0x001, 0x010
	le, mine := binary.LittleEndian, false
	if len(raw) < 24 {
		return "", false
	}
	for at := int(le.Uint32(raw)); at >= 0 && at+8 <= len(raw); {
		n, kind := int(le.Uint32(raw[at:])), le.Uint32(raw[at+4:])
		if n <= 24 || at+n > len(raw) {
			break // the closing record
		}
		switch rec := raw[at : at+n]; {
		case kind == connection:
			mine = int(binary.BigEndian.Uint16(rec[18:])) == port
		case kind == socket && mine && n >= 68:
			return fmt.Sprint(le.Uint32(rec[64:])), true
		}
		at += (n + 7) &^ 7
	}
	return "", false
}
