package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

func homeDir() string { h, _ := os.UserHomeDir(); return h }

// localPath reports whether a path that was read from a file or a label is on
// this computer. On Windows, just looking at \\server\share sends the user's
// sign-in to that server.
func localPath(p string) bool {
	if runtime.GOOS == "windows" {
		return driveLetter(p)
	}
	return filepath.IsAbs(p)
}

func driveLetter(p string) bool {
	return len(p) > 2 && (p[0]|32 >= 'a' && p[0]|32 <= 'z') && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// readSmall reads a settings file, but nothing huge and nothing that isn't a file.
func readSmall(p string) ([]byte, error) {
	if fi, err := os.Stat(p); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() || fi.Size() > 8<<20 {
		return nil, errors.New("not a settings file")
	}
	return os.ReadFile(p)
}

func isDir(p string) bool  { fi, err := os.Stat(p); return err == nil && fi.IsDir() }
func isFile(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Mode().IsRegular() }

func env(name, fallback string) string {
	if v := os.Getenv(name); filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return fallback
}

func subdirs(p string) []string {
	var out []string
	ents, _ := os.ReadDir(p)
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, filepath.Join(p, e.Name()))
		}
	}
	return out
}

func glob(parts ...string) []string { m, _ := filepath.Glob(filepath.Join(parts...)); return m }

// knownCaches finds the shared places tools download to outside your projects.
func knownCaches() []*Item {
	home := homeDir()
	win := runtime.GOOS == "windows"
	cache := env("XDG_CACHE_HOME", filepath.Join(home, ".cache")) // HF, torch and whisper use this on Windows too
	local := env("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	roaming := env("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	mac := runtime.GOOS == "darwin"
	library := filepath.Join(home, "Library", "Caches")
	// pick takes the place on Windows, on Linux, and on a Mac where that differs from Linux.
	pick := func(w, u string, m ...string) string {
		if win {
			return w
		}
		if mac && len(m) > 0 {
			return filepath.Join(m...)
		}
		return u
	}
	var items []*Item
	add := func(it *Item) {
		if it.Via == "" {
			it.Via = viaFiles
		}
		if _, err := os.Lstat(it.Path); err == nil {
			items = append(items, it)
		}
	}

	items = append(items, huggingFace(cache)...)
	items = append(items, ollama(home)...)

	// Folders where each entry is a separate model.
	each := func(dir, source, restore string, depth int) {
		var walk func(string, int)
		walk = func(d string, left int) {
			ents, _ := os.ReadDir(d)
			for _, e := range ents {
				p := filepath.Join(d, e.Name())
				if strings.HasPrefix(e.Name(), ".") {
					continue
				}
				if e.IsDir() && left > 1 {
					walk(p, left-1)
					continue
				}
				if !e.IsDir() {
					if fi, err := e.Info(); err != nil || fi.Size() < 1<<20 {
						continue
					}
				}
				rel, _ := filepath.Rel(dir, p)
				add(&Item{Path: p, Name: filepath.ToSlash(rel), Source: source, Category: CatModels, Safety: SafeEasy,
					Restore: restore, needle: modelNeedles(e.Name())})
			}
		}
		walk(dir, depth)
	}
	torch := env("TORCH_HOME", filepath.Join(cache, "torch"))
	each(filepath.Join(torch, "hub", "checkpoints"), "PyTorch Hub", "Downloads again the next time your code loads it", 1)
	for _, d := range subdirs(filepath.Join(torch, "hub")) {
		if filepath.Base(d) != "checkpoints" {
			add(&Item{Path: d, Name: filepath.Base(d), Source: "PyTorch Hub", Category: CatModels, Safety: SafeEasy, Restore: "Downloads again the next time your code loads it"})
		}
	}
	each(filepath.Join(torch, "sentence_transformers"), "Sentence Transformers", "Downloads again the next time your code loads it", 1)
	each(filepath.Join(cache, "whisper"), "Whisper", "Downloads again the next time Whisper runs", 1)
	each(filepath.Join(home, ".keras", "models"), "Keras", "Downloads again the next time your code loads it", 1)
	each(filepath.Join(home, ".keras", "datasets"), "Keras datasets", "Downloads again the next time your code loads it", 1)
	each(filepath.Join(home, ".lmstudio", "models"), "LM Studio", "Download it again inside LM Studio", 2)
	each(filepath.Join(cache, "lm-studio", "models"), "LM Studio", "Download it again inside LM Studio", 2)
	each(pick(filepath.Join(local, "nomic.ai", "GPT4All"), filepath.Join(home, ".local", "share", "nomic.ai", "GPT4All"), home, "Library", "Application Support", "nomic.ai", "GPT4All"), "GPT4All", "Download it again inside GPT4All", 1)
	each(filepath.Join(home, ".insightface", "models"), "InsightFace", "Downloads again the next time your code loads it", 1)
	each(filepath.Join(home, ".EasyOCR", "model"), "EasyOCR", "Downloads again the next time your code loads it", 1)
	each(filepath.Join(home, ".u2net"), "rembg", "Downloads again the next time your code loads it", 1)
	each(filepath.Join(cache, "kagglehub", "models"), "Kaggle", "Downloads again the next time your code loads it", 2)
	each(filepath.Join(cache, "kagglehub", "datasets"), "Kaggle datasets", "Downloads again the next time your code loads it", 2)
	for _, p := range []string{filepath.Join(home, "nltk_data"), filepath.Join(roaming, "nltk_data")} {
		add(&Item{Path: p, Name: "NLTK data", Source: "NLTK", Category: CatModels, Safety: SafeEasy, Restore: "nltk.download(...) fetches it again", needle: []string{"nltk"}})
	}
	add(&Item{Path: filepath.Join(home, "scikit_learn_data"), Name: "scikit-learn datasets", Source: "scikit-learn", Category: CatModels, Safety: SafeEasy, Restore: "Downloads again the next time your code loads it"})

	tool := func(name, restore string, paths ...string) {
		seen := map[string]bool{}
		for _, p := range paths {
			if p != "" && !seen[p] {
				seen[p] = true
				add(&Item{Path: p, Name: name, Source: strings.TrimSuffix(name, " cache"), Category: CatCache, Safety: SafeEasy, Restore: restore})
			}
		}
	}
	again := "Fills up again as you install packages. Installed projects keep working"
	tool("pip cache", again, append(glob(local, "Packages", "PythonSoftwareFoundation.Python.*", "LocalCache", "Local", "pip", "cache"),
		env("PIP_CACHE_DIR", pick(filepath.Join(local, "pip", "cache"), filepath.Join(cache, "pip"), library, "pip")))...)
	tool("uv cache", again, env("UV_CACHE_DIR", pick(filepath.Join(local, "uv", "cache"), filepath.Join(cache, "uv"))))
	// Poetry keeps virtual environments beside its cache, so list the two parts separately.
	poetry := env("POETRY_CACHE_DIR", pick(filepath.Join(local, "pypoetry", "Cache"), filepath.Join(cache, "pypoetry"), library, "pypoetry"))
	tool("Poetry cache", again, filepath.Join(poetry, "cache"), filepath.Join(poetry, "artifacts"))
	shared := append(subdirs(filepath.Join(poetry, "virtualenvs")), subdirs(filepath.Join(home, ".virtualenvs"))...)
	for _, d := range append(shared, subdirs(filepath.Join(home, ".local", "share", "virtualenvs"))...) {
		if isFile(filepath.Join(d, "pyvenv.cfg")) {
			items = append(items, venvItem(d, "", false))
		}
	}
	bases := glob(home, "*conda3")
	bases = append(bases, glob(home, "miniforge3")...)
	bases = append(bases, glob(home, "mambaforge")...)
	bases = append(bases, glob(local, "*conda3")...)
	bases = append(bases, glob(local, "miniforge3")...)
	if win {
		bases = append(bases, glob(env("ProgramData", `C:\ProgramData`), "*conda3")...)
	} else {
		bases = append(bases, "/opt/conda")
		bases = append(bases, glob("/opt", "*conda3")...)
		bases = append(bases, glob("/opt/homebrew/Caskroom", "mini*", "base")...)
	}
	bases = append(bases, subdirs(filepath.Join(home, ".conda", "envs"))...)
	for _, d := range bases {
		if isDir(filepath.Join(d, "conda-meta")) {
			items = append(items, condaItems(d)...)
		}
	}
	tool("npm cache", again, env("npm_config_cache", pick(filepath.Join(local, "npm-cache"), filepath.Join(home, ".npm"))))
	tool("Yarn cache", again, env("YARN_CACHE_FOLDER", pick(filepath.Join(local, "Yarn", "Cache"), filepath.Join(cache, "yarn"), library, "Yarn")))
	tool("pnpm store", again+", but new installs download everything again",
		pick(filepath.Join(local, "pnpm", "store"), filepath.Join(home, ".local", "share", "pnpm", "store"), home, "Library", "pnpm", "store"))
	tool("Bun cache", again, filepath.Join(home, ".bun", "install", "cache"))
	tool("Playwright browsers", "npx playwright install (or: playwright install)", env("PLAYWRIGHT_BROWSERS_PATH", pick(filepath.Join(local, "ms-playwright"), filepath.Join(cache, "ms-playwright"), library, "ms-playwright")))
	tool("Puppeteer browsers", "npx puppeteer browsers install", filepath.Join(cache, "puppeteer"))
	tool("Selenium drivers", "Downloads again the next time Selenium runs", filepath.Join(cache, "selenium"))
	tool("Electron cache", again, pick(filepath.Join(local, "electron", "Cache"), filepath.Join(cache, "electron"), library, "electron"))
	tool("Cargo registry", "Downloads again on the next cargo build", filepath.Join(env("CARGO_HOME", filepath.Join(home, ".cargo")), "registry"))
	tool("Go build cache", "Rebuilt on the next go build", env("GOCACHE", pick(filepath.Join(local, "go-build"), filepath.Join(cache, "go-build"), library, "go-build")))
	tool("Go modules", "Downloads again on the next go build", env("GOMODCACHE", filepath.Join(home, "go", "pkg", "mod")))
	tool("Gradle cache", "Downloads again on the next Gradle build", filepath.Join(env("GRADLE_USER_HOME", filepath.Join(home, ".gradle")), "caches"))
	tool("Maven repository", "Downloads again on the next Maven build. Anything you installed only locally with mvn install must be rebuilt", filepath.Join(home, ".m2", "repository"))
	tool("NuGet packages", "dotnet restore", env("NUGET_PACKAGES", filepath.Join(home, ".nuget", "packages")))

	if mac {
		tool("Homebrew downloads", "Downloads again when you install something", filepath.Join(library, "Homebrew"))
		tool("CocoaPods cache", "Downloads again on the next pod install", filepath.Join(library, "CocoaPods"))
		tool("Swift packages", "Downloads again on the next build", filepath.Join(library, "org.swift.swiftpm"))
	}

	items = append(items, reportOnly(home, local, roaming)...)
	return items
}

// huggingFace lists each repository in the Hugging Face cache separately.
func huggingFace(cache string) []*Item {
	hfHome := env("HF_HOME", filepath.Join(cache, "huggingface"))
	hub := env("HF_HUB_CACHE", env("HUGGINGFACE_HUB_CACHE", filepath.Join(hfHome, "hub")))
	var out []*Item
	for _, d := range subdirs(hub) {
		parts := strings.Split(filepath.Base(d), "--")
		if len(parts) < 2 || (parts[0] != "models" && parts[0] != "datasets" && parts[0] != "spaces") {
			continue
		}
		id := strings.Join(parts[1:], "/")
		src := map[string]string{"models": "Hugging Face", "datasets": "Hugging Face dataset", "spaces": "Hugging Face space"}[parts[0]]
		out = append(out, &Item{Path: d, Name: id, Source: src, Category: CatModels, Safety: SafeEasy, Via: viaFiles,
			Restore: "Downloads again the next time your code loads it", needle: hfNeedles(id)})
	}
	for _, sub := range []string{"datasets", "xet", "assets", "modules"} {
		p := filepath.Join(hfHome, sub)
		if sub == "datasets" {
			p = env("HF_DATASETS_CACHE", p)
		}
		if isDir(p) {
			safety := SafeEasy
			if os.Getenv("HF_DATASETS_CACHE") != "" && sub == "datasets" {
				safety = SafeCareful // a folder the user chose may hold other files too
			}
			out = append(out, &Item{Path: p, Name: "Hugging Face " + sub + " cache", Source: "Hugging Face", Category: CatModels, Safety: safety, Via: viaFiles,
				Restore: "Rebuilt or downloaded again when needed"})
		}
	}
	return out
}

func hfNeedles(id string) []string {
	n := []string{id}
	// sentence-transformers models are normally loaded without the owner.
	if name, ok := strings.CutPrefix(id, "sentence-transformers/"); ok {
		n = append(n, name)
	}
	return n
}

var hashSuffix = regexp.MustCompile(`-[0-9a-f]{8,}$`)

func modelNeedles(file string) []string {
	base := file
	for _, ext := range []string{".gz", ".tar", ".pth", ".pt", ".h5", ".onnx", ".gguf", ".bin", ".npz", ".keras", ".zip"} {
		base = strings.TrimSuffix(base, ext)
	}
	base = hashSuffix.ReplaceAllString(base, "")
	if len(base) < 6 { // names such as "base" or "small" match far too much
		return nil
	}
	return []string{base}
}

// ollama reads Ollama's manifests. Models share layers, so each is shown with
// its full size and removed through Ollama itself.
func ollama(home string) []*Item {
	dirs := []string{env("OLLAMA_MODELS", filepath.Join(home, ".ollama", "models"))}
	if runtime.GOOS == "linux" {
		dirs = append(dirs, "/usr/share/ollama/.ollama/models")
	}
	var out []*Item
	for _, dir := range dirs {
		seen := map[string]bool{}
		for _, m := range glob(dir, "manifests", "*", "*", "*", "*") {
			raw, err := readSmall(m)
			if err != nil {
				continue
			}
			var mf struct {
				Config struct {
					Digest string
					Size   int64
				}
				Layers []struct {
					Digest string
					Size   int64
				}
			}
			if json.Unmarshal(raw, &mf) != nil {
				continue
			}
			rel, _ := filepath.Rel(filepath.Join(dir, "manifests"), m)
			p := strings.Split(filepath.ToSlash(rel), "/")
			name := p[2]
			if p[1] != "library" {
				name = p[1] + "/" + name
			}
			if p[0] != "registry.ollama.ai" {
				name = p[0] + "/" + name
			}
			it := &Item{Path: m, Name: name + ":" + p[3], Source: "Ollama", Category: CatModels, Safety: SafeEasy, Via: viaOllama,
				Restore: "ollama pull " + name + ":" + p[3], needle: []string{name + ":" + p[3]}, weak: true}
			if p[3] == "latest" {
				it.needle = append(it.needle, name)
			}
			count := func(digest string, size int64) {
				if !seen[digest] { // a shared layer is counted for the first model only
					seen[digest] = true
					it.Size += size
					it.Files++
				}
			}
			count(mf.Config.Digest, mf.Config.Size)
			for _, l := range mf.Layers {
				count(l.Digest, l.Size)
				if p := blobPath(dir, l.Digest); p != "" && l.Size >= bigFile {
					it.blobs = append(it.blobs, p)
				}
			}
			out = append(out, it)
		}
	}
	return out
}

// reportOnly covers things worth knowing about that should not be deleted as files.
func reportOnly(home, local, roaming string) []*Item {
	var out []*Item
	info := func(path, name, source, cmd, restore string) {
		if _, err := os.Lstat(path); err == nil {
			out = append(out, &Item{Path: path, Name: name, Source: source, Group: "Installed for the whole computer", Category: CatSystem, Safety: SafeInfo, Command: cmd, Restore: restore})
		}
	}
	var site []string
	mac := runtime.GOOS == "darwin"
	if runtime.GOOS == "windows" {
		site = append(site, glob(local, "Programs", "Python", "Python*", "Lib", "site-packages")...)
		site = append(site, glob(roaming, "Python", "Python*", "site-packages")...)
		site = append(site, glob(local, "Packages", "PythonSoftwareFoundation.Python.*", "LocalCache", "local-packages", "Python*", "site-packages")...)
		for _, d := range drives() {
			site = append(site, glob(d, "Python3*", "Lib", "site-packages")...)
		}
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			site = append(site, glob(pf, "Python3*", "Lib", "site-packages")...)
		}
	} else {
		site = append(site, glob(home, ".local", "lib", "python3*", "site-packages")...)
		site = append(site, glob("/usr/local/lib/python3*", "dist-packages")...)
		if mac {
			site = append(site, glob("/usr/local/lib/python3*", "site-packages")...)
			site = append(site, glob("/opt/homebrew/lib/python3*", "site-packages")...)
			site = append(site, glob("/Library/Frameworks/Python.framework/Versions/3*/lib/python3*", "site-packages")...)
			site = append(site, glob(home, "Library", "Python", "3*", "lib", "python", "site-packages")...)
		}
	}
	for _, p := range site {
		if ents, _ := os.ReadDir(p); len(ents) < 6 {
			continue // only pip itself
		}
		info(p, "Packages installed outside any project ("+pythonLabel(p)+")", "Python", "pip uninstall <package>",
			"These came from running pip install without a virtual environment, so every project shares them")
	}
	for _, p := range glob(home, ".pyenv", "versions", "*") {
		info(p, "pyenv Python "+filepath.Base(p), "pyenv", "pyenv uninstall "+filepath.Base(p), "")
	}
	npm := filepath.Join(roaming, "npm", "node_modules")
	if runtime.GOOS != "windows" {
		npm = "/usr/local/lib/node_modules"
	}
	if mac && isDir("/opt/homebrew/lib/node_modules") {
		npm = "/opt/homebrew/lib/node_modules"
	}
	info(npm, "Global npm packages", "npm", "npm uninstall -g <package>", "Command line tools installed for the whole computer")
	for _, p := range []string{filepath.Join(local, "Docker", "wsl", "disk", "docker_data.vhdx"), filepath.Join(local, "Docker", "wsl", "data", "ext4.vhdx")} {
		info(p, "Docker images, containers and volumes", "Docker", "docker system df", "Use Docker Desktop, or docker system prune, to remove what you no longer need")
	}
	for _, p := range append(glob(local, "Packages", "*", "LocalState", "ext4.vhdx"), glob(local, "wsl", "*", "ext4.vhdx")...) {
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
