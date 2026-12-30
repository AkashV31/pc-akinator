package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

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
	Error      string      `json:"error"`
	Containers []Container `json:"containers"`
	Images     []Image     `json:"images"`
	Volumes    []Volume    `json:"volumes"`
	Cache      int64       `json:"cache"`
	CacheFree  int64       `json:"cacheFree"` // part not in use right now
	Layers     int64       `json:"layers"`    // real size of all images, shared parts once
	Total      int64       `json:"total"`
}

var dockerClient = &http.Client{Transport: &http.Transport{
	DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dockerDial(ctx) }}}

var (
	dockerVerMu sync.Mutex
	dockerVer   string
)

func dockerCall(method, path string, timeout time.Duration, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	res, err := dockerClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var m struct{ Message string }
		json.Unmarshal(body, &m)
		if m.Message == "" {
			m.Message = fmt.Sprintf("error %d", res.StatusCode)
		}
		return errors.New(m.Message)
	}
	if out != nil && len(bytes.TrimSpace(body)) > 0 {
		return json.Unmarshal(body, out)
	}
	return nil
}

// dockerAPI picks an API version both sides know. 1.44 returns per-item sizes.
func dockerAPI() (string, error) {
	dockerVerMu.Lock()
	defer dockerVerMu.Unlock()
	if dockerVer != "" {
		return dockerVer, nil
	}
	var v struct{ ApiVersion, MinAPIVersion string }
	if err := dockerCall("GET", "/version", 8*time.Second, &v); err != nil {
		return "", err
	}
	minor := func(s string) int { _, m, _ := strings.Cut(s, "."); n, _ := strconv.Atoi(m); return n }
	n := 44
	if m := minor(v.ApiVersion); m > 0 && m < n {
		n = m
	}
	n = max(n, minor(v.MinAPIVersion))
	dockerVer = fmt.Sprintf("/v1.%d", n)
	return dockerVer, nil
}

func readDocker(projects []*Project) *Docker {
	d := &Docker{Containers: []Container{}, Images: []Image{}, Volumes: []Volume{}}
	api, err := dockerAPI()
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "permission denied") {
			d.Error = "Docker is installed, but your user is not allowed to use it. On Linux, add yourself to the docker group."
		}
		return d
	}
	var df struct {
		LayersSize int64
		Images     []struct {
			Id                        string
			RepoTags, RepoDigests     []string
			Created, Size, SharedSize int64
			Labels                    map[string]string
		}
		Containers []struct {
			Id, Image, ImageID, State, Status string
			Names                             []string
			Created, SizeRw                   int64
			Labels                            map[string]string
			Mounts                            []struct{ Type, Name, Source string }
		}
		Volumes []struct {
			Name, CreatedAt string
			Labels          map[string]string
			UsageData       *struct{ Size int64 }
		}
		BuildCache []struct {
			Size          int64
			InUse, Shared bool
		}
	}
	if err := dockerCall("GET", api+"/system/df", 3*time.Minute, &df); err != nil {
		dockerVerMu.Lock()
		dockerVer = ""
		dockerVerMu.Unlock()
		d.Error = "Docker answered with an error: " + err.Error()
		return d
	}
	d.Running = true
	d.Layers = df.LayersSize

	stacks := map[string]string{} // compose project -> folder
	for _, c := range df.Containers {
		if dir := c.Labels["com.docker.compose.project.working_dir"]; dir != "" {
			stacks[c.Labels["com.docker.compose.project"]] = hostPath(dir)
		}
	}
	link := func(labels map[string]string, mounts []string, image string) (name, folder, how string) {
		return linkProject(labels, mounts, image, stacks, projects)
	}

	imgSize := map[string]int64{}
	for _, im := range df.Images {
		imgSize[im.Id] = im.Size
	}
	volSize := map[string]int64{}
	for _, v := range df.Volumes {
		if v.UsageData != nil && v.UsageData.Size > 0 {
			volSize[v.Name] = v.UsageData.Size
		}
	}
	imgUse, volUse := map[string][]string{}, map[string][]string{}
	imgProj, volProj := map[string]map[string]bool{}, map[string]map[string]bool{}
	mark := func(m map[string]map[string]bool, k, v string) {
		if v == "" {
			return
		}
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		m[k][v] = true
	}
	for _, c := range df.Containers {
		x := Container{ID: c.Id, State: c.State, Status: c.Status, Created: c.Created, ImageID: c.ImageID, Image: c.Image, Own: c.SizeRw,
			ImgSize: imgSize[c.ImageID], Volumes: []string{}, Stack: c.Labels["com.docker.compose.project"]}
		if len(c.Names) > 0 {
			x.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		var binds []string
		for _, m := range c.Mounts {
			if m.Type == "volume" {
				x.Volumes = append(x.Volumes, m.Name)
				x.VolSize += volSize[m.Name]
			} else if m.Type == "bind" {
				binds = append(binds, m.Source)
			}
		}
		x.Total = x.Own + x.ImgSize + x.VolSize
		x.Project, x.Folder, x.How = link(c.Labels, binds, c.Image)
		imgUse[c.ImageID] = append(imgUse[c.ImageID], x.Name)
		mark(imgProj, c.ImageID, x.Project)
		for _, v := range x.Volumes {
			volUse[v] = append(volUse[v], x.Name)
			mark(volProj, v, x.Project)
		}
		d.Total += x.Own
		d.Containers = append(d.Containers, x)
	}
	for _, im := range df.Images {
		tags := []string{}
		for _, t := range im.RepoTags {
			if t != "<none>:<none>" {
				tags = append(tags, t)
			}
		}
		if len(imgProj[im.Id]) == 0 {
			first := ""
			if len(tags) > 0 {
				first = tags[0]
			}
			p, _, _ := link(im.Labels, nil, first)
			mark(imgProj, im.Id, p)
		}
		d.Images = append(d.Images, Image{ID: im.Id, Tags: tags, Size: im.Size, Shared: max(im.SharedSize, 0), Created: im.Created, UsedBy: list(imgUse[im.Id]), Projects: keys(imgProj[im.Id])})
	}
	for _, v := range df.Volumes {
		if len(volProj[v.Name]) == 0 {
			p, _, _ := link(v.Labels, nil, "")
			mark(volProj, v.Name, p)
		}
		d.Volumes = append(d.Volumes, Volume{Name: v.Name, Size: volSize[v.Name], Created: v.CreatedAt, UsedBy: list(volUse[v.Name]), Projects: keys(volProj[v.Name])})
		d.Total += volSize[v.Name]
	}
	for _, b := range df.BuildCache {
		if b.Shared {
			continue
		}
		d.Cache += b.Size
		if !b.InUse {
			d.CacheFree += b.Size
		}
	}
	d.Total += d.Layers + d.Cache
	sort.Slice(d.Containers, func(i, j int) bool { return d.Containers[i].Total > d.Containers[j].Total })
	sort.Slice(d.Images, func(i, j int) bool { return d.Images[i].Size > d.Images[j].Size })
	sort.Slice(d.Volumes, func(i, j int) bool { return d.Volumes[i].Size > d.Volumes[j].Size })
	return d
}

func list(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func keys(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// hostPath turns the paths Docker Desktop reports into Windows paths.
func hostPath(p string) string {
	if runtime.GOOS != "windows" {
		return p
	}
	return windowsPath(p)
}

var vmPath = regexp.MustCompile(`^(?:/run/desktop/mnt/host|/host_mnt|/mnt|/mnt/host)?/([a-zA-Z])(?:/(.*))?$`)

func windowsPath(p string) string {
	if m := vmPath.FindStringSubmatch(p); m != nil {
		return strings.ToUpper(m[1]) + `:\` + strings.ReplaceAll(m[2], "/", `\`)
	}
	return p
}

var stackChars = regexp.MustCompile(`[^a-z0-9_-]`)

// stackName is how Docker Compose turns a folder name into a project name.
func stackName(folder string) string {
	return strings.TrimLeft(stackChars.ReplaceAllString(strings.ToLower(folder), ""), "_-")
}

// linkProject works out which project something in Docker belongs to, using
// the strongest evidence first.
func linkProject(labels map[string]string, binds []string, image string, stacks map[string]string, projects []*Project) (name, folder, how string) {
	find := func(p string) *Project {
		var best *Project
		for _, pr := range projects {
			if within(pr.Path, p) && (best == nil || len(pr.Path) > len(best.Path)) {
				best = pr
			}
		}
		return best
	}
	named := func(p, how string) (string, string, string) {
		if pr := find(p); pr != nil {
			return pr.Name, pr.Path, how
		}
		name := filepath.Base(filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")))
		if !localPath(p) { // anyone who made the image can set this label, so only the name is used
			return name, "", ""
		}
		return name, p, how
	}
	stack := labels["com.docker.compose.project"]
	if dir := labels["com.docker.compose.project.working_dir"]; dir != "" {
		return named(hostPath(dir), "Started by Docker Compose from this folder")
	}
	if dir := labels["devcontainer.local_folder"]; dir != "" {
		return named(dir, "Dev container for this folder")
	}
	if dir := stacks[stack]; stack != "" && dir != "" {
		return named(dir, "Same Docker Compose project")
	}
	for _, b := range binds {
		if pr := find(hostPath(b)); pr != nil {
			return pr.Name, pr.Path, "Uses files from this folder"
		}
	}
	base := image[strings.LastIndex(image, "/")+1:]
	base, _, _ = strings.Cut(base, ":")
	var best *Project
	for _, pr := range projects {
		n := stackName(pr.Name)
		if len(n) < 4 || best != nil && len(n) <= len(stackName(best.Name)) {
			continue
		}
		if stack == n || base == n || strings.HasPrefix(base, n+"-") || strings.HasPrefix(base, n+"_") {
			best = pr
		}
	}
	if best != nil {
		return best.Name, best.Path, "Name matches this folder"
	}
	if stack != "" {
		return stack, "", "Docker Compose project name"
	}
	return "", "", ""
}

// removeDocker deletes one container, image, volume, or the unused build cache.
func removeDocker(kind, id string, tags []string) error {
	api, err := dockerAPI()
	if err != nil {
		return errors.New("Docker is not running")
	}
	call := func(method, path string) error { return dockerCall(method, api+path, 5*time.Minute, nil) }
	if kind != "cache" && id == "" {
		return errors.New("nothing was selected")
	}
	switch kind {
	case "stop":
		return call("POST", "/containers/"+url.PathEscape(id)+"/stop")
	case "container": // never forced: a running container is refused by Docker
		return call("DELETE", "/containers/"+url.PathEscape(id))
	case "image":
		if len(tags) == 0 {
			return call("DELETE", "/images/"+url.PathEscape(id))
		}
		for _, t := range tags {
			if err := call("DELETE", "/images/"+(&url.URL{Path: t}).EscapedPath()); err != nil {
				return err
			}
		}
		return nil
	case "volume":
		return call("DELETE", "/volumes/"+url.PathEscape(id))
	case "cache":
		return call("POST", "/build/prune?all=true")
	}
	return errors.New("unknown request")
}
