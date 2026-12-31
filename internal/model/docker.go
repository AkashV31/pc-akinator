package model

// Docker is read through its own local API, so sizes are exact and deleting
// goes through Docker's own checks.

type Container struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	State   string   `json:"state"`
	Status  string   `json:"status"`
	Created int64    `json:"created"`
	ImageID string   `json:"imageId"`
	Image   string   `json:"image"`
	Own     int64    `json:"own"`     // files the container itself wrote
	ImgSize int64    `json:"imgSize"` // its image, which other containers may share
	VolSize int64    `json:"volSize"` // its volumes
	Total   int64    `json:"total"`
	Volumes []string `json:"volumes"`
	Stack   string   `json:"stack"` // compose project name
	Project string   `json:"project"`
	Folder  string   `json:"folder"`
	How     string   `json:"how"` // why we think it belongs to the project
}

type Image struct {
	ID       string   `json:"id"`
	Tags     []string `json:"tags"`
	Size     int64    `json:"size"`
	Shared   int64    `json:"shared"`
	Created  int64    `json:"created"`
	UsedBy   []string `json:"usedBy"` // container names
	Projects []string `json:"projects"`
}

type Volume struct {
	Name     string   `json:"name"`
	Size     int64    `json:"size"`
	Created  string   `json:"created"`
	UsedBy   []string `json:"usedBy"`
	Projects []string `json:"projects"`
}

type Docker struct {
	Running    bool        `json:"running"`
	Stale      bool        `json:"stale"` // from before the last scan
	Error      string      `json:"error"`
	Containers []Container `json:"containers"`
	Images     []Image     `json:"images"`
	Volumes    []Volume    `json:"volumes"`
	Cache      int64       `json:"cache"`
	CacheFree  int64       `json:"cacheFree"` // part not in use right now
	Layers     int64       `json:"layers"`    // real size of all images, shared parts once
	Total      int64       `json:"total"`
}
