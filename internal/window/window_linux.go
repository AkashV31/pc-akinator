//go:build !windows && !darwin

// Package window opens the app's window with what the system offers.
package window

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/AkashV31/pc-akinator/internal/server"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// offline stops the browser from contacting its maker. The proxy address leads
// nowhere on purpose: pages on this computer skip it, everything else fails.
var offline = []string{"--proxy-server=127.0.0.1:9", "--disable-background-networking", "--disable-component-update", "--disable-sync", "--no-default-browser-check"}

// Show opens a Chromium-type browser in app mode, which looks like a
// normal window, or a tab in the default browser.
func Show(srv *server.Server, url string) {
	fmt.Println("PC Akinator is open at", url)
	fmt.Println("Press Ctrl+C to quit. It also quits by itself when you close the window.")
	profile := "--user-data-dir=" + filepath.Join(system.DataDir(), "window")
	open := func() {
		for _, b := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
			if p, err := exec.LookPath(b); err == nil && os.Getenv("DISPLAY")+os.Getenv("WAYLAND_DISPLAY") != "" {
				if exec.Command(p, append(offline, "--app="+url, profile, "--window-size=1240,820", "--no-first-run", "--class=pc-akinator")...).Start() == nil {
					return
				}
			}
		}
		exec.Command("xdg-open", url).Start()
	}
	open()
	srv.WaitClosed(60*time.Second, open)
	srv.FinishWork()
}
