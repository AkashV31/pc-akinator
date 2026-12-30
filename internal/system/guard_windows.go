package system

import (
	"net"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Harden runs before anything else.
func Harden() {
	// Load DLLs only from System32, never from the folder the program is in,
	// which is often Downloads.
	windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	windows.SetDllDirectory("")
	// These can point the window at another browser program, or open it to
	// remote control. Any program can set them for the user.
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(strings.ToUpper(name), "WEBVIEW2_") {
			os.Unsetenv(name)
		}
	}
}

const adminText = "PC Akinator doesn't need administrator rights, and your PC is safer if it doesn't have them.\n\n" +

	"Close this message and open the app with a normal double-click.\n\n" +
	"If you see this every time, right-click PC-Akinator.exe, choose Properties, then Compatibility, and clear \"Run this program as an administrator\"."

// AllowedToRun refuses to start with rights the user's other programs don't
// have. The files this app reads can be changed by any of those programs, so
// running it as administrator would give them a way to those rights.
func AllowedToRun() bool {
	const full = 2 // TokenElevationTypeFull: "Run as administrator" was used
	token := windows.GetCurrentProcessToken()
	var kind, n uint32
	err := windows.GetTokenInformation(token, windows.TokenElevationType, (*byte)(unsafe.Pointer(&kind)), 4, &n)
	if err == nil && kind == full {
		say(adminText, windows.MB_OK|windows.MB_ICONINFORMATION)
		return false
	}
	if token.IsElevated() { // UAC is off, so there are no lower rights to fall back to
		return say("Windows is set to run every program as administrator, because User Account Control (UAC) is off. That makes any program on this PC more dangerous, including this one. Turning UAC on is safer.\n\nOpen PC Akinator anyway?",
			windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) == 6 // IDYES
	}
	return true
}

func say(text string, kind uint32) int32 {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("PC Akinator")
	r, _ := windows.MessageBox(0, t, c, kind|windows.MB_SETFOREGROUND)
	return r
}

// SystemDirs are never touched, whatever the saved scan says.
func SystemDirs() []string {
	var out []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Windows, windows.FOLDERID_ProgramFilesX64, windows.FOLDERID_ProgramFilesX86} {
		if p, err := windows.KnownFolderPath(id, 0); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func SameUser(net.Conn) bool { return true } // the address and token are only visible to the user here
