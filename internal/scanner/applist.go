package scanner

import (
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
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
	{"Cache", "Web cache", model.SafeEasy, again, ""},
	{"Code Cache", "Web cache", model.SafeEasy, again, ""},
	{"GPUCache", "Graphics cache", model.SafeEasy, again, ""},
	{"DawnGraphiteCache", "Graphics cache", model.SafeEasy, again, ""},
	{"DawnWebGPUCache", "Graphics cache", model.SafeEasy, again, ""},
	{"Crashpad", "Crash reports", model.SafeEasy, "Only used to report crashes", ""},
	{"logs", "Logs", model.SafeEasy, "Only used to investigate problems", ""},
	{"Service Worker/CacheStorage", "Web cache", model.SafeEasy, again, ""},
	{"Partitions/*/Cache", "Web cache", model.SafeEasy, again, ""},
}

var vscodeParts = append([]appPart{
	{"CachedData", "Editor cache", model.SafeEasy, again, ""},
	{"CachedExtensionVSIXs", "Old extension downloads", model.SafeEasy, "Leftover installers. Extensions keep working", ""},
	{"WebStorage", "Extension web storage", model.SafeInfo, "Used by extension panels", ""},
	{"User/workspaceStorage", "Data per project", model.SafeCareful, "Editor state and AI chat history for this project", "vscode"},
	{"User/History", "Local file history", model.SafeCareful, "Older versions of files you edited, used by the Timeline view", ""},
	{"User/globalStorage", "Extension and chat data", model.SafeInfo, "Settings, sign-ins and chat history that extensions keep", ""},
}, electronParts...)

func ext(dir string) appPart {
	return appPart{dir, "Extensions", model.SafeInfo, "Uninstall extensions you don't need from the Extensions view", ""}
}

var appSpecs = []appSpec{
	// AI agents and assistants
	{name: "Claude Code", ai: true, dirs: []string{"~/.claude", "$L/claude-cli-nodejs", "$S/claude"}, parts: []appPart{
		{"projects", "Chats and memory per project", model.SafeCareful, "Past Claude Code chats and Claude's saved notes for this project", "claude"},
		{"file-history", "File checkpoints", model.SafeCareful, "Used to rewind file changes in past sessions", ""},
		{"debug", "Debug logs", model.SafeEasy, "Nothing you would notice", ""},
		{"shell-snapshots", "Shell snapshots", model.SafeEasy, "Nothing you would notice", ""},
		{"image-cache", "Old pasted images", model.SafeEasy, "No longer used by current versions", ""},
		{"paste-cache", "Large pastes", model.SafeCareful, "Pasted text in recalled prompts", ""},
		{"todos", "Old to-do lists", model.SafeEasy, "No longer used by current versions", ""},
		{"statsig", "Old feature cache", model.SafeEasy, "No longer used by current versions", ""},
		{"plugins", "Plugins", model.SafeInfo, "Remove plugins with the /plugin command", ""},
		{"versions", "Installed versions", model.SafeInfo, "The program itself. It updates and tidies this on its own", ""},
		{"Cache", "Logs", model.SafeEasy, "Only used to investigate problems", ""},
	}},
	{name: "Claude desktop", ai: true, base: "electron", dirs: []string{"$R/Claude", "$L/Claude", "$L/Claude-3p", "$L/Claude-Data", "$L/Packages/Claude_*/LocalCache/Roaming/Claude", "$L/Packages/Claude_*/LocalCache/Local/Claude", "$L/AnthropicClaude"}, parts: []appPart{
		{"vm_bundles", "Cowork virtual machine", model.SafeCareful, "Often several GB. The base system downloads again, but files kept only inside the virtual machine are lost. Close Claude fully first", ""},
		{"claude-code-vm", "Claude Code for the virtual machine", model.SafeEasy, "Downloads again when needed. Close Claude fully first", ""},
		{"claude-code", "Claude Code for the desktop app", model.SafeEasy, "Downloads again when needed. Close Claude fully first", ""},
		{"local-agent-mode-sessions", "Cowork chats and files", model.SafeInfo, "Delete tasks inside Claude, because these include files Claude made for you", ""},
		{"Claude Extensions", "Extensions", model.SafeInfo, "Remove these in Claude's settings", ""},
	}},
	{name: "Cursor", ai: true, base: "vscode", dirs: []string{"$R/Cursor", "~/.cursor", "$L/Programs/cursor", "$L/cursor-updater"}, parts: []appPart{
		ext("extensions"),
		{"projects", "Agent data per project", model.SafeCareful, "Agent transcripts and terminal logs for this project", "claude"},
		{"worktrees", "Agent working copies", model.SafeCareful, "Copies of your projects that agents work in. They can hold unmerged changes", "each"},
	}},
	{name: "Windsurf", ai: true, base: "vscode", dirs: []string{"$R/Windsurf", "~/.windsurf", "~/.codeium", "$L/Programs/Windsurf"}, parts: []appPart{
		ext("extensions"), {"windsurf/cascade", "Cascade chats", model.SafeCareful, chats, ""}, {"database", "Code index", model.SafeInfo, "Used for code search", ""},
	}},
	{name: "Antigravity", ai: true, base: "vscode", dirs: []string{"$R/antigravity", "$R/Antigravity", "$R/Antigravity IDE", "~/.antigravity", "~/.antigravity-ide", "~/.gemini/antigravity*", "$L/antigravity", "$L/agy", "$L/Programs/antigravity", "$L/Programs/Antigravity IDE", "$L/antigravity-updater"}, parts: []appPart{
		ext("extensions"),
		{"conversations", "Agent chats", model.SafeCareful, chats, ""},
		{"brain", "Agent plans and artifacts", model.SafeCareful, "Plans, screenshots and notes made by agents in past chats", ""},
		{"browser_recordings", "Browser recordings", model.SafeCareful, "Videos of agents using the browser", ""},
	}},
	{name: "Codex", ai: true, base: "electron", dirs: []string{"~/.codex", "$L/OpenAI", "$R/Codex", "$L/Packages/OpenAI.Codex_*/LocalCache"}, parts: []appPart{
		{"sessions", "Chats", model.SafeCareful, chats, ""}, {"archived_sessions", "Archived chats", model.SafeCareful, chats, ""},
		{"log", "Logs", model.SafeEasy, "Only used to investigate problems", ""},
		{"worktrees", "Agent working copies", model.SafeCareful, "Copies of your projects that agents work in. They can hold unmerged changes", "each"},
	}},
	{name: "ChatGPT", ai: true, dirs: []string{"$L/Packages/OpenAI.ChatGPT-Desktop_*"}},
	{name: "Gemini CLI", ai: true, dirs: []string{"~/.gemini"}, parts: []appPart{
		{"tmp", "Chats and checkpoints", model.SafeCareful, chats, ""}, {"history", "File checkpoints", model.SafeCareful, "Used to undo file changes in past sessions", ""},
	}},
	{name: "GitHub Copilot", ai: true, dirs: []string{"~/.copilot", "$L/copilot", "$L/github-copilot", "$R/github-copilot", "$L/GitHub Copilot"}, parts: []appPart{
		{"session-state", "Chats", model.SafeCareful, chats, ""}, {"logs", "Logs", model.SafeEasy, "Only used to investigate problems", ""}, {"pkg", "Installed versions", model.SafeEasy, "Downloads again when Copilot starts", ""},
	}},
	{name: "OpenCode", ai: true, base: "electron", dirs: []string{"$S/opencode", "~/.cache/opencode", "~/.opencode", "~/.config/opencode", "$R/ai.opencode.desktop", "$L/ai.opencode.desktop", "$L/Programs/@opencode-aidesktop", "$L/@opencode-aidesktop-updater"}, parts: []appPart{
		{"snapshot", "File checkpoints", model.SafeCareful, "Used to undo file changes in past sessions", ""}, {"log", "Logs", model.SafeEasy, "Only used to investigate problems", ""},
	}},
	{name: "Cline", ai: true, dirs: []string{"~/.cline"}},
	{name: "Continue", ai: true, dirs: []string{"~/.continue"}, parts: []appPart{
		{"index", "Code index", model.SafeEasy, "Built again the next time Continue indexes your code", ""}, {"sessions", "Chats", model.SafeCareful, chats, ""}, {"dev_data", "Usage records", model.SafeEasy, "Local usage records", ""},
	}},
	{name: "Qwen Code", ai: true, dirs: []string{"~/.qwen", "$L/qwen-updater", "$R/Qwen"}, parts: []appPart{{"tmp", "Chats and checkpoints", model.SafeCareful, chats, ""}}},
	{name: "Kiro", ai: true, base: "vscode", dirs: []string{"$R/Kiro", "~/.kiro", "$L/Programs/Kiro"}, parts: []appPart{ext("extensions")}},
	{name: "Trae", ai: true, base: "vscode", dirs: []string{"$R/Trae", "~/.trae", "$L/Programs/Trae"}, parts: []appPart{ext("extensions")}},
	{name: "Aider", ai: true, dirs: []string{"~/.aider"}},
	{name: "Amazon Q", ai: true, dirs: []string{"~/.aws/amazonq", "$S/amazon-q"}},
	{name: "Goose", ai: true, dirs: []string{"$R/Block/goose", "$S/goose"}},
	{name: "Tabnine", ai: true, dirs: []string{"~/.tabnine", "$R/TabNine"}},
	{name: "OpenClaw", ai: true, dirs: []string{"~/.openclaw"}, parts: []appPart{{"cache", "Cache", model.SafeEasy, again, ""}}},
	{name: "Lyra CLI", ai: true, dirs: []string{"~/.lyra-cli"}},
	{name: "LM Studio", ai: true, base: "electron", dirs: []string{"~/.lmstudio", "$R/LM Studio", "$L/Programs/LM Studio", "$L/LM-Studio"}, parts: []appPart{
		{"extensions/backends", "Model runtimes", model.SafeInfo, "Remove old runtimes inside LM Studio", ""}, {"conversations", "Chats", model.SafeCareful, chats, ""},
	}},
	{name: "Ollama", ai: true, dirs: []string{"~/.ollama", "$L/Ollama", "$L/Programs/Ollama"}, parts: []appPart{
		{"updates", "Old installers", model.SafeEasy, "Leftover update downloads", ""},
	}},
	{name: "Jan", ai: true, base: "electron", dirs: []string{"$R/Jan", "~/jan"}, parts: []appPart{{"data/models", "Models", model.SafeCareful, "Download them again inside Jan", "each"}}},
	{name: "GPT4All", ai: true, dirs: []string{"$L/nomic.ai/GPT4All"}},
	{name: "AnythingLLM", ai: true, base: "electron", dirs: []string{"$R/anythingllm-desktop"}},
	{name: "Msty", ai: true, base: "electron", dirs: []string{"$R/Msty"}},
	{name: "Pinokio", ai: true, dirs: []string{"~/pinokio"}, parts: []appPart{{"api", "Installed AI apps", model.SafeCareful, "Reinstall it from Pinokio. Images or files it made are inside", "each"}, {"cache", "Cache", model.SafeEasy, again, ""}}},
	{name: "ComfyUI", ai: true, dirs: []string{"$R/ComfyUI", "$L/Programs/@comfyorgcomfyui-electron"}},

	// Editors and IDEs
	{name: "VS Code", base: "vscode", dirs: []string{"$R/Code", "$R/Code - Insiders", "~/.vscode", "~/.vscode-insiders", "~/.vscode-shared", "~/.vscode-server", "$L/Programs/Microsoft VS Code", "$P/Microsoft VS Code"}, parts: []appPart{ext("extensions")}},
	{name: "Zed", dirs: []string{"$L/Zed", "$R/Zed", "$S/zed"}},
	{name: "JetBrains IDEs", dirs: []string{"$L/JetBrains", "$R/JetBrains", "~/.cache/JetBrains", "$S/JetBrains", "$P/JetBrains"}, parts: []appPart{
		{"*20*", "Data per IDE version", model.SafeCareful, "Indexes and caches are rebuilt, but Local History for this version is lost", ""},
	}},
	{name: "Android Studio", dirs: []string{"$L/Google/AndroidStudio*", "$R/Google/AndroidStudio*", "$L/Android/Sdk", "~/Android/Sdk", "~/.android", "$P/Android/Android Studio"}, parts: []appPart{
		{"avd/*.avd", "Virtual phones", model.SafeCareful, "The virtual phone and everything installed on it", ""},
		{"system-images", "Android system images", model.SafeEasy, "Download them again in SDK Manager. Virtual phones need theirs to start", ""},
		{"ndk", "Native tools (NDK)", model.SafeEasy, "Downloads again in SDK Manager", ""},
		{"platforms", "Android platforms", model.SafeEasy, "Downloads again when a project needs it", ""},
		{"build-tools", "Build tools", model.SafeEasy, "Downloads again when a project needs it", ""},
	}},
	{name: "Visual Studio", dirs: []string{"$L/Microsoft/VisualStudio", "$P/Microsoft Visual Studio", "$X/Microsoft Visual Studio", "$X/Windows Kits", "$D/Package Cache"}},

	// Containers, virtual machines, databases and other tools
	{name: "Docker", base: "electron", dirs: []string{"$L/Docker", "$R/Docker", "$R/Docker Desktop", "~/.docker", "$P/Docker", "$L/Programs/DockerDesktop"}, parts: []appPart{{"log", "Logs", model.SafeEasy, "Only used to investigate problems", ""}}},
	{name: "VirtualBox", dirs: []string{"~/VirtualBox VMs", "~/.VirtualBox", "$P/Oracle/VirtualBox"}},
	{name: "PostgreSQL", dirs: []string{"~/pgdata", "$P/PostgreSQL"}},
	{name: "MySQL", dirs: []string{"$P/MySQL", "$D/MySQL"}},
	{name: "MongoDB", dirs: []string{"$P/MongoDB", "$L/MongoDBCompass", "$R/MongoDB Compass"}},
	{name: "DBeaver", dirs: []string{"$R/DBeaverData", "$L/DBeaver", "$S/DBeaverData", "$P/DBeaver"}},
	{name: "HeidiSQL", dirs: []string{"$R/HeidiSQL", "$P/HeidiSQL"}},
	{name: "Postman", base: "electron", dirs: []string{"$R/Postman", "$L/Postman", "~/Postman"}, parts: []appPart{
		{"app-*", "Installed versions", model.SafeInfo, "The program itself. Older versions are cleaned up by Postman", ""}, {"packages", "Update downloads", model.SafeInfo, "Managed by Postman's updater", ""},
	}},
	{name: "Insomnia", base: "electron", dirs: []string{"$R/Insomnia", "$L/insomnia"}},
	{name: "GitHub Desktop", base: "electron", dirs: []string{"$R/GitHub Desktop", "$L/GitHubDesktop"}},
	{name: "Git", dirs: []string{"$P/Git"}},
	{name: "Figma", base: "electron", dirs: []string{"$R/Figma", "$L/Figma", "$L/FigmaAgent"}},
	{name: "Unreal Engine", dirs: []string{"$L/UnrealEngine", "$L/UnrealEngineLauncher", "$P/Epic Games/UE_*"}, parts: []appPart{{"Common/DerivedDataCache", "Shader and asset cache", model.SafeEasy, "Rebuilt when you open a project. The first load is slow", ""}}},
	{name: "Unity", dirs: []string{"$L/Unity", "$R/Unity", "$P/Unity"}, parts: []appPart{{"cache", "Package cache", model.SafeEasy, "Downloads again when a project needs it", ""}}},

	// Languages
	{name: "Rust", dirs: []string{"~/.rustup", "~/.cargo"}, parts: []appPart{{"toolchains/*", "Compiler version", model.SafeInfo, "Remove it with rustup toolchain uninstall", ""}, {"downloads", "Old downloads", model.SafeEasy, again, ""}}},
	{name: "Go", dirs: []string{"~/go/bin", "~/go/pkg", "~/sdk", "$L/golangci-lint", "$L/staticcheck", "$L/goimports", "$P/Go", "/usr/local/go"}},
	{name: "Node.js", dirs: []string{"$P/nodejs", "$R/nvm", "$L/nvm", "~/.nvm", "~/.volta", "$L/fnm_multishells", "$R/fnm", "~/.bun", "~/.deno", "$L/vitest"}, parts: []appPart{{"v[0-9]*", "Node version", model.SafeInfo, "Remove it with nvm uninstall", ""}, {"versions/node/*", "Node version", model.SafeInfo, "Remove it with nvm uninstall", ""}}},
	{name: "Python", dirs: []string{"$L/Programs/Python", "$S/uv", "$R/uv", "~/.pyenv", "~/.ipython", "~/.jupyter", "$R/jupyter"}, parts: []appPart{{"python/*", "Python version", model.SafeInfo, "Remove it with uv python uninstall", ""}, {"tools/*", "Command line tool", model.SafeInfo, "Remove it with uv tool uninstall", ""}}},
	{name: "Java", dirs: []string{"$P/Java", "$P/Eclipse Adoptium", "$P/Microsoft/jdk-*", "$L/Programs/jdk-*", "~/.jdks", "~/.sdkman", "~/.m2", "~/.gradle"}},
	{name: ".NET", dirs: []string{"$P/dotnet", "~/.dotnet", "~/.nuget"}},
	{name: "Flutter", dirs: []string{"$L/Pub/Cache", "~/.pub-cache", "~/flutter"}},
	{name: "CUDA", dirs: []string{"$P/NVIDIA GPU Computing Toolkit"}},
	{name: "Chocolatey", dirs: []string{"$D/chocolatey", "~/.chocolatey"}},
}

// programFor names the program behind items found by the other rules.
func programFor(it *model.Item) (string, bool) {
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
		it.Category == model.CatBuild && !strings.HasPrefix(s, "Rust") && !strings.HasPrefix(s, "Gradle") && !strings.HasPrefix(s, "Flutter"):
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
	case it.Category == model.CatModels:
		return s, true
	}
	return s, false
}
