//go:build !windows && !darwin

package tray

import (
	_ "embed"
	"fmt"
	"html"
	"os"
	"sync"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
)

//go:embed icon.png
var picture []byte

var (
	bus   *dbus.Conn
	line  *systray.MenuItem
	mu    sync.Mutex
	quit  = make(chan struct{})
	once  sync.Once
	first string
	sent  sync.Map // numbers of our own messages
)

func known(id uint32) bool { _, ok := sent.Load(id); return ok }

// Run shows the icon until Quit. Some desktops, such as plain GNOME, have no
// place for such icons. The messages still work there.
func Run(a Actions) {
	var err error
	if bus, err = dbus.ConnectSessionBus(); err != nil {
		fmt.Fprintln(os.Stderr, "No desktop session was found, so the watch can't show an icon or messages.")
		<-quit
		return
	}
	go clicks(a.Open)
	go func() { <-quit; systray.Quit() }()
	systray.Run(func() {
		systray.SetIcon(picture)
		systray.SetTitle(name)
		mu.Lock()
		line = systray.AddMenuItem(first, "")
		line.Disable()
		systray.SetTooltip(name + "\n" + first)
		mu.Unlock()
		systray.AddSeparator()
		o, c, t := systray.AddMenuItem(open, ""), systray.AddMenuItem(check, ""), systray.AddMenuItem(turnOff, "")
		for {
			select {
			case <-o.ClickedCh:
				a.Open()
			case <-c.ClickedCh:
				a.Check()
			case <-t.ClickedCh:
				a.TurnOff()
			case <-quit:
				return
			}
		}
	}, nil)
}

func Quit() { once.Do(func() { close(quit) }) }

// Status sets the first line of the menu.
func Status(text string) {
	mu.Lock()
	defer mu.Unlock()
	first = text
	if line != nil {
		line.SetTitle(text)
		systray.SetTooltip(name + "\n" + text)
	}
}

const notes = "org.freedesktop.Notifications"

// Notify shows a message on the desktop. Names in it come from the disk, and
// some desktops read the text as HTML.
func Notify(title, text string) {
	if bus == nil {
		return
	}
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant("pc-akinator")}
	var id uint32
	if bus.Object(notes, "/org/freedesktop/Notifications").Call(notes+".Notify", 0, name, uint32(0), "drive-harddisk",
		title, html.EscapeString(text), []string{"default", "Open"}, hints, int32(-1)).Store(&id) == nil {
		sent.Store(id, true)
	}
}

// clicks opens the app when one of the messages is clicked.
func clicks(open func()) {
	if bus.AddMatchSignal(dbus.WithMatchInterface(notes), dbus.WithMatchMember("ActionInvoked")) != nil {
		return
	}
	ch := make(chan *dbus.Signal, 8)
	bus.Signal(ch)
	for s := range ch {
		if len(s.Body) == 2 && s.Name == notes+".ActionInvoked" {
			if id, ok := s.Body[0].(uint32); ok && known(id) {
				open()
			}
		}
	}
}
