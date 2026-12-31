package tray

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() { runtime.LockOSThread() } // macOS allows menus on the first thread only

var (
	sel      = objc.RegisterName
	todo     tasks
	mu       sync.Mutex
	delegate objc.ID // set once the icon is there
	button   objc.ID
	line     objc.ID
	stop     = make(chan struct{})
)

type extent struct{ w, h float64 }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), s)
}

// Run shows the icon in the menu bar until Quit.
func Run(a Actions) {
	for _, f := range []string{"Cocoa"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+f+".framework/"+f, purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			fmt.Fprintln(os.Stderr, err)
			<-stop
			return
		}
	}
	class("NSAutoreleasePool").Send(sel("new"))
	app := class("NSApplication").Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), 1) // no icon in the Dock
	does := func(fn func()) func(objc.ID, objc.SEL, objc.ID) {
		return func(objc.ID, objc.SEL, objc.ID) { fn() }
	}
	kind, err := objc.RegisterClass("PCAkinatorWatch", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("openApp:"), Fn: does(func() { button.Send(sel("setTitle:"), nsString("")); a.Open() })},
		{Cmd: sel("checkNow:"), Fn: does(a.Check)},
		{Cmd: sel("turnOff:"), Fn: does(a.TurnOff)},
		{Cmd: sel("work:"), Fn: does(todo.run)},
		// Opening the app in Finder reaches this copy, because it is the same program.
		{Cmd: sel("applicationShouldHandleReopen:hasVisibleWindows:"), Fn: func(objc.ID, objc.SEL, objc.ID, bool) bool { a.Open(); return false }},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	me := objc.ID(kind).Send(sel("new"))
	app.Send(sel("setDelegate:"), me)

	const anyWidth, imageLeft = -1.0, 2
	item := class("NSStatusBar").Send(sel("systemStatusBar")).Send(sel("statusItemWithLength:"), anyWidth)
	item.Send(sel("retain"))
	button = item.Send(sel("button"))
	image := app.Send(sel("applicationIconImage")).Send(sel("copy"))
	image.Send(sel("setSize:"), extent{18, 18})
	button.Send(sel("setImage:"), image)
	button.Send(sel("setImagePosition:"), imageLeft)
	menu := class("NSMenu").Send(sel("new"))
	entry := func(title, action string) objc.ID {
		var do objc.SEL
		if action != "" {
			do = sel(action)
		}
		i := menu.Send(sel("addItemWithTitle:action:keyEquivalent:"), nsString(title), do, nsString(""))
		if action != "" {
			i.Send(sel("setTarget:"), me)
		}
		return i
	}
	line = entry(name, "")
	menu.Send(sel("addItem:"), class("NSMenuItem").Send(sel("separatorItem")))
	entry(open, "openApp:")
	entry(check, "checkNow:")
	entry(turnOff, "turnOff:")
	item.Send(sel("setMenu:"), menu)

	mu.Lock()
	delegate = me
	mu.Unlock()
	todo.run()
	app.Send(sel("run"))
}

func onMain(fn func()) {
	todo.add(fn)
	mu.Lock()
	defer mu.Unlock()
	if delegate != 0 {
		delegate.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("work:"), objc.ID(0), false)
	}
}

// Quit ends the program, because macOS never returns from its event loop.
func Quit() { onMain(func() { os.Exit(0) }) }

// Status sets the first line of the menu.
func Status(text string) {
	onMain(func() {
		line.Send(sel("setTitle:"), nsString(text))
		button.Send(sel("setToolTip:"), nsString(name+"\n"+text))
	})
}

// Notify shows a message, and marks the icon until the app is opened, because
// macOS may not have been told to allow the messages. The texts are given as
// arguments, so nothing in a name can become part of the script.
func Notify(title, text string) {
	onMain(func() { button.Send(sel("setTitle:"), nsString(" !")) })
	const script = "on run argv\ndisplay notification (item 2 of argv) with title (item 1 of argv)\nend run"
	exec.Command("/usr/bin/osascript", "-e", script, "--", title, text).Run()
}
