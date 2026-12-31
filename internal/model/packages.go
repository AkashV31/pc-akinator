package model

import "time"

// PackageChange is one package that an update, a rollback or an install touches.
type PackageChange struct {
	Name string `json:"name"`
	From string `json:"from"` // empty when it was not there
	To   string `json:"to"`   // empty when it goes away
}

// PackageRecord remembers one change to an environment, so it can be undone.
type PackageRecord struct {
	ID      string          `json:"id"`
	Time    time.Time       `json:"time"`
	Env     string          `json:"env"` // id of the item
	EnvName string          `json:"envName"`
	Changes []PackageChange `json:"changes"`
	Undone  bool            `json:"undone"`
	Before  []string        `json:"before,omitempty"` // Python: every package as name==version
	After   string          `json:"after,omitempty"`  // Node: fingerprint of the project's files after the change
}

// Problem is a published warning about one version of a package.
type Problem struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Level   string `json:"level"`
	Fixed   string `json:"fixed"`
	Malware bool   `json:"malware"`
}

// Audit is the last security check of everything that is installed.
type Audit struct {
	Time     time.Time `json:"time"`
	Packages int       `json:"packages"` // different versions that were looked up
	Places   int       `json:"places"`
	Unread   []string  `json:"unread"` // places that could not be read
	Findings []Finding `json:"findings"`
}

// Finding is one installed copy of a version with known problems.
type Finding struct {
	Item     string    `json:"item"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Version  string    `json:"version"`
	Folder   string    `json:"folder"` // inside the item
	Inner    bool      `json:"inner"`  // a copy that belongs to another package
	Problems []Problem `json:"problems"`
}
