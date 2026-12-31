package server

import (
	"net/http"
	"time"

	"github.com/AkashV31/pc-akinator/internal/docker"
	"github.com/AkashV31/pc-akinator/internal/model"
)

func (s *Server) refreshDocker() *model.Docker {
	s.store.Mu.Lock()
	var projects []*model.Project
	if s.store.Scan != nil {
		projects = s.store.Scan.Projects
	}
	s.store.Mu.Unlock()
	d := docker.Read(projects)
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	if s.store.Scan != nil { // also when Docker is stopped, so that old containers don't stay
		s.store.Scan.Docker = d
		s.store.Save()
	}
	return d
}

func (s *Server) docker(w http.ResponseWriter, r *http.Request) { send(w, s.refreshDocker()) }

func (s *Server) dockerRemove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind, ID, Name, Project string
		Tags                    []string
		Size                    int64
	}
	if err := body(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := docker.Remove(in.Kind, in.ID, in.Tags); err != nil {
		fail(w, err)
		return
	}
	if in.Kind != "stop" {
		restore := map[string]string{"container": "Start it again with docker compose up or docker run", "image": "docker pull " + in.Name + ", or build it again", "volume": "Deleted for good", "cache": "Fills up again as you build"}[in.Kind]
		s.store.Mu.Lock()
		s.store.Removals = append([]*model.Removal{{Time: time.Now(), Name: in.Name, Path: "", Project: in.Project, Source: "Docker " + in.Kind, Size: in.Size, Mode: "delete", Restore: restore, Packages: []string{}}}, s.store.Removals...)
		s.store.Save()
		s.store.Mu.Unlock()
	}
	send(w, map[string]bool{"ok": true})
}
