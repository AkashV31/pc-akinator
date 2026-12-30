package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Every program is described by the folders it uses and what the big parts of
// those folders are for. Anything not described is still counted, as an
// "everything else" line that the app never offers to delete.

type appPart struct {
	path   string // relative to the folder; may contain *
	label  string
	safety string
	what   string
	split  string // "" one line; "each" one line per child; "claude", "vscode" also link children to projects
}

type appSpec struct {
	name  string
	ai    bool
	dirs  []string // ~ home, $R Roaming or ~/.config, $L Local, $P Program Files, $S ~/.local/share
	parts []appPart
	base  string // "electron" or "vscode" adds the parts that framework always has
}

const (
	again = "Made again automatically. Close the app first"
	chats = "Past conversations. They can't be opened again after this"
)

var electronParts = []appPart{
	{"Cache", "Web cache", SafeEasy, again, ""},
	{"Code Cache", "Web cache", SafeEasy, again, ""},
	{"GPUCache", "Graphics cache", SafeEasy, again, ""},
	{"DawnGraphiteCache", "Graphics cache", SafeEasy, again, ""},
	{"DawnWebGPUCache", "Graphics cache", SafeEasy, again, ""},
	{"Crashpad", "Crash reports", SafeEasy, "Only used to report crashes", ""},
	{"logs", "Logs", SafeEasy, "Only used to investigate problems", ""},
	{"Service Worker/CacheStorage", "Web cache", SafeEasy, again, ""},
	{"Partitions/*/Cache", "Web cache", SafeEasy, again, ""},
}

var vscodeParts = append([]appPart{
	{"CachedData", "Editor cache", SafeEasy, again, ""},
	{"CachedExtensionVSIXs", "Old extension downloads", SafeEasy, "Leftover installers. Extensions keep working", ""},
	{"WebStorage", "Extension web storage", SafeInfo, "Used by extension panels", ""},
	{"User/workspaceStorage", "Data per project", SafeCareful, "Editor state and AI chat history for this project", "vscode"},
	{"User/History", "Local file history", SafeCareful, "Older versions of files you edited, used by the Timeline view", ""},
	{"User/globalStorage", "Extension and chat data", SafeInfo, "Settings, sign-ins and chat history that extensions keep", ""},
}, electronParts...)

func ext(dir string) appPart {
	return appPart{dir, "Extensions", SafeInfo, "Uninstall extensions you don't need from the Extensions view", ""}
}

var appSpecs = []appSpec{
	// AI agents and assistants
	{name: "Claude Code", ai: true, dirs: []string{"~/.claude", "$L/claude-cli-nodejs", "$S/claude"}, parts: []appPart{
		{"projects", "Chats and memory per project", SafeCareful, "Past Claude Code chats and Claude's saved notes for this project", "claude"},
		{"file-history", "File checkpoints", SafeCareful, "Used to rewind file changes in past sessions", ""},
		{"debug", "Debug logs", SafeEasy, "Nothing you would notice", ""},
		{"shell-snapshots", "Shell snapshots", SafeEasy, "Nothing you would notice", ""},
		{"image-cache", "Old pasted images", SafeEasy, "No longer used by current versions", ""},
		{"paste-cache", "Large pastes", SafeCareful, "Pasted text in recalled prompts", ""},
		{"todos", "Old to-do lists", SafeEasy, "No longer used by current versions", ""},
		{"statsig", "Old feature cache", SafeEasy, "No longer used by current versions", ""},
		{"plugins", "Plugins", SafeInfo, "Remove plugins with the /plugin command", ""},
		{"versions", "Installed versions", SafeInfo, "The program itself. It updates and tidies this on its own", ""},
		{"Cache", "Logs", SafeEasy, "Only used to investigate problems", ""},
	}},
	{name: "Claude desktop", ai: true, base: "electron", dirs: []string{"$R/Claude", "$L/Claude", "$L/Claude-3p", "$L/Claude-Data", "$L/Packages/Claude_*/LocalCache/Roaming/Claude", "$L/Packages/Claude_*/LocalCache/Local/Claude", "$L/AnthropicClaude"}, parts: []appPart{
		{"vm_bundles", "Cowork virtual machine", SafeCareful, "Often several GB. The base system downloads again, but files kept only inside the virtual machine are lost. Close Claude fully first", ""},
		{"claude-code-vm", "Claude Code for the virtual machine", SafeEasy, "Downloads again when needed. Close Claude fully first", ""},
		{"claude-code", "Claude Code for the desktop app", SafeEasy, "Downloads again when needed. Close Claude fully first", ""},
		{"local-agent-mode-sessions", "Cowork chats and files", SafeInfo, "Delete tasks inside Claude, because these include files Claude made for you", ""},
		{"Claude Extensions", "Extensions", SafeInfo, "Remove these in Claude's settings", ""},
	}},
	{name: "Cursor", ai: true, base: "vscode", dirs: []string{"$R/Cursor", "~/.cursor", "$L/Programs/cursor", "$L/cursor-updater"}, parts: []appPart{
		ext("extensions"),
		{"projects", "Agent data per project", SafeCareful, "Agent transcripts and terminal logs for this project", "claude"},
		{"worktrees", "Agent working copies", SafeCareful, "Copies of your projects that agents work in. They can hold unmerged changes", "each"},
	}},
	{name: "Windsurf", ai: true, base: "vscode", dirs: []string{"$R/Windsurf", "~/.windsurf", "~/.codeium", "$L/Programs/Windsurf"}, parts: []appPart{
		ext("extensions"), {"windsurf/cascade", "Cascade chats", SafeCareful, chats, ""}, {"database", "Code index", SafeInfo, "Used for code search", ""},
	}},
	{name: "Antigravity", ai: true, base: "vscode", dirs: []string{"$R/antigravity", "$R/Antigravity", "$R/Antigravity IDE", "~/.antigravity", "~/.antigravity-ide", "~/.gemini/antigravity*", "$L/antigravity", "$L/agy", "$L/Programs/antigravity", "$L/Programs/Antigravity IDE", "$L/antigravity-updater"}, parts: []appPart{
		ext("extensions"),
		{"conversations", "Agent chats", SafeCareful, chats, ""},
		{"brain", "Agent plans and artifacts", SafeCareful, "Plans, screenshots and notes made by agents in past chats", ""},
		{"browser_recordings", "Browser recordings", SafeCareful, "Videos of agents using the browser", ""},
	}},
	{name: "Codex", ai: true, base: "electron", dirs: []string{"~/.codex", "$L/OpenAI", "$R/Codex", "$L/Packages/OpenAI.Codex_*/LocalCache"}, parts: []appPart{
		{"sessions", "Chats", SafeCareful, chats, ""}, {"archived_sessions", "Archived chats", SafeCareful, chats, ""},
		{"log", "Logs", SafeEasy, "Only used to investigate problems", ""},
		{"worktrees", "Agent working copies", SafeCareful, "Copies of your projects that agents work in. They can hold unmerged changes", "each"},
	}},
	{name: "ChatGPT", ai: true, dirs: []string{"$L/Packages/OpenAI.ChatGPT-Desktop_*"}},
	{name: "Gemini CLI", ai: true, dirs: []string{"~/.gemini"}, parts: []appPart{
		{"tmp", "Chats and checkpoints", SafeCareful, chats, ""}, {"history", "File checkpoints", SafeCareful, "Used to undo file changes in past sessions", ""},
	}},
	{name: "GitHub Copilot", ai: true, dirs: []string{"~/.copilot", "$L/copilot", "$L/github-copilot", "$R/github-copilot", "$L/GitHub Copilot"}, parts: []appPart{
		{"session-state", "Chats", SafeCareful, chats, ""}, {"logs", "Logs", SafeEasy, "Only used to investigate problems", ""}, {"pkg", "Installed versions", SafeEasy, "Downloads again when Copilot starts", ""},
	}},
	{name: "OpenCode", ai: true, base: "electron", dirs: []string{"$S/opencode", "~/.cache/opencode", "~/.opencode", "~/.config/opencode", "$R/ai.opencode.desktop", "$L/ai.opencode.desktop", "$L/Programs/@opencode-aidesktop", "$L/@opencode-aidesktop-updater"}, parts: []appPart{
		{"snapshot", "File checkpoints", SafeCareful, "Used to undo file changes in past sessions", ""}, {"log", "Logs", SafeEasy, "Only used to investigate problems", ""},
	}},
	{name: "Cline", ai: true, dirs: []string{"~/.cline"}},
	{name: "Continue", ai: true, dirs: []string{"~/.continue"}, parts: []appPart{
		{"index", "Code index", SafeEasy, "Built again the next time Continue indexes your code", ""}, {"sessions", "Chats", SafeCareful, chats, ""}, {"dev_data", "Usage records", SafeEasy, "Local usage records", ""},
	}},
	{name: "Qwen Code", ai: true, dirs: []string{"~/.qwen", "$L/qwen-updater", "$R/Qwen"}, parts: []appPart{{"tmp", "Chats and checkpoints", SafeCareful, chats, ""}}},
	{name: "Kiro", ai: true, base: "vscode", dirs: []string{"$R/Kiro", "~/.kiro", "$L/Programs/Kiro"}, parts: []appPart{ext("extensions")}},
	{name: "Trae", ai: true, base: "vscode", dirs: []string{"$R/Trae", "~/.trae", "$L/Programs/Trae"}, parts: []appPart{ext("extensions")}},
	{name: "Aider", ai: true, dirs: []string{"~/.aider"}},
	{name: "Amazon Q", ai: true, dirs: []string{"~/.aws/amazonq", "$S/amazon-q"}},
	{name: "Goose", ai: true, dirs: []string{"$R/Block/goose", "$S/goose"}},
	{name: "Tabnine", ai: true, dirs: []string{"~/.tabnine", "$R/TabNine"}},
	{name: "OpenClaw", ai: true, dirs: []string{"~/.openclaw"}, parts: []appPart{{"cache", "Cache", SafeEasy, again, ""}}},
	{name: "Lyra CLI", ai: true, dirs: []string{"~/.lyra-cli"}},
	{name: "LM Studio", ai: true, base: "electron", dirs: []string{"~/.lmstudio", "$R/LM Studio", "$L/Programs/LM Studio", "$L/LM-Studio"}, parts: []appPart{
		{"extensions/backends", "Model runtimes", SafeInfo, "Remove old runtimes inside LM Studio", ""}, {"conversations", "Chats", SafeCareful, chats, ""},
	}},
	{name: "Ollama", ai: true, dirs: []string{"~/.ollama", "$L/Ollama", "$L/Programs/Ollama"}, parts: []appPart{
		{"updates", "Old installers", SafeEasy, "Leftover update downloads", ""},
	}},
	{name: "Jan", ai: true, base: "electron", dirs: []string{"$R/Jan", "~/jan"}, parts: []appPart{{"data/models", "Models", SafeCareful, "Download them again inside Jan", "each"}}},
	{name: "GPT4All", ai: true, dirs: []string{"$L/nomic.ai/GPT4All"}},
	{name: "AnythingLLM", ai: true, base: "electron", dirs: []string{"$R/anythingllm-desktop"}},
	{name: "Msty", ai: true, base: "electron", dirs: []string{"$R/Msty"}},
	{name: "Pinokio", ai: true, dirs: []string{"~/pinokio"}, parts: []appPart{{"api", "Installed AI apps", SafeCareful, "Reinstall it from Pinokio. Images or files it made are inside", "each"}, {"cache", "Cache", SafeEasy, again, ""}}},
	{name: "ComfyUI", ai: true, dirs: []string{"$R/ComfyUI", "$L/Programs/@comfyorgcomfyui-electron"}},

	// Editors and IDEs
	{name: "VS Code", base: "vscode", dirs: []string{"$R/Code", "$R/Code - Insiders", "~/.vscode", "~/.vscode-insiders", "~/.vscode-shared", "~/.vscode-server", "$L/Programs/Microsoft VS Code", "$P/Microsoft VS Code"}, parts: []appPart{ext("extensions")}},
	{name: "Zed", dirs: []string{"$L/Zed", "$R/Zed", "$S/zed"}},
	{name: "JetBrains IDEs", dirs: []string{"$L/JetBrains", "$R/JetBrains", "~/.cache/JetBrains", "$S/JetBrains", "$P/JetBrains"}, parts: []appPart{
		{"*20*", "Data per IDE version", SafeCareful, "Indexes and caches are rebuilt, but Local History for this version is lost", ""},
	}},
	{name: "Android Studio", dirs: []string{"$L/Google/AndroidStudio*", "$R/Google/AndroidStudio*", "$L/Android/Sdk", "~/Android/Sdk", "~/.android", "$P/Android/Android Studio"}, parts: []appPart{
		{"avd/*.avd", "Virtual phones", SafeCareful, "The virtual phone and everything installed on it", ""},
		{"system-images", "Android system images", SafeEasy, "Download them again in SDK Manager. Virtual phones need theirs to start", ""},
		{"ndk", "Native tools (NDK)", SafeEasy, "Downloads again in SDK Manager", ""},
		{"platforms", "Android platforms", SafeEasy, "Downloads again when a project needs it", ""},
		{"build-tools", "Build tools", SafeEasy, "Downloads again when a project needs it", ""},
	}},
	{name: "Visual Studio", dirs: []string{"$L/Microsoft/VisualStudio", "$P/Microsoft Visual Studio", "$X/Microsoft Visual Studio", "$X/Windows Kits", "$D/Package Cache"}},

	// Containers, virtual machines, databases and other tools
	{name: "Docker", base: "electron", dirs: []string{"$L/Docker", "$R/Docker", "$R/Docker Desktop", "~/.docker", "$P/Docker", "$L/Programs/DockerDesktop"}, parts: []appPart{{"log", "Logs", SafeEasy, "Only used to investigate problems", ""}}},
	{name: "VirtualBox", dirs: []string{"~/VirtualBox VMs", "~/.VirtualBox", "$P/Oracle/VirtualBox"}},
	{name: "PostgreSQL", dirs: []string{"~/pgdata", "$P/PostgreSQL"}},
	{name: "MySQL", dirs: []string{"$P/MySQL", "$D/MySQL"}},
	{name: "MongoDB", dirs: []string{"$P/MongoDB", "$L/MongoDBCompass", "$R/MongoDB Compass"}},
	{name: "DBeaver", dirs: []string{"$R/DBeaverData", "$L/DBeaver", "$S/DBeaverData", "$P/DBeaver"}},
	{name: "HeidiSQL", dirs: []string{"$R/HeidiSQL", "$P/HeidiSQL"}},
	{name: "Postman", base: "electron", dirs: []string{"$R/Postman", "$L/Postman", "~/Postman"}, parts: []appPart{
		{"app-*", "Installed versions", SafeInfo, "The program itself. Older versions are cleaned up by Postman", ""}, {"packages", "Update downloads", SafeInfo, "Managed by Postman's updater", ""},
	}},
	{name: "Insomnia", base: "electron", dirs: []string{"$R/Insomnia", "$L/insomnia"}},
	{name: "GitHub Desktop", base: "electron", dirs: []string{"$R/GitHub Desktop", "$L/GitHubDesktop"}},
	{name: "Git", dirs: []string{"$P/Git"}},
	{name: "Figma", base: "electron", dirs: []string{"$R/Figma", "$L/Figma", "$L/FigmaAgent"}},
	{name: "Unreal Engine", dirs: []string{"$L/UnrealEngine", "$L/UnrealEngineLauncher", "$P/Epic Games/UE_*"}, parts: []appPart{{"Common/DerivedDataCache", "Shader and asset cache", SafeEasy, "Rebuilt when you open a project. The first load is slow", ""}}},
	{name: "Unity", dirs: []string{"$L/Unity", "$R/Unity", "$P/Unity"}, parts: []appPart{{"cache", "Package cache", SafeEasy, "Downloads again when a project needs it", ""}}},

	// Languages
	{name: "Rust", dirs: []string{"~/.rustup", "~/.cargo"}, parts: []appPart{{"toolchains/*", "Compiler version", SafeInfo, "Remove it with rustup toolchain uninstall", ""}, {"downloads", "Old downloads", SafeEasy, again, ""}}},
	{name: "Go", dirs: []string{"~/go/bin", "~/go/pkg", "~/sdk", "$L/golangci-lint", "$L/staticcheck", "$L/goimports", "$P/Go", "/usr/local/go"}},
	{name: "Node.js", dirs: []string{"$P/nodejs", "$R/nvm", "$L/nvm", "~/.nvm", "~/.volta", "$L/fnm_multishells", "$R/fnm", "~/.bun", "~/.deno", "$L/vitest"}, parts: []appPart{{"v[0-9]*", "Node version", SafeInfo, "Remove it with nvm uninstall", ""}, {"versions/node/*", "Node version", SafeInfo, "Remove it with nvm uninstall", ""}}},
	{name: "Python", dirs: []string{"$L/Programs/Python", "$S/uv", "$R/uv", "~/.pyenv", "~/.ipython", "~/.jupyter", "$R/jupyter"}, parts: []appPart{{"python/*", "Python version", SafeInfo, "Remove it with uv python uninstall", ""}, {"tools/*", "Command line tool", SafeInfo, "Remove it with uv tool uninstall", ""}}},
	{name: "Java", dirs: []string{"$P/Java", "$P/Eclipse Adoptium", "$P/Microsoft/jdk-*", "$L/Programs/jdk-*", "~/.jdks", "~/.sdkman", "~/.m2", "~/.gradle"}},
	{name: ".NET", dirs: []string{"$P/dotnet", "~/.dotnet", "~/.nuget"}},
	{name: "Flutter", dirs: []string{"$L/Pub/Cache", "~/.pub-cache", "~/flutter"}},
	{name: "CUDA", dirs: []string{"$P/NVIDIA GPU Computing Toolkit"}},
	{name: "Chocolatey", dirs: []string{"$D/chocolatey", "~/.chocolatey"}},
}

// expand finds the folders a rule stands for. On a Mac, $R and $L each stand
// for two places, because command line tools use the same folders as on Linux.
func expand(p string) []string {
	if runtime.GOOS == "darwin" {
		if rest, ok := strings.CutPrefix(p, "$R/"); ok {
			return append(glob(homeDir(), "Library", "Application Support", rest), expandIn("$R/"+rest)...)
		}
		if rest, ok := strings.CutPrefix(p, "$L/"); ok {
			return glob(homeDir(), "Library", "Caches", rest)
		}
		if strings.HasPrefix(p, "$P/") {
			return nil // see macApps
		}
	}
	return expandIn(p)
}

func expandIn(p string) []string {
	win := runtime.GOOS == "windows"
	home := homeDir()
	roots := map[string]string{
		"~": home, "$S": env("XDG_DATA_HOME", filepath.Join(home, ".local", "share")),
		"$R": env("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "$L": "", "$P": "/opt", "$X": "", "$D": "",
	}
	if win {
		roots["$R"], roots["$L"] = os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
		roots["$P"], roots["$X"], roots["$D"] = os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData")
	} else if strings.HasPrefix(p, "/") {
		return glob(p)
	}
	head, rest, _ := strings.Cut(p, "/")
	if roots[head] == "" {
		return nil
	}
	return glob(roots[head], filepath.FromSlash(rest))
}

// appData lists what AI agents and development apps keep on disk.
func appData() []*Item {
	var out []*Item
	seen := map[string]bool{}
	mac := runtime.GOOS == "darwin"
	specs := appSpecs
	if mac {
		specs = append(append([]appSpec{}, appSpecs...), macSpecs...)
	}
	for _, a := range specs {
		parts := a.parts
		switch a.base {
		case "electron":
			parts = append(append([]appPart{}, parts...), electronParts...)
		case "vscode":
			parts = append(append([]appPart{}, parts...), vscodeParts...)
		}
		add := func(it *Item) {
			fi, err := os.Lstat(it.Path)
			if err != nil || fi.Mode()&os.ModeSymlink != 0 || seen[key(it.Path)] {
				return
			}
			seen[key(it.Path)] = true
			it.App, it.AI, it.Source, it.Category, it.Via = a.name, a.ai, a.name, CatApps, viaFiles
			out = append(out, it)
		}
		dirs := a.dirs
		if mac {
			more := macApps[a.name]
			for _, n := range more.apps {
				for _, dir := range append(glob("/Applications", n+".app"), glob(homeDir(), "Applications", n+".app")...) {
					add(&Item{Path: dir, Name: "The program itself", Group: "Installed program", Safety: SafeInfo, Restore: "Drag it to the Trash in Finder if you no longer use it"})
				}
			}
			for _, n := range more.caches {
				for _, dir := range glob(homeDir(), "Library", "Caches", n) {
					add(&Item{Path: dir, Name: "App cache", Group: "App cache", Safety: SafeEasy, Restore: again})
				}
			}
			dirs = append(append([]string{}, dirs...), more.dirs...)
		}
		for _, d := range dirs {
			program := strings.HasPrefix(d, "$P") || strings.HasPrefix(d, "$X") || strings.HasPrefix(d, "$L/Programs/")
			for _, dir := range expand(d) {
				if program && a.name != "Python" {
					add(&Item{Path: dir, Name: "The program itself", Group: "Installed program", Safety: SafeInfo, Restore: "Uninstall it from Windows Settings if you no longer use it"})
					continue
				}
				for _, p := range parts {
					for _, path := range glob(dir, filepath.FromSlash(p.path)) {
						if p.split == "" {
							name := p.label
							if strings.Contains(p.path, "*") && !strings.HasPrefix(p.path, "Partitions") {
								name = filepath.Base(path)
							}
							add(&Item{Path: path, Name: name, Group: p.label, Safety: p.safety, Restore: p.what})
							continue
						}
						for _, child := range subdirs(path) {
							it := &Item{Path: child, Name: filepath.Base(child), Group: p.label, Safety: p.safety, Restore: p.what}
							switch p.split {
							case "claude":
								it.encoded = it.Name
							case "vscode":
								vscodeWorkspace(it)
							}
							add(it)
						}
					}
				}
				add(&Item{Path: dir, Name: "Everything else", Group: "Settings and other data", Safety: SafeInfo, Restore: "Settings, sign-ins, databases and files this app needs"})
			}
		}
	}
	return out
}

// vscodeWorkspace reads which project folder an editor storage folder is for.
func vscodeWorkspace(it *Item) {
	raw, err := readSmall(filepath.Join(it.Path, "workspace.json"))
	var w struct{ Folder, Workspace string }
	if err != nil || json.Unmarshal(raw, &w) != nil {
		it.Name = "Unknown project"
		return
	}
	if w.Folder == "" {
		w.Folder = w.Workspace
	}
	p, local := fileURI(w.Folder)
	it.Name = filepath.Base(p)
	if !local {
		return // a remote or WSL folder, which cannot be checked from here
	}
	if w.Folder == w.Workspace && w.Workspace != "" { // several folders opened together
		dirs := workspaceFolders(p)
		if len(dirs) == 0 {
			it.Name = "Several folders (workspace no longer exists)"
			return
		}
		var names []string
		for _, d := range dirs {
			names = append(names, filepath.Base(d))
		}
		it.Name = strings.Join(names, " + ")
		p = dirs[0]
	}
	if _, err := os.Stat(p); err == nil {
		it.Project = p
	} else if os.IsNotExist(err) {
		it.Name += " (project folder no longer exists)"
	}
}

func fileURI(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil {
		return uri, false
	}
	p := u.Path
	if runtime.GOOS == "windows" && u.Scheme == "file" {
		p = strings.TrimPrefix(p, "/")
		if len(p) > 1 && p[1] == ':' {
			p = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	p = filepath.FromSlash(p)
	return p, u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") && localPath(p)
}

// workspaceFolders reads the folder list of a multi-folder workspace file.
func workspaceFolders(file string) []string {
	raw, err := readSmall(file)
	var w struct{ Folders []struct{ Path, URI string } }
	if err != nil || json.Unmarshal(raw, &w) != nil {
		return nil
	}
	var out []string
	for _, f := range w.Folders {
		p := filepath.FromSlash(f.Path)
		if f.URI != "" {
			p, _ = fileURI(f.URI)
		}
		if p == "" || strings.HasPrefix(p, `\\`) {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(file), p)
		}
		if p = filepath.Clean(p); localPath(p) {
			out = append(out, p)
		}
	}
	return out
}

// decodePath finds the real folder whose encoded form is enc. Encoding loses
// which characters were replaced, so this follows the folders that exist.
func decodePath(enc string) string {
	roots := append(drives(), "/")
	var follow func(dir, rest string, depth int) string
	follow = func(dir, rest string, depth int) string {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			n := encodePath(e.Name())
			if !e.IsDir() || len(rest) < len(n) || !sameName(rest[:len(n)], n) {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if len(rest) == len(n) {
				return p
			}
			if rest[len(n)] == '-' && depth < 20 {
				if found := follow(p, rest[len(n)+1:], depth+1); found != "" {
					return found
				}
			}
		}
		return ""
	}
	for _, r := range roots {
		e := encodePath(r)
		if runtime.GOOS == "windows" && r == "/" || len(enc) <= len(e) || !sameName(enc[:len(e)], e) {
			continue
		}
		if p := follow(r, enc[len(e):], 0); p != "" {
			return p
		}
	}
	return ""
}

func sameName(a, b string) bool {
	return a == b || runtime.GOOS != "linux" && strings.EqualFold(a, b)
}

var notAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// encodePath writes a path the way Claude Code names its project folders.
func encodePath(p string) string { return notAlnum.ReplaceAllString(p, "-") }

// otherFolders reports large hidden folders in the home folder that no rule
// describes, so a new tool never goes unnoticed.
func otherFolders(known []*Item) []*Item {
	home := homeDir()
	var candidates []string
	for _, d := range subdirs(home) {
		switch base := filepath.Base(d); {
		case base == ".cache" || base == ".config":
			candidates = append(candidates, subdirs(d)...)
		case base == ".local" || base == ".Trash" || !strings.HasPrefix(base, "."):
		default:
			candidates = append(candidates, d)
		}
	}
	var out []*Item
next:
	for _, d := range candidates {
		for _, k := range known {
			if within(k.Path, d) {
				continue next
			}
		}
		out = append(out, &Item{Path: d, Name: strings.TrimPrefix(filepath.Base(d), "."), Source: "Other tools", App: "Other tools", Group: "Hidden folders in your home folder",
			Category: CatApps, Safety: SafeInfo, Restore: "PC Akinator does not know this tool. Check what it is before removing it yourself", Via: viaFiles, min: 20 << 20})
	}
	return out
}

// programFor names the program behind items found by the other rules.
func programFor(it *Item) (string, bool) {
	s := it.Source
	switch {
	case s == "Hugging Face" || strings.HasPrefix(s, "Hugging Face"):
		return "Hugging Face", true
	case s == "Ollama" || s == "LM Studio" || s == "GPT4All":
		return s, true
	case s == "Model file" || s == "Large data file":
		return "Files in your projects", false
	case s == "Docker" || s == "WSL" || s == "Playwright browsers":
		return s, false
	case strings.HasPrefix(s, "Python") || s == "pip" || s == "uv" || s == "Poetry" || s == "pyenv" || strings.HasPrefix(s, "Conda") ||
		strings.HasPrefix(s, "tox") || strings.HasPrefix(s, "nox") || s == "mypy cache" || s == "Ruff cache" || s == "pytest cache":
		return "Python", false
	case strings.HasPrefix(s, "npm") || s == "Yarn" || s == "pnpm store" || s == "Bun" || s == "Electron" || s == "Puppeteer browsers" ||
		it.Category == CatBuild && !strings.HasPrefix(s, "Rust") && !strings.HasPrefix(s, "Gradle") && !strings.HasPrefix(s, "Flutter"):
		return "Node.js", false
	case s == "Cargo registry" || strings.HasPrefix(s, "Rust"):
		return "Rust", false
	case s == "Go build" || s == "Go modules":
		return "Go", false
	case strings.HasPrefix(s, "Gradle") || strings.HasPrefix(s, "Maven"):
		return "Java", false
	case s == "Homebrew downloads":
		return "Homebrew", false
	case s == "CocoaPods" || s == "Swift packages":
		return "Xcode and Swift", false
	case s == "NuGet packages":
		return ".NET", false
	case strings.HasPrefix(s, "Flutter"):
		return "Flutter", false
	case it.Category == CatModels:
		return s, true
	}
	return s, false
}
