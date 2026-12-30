// Package window opens the app's window with what the system offers.
package window

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/AkashV31/pc-akinator/internal/server"
	"github.com/AkashV31/pc-akinator/internal/system"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// Show uses the WebView2 runtime that ships with Windows 10 and 11.
func Show(srv *server.Server, url string) {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(system.DataDir(), "window"),
		WindowOptions: webview2.WindowOptions{Title: "PC Akinator", Width: 1240, Height: 820, IconId: 1, Center: true},
	})
	if w == nil { // no WebView2: use Edge, or the default browser
		open := func() {
			edge := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe")
			if exec.Command(edge, "--app="+url).Start() != nil {
				verb, _ := windows.UTF16PtrFromString("open")
				target, _ := windows.UTF16PtrFromString(url)
				windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
			}
		}
		open()
		srv.WaitClosed(60*time.Second, open)
		srv.FinishWork()
		return
	}
	defer w.Destroy()
	w.SetSize(900, 600, webview2.HintMin)
	w.Navigate(url)
	w.Run()
	srv.FinishWork()
}
