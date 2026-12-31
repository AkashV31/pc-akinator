package watch

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// Mark remembers the size of one item.
type Mark struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	From int64  `json:"from"` // growth is counted from this size
	Full int64  `json:"full"` // with the files it shares with older items
}

// News is one message: a project or an app that grew.
type News struct {
	Time    time.Time `json:"time"`
	Name    string    `json:"name"`
	Project string    `json:"project"` // its path; empty for an app
	Size    int64     `json:"size"`
	Text    string    `json:"text"`
}

func (n News) Title() string { return n.Name + " grew by " + model.Bytes(n.Size) }

// compare finds what grew by at least limit since it was last told, and
// returns the marks for the next time. Smaller growth keeps adding up.
// there says whether the drive or folder that holds a path can be seen now.
func compare(old map[string]Mark, items []*model.Item, projects []*model.Project, limit int64, there func(string) bool) ([]News, map[string]Mark) {
	next, now := map[string]Mark{}, map[string]bool{}
	for _, it := range items {
		now[it.ID] = true
	}
	gone := map[string][]string{} // by name
	for id, m := range old {
		if now[id] {
			continue
		}
		if !there(m.Path) {
			next[id] = m // a drive that is unplugged comes back with the same things
			continue
		}
		gone[m.Name] = append(gone[m.Name], id)
	}
	type group struct {
		News
		grew map[*model.Item]int64
	}
	groups := map[string]*group{}
	for _, it := range items {
		m := old[it.ID] // all zero when it is new
		if m.Path == "" {
			for i, id := range gone[it.Name] { // moved, or in a folder that got another name
				if g := old[id]; near(g.Size, it.Size) {
					m, gone[it.Name][i] = g, gone[it.Name][len(gone[it.Name])-1]
					gone[it.Name] = gone[it.Name][:len(gone[it.Name])-1]
					break
				}
			}
		}
		full := it.Size + it.Shared
		if m.Path != "" && it.Size > m.Size && full <= m.Full+m.Full/50 {
			m.From += it.Size - m.Size // another item is gone, and its shared files count here now
		}
		m.Full = full
		m.Name, m.Path, m.Size, m.From = it.Name, it.Path, it.Size, min(m.From, it.Size)
		next[it.ID] = m
		if it.Size == m.From {
			continue
		}
		key, name := "app:"+it.App, it.App
		if it.Project != "" {
			key, name = it.Project, it.ProjectName
		}
		g := groups[key]
		if g == nil {
			g = &group{News: News{Name: name, Project: it.Project}, grew: map[*model.Item]int64{}}
			groups[key] = g
		}
		g.Size += it.Size - m.From
		g.grew[it] = it.Size - m.From
	}
	names := map[string]string{}
	for _, p := range projects {
		names[p.Path] = p.Name
	}
	out := []News{}
	for _, g := range groups {
		if g.Size < limit {
			continue
		}
		var l []*model.Item
		for it := range g.grew {
			l = append(l, it)
			m := next[it.ID]
			m.From = m.Size
			next[it.ID] = m
		}
		sort.Slice(l, func(i, j int) bool {
			a, b := g.grew[l[i]], g.grew[l[j]]
			return a > b || a == b && l[i].Path < l[j].Path
		})
		var say []string
		for _, it := range l[:min(len(l), 3)] {
			s := it.Name + " " + model.Bytes(g.grew[it])
			if it.Project == "" && len(it.UsedBy) > 0 {
				var by []string
				for _, p := range it.UsedBy[:min(len(it.UsedBy), 2)] {
					if names[p] != "" {
						by = append(by, names[p])
					}
				}
				if len(by) > 0 {
					s += " (used by " + strings.Join(by, " and ") + ")"
				}
			}
			say = append(say, s)
		}
		g.Text = strings.Join(say, ", ")
		out = append(out, g.News)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out, next
}

func near(a, b int64) bool { d := a - b; return max(d, -d) <= max(a, b)/50 }

// reachable reports whether one of the scanned folders that holds a path is
// there. A path in none of them, such as an app's own data, is taken as there.
func reachable(roots []string) func(string) bool {
	return func(path string) bool {
		held := false
		for _, r := range roots {
			if system.Within(r, path) {
				held = true
				if system.IsDir(r) {
					return true
				}
			}
		}
		return !held && system.IsDir(filepath.VolumeName(path)+string(filepath.Separator))
	}
}
