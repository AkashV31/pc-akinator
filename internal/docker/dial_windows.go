package docker

import (
	"context"
	"net"
	"os"
	"strings"

	"github.com/Microsoft/go-winio"
)

func dockerDial(ctx context.Context) (net.Conn, error) {
	pipes := []string{`\\.\pipe\docker_engine`, `\\.\pipe\dockerDesktopLinuxEngine`, `\\.\pipe\podman-machine-default`}
	if h, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "npipe://"); ok {
		if h = strings.ReplaceAll(h, "/", `\`); strings.HasPrefix(h, `\\.\pipe\`) { // only this PC, never another one
			pipes = append([]string{h}, pipes...)
		}
	}
	var err error
	for _, p := range pipes {
		var c net.Conn
		if c, err = winio.DialPipeContext(ctx, p); err == nil {
			return c, nil
		}
	}
	return nil, err
}
