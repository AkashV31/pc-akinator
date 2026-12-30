// Package window opens the app's window with what the system offers.
package window

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/AkashV31/pc-akinator/internal/server"
	"github.com/AkashV31/pc-akinator/internal/system"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() { runtime.LockOSThread() } // macOS allows windows on the first thread only

type rect struct{ x, y, w, h float64 }

type extent struct{ w, h float64 }

var sel = objc.RegisterName

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), s)
}

// Show opens a Mac window with the system's own web view inside.
func Show(srv *server.Server, url string) {
	for _, f := range []string{"Cocoa", "WebKit"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+f+".framework/"+f, purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			fmt.Println("PC Akinator is open at", url)
			open := func() { exec.Command("/usr/bin/open", url).Run() }
			open()
			srv.WaitClosed(60*time.Second, open)
			srv.FinishWork()
			return
		}
	}
	class("NSAutoreleasePool").Send(sel("new"))
	app := class("NSApplication").Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), 0)
	app.Send(sel("setMainMenu:"), menu())

	const titled, closable, small, resizable = 1, 2, 4, 8
	win := objc.Send[objc.ID](class("NSWindow").Send(sel("alloc")), sel("initWithContentRect:styleMask:backing:defer:"),
		rect{0, 0, 1240, 820}, uint(titled|closable|small|resizable), uint(2), false)
	win.Send(sel("setReleasedWhenClosed:"), false)
	win.Send(sel("setTitle:"), nsString("PC Akinator"))
	win.Send(sel("setContentMinSize:"), extent{900, 600})

	conf := class("WKWebViewConfiguration").Send(sel("new"))
	conf.Send(sel("setWebsiteDataStore:"), class("WKWebsiteDataStore").Send(sel("nonPersistentDataStore")))
	view := objc.Send[objc.ID](class("WKWebView").Send(sel("alloc")), sel("initWithFrame:configuration:"), rect{0, 0, 1240, 820}, conf)
	win.Send(sel("setContentView:"), view)
	address := class("NSURL").Send(sel("URLWithString:"), nsString(url))
	view.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), address))

	raise := func() {
		win.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
		app.Send(sel("activateIgnoringOtherApps:"), true)
	}
	kind, err := objc.RegisterClass("PCAkinatorDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("applicationShouldTerminateAfterLastWindowClosed:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: sel("applicationWillTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) { srv.FinishWork() }},
		{Cmd: sel("raise:"), Fn: func(objc.ID, objc.SEL, objc.ID) { raise() }},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	delegate := objc.ID(kind).Send(sel("new"))
	app.Send(sel("setDelegate:"), delegate)
	go func() { // the app was started a second time
		for ; ; time.Sleep(time.Second) {
			if os.Remove(system.SignalFile()) == nil {
				delegate.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("raise:"), objc.ID(0), false)
			}
		}
	}()
	win.Send(sel("center"))
	raise()
	app.Send(sel("run"))
}

// menu gives the window the usual shortcuts, because macOS takes them from the menu.
func menu() objc.ID {
	bar := class("NSMenu").Send(sel("new"))
	add := func(title string, items ...[3]string) {
		m := class("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(title))
		for _, i := range items {
			m.Send(sel("addItemWithTitle:action:keyEquivalent:"), nsString(i[0]), sel(i[1]), nsString(i[2]))
		}
		bar.Send(sel("addItemWithTitle:action:keyEquivalent:"), nsString(title), objc.SEL(0), nsString("")).Send(sel("setSubmenu:"), m)
	}
	add("PC Akinator", [3]string{"Hide PC Akinator", "hide:", "h"}, [3]string{"Quit PC Akinator", "terminate:", "q"})
	add("Edit", [3]string{"Cut", "cut:", "x"}, [3]string{"Copy", "copy:", "c"}, [3]string{"Paste", "paste:", "v"}, [3]string{"Select All", "selectAll:", "a"})
	add("Window", [3]string{"Minimize", "performMiniaturize:", "m"}, [3]string{"Close", "performClose:", "w"})
	return bar
}
