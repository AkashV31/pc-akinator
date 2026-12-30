package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

var dockerClient = &http.Client{Transport: &http.Transport{
	DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dockerDial(ctx) }}}

var (
	dockerVerMu sync.Mutex
	dockerVer   string
)

func dockerCall(method, path string, timeout time.Duration, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	res, err := dockerClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var m struct{ Message string }
		json.Unmarshal(body, &m)
		if m.Message == "" {
			m.Message = fmt.Sprintf("error %d", res.StatusCode)
		}
		return errors.New(m.Message)
	}
	if out != nil && len(bytes.TrimSpace(body)) > 0 {
		return json.Unmarshal(body, out)
	}
	return nil
}

// dockerAPI picks an API version both sides know. 1.44 returns per-item sizes.
func dockerAPI() (string, error) {
	dockerVerMu.Lock()
	defer dockerVerMu.Unlock()
	if dockerVer != "" {
		return dockerVer, nil
	}
	var v struct{ ApiVersion, MinAPIVersion string }
	if err := dockerCall("GET", "/version", 8*time.Second, &v); err != nil {
		return "", err
	}
	minor := func(s string) int { _, m, _ := strings.Cut(s, "."); n, _ := strconv.Atoi(m); return n }
	n := 44
	if m := minor(v.ApiVersion); m > 0 && m < n {
		n = m
	}
	n = max(n, minor(v.MinAPIVersion))
	dockerVer = fmt.Sprintf("/v1.%d", n)
	return dockerVer, nil
}
