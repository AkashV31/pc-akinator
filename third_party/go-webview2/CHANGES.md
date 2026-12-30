Copy of github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808 (MIT) with one change:
webviewloader/module.go looks for WebView2Loader.dll only in System32 and otherwise uses the
copy built into the program. The original also searched the program's own folder, so a
malicious DLL saved next to the .exe, for example in Downloads, would have been run.
