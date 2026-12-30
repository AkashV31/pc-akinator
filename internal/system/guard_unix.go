//go:build !windows

package system

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"
)

// AllowedToRun refuses sudo and su. The files this app reads can be changed by
// any of the user's programs, so running it as root would give them a way to root.
func AllowedToRun() bool {
	if os.Geteuid() != 0 {
		return true
	}
	login, _ := os.ReadFile("/proc/self/loginuid")
	id := strings.TrimSpace(string(login))
	if runtime.GOOS == "darwin" || os.Getenv("SUDO_UID")+os.Getenv("PKEXEC_UID")+os.Getenv("DOAS_USER") != "" || id != "" && id != "0" && id != "4294967295" {
		fmt.Fprintln(os.Stderr, "PC Akinator doesn't need root rights, and your computer is safer without them. Start it again without sudo.")
		return false
	}
	return true
}

// SameUser refuses other people on this computer. They could read the window's
// address, with its token, from the browser's command line in the process list.
func SameUser(c net.Conn) bool {
	a, ok := c.RemoteAddr().(*net.TCPAddr)
	if !ok {
		return false
	}
	uid, found := socketOwner(a.Port)
	return !found || uid == fmt.Sprint(os.Geteuid())
}
