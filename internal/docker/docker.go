// Package docker reads containers, images and volumes through Docker's local API.
package docker

import (
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
)

func Read(projects []*model.Project) *model.Docker {
	d := &model.Docker{Containers: []model.Container{}, Images: []model.Image{}, Volumes: []model.Volume{}}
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
		x := model.Container{ID: c.Id, State: c.State, Status: c.Status, Created: c.Created, ImageID: c.ImageID, Image: c.Image, Own: c.SizeRw,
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
		d.Images = append(d.Images, model.Image{ID: im.Id, Tags: tags, Size: im.Size, Shared: max(im.SharedSize, 0), Created: im.Created, UsedBy: list(imgUse[im.Id]), Projects: keys(imgProj[im.Id])})
	}
	for _, v := range df.Volumes {
		if len(volProj[v.Name]) == 0 {
			p, _, _ := link(v.Labels, nil, "")
			mark(volProj, v.Name, p)
		}
		d.Volumes = append(d.Volumes, model.Volume{Name: v.Name, Size: volSize[v.Name], Created: v.CreatedAt, UsedBy: list(volUse[v.Name]), Projects: keys(volProj[v.Name])})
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

// Remove deletes one container, image, volume, or the unused build cache.
func Remove(kind, id string, tags []string) error {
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
