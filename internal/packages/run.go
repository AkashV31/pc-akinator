package packages

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/system"
)

// settings that would change where packages come from or what gets run.
func cleanEnviron() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		drop := k == "VIRTUAL_ENV" || k == "NODE_OPTIONS" || k == "NODE_PATH"
		for _, p := range []string{"PIP_", "PYTHON", "NPM_", "UV_", "CONDA_"} {
			drop = drop || strings.HasPrefix(k, p)
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return append(out, "PIP_CONFIG_FILE="+os.DevNull)
}

// run starts an installer and returns what it printed to its standard output.
// The error holds what it complained about.
func run(ctx context.Context, limit time.Duration, dir, in string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c := system.Quiet(exec.CommandContext(ctx, args[0], args[1:]...))
	c.Dir, c.Env, c.WaitDelay = dir, cleanEnviron(), 5*time.Second
	c.Stdin = strings.NewReader(in)
	var out, bad bytes.Buffer
	c.Stdout, c.Stderr = &out, &bad
	err := c.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, errors.New("this took too long and was stopped")
	} else if ctx.Err() != nil {
		return nil, errors.New("this was stopped")
	}
	if err != nil {
		text := said(bad.String())
		if text == "" {
			text = said(out.String())
		}
		if text == "" {
			text = err.Error()
		}
		return out.Bytes(), errors.New(text)
	}
	return out.Bytes(), nil
}

// said keeps the lines of an installer's message that explain what went wrong.
func said(text string) string {
	var keep []string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		low := strings.ToLower(l)
		if l == "" || strings.HasPrefix(low, "warning:") || strings.HasPrefix(low, "[notice]") || strings.HasPrefix(low, "npm warn") || strings.Contains(l, "A complete log of this run") || strings.HasSuffix(l, "-debug-0.log") {
			continue
		}
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(l, "ERROR: "), "npm error"), "npm ERR!"))
		if l != "" {
			keep = append(keep, l)
		}
	}
	if len(keep) > 14 {
		keep = append(append(keep[:9:9], "…"), keep[len(keep)-4:]...)
	}
	return strings.Join(keep, "\n")
}
