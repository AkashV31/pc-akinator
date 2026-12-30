package scanner

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// reportOnly covers things worth knowing about that should not be deleted as files.
func reportOnly(home, local, roaming string) []*model.Item {
	var out []*model.Item
	info := func(path, name, source, cmd, restore string) {
		if _, err := os.Lstat(path); err == nil {
			out = append(out, &model.Item{Path: path, Name: name, Source: source, Group: "Installed for the whole computer", Category: model.CatSystem, Safety: model.SafeInfo, Command: cmd, Restore: restore})
		}
	}
	var site []string
	mac := runtime.GOOS == "darwin"
	if runtime.GOOS == "windows" {
		site = append(site, system.Glob(local, "Programs", "Python", "Python*", "Lib", "site-packages")...)
		site = append(site, system.Glob(roaming, "Python", "Python*", "site-packages")...)
		site = append(site, system.Glob(local, "Packages", "PythonSoftwareFoundation.Python.*", "LocalCache", "local-packages", "Python*", "site-packages")...)
		for _, d := range system.Drives() {
			site = append(site, system.Glob(d, "Python3*", "Lib", "site-packages")...)
		}
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			site = append(site, system.Glob(pf, "Python3*", "Lib", "site-packages")...)
		}
	} else {
		site = append(site, system.Glob(home, ".local", "lib", "python3*", "site-packages")...)
		site = append(site, system.Glob("/usr/local/lib/python3*", "dist-packages")...)
		if mac {
			site = append(site, system.Glob("/usr/local/lib/python3*", "site-packages")...)
			site = append(site, system.Glob("/opt/homebrew/lib/python3*", "site-packages")...)
			site = append(site, system.Glob("/Library/Frameworks/Python.framework/Versions/3*/lib/python3*", "site-packages")...)
			site = append(site, system.Glob(home, "Library", "Python", "3*", "lib", "python", "site-packages")...)
		}
	}
	for _, p := range site {
		if ents, _ := os.ReadDir(p); len(ents) < 6 {
			continue // only pip itself
		}
		info(p, "Packages installed outside any project ("+pythonLabel(p)+")", "Python", "pip uninstall <package>",
			"These came from running pip install without a virtual environment, so every project shares them")
	}
	for _, p := range system.Glob(home, ".pyenv", "versions", "*") {
		info(p, "pyenv Python "+filepath.Base(p), "pyenv", "pyenv uninstall "+filepath.Base(p), "")
	}
	npm := filepath.Join(roaming, "npm", "node_modules")
	if runtime.GOOS != "windows" {
		npm = "/usr/local/lib/node_modules"
	}
	if mac && system.IsDir("/opt/homebrew/lib/node_modules") {
		npm = "/opt/homebrew/lib/node_modules"
	}
	info(npm, "Global npm packages", "npm", "npm uninstall -g <package>", "Command line tools installed for the whole computer")
	for _, p := range []string{filepath.Join(local, "Docker", "wsl", "disk", "docker_data.vhdx"), filepath.Join(local, "Docker", "wsl", "data", "ext4.vhdx")} {
		info(p, "Docker images, containers and volumes", "Docker", "docker system df", "Use Docker Desktop, or docker system prune, to remove what you no longer need")
	}
	for _, p := range append(system.Glob(local, "Packages", "*", "LocalState", "ext4.vhdx"), system.Glob(local, "wsl", "*", "ext4.vhdx")...) {
		info(p, "WSL Linux disk", "WSL", "wsl --list --verbose", "Contains a whole Linux system and any projects inside it")
	}
	if mac {
		info(filepath.Join(home, "Library", "Containers", "com.docker.docker", "Data", "vms", "0", "data", "Docker.raw"), "Docker images, containers and volumes", "Docker", "docker system df", "Use Docker Desktop, or docker system prune, to remove what you no longer need")
	}
	if runtime.GOOS != "windows" {
		if _, err := os.ReadDir("/var/lib/docker"); err == nil {
			info("/var/lib/docker", "Docker images, containers and volumes", "Docker", "docker system df", "Use docker system prune to remove what you no longer need")
		}
	}
	return out
}

var pyVer = regexp.MustCompile(`(?i)python(\d)\.?(\d+)`)

func pythonLabel(p string) string {
	m := pyVer.FindAllStringSubmatch(p, -1)
	if len(m) == 0 {
		return "Python"
	}
	last := m[len(m)-1]
	return "Python " + last[1] + "." + last[2]
}
