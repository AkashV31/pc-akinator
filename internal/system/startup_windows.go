package system

import (
	"errors"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var runKey = `Software\Microsoft\Windows\CurrentVersion\Run` // tests use another one

const runName = "PC Akinator watch"

// StartAtSignIn adds the watch to the programs that Windows starts, or removes it.
func StartAtSignIn(exe string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(runName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return k.SetStringValue(runName, `"`+exe+`" --watch`)
}

func detached(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP | windows.NORMAL_PRIORITY_CLASS}
}

// LowPriority lets every other program go first.
func LowPriority() {
	windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
}

// AllowedToWatch is AllowedToRun without the questions: nobody may be looking.
func AllowedToWatch() bool {
	var kind, n uint32
	err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenElevationType, (*byte)(unsafe.Pointer(&kind)), 4, &n)
	return err != nil || kind != 2 // "Run as administrator" was used
}
