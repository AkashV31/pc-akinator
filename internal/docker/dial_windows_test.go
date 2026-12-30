package docker

import (
	"net"
	"testing"

	"github.com/Microsoft/go-winio"
)

func fakeDocker(t *testing.T) net.Listener {
	t.Setenv("DOCKER_HOST", "npipe:////./pipe/pc-akinator-test")
	ln, err := winio.ListenPipe(`\\.\pipe\pc-akinator-test`, nil)
	if err != nil {
		t.Fatal(err)
	}
	return ln
}
