//go:build !windows

package system

import (
	"os/exec"
	"syscall"
)

// detached lets the watch go on when the app, or the terminal it runs in, is closed.
func detached(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// LowPriority does nothing here: the window that the watch opens would be slow
// too, because a program can't raise its priority again.
func LowPriority() {}

func AllowedToWatch() bool { return AllowedToRun() }
