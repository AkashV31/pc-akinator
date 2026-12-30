package scanner

import (
	"path/filepath"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

func hasRequirements(dir string, p *model.Project) bool {
	for _, d := range []string{dir, projectPath(p)} {
		if d == "" {
			continue
		}
		for _, f := range []string{"requirements.txt", "pyproject.toml", "Pipfile", "setup.py", "uv.lock"} {
			if system.IsFile(filepath.Join(d, f)) {
				return true
			}
		}
	}
	return false
}

func SitePackages(env string) string {
	if p := filepath.Join(env, "Lib", "site-packages"); system.IsDir(p) {
		return p
	}
	for _, p := range system.Glob(env, "lib", "python3*", "site-packages") {
		return p
	}
	return ""
}

func venvItem(dir, proj string, listed bool) *model.Item {
	it := &model.Item{Path: dir, Name: filepath.Base(dir), Source: "Python environment", Category: model.CatEnvs, Safety: model.SafeEasy, Via: model.ViaFiles, Marker: "pyvenv.cfg",
		Inside: SitePackages(dir), Restore: "Create it again with python -m venv, then install from your project's requirements. Versions can differ, so PC Akinator also saves the exact package list in History"}
	if !listed {
		it.Safety = model.SafeCareful
		it.Restore = "No requirements file was found. PC Akinator saves the package list in History when you remove it"
	}
	return it
}

func condaItems(dir string) []*model.Item {
	envItem := func(p string) *model.Item {
		name := filepath.Base(p)
		return &model.Item{Path: p, Name: name, Source: "Conda environment", Category: model.CatEnvs, Safety: model.SafeCareful, Via: model.ViaFiles, Marker: "conda-meta", Inside: SitePackages(p),
			Needle: []string{"conda activate " + name, "name: " + name}, Restore: "PC Akinator saves the package list in History when you remove it"}
	}
	pkgs, envs := filepath.Join(dir, "pkgs"), filepath.Join(dir, "envs")
	if !system.IsDir(pkgs) && !system.IsDir(filepath.Join(dir, "condabin")) {
		return []*model.Item{envItem(dir)}
	}
	out := []*model.Item{{Path: dir, Name: "Conda itself (base)", Source: "Conda", Category: model.CatSystem, Safety: model.SafeInfo, Skip: []string{pkgs, envs},
		Inside: SitePackages(dir), Restore: "Remove it through the Conda uninstaller if you no longer use Conda"}}
	if system.IsDir(pkgs) {
		out = append(out, &model.Item{Path: pkgs, Name: "Conda package cache", Source: "Conda", Category: model.CatCache, Safety: model.SafeEasy, Via: model.ViaFiles,
			Restore: "Fills up again as you install packages. Installed environments keep working"})
	}
	for _, p := range system.Subdirs(envs) {
		if system.IsDir(filepath.Join(p, "conda-meta")) {
			out = append(out, envItem(p))
		}
	}
	return out
}
