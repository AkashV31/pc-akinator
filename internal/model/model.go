// Package model describes what a scan finds: items, projects, Docker and duplicates.
package model

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/AkashV31/pc-akinator/internal/system"
)

// Package is one library inside a Python environment or node_modules.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Size    int64  `json:"size"`
	Dir     string `json:"-"` // where it is
	Largest string `json:"-"` // its biggest file inside dir, to see whether copies share space
}

// Dup is one thing that is stored more than once.
type Dup struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // model, python or npm
	Name   string `json:"name"`
	Size   int64  `json:"size"`  // of one copy
	Extra  int64  `json:"extra"` // what the other copies take
	Copies []Copy `json:"copies"`
}

type Copy struct {
	Item string `json:"item"` // id of the item that holds it
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Categories, in the fixed order used by the UI.
const (
	CatModels = "models" // AI model weights and datasets
	CatEnvs   = "envs"   // Python/conda environments
	CatNode   = "node"   // node_modules
	CatCache  = "cache"  // package-manager and tool download caches
	CatBuild  = "build"  // build output that is regenerated
	CatApps   = "apps"   // data kept by AI agents and development apps
	CatSystem = "system" // report-only: global Python packages, Docker/WSL disks
)

// Safety levels decide what the UI offers.
const (
	SafeEasy    = "easy"    // rebuilt or downloaded again automatically by the tool that made it
	SafeCareful = "careful" // may not be possible to get back (own checkpoints, private models)
	SafeInfo    = "info"    // shown for information; the app never deletes it
)

// How an item is removed.
const (
	ViaFiles  = "files"
	ViaOllama = "ollama"
)

type Part struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Item is one thing on disk that something downloaded or generated.
type Item struct {
	ID          string    `json:"id"`
	Path        string    `json:"path"`
	Name        string    `json:"name"`
	Source      string    `json:"source"`
	Category    string    `json:"category"`
	Safety      string    `json:"safety"`
	Size        int64     `json:"size"`
	Files       int64     `json:"files"`
	Shared      int64     `json:"shared"` // also part of an older item, so not in size and not freed by a removal
	Dir         bool      `json:"dir"`
	Added       time.Time `json:"added"`
	Project     string    `json:"project"` // path of the project it lives in
	ProjectName string    `json:"projectName"`
	UsedBy      []string  `json:"usedBy"`  // projects whose code mentions it
	Restore     string    `json:"restore"` // how to get it back
	Command     string    `json:"command"` // command to run, for report-only items
	Parts       []Part    `json:"parts"`   // biggest things inside
	Via         string    `json:"via"`
	App         string    `json:"app"`   // the program responsible
	AI          bool      `json:"ai"`    // the program is an AI agent or model runner
	Group       string    `json:"group"` // heading inside the program's page

	Packages []Package `json:"packages,omitempty"` // libraries inside an environment or node_modules

	Marker  string   `json:"marker"` // file that must still exist inside before we delete
	Skip    []string `json:"-"`      // folders inside that are listed as their own items
	Inside  string   `json:"-"`      // folder whose children are worth listing (site-packages)
	Encoded string   `json:"-"`      // project path as Claude Code writes it in folder names
	Min     int64    `json:"-"`      // hide when smaller than this
	Needle  []string `json:"-"`      // strings that identify it in source code
	Blobs   []string `json:"-"`      // files behind an Ollama model
	Weak    bool     `json:"-"`      // needles only count in a file that also mentions the source
}

// Project is a folder the user works in.
type Project struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	LastActive time.Time `json:"lastActive"` // newest hand-written file
}

// ScanVersion goes up when saved scans lack something the window needs.
const ScanVersion = 4

type Scan struct {
	Version  int        `json:"version"`
	Time     time.Time  `json:"time"`
	Took     float64    `json:"took"`
	Roots    []string   `json:"roots"`
	Items    []*Item    `json:"items"`
	Projects []*Project `json:"projects"`
	Skipped  int64      `json:"skipped"` // folders that could not be read
	Docker   *Docker    `json:"docker"`
	Dups     []Dup      `json:"dups"`
}

// Removal is one line of the cleanup history.
type Removal struct {
	Time     time.Time `json:"time"`
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Project  string    `json:"project"`
	Source   string    `json:"source"`
	Size     int64     `json:"size"`
	Mode     string    `json:"mode"`
	Restore  string    `json:"restore"`
	Packages []string  `json:"packages"` // name==version list for Python environments
}

func ItemID(p string) string { h := sha1.Sum([]byte(system.Key(p))); return hex.EncodeToString(h[:8]) }

// Bytes writes a size the way people read it.
func Bytes(n int64) string {
	f, u := float64(n), 0
	units := []string{"B", "KB", "MB", "GB", "TB"}
	for f >= 1024 && u < len(units)-1 {
		f /= 1024
		u++
	}
	return fmt.Sprintf("%.1f %s", f, units[u])
}
