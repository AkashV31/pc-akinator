//go:build !windows && !darwin

package system

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// StartAtSignIn adds the watch to the programs that the desktop starts, or removes it.
func StartAtSignIn(exe string, on bool) error {
	path := filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "autostart", "pc-akinator-watch.desktop")
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if strings.ContainsAny(exe, "\n\r") {
		return errors.New("the folder that PC Akinator is in has a name that can't be used here")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("[Desktop Entry]\nType=Application\nName=PC Akinator watch\nComment=Tells you when a project downloads something big\nExec="+desktopQuote(exe)+" --watch\nTerminal=false\n"), 0o600)
}

// desktopQuote follows the rules for Exec lines: the quoted argument is escaped
// first, then the value as a whole.
func desktopQuote(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`).Replace(s)
	return `"` + strings.NewReplacer(`\`, `\\`, "%", "%%").Replace(s) + `"`
}
