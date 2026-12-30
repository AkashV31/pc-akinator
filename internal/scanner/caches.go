package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// knownCaches finds the shared places tools download to outside your projects.
func knownCaches() []*model.Item {
	home := system.HomeDir()
	win := runtime.GOOS == "windows"
	cache := system.EnvPath("XDG_CACHE_HOME", filepath.Join(home, ".cache")) // HF, torch and whisper use this on Windows too
	local := system.EnvPath("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	roaming := system.EnvPath("APPDATA", filepath.Join(home, "AppData", "Roaming"))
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
	var items []*model.Item
	add := func(it *model.Item) {
		if it.Via == "" {
			it.Via = model.ViaFiles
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
				add(&model.Item{Path: p, Name: filepath.ToSlash(rel), Source: source, Category: model.CatModels, Safety: model.SafeEasy,
					Restore: restore, Needle: modelNeedles(e.Name())})
			}
		}
		walk(dir, depth)
	}
	torch := system.EnvPath("TORCH_HOME", filepath.Join(cache, "torch"))
	each(filepath.Join(torch, "hub", "checkpoints"), "PyTorch Hub", "Downloads again the next time your code loads it", 1)
	for _, d := range system.Subdirs(filepath.Join(torch, "hub")) {
		if filepath.Base(d) != "checkpoints" {
			add(&model.Item{Path: d, Name: filepath.Base(d), Source: "PyTorch Hub", Category: model.CatModels, Safety: model.SafeEasy, Restore: "Downloads again the next time your code loads it"})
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
		add(&model.Item{Path: p, Name: "NLTK data", Source: "NLTK", Category: model.CatModels, Safety: model.SafeEasy, Restore: "nltk.download(...) fetches it again", Needle: []string{"nltk"}})
	}
	add(&model.Item{Path: filepath.Join(home, "scikit_learn_data"), Name: "scikit-learn datasets", Source: "scikit-learn", Category: model.CatModels, Safety: model.SafeEasy, Restore: "Downloads again the next time your code loads it"})

	tool := func(name, restore string, paths ...string) {
		seen := map[string]bool{}
		for _, p := range paths {
			if p != "" && !seen[p] {
				seen[p] = true
				add(&model.Item{Path: p, Name: name, Source: strings.TrimSuffix(name, " cache"), Category: model.CatCache, Safety: model.SafeEasy, Restore: restore})
			}
		}
	}
	again := "Fills up again as you install packages. Installed projects keep working"
	tool("pip cache", again, append(system.Glob(local, "Packages", "PythonSoftwareFoundation.Python.*", "LocalCache", "Local", "pip", "cache"),
		system.EnvPath("PIP_CACHE_DIR", pick(filepath.Join(local, "pip", "cache"), filepath.Join(cache, "pip"), library, "pip")))...)
	tool("uv cache", again, system.EnvPath("UV_CACHE_DIR", pick(filepath.Join(local, "uv", "cache"), filepath.Join(cache, "uv"))))
	// Poetry keeps virtual environments beside its cache, so list the two parts separately.
	poetry := system.EnvPath("POETRY_CACHE_DIR", pick(filepath.Join(local, "pypoetry", "Cache"), filepath.Join(cache, "pypoetry"), library, "pypoetry"))
	tool("Poetry cache", again, filepath.Join(poetry, "cache"), filepath.Join(poetry, "artifacts"))
	shared := append(system.Subdirs(filepath.Join(poetry, "virtualenvs")), system.Subdirs(filepath.Join(home, ".virtualenvs"))...)
	for _, d := range append(shared, system.Subdirs(filepath.Join(home, ".local", "share", "virtualenvs"))...) {
		if system.IsFile(filepath.Join(d, "pyvenv.cfg")) {
			items = append(items, venvItem(d, "", false))
		}
	}
	bases := system.Glob(home, "*conda3")
	bases = append(bases, system.Glob(home, "miniforge3")...)
	bases = append(bases, system.Glob(home, "mambaforge")...)
	bases = append(bases, system.Glob(local, "*conda3")...)
	bases = append(bases, system.Glob(local, "miniforge3")...)
	if win {
		bases = append(bases, system.Glob(system.EnvPath("ProgramData", `C:\ProgramData`), "*conda3")...)
	} else {
		bases = append(bases, "/opt/conda")
		bases = append(bases, system.Glob("/opt", "*conda3")...)
		bases = append(bases, system.Glob("/opt/homebrew/Caskroom", "mini*", "base")...)
	}
	bases = append(bases, system.Subdirs(filepath.Join(home, ".conda", "envs"))...)
	for _, d := range bases {
		if system.IsDir(filepath.Join(d, "conda-meta")) {
			items = append(items, condaItems(d)...)
		}
	}
	tool("npm cache", again, system.EnvPath("npm_config_cache", pick(filepath.Join(local, "npm-cache"), filepath.Join(home, ".npm"))))
	tool("Yarn cache", again, system.EnvPath("YARN_CACHE_FOLDER", pick(filepath.Join(local, "Yarn", "Cache"), filepath.Join(cache, "yarn"), library, "Yarn")))
	tool("pnpm store", again+", but new installs download everything again",
		pick(filepath.Join(local, "pnpm", "store"), filepath.Join(home, ".local", "share", "pnpm", "store"), home, "Library", "pnpm", "store"))
	tool("Bun cache", again, filepath.Join(home, ".bun", "install", "cache"))
	tool("Playwright browsers", "npx playwright install (or: playwright install)", system.EnvPath("PLAYWRIGHT_BROWSERS_PATH", pick(filepath.Join(local, "ms-playwright"), filepath.Join(cache, "ms-playwright"), library, "ms-playwright")))
	tool("Puppeteer browsers", "npx puppeteer browsers install", filepath.Join(cache, "puppeteer"))
	tool("Selenium drivers", "Downloads again the next time Selenium runs", filepath.Join(cache, "selenium"))
	tool("Electron cache", again, pick(filepath.Join(local, "electron", "Cache"), filepath.Join(cache, "electron"), library, "electron"))
	tool("Cargo registry", "Downloads again on the next cargo build", filepath.Join(system.EnvPath("CARGO_HOME", filepath.Join(home, ".cargo")), "registry"))
	tool("Go build cache", "Rebuilt on the next go build", system.EnvPath("GOCACHE", pick(filepath.Join(local, "go-build"), filepath.Join(cache, "go-build"), library, "go-build")))
	tool("Go modules", "Downloads again on the next go build", system.EnvPath("GOMODCACHE", filepath.Join(home, "go", "pkg", "mod")))
	tool("Gradle cache", "Downloads again on the next Gradle build", filepath.Join(system.EnvPath("GRADLE_USER_HOME", filepath.Join(home, ".gradle")), "caches"))
	tool("Maven repository", "Downloads again on the next Maven build. Anything you installed only locally with mvn install must be rebuilt", filepath.Join(home, ".m2", "repository"))
	tool("NuGet packages", "dotnet restore", system.EnvPath("NUGET_PACKAGES", filepath.Join(home, ".nuget", "packages")))

	if mac {
		tool("Homebrew downloads", "Downloads again when you install something", filepath.Join(library, "Homebrew"))
		tool("CocoaPods cache", "Downloads again on the next pod install", filepath.Join(library, "CocoaPods"))
		tool("Swift packages", "Downloads again on the next build", filepath.Join(library, "org.swift.swiftpm"))
	}

	items = append(items, reportOnly(home, local, roaming)...)
	return items
}
