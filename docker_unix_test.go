//go:build !windows

package main

import (
	"net"
	"path/filepath"
	"testing"
)

func fakeDocker(t *testing.T) net.Listener {
	sock := filepath.Join(t.TempDir(), "d.sock")
	t.Setenv("DOCKER_HOST", "unix://"+sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	return ln
}
