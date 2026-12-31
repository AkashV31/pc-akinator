// Package watch is the part that keeps running when the window is closed. It
// looks at the free space of the drives now and then, scans when a lot of it
// is gone, and says which project or app grew. It is off until it is turned on.
package watch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/storage"
	"github.com/AkashV31/pc-akinator/internal/system"
	"github.com/AkashV31/pc-akinator/internal/tray"
)

var Version string

var notify = tray.Notify // tests replace it

const (
	settingsFile, notesFile, lockFile = "watch.json", "watch-notes.json", "watch.lock"

	minLimit = 100 << 20
	Usual    = 1 << 30
)

// Settings are written by the window, and by "Stop watching" in the menu.
type Settings struct {
	On      bool   `json:"on"`
	Limit   int64  `json:"limit"` // tell about growth of at least this
	SignIn  bool   `json:"signIn"`
	Exe     string `json:"exe"` // the program and version that should be watching
	Version string `json:"version"`
}

// Notes are written by the watch only.
type Notes struct {
	Checked time.Time       `json:"checked"`
	Roots   []string        `json:"roots"`
	Marks   map[string]Mark `json:"marks"`
	News    []News          `json:"news"` // newest first
}

func read(name string, v any) {
	for i := 0; i < 20; i++ { // on Windows, not while it is being replaced
		raw, err := os.ReadFile(filepath.Join(system.DataDir(), name))
		if err == nil && json.Unmarshal(raw, v) == nil || errors.Is(err, fs.ErrNotExist) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func write(name string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return system.WriteFile(name, raw)
}

func load() Settings {
	s := Settings{Limit: Usual, SignIn: true}
	read(settingsFile, &s)
	s.Limit = max(s.Limit, minLimit)
	return s
}

func running() bool {
	f := system.Lock(lockFile)
	if f != nil {
		f.Close()
	}
	return f == nil
}

// State is what the window shows.
type State struct {
	On      bool      `json:"on"`
	Limit   int64     `json:"limit"`
	SignIn  bool      `json:"signIn"`
	Running bool      `json:"running"`
	Checked time.Time `json:"checked"`
	News    []News    `json:"news"`
}

func Now() State {
	s, n := load(), Notes{News: []News{}}
	read(notesFile, &n)
	return State{s.On, s.Limit, s.SignIn, s.On && running(), n.Checked, n.News}
}

// Set turns the watch on or off, or changes how it works.
func Set(on bool, limit int64, signIn bool) error {
	if limit < minLimit {
		return errors.New("choose a larger size")
	}
	s := load()
	if on {
		exe, err := system.Program()
		if err != nil {
			return err
		}
		s.Exe, s.Version = exe, Version
	}
	if err := system.StartAtSignIn(s.Exe, on && signIn); err != nil {
		return fmt.Errorf("starting it at sign-in could not be changed: %w", err)
	}
	s.On, s.Limit, s.SignIn = on, limit, signIn
	if err := write(settingsFile, s); err != nil {
		return err
	}
	if on && !running() {
		return system.Launch("--watch")
	}
	for i := 0; !on && i < 40 && running(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// Ensure starts the watch again if it should be running, and replaces it after
// the app was updated or moved.
func Ensure() {
	s := load()
	if !s.On {
		return
	}
	exe, err := system.Program()
	if err != nil || exe == s.Exe && Version == s.Version && running() {
		return
	}
	s.Exe, s.Version = exe, Version
	if s.SignIn {
		system.StartAtSignIn(exe, true)
	}
	if write(settingsFile, s) == nil { // an older copy sees this and quits
		system.Launch("--watch")
	}
}

// Run is the background program. It returns when the watch is turned off.
func Run() {
	exe, _ := system.Program()
	mine := func(s Settings) bool { return s.On && s.Exe == exe && s.Version == Version }
	if !mine(load()) {
		return
	}
	var lock *os.File
	for i := 0; i < 60 && lock == nil; i++ { // an older copy may still be quitting
		if lock = system.Lock(lockFile); lock == nil {
			time.Sleep(500 * time.Millisecond)
		}
	}
	if lock == nil {
		return
	}
	defer lock.Close()
	system.LowPriority()
	runtime.GOMAXPROCS(max(1, min(4, runtime.NumCPU()/4)))

	now := make(chan struct{}, 1)
	tray.Status("Watching")
	go func() {
		look(now, mine)
		tray.Quit()
	}()
	tray.Run(tray.Actions{
		Open: func() { system.Launch() },
		Check: func() {
			select {
			case now <- struct{}{}:
			default:
			}
		},
		TurnOff: func() {
			s := load()
			system.StartAtSignIn(s.Exe, false)
			s.On = false
			write(settingsFile, s)
		},
	})
}

// look runs until the settings say that this copy should stop.
func look(now chan struct{}, mine func(Settings) bool) {
	const tick, often, seldom = 2 * time.Second, 30 * time.Second, 6 * time.Hour
	var n Notes
	read(notesFile, &n)
	t := trigger{}
	var roots []string
	var saved time.Time
	due := len(n.Marks) == 0                 // the first look only remembers what is there
	wake := time.Now().Add(20 * time.Second) // signing in is busy enough
	for ; ; time.Sleep(tick) {
		s := load()
		if !mine(s) {
			return
		}
		asked := false
		select {
		case <-now:
			asked = true
		default:
		}
		if !due && !asked && time.Now().Before(wake) {
			continue
		}
		wake = time.Now().Add(often)
		if fi, err := os.Stat(storage.File()); roots == nil || err == nil && !fi.ModTime().Equal(saved) {
			roots = storage.Open().Roots // the window may have changed them
			if err == nil {
				saved = fi.ModTime()
			}
		}
		if !due && !asked && time.Since(n.Checked) < seldom && !t.drop(space(roots), s.Limit/2, time.Now()) {
			continue
		}
		due = false
		tray.Status("Checking")
		before := space(roots) // so that a download during the scan is noticed next time
		var stopped bool
		n, stopped = scan(n, roots, s.Limit, asked, func() bool { return !mine(load()) })
		if stopped {
			return
		}
		t = trigger{}
		t.drop(before, s.Limit/2, time.Now())
		tray.Status("Last checked " + n.Checked.Format("15:04"))
	}
}

func scan(n Notes, roots []string, limit int64, asked bool, stop func() bool) (Notes, bool) {
	sc := scanner.New(func(scanner.Progress) {})
	sc.Light = true
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(2 * time.Second):
				if stop() {
					sc.StopFlag.Store(true)
				}
			}
		}
	}()
	found := sc.Run(roots)
	close(done)
	if sc.StopFlag.Load() {
		return n, true
	}
	first := len(n.Marks) == 0 || !slices.Equal(n.Roots, roots) // other folders: nothing to compare with
	if first {
		n.Marks = nil
	}
	news, marks := compare(n.Marks, found.Items, found.Projects, limit, reachable(roots))
	if first {
		news = nil
		for id, m := range marks {
			m.From = m.Size
			marks[id] = m
		}
	}
	n.Checked, n.Roots, n.Marks = found.Time, roots, marks
	for i := range news {
		news[i].Time = found.Time
	}
	n.News = append(news, n.News...)
	n.News = n.News[:min(len(n.News), 20)]
	if n.News == nil {
		n.News = []News{}
	}
	write(notesFile, n)
	if title, text := message(news); title != "" {
		notify(title, text)
	} else if asked {
		notify("Nothing big is new", "No project or app grew by "+model.Bytes(limit)+" or more since the last message.")
	}
	debug.FreeOSMemory()
	return n, false
}

func message(l []News) (string, string) {
	switch len(l) {
	case 0:
		return "", ""
	case 1:
		return l[0].Title(), l[0].Text
	}
	var sum int64
	var all []string
	for _, x := range l {
		sum += x.Size
		if len(all) < 3 {
			all = append(all, x.Name+" "+model.Bytes(x.Size))
		}
	}
	text := strings.Join(all, ", ")
	if len(l) > 3 {
		text += fmt.Sprintf(" and %d more", len(l)-3)
	}
	return fmt.Sprintf("%d projects and apps grew by %s", len(l), model.Bytes(sum)), text
}

// space is the free space of each drive that holds something to look at.
func space(roots []string) map[string]uint64 {
	out := map[string]uint64{}
	for _, p := range append([]string{system.HomeDir()}, roots...) {
		if free, all := system.DiskSpace(p); all > 0 {
			out[p] = free
		}
	}
	return out
}

// trigger says when enough space is gone to be worth a scan, and the download
// that took it seems to be over.
type trigger struct {
	most, last map[string]uint64
	since      time.Time // when the space was first gone
}

func (t *trigger) drop(free map[string]uint64, enough int64, now time.Time) bool {
	if t.most == nil {
		t.most, t.last = map[string]uint64{}, map[string]uint64{}
	}
	gone, calm := false, true
	for p, f := range free {
		if most, ok := t.most[p]; !ok || f > most {
			t.most[p] = f
		}
		gone = gone || t.most[p]-f >= uint64(enough)
		if last, ok := t.last[p]; ok && last > f && last-f > uint64(enough)/10 {
			calm = false
		}
		t.last[p] = f
	}
	if !gone {
		t.since = time.Time{}
		return false
	}
	if t.since.IsZero() {
		t.since = now
		return false // look once more before believing that it is over
	}
	return calm || now.Sub(t.since) > 15*time.Minute
}
