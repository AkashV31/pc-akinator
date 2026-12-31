package scanner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/system"
	"github.com/AkashV31/pc-akinator/internal/testhome"
)

// Problems found on a real Windows PC.
func TestRealWorldLayouts(t *testing.T) {
	h := testhome.New(t)
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if runtime.GOOS != "windows" {
		roaming = filepath.Join(h, ".config")
	}
	// A listed file inside an app folder, and a folder whose real name differs in case.
	testhome.Put(t, 3*testhome.MB, local, "Docker", "wsl", "disk", "docker_data.vhdx")
	testhome.Put(t, 2*testhome.MB, local, "Docker", "log2", "x")
	cache := "Cache"
	if runtime.GOOS == "windows" {
		cache = "cache"
	}
	testhome.Put(t, 4*testhome.MB, h, ".codex", cache, "x")
	testhome.Put(t, 2*testhome.MB, h, ".codex", "other")
	testhome.Put(t, 5*testhome.MB, h, ".gemini", "antigravity-cli", "x")
	// Chats about folders that do not look like projects, or are gone.
	notes := filepath.Join(h, "Desktop", "Dev", "My notes (old)")
	testhome.Put(t, 1, notes, "a.docx")
	testhome.Put(t, 2*testhome.MB, h, ".claude", "projects", encodePath(notes), "s.jsonl")
	testhome.Put(t, 2*testhome.MB, h, ".claude", "projects", encodePath(filepath.Join(h, "deleted")), "s.jsonl")
	// Several folders opened together in VS Code.
	uri := func(p string) string { return "file:///" + strings.TrimPrefix(filepath.ToSlash(p), "/") }
	ws := testhome.Write(t, `{"folders":[{"path":"`+filepath.ToSlash(filepath.Join(h, "Desktop", "Dev", "web"))+`"},{"path":"../two"}]}`, h, "ws", "x.code-workspace")
	testhome.Put(t, 2*testhome.MB, roaming, "Code", "User", "workspaceStorage", "a1", "state.vscdb")
	testhome.Write(t, `{"workspace":"`+uri(ws)+`"}`, roaming, "Code", "User", "workspaceStorage", "a1", "workspace.json")

	s := scanHome(h)
	at := func(parts ...string) *model.Item {
		for _, i := range s.Items {
			if system.Key(i.Path) == system.Key(filepath.Join(parts...)) {
				return i
			}
		}
		t.Fatalf("%v not found", parts)
		return nil
	}
	if runtime.GOOS == "windows" {
		if i := at(local, "Docker"); i.Size != 2*testhome.MB {
			t.Errorf("Docker folder still counts its disk file: %d", i.Size)
		}
	}
	if i := at(h, ".codex"); i.Size != 2*testhome.MB || len(i.Parts) != 1 {
		t.Errorf("Codex: %d %v", i.Size, i.Parts)
	}
	if i := at(h, ".gemini", "antigravity-cli"); i.App != "Antigravity" {
		t.Error(i.App)
	}
	if i := at(h, ".claude", "projects", encodePath(notes)); i.Project != notes || i.Name != "My notes (old)" {
		t.Errorf("chat folder: %q %q", i.Project, i.Name)
	}
	if i := at(h, ".claude", "projects", encodePath(filepath.Join(h, "deleted"))); !strings.HasSuffix(i.Name, "(folder not found)") {
		t.Error(i.Name)
	}
	if i := at(roaming, "Code", "User", "workspaceStorage", "a1"); i.Name != "web + two" || i.ProjectName != "web" {
		t.Errorf("workspace: %q %q", i.Name, i.ProjectName)
	}
}

func scanHome(h string) *model.Scan {
	s := New(func(Progress) {})
	s.HomeOnly = true // the computer that runs the tests can hold a lot
	return s.Run([]string{h})
}

func byName(s *model.Scan, name string) *model.Item {
	for _, i := range s.Items {
		if i.Name == name {
			return i
		}
	}
	return nil
}

func TestScan(t *testing.T) {
	h := testhome.New(t)
	s := scanHome(h)
	want := func(name, project, app, safety string, size int64) *model.Item {
		i := byName(s, name)
		if i == nil {
			t.Fatalf("%s not found", name)
		}
		if i.ProjectName != project || i.App != app || i.Safety != safety || size > 0 && (i.Size < size || i.Size > size+1000) {
			t.Errorf("%s: project %q app %q safety %q size %d", name, i.ProjectName, i.App, i.Safety, i.Size)
		}
		return i
	}
	v := want(".venv", "chat app", "Python", model.SafeEasy, 3*testhome.MB)
	if len(v.Parts) != 1 || v.Parts[0].Name != "torch" {
		t.Errorf("parts %v", v.Parts)
	}
	want("mine.safetensors", "chat app", "Files in your projects", model.SafeCareful, 25*testhome.MB)
	if n := want("node_modules", "web", "Node.js", model.SafeEasy, 2*testhome.MB); n.Restore != "pnpm install" {
		t.Error(n.Restore)
	}
	want(".next", "web", "Node.js", model.SafeEasy, 2*testhome.MB)
	if u := want("org/llama-2", "", "Hugging Face", model.SafeEasy, 5*testhome.MB).UsedBy; len(u) != 1 {
		t.Errorf("used by %v", u)
	}
	if u := want("org/llama", "", "Hugging Face", model.SafeEasy, 4*testhome.MB).UsedBy; len(u) != 0 {
		t.Errorf("org/llama wrongly used by %v", u)
	}
	if c := want("chat app", "chat app", "Claude Code", model.SafeCareful, 2*testhome.MB); !c.AI {
		t.Error("Claude Code should be an AI app")
	}
	want("phi3:latest", "", "Ollama", model.SafeEasy, 3000010)
	want("newtool", "", "Other tools", model.SafeInfo, 30*testhome.MB)
	var sum int64
	for _, i := range s.Items {
		if system.Within(h, i.Path) {
			sum += i.Size
		}
	}
	if limit := int64(3+25+2+2+4+5+2+2+30)*testhome.MB + 3000010 + 2000; sum > limit {
		t.Errorf("something is counted twice: %d > %d", sum, limit)
	}
}

// Every file is counted once, whichever items it is listed under.
func TestSizesAddUp(t *testing.T) {
	h := testhome.New(t)
	const claude = ".claude"
	big := testhome.Put(t, 6*testhome.MB, h, claude, "todos", "one", "deep", "er", "still", "x")
	if err := os.Link(big, filepath.Join(h, claude, "todos", "two")); err != nil {
		t.Fatal(err)
	}
	items := scanHome(h).Items
	var sum, want int64
	seen := []os.FileInfo{}
	for _, it := range items {
		if it.Via == model.ViaOllama {
			continue
		}
		sum += it.Size
		held := slices.ContainsFunc(items, func(o *model.Item) bool { return o != it && o.Via != model.ViaOllama && system.Within(o.Path, it.Path) })
		if held {
			continue // counted with the item around it
		}
		filepath.WalkDir(it.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			fi, _ := os.Lstat(p)
			if runtime.GOOS != "windows" && slices.ContainsFunc(seen, func(o os.FileInfo) bool { return os.SameFile(o, fi) }) {
				return nil
			}
			seen = append(seen, fi)
			want += system.DiskSize(fi)
			return nil
		})
	}
	if want == 0 || sum != want {
		t.Errorf("the items add up to %d, the files to %d", sum, want)
	}
}

// Tools such as uv give each environment another name for the same files. The
// oldest item has the size, in every scan, and the others stay in the list.
func TestSharedFilesStayPut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not detected there")
	}
	h := testhome.New(t)
	for i, n := range []string{"z", "a", "m"} {
		venv := filepath.Join(h, "Dev", n, ".venv")
		cfg := testhome.Write(t, "home = x", venv, "pyvenv.cfg")
		file := filepath.Join(venv, "lib", "python3.12", "site-packages", "torch", "x.so")
		if i == 0 {
			testhome.Put(t, 7*testhome.MB, file)
		} else {
			os.MkdirAll(filepath.Dir(file), 0o755)
			if err := os.Link(filepath.Join(h, "Dev", "z", ".venv", "lib", "python3.12", "site-packages", "torch", "x.so"), file); err != nil {
				t.Fatal(err)
			}
		}
		when := time.Now().Add(time.Duration(i-10) * time.Hour)
		os.Chtimes(cfg, when, when)
		time.Sleep(20 * time.Millisecond) // macOS goes by when it was made
	}
	for range 5 {
		got := map[string]string{}
		for _, it := range scanHome(h).Items {
			if it.Category == model.CatEnvs {
				got[it.ProjectName] = fmt.Sprint(it.Size>>20, it.Shared>>20)
			}
		}
		if got["z"] != "7 0" || got["a"] != "0 7" || got["m"] != "0 7" {
			t.Fatal(got)
		}
	}
}

func TestFileURI(t *testing.T) {
	if _, ok := fileURI("file://evil.example/share/x"); ok {
		t.Error("a folder on another computer was accepted")
	}
}

func TestDuplicates(t *testing.T) {
	h := testhome.New(t)
	dev := filepath.Join(h, "Desktop", "Dev")
	chat, bot := filepath.Join(dev, "chat app"), filepath.Join(dev, "bot")
	testhome.Write(t, "x", bot, "main.py")
	testhome.Write(t, "home = x", bot, "venv", "pyvenv.cfg")
	for _, site := range []string{filepath.Join(chat, ".venv", "Lib", "site-packages"), filepath.Join(bot, "venv", "Lib", "site-packages")} {
		testhome.Put(t, 6*testhome.MB, site, "torch", "big.bin")
		testhome.Write(t, "torch/big.bin,sha256=x,6291456\n\"../../a,b\",,9\nbroken\n", site, "torch-2.9.0.dist-info", "RECORD")
	}
	testhome.Put(t, 25*testhome.MB, bot, "copy.safetensors") // the same content as mine.safetensors
	other := testhome.Put(t, 25*testhome.MB, bot, "other.safetensors")
	f, _ := os.OpenFile(other, os.O_WRONLY, 0)
	f.WriteAt([]byte("different"), 0)
	f.Close()
	if err := os.Link(filepath.Join(bot, "copy.safetensors"), filepath.Join(bot, "link.safetensors")); err != nil {
		t.Skip(err)
	}
	s := scanHome(h)
	kinds := map[string]model.Dup{}
	for _, d := range s.Dups {
		kinds[d.Kind+" "+d.Name] = d
	}
	if d := kinds["python torch 2.9.0"]; len(d.Copies) != 2 || d.Extra != 6291465 {
		t.Errorf("torch: %+v", d)
	}
	models := 0
	for _, d := range s.Dups {
		if d.Kind == "model" {
			models++
			if len(d.Copies) != 2 || d.Extra != 25*testhome.MB {
				t.Errorf("model: %+v", d)
			}
			same, err := Identical(t.Context(), []string{d.Copies[0].Path, d.Copies[1].Path})
			if !same || err != nil {
				t.Error("copies should be identical", err)
			}
		}
	}
	if models != 1 {
		t.Errorf("found %d duplicate models: %+v", models, s.Dups)
	}
	if same, _ := Identical(t.Context(), []string{other, filepath.Join(bot, "copy.safetensors")}); same {
		t.Error("different files were called identical")
	}
	// Packages that share their space through hard links are not duplicates.
	big := filepath.Join(bot, "venv", "Lib", "site-packages", "torch", "big.bin")
	os.Remove(big)
	os.Link(filepath.Join(chat, ".venv", "Lib", "site-packages", "torch", "big.bin"), big)
	for _, d := range scanHome(h).Dups {
		if d.Kind == "python" {
			t.Errorf("hard links counted as a duplicate: %+v", d)
		}
	}
}

func TestPackageFilesBehindLinksAreNotRead(t *testing.T) {
	site, away := t.TempDir(), t.TempDir()
	testhome.Write(t, "a,,99999999\n", away, "RECORD")
	if os.Symlink(away, filepath.Join(site, "evil-1.0.dist-info")) != nil {
		t.Skip("no links here")
	}
	if l := pythonPackages(site); len(l) != 1 || l[0].Size != 0 {
		t.Errorf("read through a link: %+v", l)
	}
	if blobPath("/m", "sha256:../../x") != "" || blobPath("/m", "sha256:ab12") == "" {
		t.Error("blobPath accepts the wrong digests")
	}
}
