package docker

import (
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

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
func linkProject(labels map[string]string, binds []string, image string, stacks map[string]string, projects []*model.Project) (name, folder, how string) {
	find := func(p string) *model.Project {
		var best *model.Project
		for _, pr := range projects {
			if system.Within(pr.Path, p) && (best == nil || len(pr.Path) > len(best.Path)) {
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
		if !system.LocalPath(p) { // anyone who made the image can set this label, so only the name is used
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
	var best *model.Project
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
