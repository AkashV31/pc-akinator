package main

import (
	"os"
	"path/filepath"
	"time"
)

var lockFile *os.File // kept open, so the lock lasts as long as the app runs

func signalFile() string { return filepath.Join(dataDir(), "show-window") }

// onlyOne makes sure one copy of the app runs for each user, because two would
// overwrite each other's saved history and settings. A second start brings the
// window of the first one forward and returns false.
func onlyOne() bool {
	os.MkdirAll(dataDir(), 0o700)
	f, err := os.OpenFile(filepath.Join(dataDir(), "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true // nothing can be saved here either, so there is nothing to protect
	}
	first := func() bool {
		if taken := lockTaken(f); taken {
			return false
		}
		lockFile = f
		os.Remove(signalFile())
		return true
	}
	if first() {
		return true
	}
	// The other copy may still be opening its window, or be about to quit.
	asked := false
	for i := 0; i < 50; i++ {
		if raiseWindow() {
			os.Remove(signalFile())
			return false
		}
		if !asked {
			asked = os.WriteFile(signalFile(), nil, 0o600) == nil
		} else if _, err := os.Stat(signalFile()); os.IsNotExist(err) {
			return false // the other copy has seen it and opens a window
		}
		time.Sleep(200 * time.Millisecond)
		if first() {
			return true
		}
	}
	os.Remove(signalFile())
	tellBusy()
	return false
}
