package system

import (
	"os"
	"path/filepath"
	"time"
)

var lockFile *os.File // kept open, so the lock lasts as long as the app runs

func SignalFile() string { return filepath.Join(DataDir(), "show-window") }

func lockName(name string) (*os.File, error) {
	os.MkdirAll(DataDir(), 0o700)
	return os.OpenFile(filepath.Join(DataDir(), name), os.O_CREATE|os.O_RDWR, 0o600)
}

// Lock takes a named lock for as long as the file stays open. It returns nil
// when another copy of the program has it.
func Lock(name string) *os.File {
	f, err := lockName(name)
	if err != nil {
		return nil
	}
	if lockTaken(f) {
		f.Close()
		return nil
	}
	return f
}

// WriteFile writes to a temporary file first, so a crash cannot leave half a file.
func WriteFile(name string, raw []byte) error {
	if err := os.MkdirAll(DataDir(), 0o700); err != nil {
		return err
	}
	path := filepath.Join(DataDir(), name)
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	err := os.Rename(path+".tmp", path)
	for i := 0; err != nil && i < 20; i++ { // on Windows, not while another program reads it
		time.Sleep(50 * time.Millisecond)
		err = os.Rename(path+".tmp", path)
	}
	return err
}

// OnlyOne makes sure one copy of the app runs for each user, because two would
// overwrite each other's saved history and settings. A second start brings the
// window of the first one forward and returns false.
func OnlyOne() bool {
	f, err := lockName("lock")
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
