// Package tray shows the small icon next to the clock (in the menu bar on a
// Mac) and the messages of the background watch. Run is called once.
package tray

import "sync"

// Actions are what the menu offers.
type Actions struct {
	Open, Check, TurnOff func()
}

const (
	name    = "PC Akinator"
	open    = "Open PC Akinator"
	check   = "Check now"
	turnOff = "Stop watching"
)

// tasks keeps work for the one thread that may touch the icon.
type tasks struct {
	mu   sync.Mutex
	list []func()
}

func (t *tasks) add(fn func()) { t.mu.Lock(); t.list = append(t.list, fn); t.mu.Unlock() }

func (t *tasks) run() {
	t.mu.Lock()
	l := t.list
	t.list = nil
	t.mu.Unlock()
	for _, fn := range l {
		fn()
	}
}
