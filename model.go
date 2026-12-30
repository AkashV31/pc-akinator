package main

import "time"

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
	viaFiles  = "files"
	viaOllama = "ollama"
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
	skip    []string // folders inside that are listed as their own items
	inside  string   // folder whose children are worth listing (site-packages)
	encoded string   // project path as Claude Code writes it in folder names
	min     int64    // hide when smaller than this
	needle  []string // strings that identify it in source code
	blobs   []string // files behind an Ollama model
	weak    bool     // needles only count in a file that also mentions the source
}

// Project is a folder the user works in.
type Project struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	LastActive time.Time `json:"lastActive"` // newest hand-written file
}

// scanVersion goes up when saved scans lack something the window needs.
const scanVersion = 3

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
