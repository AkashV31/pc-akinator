package system

import (
	"os"
	"path/filepath"
	"time"
)

var lockFile *os.File // kept open, so the lock lasts as long as the app runs

func SignalFile() string { return filepath.Join(DataDir(), "show-window") }

// OnlyOne makes sure one copy of the app runs for each user, because two would
// overwrite each other's saved history and settings. A second start brings the
// window of the first one forward and returns false.
func OnlyOne() bool {
	os.MkdirAll(DataDir(), 0o700)
	f, err := os.OpenFile(filepath.Join(DataDir(), "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true // nothing can be saved here either, so there is nothing to protect
	}
	first := func() bool {
		if taken := lockTaken(f); taken {
			return false
		}
		lockFile = f
		os.Remove(SignalFile())
		return true
	}
	if first() {
		return true
	}
	// The other copy may still be opening its window, or be about to quit.
	asked := false
	for i := 0; i < 50; i++ {
		if raiseWindow() {
			os.Remove(SignalFile())
			return false
		}
		if !asked {
			asked = os.WriteFile(SignalFile(), nil, 0o600) == nil
		} else if _, err := os.Stat(SignalFile()); os.IsNotExist(err) {
			return false // the other copy has seen it and opens a window
		}
		time.Sleep(200 * time.Millisecond)
		if first() {
			return true
		}
	}
	os.Remove(SignalFile())
	tellBusy()
	return false
}
