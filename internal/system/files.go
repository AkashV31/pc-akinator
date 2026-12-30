// Package system holds what differs between Windows, macOS and Linux, and the
// checks that keep the app away from places it must not touch.
package system

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func HomeDir() string { h, _ := os.UserHomeDir(); return h }

// LocalPath reports whether a path that was read from a file or a label is on
// this computer. On Windows, just looking at \\server\share sends the user's
// sign-in to that server.
func LocalPath(p string) bool {
	if runtime.GOOS == "windows" {
		return driveLetter(p)
	}
	return filepath.IsAbs(p)
}

func driveLetter(p string) bool {
	return len(p) > 2 && (p[0]|32 >= 'a' && p[0]|32 <= 'z') && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// ReadSmall reads a settings file, but nothing huge and nothing that isn't a file.
func ReadSmall(p string) ([]byte, error) {
	if fi, err := os.Stat(p); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() || fi.Size() > 8<<20 {
		return nil, errors.New("not a settings file")
	}
	return os.ReadFile(p)
}

func IsDir(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

func IsFile(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Mode().IsRegular() }

func EnvPath(name, fallback string) string {
	if v := os.Getenv(name); filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return fallback
}

func Subdirs(p string) []string {
	var out []string
	ents, _ := os.ReadDir(p)
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, filepath.Join(p, e.Name()))
		}
	}
	return out
}

func Glob(parts ...string) []string { m, _ := filepath.Glob(filepath.Join(parts...)); return m }

func Within(parent, child string) bool {
	p, c := Key(parent), Key(child)
	return c == p || strings.HasPrefix(c, strings.TrimSuffix(p, string(filepath.Separator))+string(filepath.Separator))
}

// RealPath follows links in the folders above a path, but not the path itself.
func RealPath(p string) string {
	if dir, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(dir, filepath.Base(p))
	}
	return p
}

func Key(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS != "linux" { // Windows and macOS treat A and a as the same name
		return strings.ToLower(p)
	}
	return p
}

// Below joins a relative path to an item, following real folders only.
func Below(base, rel string) (string, error) {
	path := base
	if rel == "" {
		return path, nil
	}
	if !filepath.IsLocal(rel) {
		return "", errors.New("this is outside the item")
	}
	for _, part := range strings.Split(filepath.Clean(rel), string(filepath.Separator)) {
		path = filepath.Join(path, part)
		fi, err := os.Lstat(path)
		if err != nil {
			return "", errors.New("this is no longer there; scan again")
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() && fi.Mode()&os.ModeIrregular != 0 { // a link or a Windows junction
			return "", errors.New("this is a link to another place")
		}
	}
	return path, nil
}
