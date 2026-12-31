package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
	"github.com/AkashV31/pc-akinator/internal/testhome"
	"github.com/AkashV31/pc-akinator/internal/tray"
)

const mb = 1 << 20

func item(path, project string, size int64) *model.Item {
	it := &model.Item{ID: model.ItemID(path), Path: path, Name: filepath.Base(path), App: "Some app", Size: size}
	if project != "" {
		it.Project, it.ProjectName = "/p/"+project, project
	}
	return it
}

func TestCompare(t *testing.T) {
	present := func(string) bool { return true }
	projects := []*model.Project{{Path: "/p/a", Name: "a"}}
	var marks map[string]Mark
	step := func(what string, there func(string) bool, want string, items ...*model.Item) {
		t.Helper()
		var news []News
		news, marks = compare(marks, items, projects, 1000*mb, there)
		var got []string
		for _, n := range news {
			got = append(got, n.Title()+": "+n.Text)
		}
		if s := strings.Join(got, " | "); s != want {
			t.Errorf("%s:\ngot  %q\nwant %q", what, s, want)
		}
	}
	model1 := item("/hf/whisper", "", 1500*mb)
	model1.UsedBy = []string{"/p/a"}
	step("everything is new", present, "a grew by 1.1 GB: .venv 1.1 GB", item("/p/a/.venv", "a", 1100*mb), item("/p/b/.venv", "b", 500*mb))
	step("a little more is not told yet", present, "", item("/p/a/.venv", "a", 1500*mb), item("/p/b/.venv", "b", 900*mb))
	step("small steps add up", present, "b grew by 1.0 GB: .venv 1.0 GB", item("/p/a/.venv", "a", 1500*mb), item("/p/b/.venv", "b", 1050*mb))
	step("a shared model", present, "Some app grew by 1.5 GB: whisper 1.5 GB (used by a)", item("/p/a/.venv", "a", 1500*mb), item("/p/b/.venv", "b", 1050*mb), model1)
	step("a renamed project is not new", present, "", item("/p/a2/.venv", "a2", 1500*mb), item("/p/b/.venv", "b", 1050*mb), model1)
	away := func(p string) bool { return !strings.HasPrefix(p, "/p/b") }
	step("an unplugged drive", away, "", item("/p/a2/.venv", "a2", 1500*mb), model1)
	step("and back again", present, "", item("/p/a2/.venv", "a2", 1500*mb), item("/p/b/.venv", "b", 1050*mb), model1)
	step("removed", present, "", item("/p/b/.venv", "b", 1050*mb), model1)
	step("downloaded again", present, "a2 grew by 1.6 GB: .venv 1.6 GB", item("/p/a2/.venv", "a2", 1600*mb), item("/p/b/.venv", "b", 1050*mb), model1)
	shares := item("/p/c/.venv", "c", 0)
	shares.Shared = 1500 * mb
	step("shares the files of another", present, "", item("/p/a2/.venv", "a2", 1600*mb), item("/p/b/.venv", "b", 1050*mb), model1, shares)
	alone := item("/p/c/.venv", "c", 1500*mb)
	step("the other one is gone", present, "", item("/p/a2/.venv", "a2", 100*mb), item("/p/b/.venv", "b", 1050*mb), model1, alone)
	step("cleared", present, "", item("/p/a2/.venv", "a2", 100*mb), item("/p/b/.venv", "b", 1050*mb), model1)
	step("and filled again", present, "a2 grew by 1.2 GB: .venv 1.2 GB", item("/p/a2/.venv", "a2", 1300*mb), item("/p/b/.venv", "b", 1050*mb), model1)
}

func TestTrigger(t *testing.T) {
	var tr trigger
	now := time.Now()
	at := func(minutes int, free uint64) bool {
		return tr.drop(map[string]uint64{"/": free * mb}, 500*mb, now.Add(time.Duration(minutes)*time.Minute))
	}
	if at(0, 9000) || at(1, 8800) {
		t.Error("200 MB is not enough for a scan")
	}
	at(2, 9500) // something was deleted
	if at(3, 8900) || at(4, 8300) || at(5, 7700) {
		t.Error("the download is still going on")
	}
	if !at(6, 7690) {
		t.Error("the download is over")
	}
	tr = trigger{}
	at(0, 9000)
	free, told := uint64(9000), 0
	for m := 1; m < 40 && told == 0; m++ {
		if free -= 100; at(m, free) {
			told = m
		}
	}
	if told < 15 || told > 30 {
		t.Errorf("an endless download was looked at after %d minutes", told)
	}
}

// A scan remembers what is there, then tells only about what comes later.
func TestScan(t *testing.T) {
	home := testhome.New(t)
	said := []string{}
	notify = func(title, _ string) { said = append(said, title) }
	defer func() { notify = tray.Notify }()
	file := func(name string, size int64) {
		p := filepath.Join(home, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file("Dev/bot/package.json", 2)
	file("Dev/bot/node_modules/one/a", 5*mb)
	roots, never := []string{home}, func() bool { return false }
	n, _ := scan(Notes{}, roots, 20*mb, false, never)
	if len(n.News) != 0 || len(n.Marks) == 0 {
		t.Fatalf("first look: %+v", n)
	}
	file("Dev/bot/node_modules/two/a", 30*mb)
	n, _ = scan(n, roots, 20*mb, false, never)
	if len(n.News) != 1 || n.News[0].Name != "bot" || n.News[0].Size < 30*mb {
		t.Fatalf("after a download: %+v", n.News)
	}
	if len(said) != 1 || !strings.HasPrefix(said[0], "bot grew by") {
		t.Error("said", said)
	}
	var saved Notes
	read(notesFile, &saved)
	if len(saved.News) != 1 || saved.Checked.IsZero() {
		t.Errorf("not saved: %+v", saved)
	}
	n, _ = scan(n, append(roots, filepath.Join(home, "Dev")), 20*mb, false, never)
	if len(n.News) != 1 {
		t.Error("other folders must not count as growth")
	}
	if system.IsDir(filepath.Join(home, "nothing")) || reachable([]string{filepath.Join(home, "nothing")})(filepath.Join(home, "nothing", "x")) {
		t.Error("a missing folder can't be reached")
	}
	if !reachable(roots)(filepath.Join(home, "Dev", "bot")) || !reachable(nil)(home) {
		t.Error("these can be reached")
	}
}
