package tray

import (
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	registerClass    = user32.NewProc("RegisterClassExW")
	createWindow     = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	defWindowProc    = user32.NewProc("DefWindowProcW")
	getMessage       = user32.NewProc("GetMessageW")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	postMessage      = user32.NewProc("PostMessageW")
	postQuit         = user32.NewProc("PostQuitMessage")
	registerMessage  = user32.NewProc("RegisterWindowMessageW")
	loadImage        = user32.NewProc("LoadImageW")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
	createPopupMenu  = user32.NewProc("CreatePopupMenu")
	appendMenu       = user32.NewProc("AppendMenuW")
	trackPopupMenu   = user32.NewProc("TrackPopupMenu")
	destroyMenu      = user32.NewProc("DestroyMenu")
	getCursorPos     = user32.NewProc("GetCursorPos")
	setForeground    = user32.NewProc("SetForegroundWindow")
	setTimer         = user32.NewProc("SetTimer")
	notifyIcon       = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	getModuleHandle  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
)

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	extraClass, extraWindow            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

// iconData is NOTIFYICONDATAW.
type iconData struct {
	size         uint32
	window       uintptr
	id, flags    uint32
	callback     uint32
	icon         uintptr
	tip          [128]uint16
	state, mask  uint32
	info         [256]uint16
	version      uint32
	infoTitle    [64]uint16
	infoFlags    uint32
	guid         windows.GUID
	balloonImage uintptr
}

const (
	wmDestroy, wmClose, wmTimer           = 0x02, 0x10, 0x113
	wmIcon, wmWork                        = 0x8001, 0x8002 // our own
	leftUp, rightUp, messageClicked       = 0x202, 0x205, 0x405
	iconAdd, iconModify, iconDelete       = 0, 1, 2
	hasCallback, hasIcon, hasTip, hasInfo = 1, 2, 4, 0x10
)

var (
	window  atomic.Uintptr
	todo    tasks
	image   uintptr
	status  string
	shown   bool
	restart uintptr // the message Explorer sends when it starts again
)

func text(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

// fill copies text into a fixed field, which has to end with a zero.
func fill(to []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(to) {
		u = append(u[:len(to)-2:len(to)-2], '…', 0)
	}
	copy(to, u)
}

func send(what uintptr, flags uint32, title, info string) bool {
	d := iconData{window: window.Load(), id: 1, flags: flags, callback: wmIcon, icon: image}
	d.size = uint32(unsafe.Sizeof(d))
	fill(d.tip[:], name+"\n"+status)
	fill(d.infoTitle[:], title)
	fill(d.info[:], info)
	r, _, _ := notifyIcon.Call(what, uintptr(unsafe.Pointer(&d)))
	return r != 0
}

// Run shows the icon until Quit.
func Run(a Actions) {
	runtime.LockOSThread()
	instance, _, _ := getModuleHandle.Call(0)
	small := func(which uintptr) uintptr { n, _, _ := getSystemMetrics.Call(which); return n }
	image, _, _ = loadImage.Call(instance, 1, 1, small(49), small(50), 0) // the program's own icon
	restart, _, _ = registerMessage.Call(uintptr(unsafe.Pointer(text("TaskbarCreated"))))
	add := func() { shown = send(iconAdd, hasCallback|hasIcon|hasTip, "", "") }
	proc := func(w, msg, wp, lp uintptr) uintptr {
		switch msg {
		case wmIcon:
			switch lp & 0xffff {
			case messageClicked:
				a.Open()
			case leftUp, rightUp:
				choose(w, a)
			}
		case wmWork:
			todo.run()
		case wmTimer: // at sign-in, the watch can be ready before the taskbar is
			if !shown {
				add()
			}
		case wmClose:
			destroyWindow.Call(w)
		case wmDestroy:
			send(iconDelete, 0, "", "")
			postQuit.Call(0)
		default:
			if msg == restart {
				add()
			}
			r, _, _ := defWindowProc.Call(w, msg, wp, lp)
			return r
		}
		return 0
	}
	class := windowClass{proc: windows.NewCallback(proc), instance: instance, name: text("PCAkinatorWatch")}
	class.size = uint32(unsafe.Sizeof(class))
	registerClass.Call(uintptr(unsafe.Pointer(&class)))
	w, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(text("PC Akinator watch"))), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if w == 0 {
		fmt.Fprintln(os.Stderr, "The watch could not start:", err)
		return
	}
	window.Store(w)
	add()
	setTimer.Call(w, 1, 5000, 0)
	todo.run() // what came before the window was there
	var m struct {
		window         uintptr
		message        uint32
		wParam, lParam uintptr
		time           uint32
		x, y           int32
		private        uint32
	}
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// choose shows the menu at the mouse pointer.
func choose(w uintptr, a Actions) {
	menu, _, _ := createPopupMenu.Call()
	defer destroyMenu.Call(menu)
	const grey, line = 1, 0x800
	appendMenu.Call(menu, grey, 0, uintptr(unsafe.Pointer(text(status))))
	appendMenu.Call(menu, line, 0, 0)
	for i, t := range []string{open, check, turnOff} {
		appendMenu.Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(text(t))))
	}
	var at struct{ x, y int32 }
	getCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	setForeground.Call(w) // otherwise the menu stays when something else is clicked
	const quiet, returnChoice = 0x80, 0x100
	n, _, _ := trackPopupMenu.Call(menu, quiet|returnChoice, uintptr(at.x), uintptr(at.y), 0, w, 0)
	postMessage.Call(w, 0, 0, 0)
	switch n {
	case 1:
		a.Open()
	case 2:
		a.Check()
	case 3:
		a.TurnOff()
	}
}

func onMain(fn func()) {
	todo.add(fn)
	if w := window.Load(); w != 0 {
		postMessage.Call(w, wmWork, 0, 0)
	}
}

func Quit() { onMain(func() { destroyWindow.Call(window.Load()) }) }

// Status sets the first line of the menu.
func Status(text string) {
	onMain(func() { status = text; send(iconModify, hasTip, "", "") })
}

// Notify shows a message in the corner of the screen.
func Notify(title, text string) {
	onMain(func() { send(iconModify, hasInfo, title, text) })
}
