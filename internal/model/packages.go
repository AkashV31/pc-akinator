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
