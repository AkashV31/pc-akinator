package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
)

// huggingFace lists each repository in the Hugging Face cache separately.
func huggingFace(cache string) []*model.Item {
	hfHome := system.EnvPath("HF_HOME", filepath.Join(cache, "huggingface"))
	hub := system.EnvPath("HF_HUB_CACHE", system.EnvPath("HUGGINGFACE_HUB_CACHE", filepath.Join(hfHome, "hub")))
	var out []*model.Item
	for _, d := range system.Subdirs(hub) {
		parts := strings.Split(filepath.Base(d), "--")
		if len(parts) < 2 || (parts[0] != "models" && parts[0] != "datasets" && parts[0] != "spaces") {
			continue
		}
		id := strings.Join(parts[1:], "/")
		src := map[string]string{"models": "Hugging Face", "datasets": "Hugging Face dataset", "spaces": "Hugging Face space"}[parts[0]]
		out = append(out, &model.Item{Path: d, Name: id, Source: src, Category: model.CatModels, Safety: model.SafeEasy, Via: model.ViaFiles,
			Restore: "Downloads again the next time your code loads it", Needle: hfNeedles(id)})
	}
	for _, sub := range []string{"datasets", "xet", "assets", "modules"} {
		p := filepath.Join(hfHome, sub)
		if sub == "datasets" {
			p = system.EnvPath("HF_DATASETS_CACHE", p)
		}
		if system.IsDir(p) {
			safety := model.SafeEasy
			if os.Getenv("HF_DATASETS_CACHE") != "" && sub == "datasets" {
				safety = model.SafeCareful // a folder the user chose may hold other files too
			}
			out = append(out, &model.Item{Path: p, Name: "Hugging Face " + sub + " cache", Source: "Hugging Face", Category: model.CatModels, Safety: safety, Via: model.ViaFiles,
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
func ollama(home string) []*model.Item {
	dirs := []string{system.EnvPath("OLLAMA_MODELS", filepath.Join(home, ".ollama", "models"))}
	if runtime.GOOS == "linux" {
		dirs = append(dirs, "/usr/share/ollama/.ollama/models")
	}
	var out []*model.Item
	for _, dir := range dirs {
		seen := map[string]bool{}
		for _, m := range system.Glob(dir, "manifests", "*", "*", "*", "*") {
			raw, err := system.ReadSmall(m)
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
			it := &model.Item{Path: m, Name: name + ":" + p[3], Source: "Ollama", Category: model.CatModels, Safety: model.SafeEasy, Via: model.ViaOllama,
				Restore: "ollama pull " + name + ":" + p[3], Needle: []string{name + ":" + p[3]}, Weak: true}
			if p[3] == "latest" {
				it.Needle = append(it.Needle, name)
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
					it.Blobs = append(it.Blobs, p)
				}
			}
			out = append(out, it)
		}
	}
	return out
}

var digestForm = regexp.MustCompile(`^sha256:[0-9A-Za-z]+$`)

// blobPath is where Ollama keeps a layer. The digest comes from a file, so
// anything that isn't a plain hash is ignored.
func blobPath(dir, digest string) string {
	if !digestForm.MatchString(digest) {
		return ""
	}
	return filepath.Join(dir, "blobs", strings.Replace(digest, ":", "-", 1))
}
