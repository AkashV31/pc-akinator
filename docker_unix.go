//go:build !windows

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

func dockerDial(ctx context.Context) (net.Conn, error) {
	socks := []string{"/var/run/docker.sock", filepath.Join(homeDir(), ".docker", "desktop", "docker.sock"),
		fmt.Sprintf("/run/user/%d/docker.sock", os.Getuid()), fmt.Sprintf("/run/user/%d/podman/podman.sock", os.Getuid())}
	for _, p := range [][]string{{".docker", "run"}, {".orbstack", "run"}, {".colima", "default"}} { // Docker Desktop, OrbStack and Colima on a Mac
		socks = append(socks, filepath.Join(homeDir(), p[0], p[1], "docker.sock"))
	}
	if h, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		socks = append([]string{h}, socks...)
	}
	var d net.Dialer
	var err error
	for _, s := range socks {
		var c net.Conn
		if c, err = d.DialContext(ctx, "unix", s); err == nil {
			return c, nil
		}
	}
	return nil, err
}
