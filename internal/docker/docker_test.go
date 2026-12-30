package docker

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
)

func TestWindowsPath(t *testing.T) {
	for in, want := range map[string]string{
		"/run/desktop/mnt/host/c/Users/me/app": `C:\Users\me\app`, "/host_mnt/d/x": `D:\x`, "/mnt/c/a": `C:\a`, `C:\a\b`: `C:\a\b`, "/var/lib/x": "/var/lib/x",
	} {
		if got := windowsPath(in); got != want {
			t.Errorf("%s: got %s", in, got)
		}
	}
}

// TestDocker runs against a small stand-in for the Docker API.
func TestDocker(t *testing.T) {
	ln := fakeDocker(t)
	dockerVer = ""
	dockerClient.CloseIdleConnections()
	var calls []string
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.String())
		switch {
		case r.URL.Path == "/version":
			w.Write([]byte(`{"ApiVersion":"1.54","MinAPIVersion":"1.44"}`))
		case r.URL.Path == "/v1.44/system/df":
			w.Write([]byte(`{"LayersSize":900,"Images":[{"Id":"i1","RepoTags":["web-api:latest"],"Size":500},{"Id":"i2","RepoTags":["postgres:17"],"Size":400}],
			"Containers":[{"Id":"c1","Names":["/api"],"ImageID":"i1","Image":"web-api","SizeRw":10,"State":"running","Labels":{"com.docker.compose.project":"web","com.docker.compose.project.working_dir":"/proj/web"}},
			{"Id":"c2","Names":["/db"],"ImageID":"i2","Image":"postgres:17","SizeRw":5,"State":"exited","Labels":{"com.docker.compose.project":"web"},"Mounts":[{"Type":"volume","Name":"web_data"}]},
			{"Id":"c3","Names":["/solo"],"ImageID":"i2","Image":"postgres:17","SizeRw":1,"State":"exited","Mounts":[{"Type":"bind","Source":"/proj/chat/data"}]}],
			"Volumes":[{"Name":"web_data","UsageData":{"Size":2000}},{"Name":"old","UsageData":{"Size":-1}}],
			"BuildCache":[{"Size":70,"InUse":false},{"Size":30,"InUse":true},{"Size":99,"Shared":true}]}`))
		case r.Method == "DELETE" && r.URL.Path == "/v1.44/containers/c1":
			w.WriteHeader(409)
			w.Write([]byte(`{"message":"container is running"}`))
		default:
			w.WriteHeader(204)
		}
	}))
	d := Read([]*model.Project{{Path: "/proj/web", Name: "web"}, {Path: "/proj/chat", Name: "chat"}})
	if !d.Running || len(d.Containers) != 3 || d.Containers[0].Name != "db" || d.Containers[0].Total != 2405 {
		b, _ := json.Marshal(d)
		t.Fatal(string(b))
	}
	got := map[string]string{}
	for _, c := range d.Containers {
		got[c.Name] = c.Folder
	}
	if got["api"] != "/proj/web" || got["db"] != "/proj/web" || got["solo"] != "/proj/chat" {
		t.Error(got)
	}
	if d.Cache != 100 || d.CacheFree != 70 || d.Total != 900+2000+100+16 {
		t.Error(d.Cache, d.CacheFree, d.Total)
	}
	if err := Remove("container", "c1", nil); err == nil || err.Error() != "container is running" {
		t.Error("a running container must be refused", err)
	}
	if err := Remove("image", "i1", []string{"ghcr.io/me/x:1"}); err != nil || calls[len(calls)-1] != "DELETE /v1.44/images/ghcr.io/me/x:1" {
		t.Error(err, calls[len(calls)-1])
	}
	_ = time.Now
}

func TestDockerLabelsAreNotTrusted(t *testing.T) {
	name, folder, _ := linkProject(map[string]string{"devcontainer.local_folder": "relative/share"}, nil, "", nil, nil)
	if name != "share" || folder != "" {
		t.Error(name, folder)
	}
}
