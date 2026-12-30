package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var skipNames = map[string]bool{
	"appdata": true, "application data": true, "windows": true, "program files": true, "program files (x86)": true,
	"programdata": true, "$recycle.bin": true, "system volume information": true, "recovery": true, "$windows.~bt": true,
	"site-packages": true, "virtualbox vms": true,
}

var projectFiles = map[string]bool{
	"package.json": true, "requirements.txt": true, "pyproject.toml": true, "pipfile": true, "setup.py": true, "environment.yml": true,
	"environment.yaml": true, "cargo.toml": true, "go.mod": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true,
	"docker-compose.yml": true, "dockerfile": true, "claude.md": true, "pubspec.yaml": true, "composer.json": true, "uv.lock": true,
}

var textExt = map[string]int64{
	".py": 2 << 20, ".ipynb": 12 << 20, ".js": 1 << 20, ".mjs": 1 << 20, ".ts": 1 << 20, ".tsx": 1 << 20, ".jsx": 1 << 20,
	".json": 1 << 20, ".yaml": 1 << 20, ".yml": 1 << 20, ".toml": 1 << 20, ".md": 1 << 20, ".txt": 256 << 10, ".sh": 1 << 20,
	".ps1": 1 << 20, ".bat": 1 << 20, ".go": 1 << 20, ".rs": 1 << 20, ".java": 1 << 20, ".cs": 1 << 20, ".cpp": 1 << 20, ".env": 64 << 10,
	".cfg": 256 << 10, ".ini": 256 << 10, ".html": 1 << 20, ".r": 1 << 20,
}

var modelExt = map[string]bool{
	".safetensors": true, ".gguf": true, ".ggml": true, ".ckpt": true, ".pt": true, ".pth": true, ".onnx": true, ".keras": true,
	".h5": true, ".tflite": true, ".caffemodel": true, ".pkl": true, ".joblib": true, ".pb": true, ".bin": true, ".engine": true,
}

var dataExt = map[string]bool{
	".csv": true, ".parquet": true, ".arrow": true, ".jsonl": true, ".npy": true, ".npz": true, ".hdf5": true, ".tfrecord": true,
	".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".7z": true, ".feather": true, ".tsv": true, ".tif": true, ".tiff": true, ".nc": true,
}

// Folders that a tool rebuilds, with the file beside them that proves which tool.
var buildDirs = map[string]struct{ source, beside, restore string }{
	".next":         {"Next.js build", "package.json", "Rebuilt by next dev or next build"},
	".nuxt":         {"Nuxt build", "package.json", "Rebuilt by nuxt dev"},
	".svelte-kit":   {"SvelteKit build", "package.json", "Rebuilt by vite dev"},
	".turbo":        {"Turborepo cache", "package.json", "Rebuilt on the next build"},
	".parcel-cache": {"Parcel cache", "package.json", "Rebuilt on the next build"},
	".angular":      {"Angular cache", "package.json", "Rebuilt on the next build"},
	"target":        {"Rust build", "Cargo.toml", "Rebuilt by cargo build"},
	".gradle":       {"Gradle build", "", "Rebuilt by Gradle"},
	".dart_tool":    {"Flutter build", "pubspec.yaml", "Rebuilt by flutter pub get"},
	".mypy_cache":   {"mypy cache", "", "Rebuilt by mypy"},
	".ruff_cache":   {"Ruff cache", "", "Rebuilt by Ruff"},
	".pytest_cache": {"pytest cache", "", "Rebuilt by pytest"},
	".tox":          {"tox environments", "", "Rebuilt by tox"},
	".nox":          {"nox environments", "", "Rebuilt by nox"},
}

// walk looks for projects under a folder. proj is the project we are inside.
func (s *scanner) walk(dir string, proj *Project, depth int) {
	if s.stopFlag.Load() || depth > 14 || s.visited[key(dir)] || s.known[key(dir)] {
		return
	}
	s.visited[key(dir)] = true
	ents, err := os.ReadDir(dir)
	if err != nil {
		s.size.skipped.Add(1)
		return
	}
	s.folders++
	s.tell("Looking for projects", dir)

	names := map[string]bool{}
	for _, e := range ents {
		names[strings.ToLower(e.Name())] = true
	}
	if names["pyvenv.cfg"] {
		s.add(venvItem(dir, projectPath(proj), hasRequirements(filepath.Dir(dir), proj)), proj)
		return
	}
	if names["conda-meta"] {
		for _, it := range condaItems(dir) {
			s.add(it, proj)
		}
		return
	}

	// Decide whether this folder is a project, or a folder full of projects.
	inherit := proj
	if !s.noProj[key(dir)] && (names[".git"] || proj == nil && looksLikeProject(names)) {
		proj = s.projects[dir]
		if proj == nil {
			proj = &Project{Path: dir, Name: filepath.Base(dir)}
			s.projects[dir] = proj
		}
		inherit = proj
		if !names[".git"] && childProjects(dir, ents) >= 3 {
			inherit = nil
		}
	}

	for _, e := range ents {
		name, low := e.Name(), strings.ToLower(e.Name())
		path := filepath.Join(dir, name)
		if !e.IsDir() {
			if e.Type().IsRegular() || runtime.GOOS == "windows" && e.Type()&os.ModeSymlink == 0 {
				s.looseFile(e, path, proj)
			}
			continue
		}
		if low == "node_modules" {
			it := &Item{Path: path, Name: "node_modules", Source: "npm packages", Category: CatNode, Safety: SafeEasy, inside: path, Restore: nodeInstall(names)}
			if !names["package.json"] {
				it.Safety, it.Restore = SafeCareful, "There is no package.json beside it, so it can't be reinstalled automatically"
			}
			s.add(it, proj)
			continue
		}
		if strings.HasPrefix(low, "models--") || strings.HasPrefix(low, "datasets--") {
			s.add(&Item{Path: path, Name: strings.Join(strings.Split(name, "--")[1:], "/"), Source: "Hugging Face", Category: CatModels, Safety: SafeEasy,
				Restore: "Downloads again the next time your code loads it"}, proj)
			continue
		}
		if b, ok := buildDirs[low]; ok && (b.beside == "" || names[strings.ToLower(b.beside)]) && proj != nil {
			s.add(&Item{Path: path, Name: name, Source: b.source, Category: CatBuild, Safety: SafeEasy, Restore: b.restore}, proj)
			continue
		}
		if dir == "/" && (low == "proc" || low == "sys" || low == "dev" || low == "run") {
			continue
		}
		if runtime.GOOS == "darwin" && macPrivate(dir, low) {
			continue
		}
		if skipNames[low] || strings.HasPrefix(low, ".") && !isFile(filepath.Join(path, "pyvenv.cfg")) {
			continue
		}
		s.walk(path, inherit, depth+1)
	}
}

// macPrivate leaves out the home Library, which other rules cover, and folders
// that macOS shows as one file: programs and photo, music and film libraries.
func macPrivate(dir, low string) bool {
	switch filepath.Ext(low) {
	case ".app", ".photoslibrary", ".musiclibrary", ".tvlibrary", ".imovielibrary", ".fcpbundle", ".logicx", ".band":
		return true
	}
	return low == "library" && key(dir) == key(homeDir()) || dir == "/" && (low == "system" || low == "library" || low == "applications" || low == "private" || low == "volumes")
}

func (s *scanner) looseFile(e os.DirEntry, path string, proj *Project) {
	ext := strings.ToLower(filepath.Ext(path))
	if strings.HasPrefix(e.Name(), ".env") {
		ext = ".env"
	}
	limit, text := textExt[ext]
	if !text && !modelExt[ext] && !dataExt[ext] {
		return
	}
	fi, err := e.Info()
	if err != nil || cloudOnly(fi) {
		return
	}
	if text {
		if proj == nil {
			return
		}
		low := strings.ToLower(e.Name())
		if !strings.Contains(low, "lock") && fi.ModTime().After(proj.LastActive) && fi.ModTime().Before(time.Now().Add(time.Hour)) {
			proj.LastActive = fi.ModTime()
		}
		if fi.Size() <= limit {
			s.texts <- textFile{path, proj}
		}
		return
	}
	const MB = 1 << 20
	switch {
	case modelExt[ext] && fi.Size() >= 20*MB && (proj != nil || ext != ".bin" && ext != ".pkl" && ext != ".pb"):
		s.add(&Item{Path: path, Name: e.Name(), Source: "Model file", Category: CatModels, Safety: SafeCareful,
			Restore: "It may be your own trained model. Check where it came from before removing it"}, proj)
	case dataExt[ext] && fi.Size() >= 100*MB && proj != nil:
		s.add(&Item{Path: path, Name: e.Name(), Source: "Large data file", Category: CatModels, Safety: SafeCareful,
			Restore: "It may be your own data. Check where it came from before removing it"}, proj)
	}
}

func projectPath(p *Project) string {
	if p == nil {
		return ""
	}
	return p.Path
}

func looksLikeProject(names map[string]bool) bool {
	for n := range names {
		if projectFiles[n] || strings.HasSuffix(n, ".ipynb") || strings.HasSuffix(n, ".py") || n == ".venv" || n == "venv" || n == "node_modules" {
			return true
		}
	}
	return false
}

func childProjects(dir string, ents []os.DirEntry) int {
	n := 0
	for _, e := range ents {
		low := strings.ToLower(e.Name())
		if !e.IsDir() || strings.HasPrefix(low, ".") || low == "node_modules" || low == "venv" || low == "env" {
			continue
		}
		sub, _ := os.ReadDir(filepath.Join(dir, e.Name()))
		for _, f := range sub {
			if l := strings.ToLower(f.Name()); projectFiles[l] || l == ".git" {
				n++
				break
			}
		}
	}
	return n
}

func hasRequirements(dir string, p *Project) bool {
	for _, d := range []string{dir, projectPath(p)} {
		if d == "" {
			continue
		}
		for _, f := range []string{"requirements.txt", "pyproject.toml", "Pipfile", "setup.py", "uv.lock"} {
			if isFile(filepath.Join(d, f)) {
				return true
			}
		}
	}
	return false
}

func sitePackages(env string) string {
	if p := filepath.Join(env, "Lib", "site-packages"); isDir(p) {
		return p
	}
	for _, p := range glob(env, "lib", "python3*", "site-packages") {
		return p
	}
	return ""
}

func venvItem(dir, proj string, listed bool) *Item {
	it := &Item{Path: dir, Name: filepath.Base(dir), Source: "Python environment", Category: CatEnvs, Safety: SafeEasy, Via: viaFiles, Marker: "pyvenv.cfg",
		inside: sitePackages(dir), Restore: "Create it again with python -m venv, then install from your project's requirements. Versions can differ, so PC Akinator also saves the exact package list in History"}
	if !listed {
		it.Safety = SafeCareful
		it.Restore = "No requirements file was found. PC Akinator saves the package list in History when you remove it"
	}
	return it
}

func condaItems(dir string) []*Item {
	envItem := func(p string) *Item {
		name := filepath.Base(p)
		return &Item{Path: p, Name: name, Source: "Conda environment", Category: CatEnvs, Safety: SafeCareful, Via: viaFiles, Marker: "conda-meta", inside: sitePackages(p),
			needle: []string{"conda activate " + name, "name: " + name}, Restore: "PC Akinator saves the package list in History when you remove it"}
	}
	pkgs, envs := filepath.Join(dir, "pkgs"), filepath.Join(dir, "envs")
	if !isDir(pkgs) && !isDir(filepath.Join(dir, "condabin")) {
		return []*Item{envItem(dir)}
	}
	out := []*Item{{Path: dir, Name: "Conda itself (base)", Source: "Conda", Category: CatSystem, Safety: SafeInfo, skip: []string{pkgs, envs},
		inside: sitePackages(dir), Restore: "Remove it through the Conda uninstaller if you no longer use Conda"}}
	if isDir(pkgs) {
		out = append(out, &Item{Path: pkgs, Name: "Conda package cache", Source: "Conda", Category: CatCache, Safety: SafeEasy, Via: viaFiles,
			Restore: "Fills up again as you install packages. Installed environments keep working"})
	}
	for _, p := range subdirs(envs) {
		if isDir(filepath.Join(p, "conda-meta")) {
			out = append(out, envItem(p))
		}
	}
	return out
}

func nodeInstall(names map[string]bool) string {
	switch {
	case names["pnpm-lock.yaml"]:
		return "pnpm install"
	case names["yarn.lock"]:
		return "yarn install"
	case names["bun.lockb"] || names["bun.lock"]:
		return "bun install"
	}
	return "npm install"
}
