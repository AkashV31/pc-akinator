package system

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const agent = "io.github.akashv31.pc-akinator.watch"

// StartAtSignIn adds the watch to the programs that macOS starts, or removes it.
func StartAtSignIn(exe string, on bool) error {
	path := filepath.Join(HomeDir(), "Library", "LaunchAgents", agent+".plist")
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, launchAgent(exe), 0o644)
}

func launchAgent(exe string) []byte {
	var name bytes.Buffer
	xml.EscapeText(&name, []byte(exe))
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + agent + `</string>
	<key>ProgramArguments</key><array><string>` + name.String() + `</string><string>--watch</string></array>
	<key>RunAtLoad</key><true/>
</dict>
</plist>
`)
}
