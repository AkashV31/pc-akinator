package scanner

import (
	"github.com/AkashV31/pc-akinator/internal/model"
)

// macApp adds what a program uses on a Mac to its line in appSpecs: programs
// in the Applications folder, and folders whose names differ from Windows.
type macApp struct{ apps, dirs, caches []string }

var macApps = map[string]macApp{
	"Claude desktop":  {apps: []string{"Claude"}, caches: []string{"com.anthropic.claudefordesktop*"}},
	"Cursor":          {apps: []string{"Cursor"}, caches: []string{"com.todesktop.230313mzl4w4u92*"}},
	"Windsurf":        {apps: []string{"Windsurf*"}, caches: []string{"com.exafunction.windsurf*"}},
	"Antigravity":     {apps: []string{"Antigravity*"}, caches: []string{"com.google.antigravity*"}},
	"Codex":           {apps: []string{"Codex"}, caches: []string{"com.openai.codex*"}},
	"ChatGPT":         {apps: []string{"ChatGPT*"}, dirs: []string{"$R/com.openai.chat"}, caches: []string{"com.openai.chat*"}},
	"OpenCode":        {apps: []string{"OpenCode*"}},
	"Kiro":            {apps: []string{"Kiro"}},
	"Trae":            {apps: []string{"Trae*"}},
	"Goose":           {apps: []string{"Goose"}, dirs: []string{"$R/Goose"}},
	"LM Studio":       {apps: []string{"LM Studio"}},
	"Ollama":          {apps: []string{"Ollama"}, dirs: []string{"$R/Ollama"}, caches: []string{"com.electron.ollama*", "ollama"}},
	"Jan":             {apps: []string{"Jan"}},
	"GPT4All":         {dirs: []string{"/Applications/gpt4all"}},
	"AnythingLLM":     {apps: []string{"AnythingLLM"}},
	"Msty":            {apps: []string{"Msty*"}},
	"Pinokio":         {apps: []string{"Pinokio"}},
	"ComfyUI":         {apps: []string{"ComfyUI"}},
	"VS Code":         {apps: []string{"Visual Studio Code*"}, caches: []string{"com.microsoft.VSCode*"}},
	"Zed":             {apps: []string{"Zed*"}},
	"JetBrains IDEs":  {apps: []string{"PyCharm*", "IntelliJ IDEA*", "WebStorm*", "GoLand*", "CLion*", "PhpStorm*", "Rider*", "RubyMine*", "DataGrip*", "DataSpell*", "RustRover*", "JetBrains Toolbox"}},
	"Android Studio":  {apps: []string{"Android Studio*"}, dirs: []string{"~/Library/Android/sdk"}},
	"Docker":          {apps: []string{"Docker"}, dirs: []string{"~/Library/Containers/com.docker.docker", "~/Library/Group Containers/group.com.docker"}, caches: []string{"com.docker.docker"}},
	"OrbStack":        {apps: []string{"OrbStack"}, dirs: []string{"~/Library/Group Containers/HUAQ24HBR6.dev.orbstack", "~/.orbstack"}},
	"VirtualBox":      {apps: []string{"VirtualBox"}},
	"PostgreSQL":      {apps: []string{"Postgres"}, dirs: []string{"/Library/PostgreSQL", "$R/Postgres"}},
	"MongoDB":         {apps: []string{"MongoDB Compass*"}},
	"DBeaver":         {apps: []string{"DBeaver*"}, dirs: []string{"~/Library/DBeaverData"}},
	"Postman":         {apps: []string{"Postman"}, caches: []string{"com.postmanlabs.mac*"}},
	"Insomnia":        {apps: []string{"Insomnia"}},
	"GitHub Desktop":  {apps: []string{"GitHub Desktop"}, caches: []string{"com.github.GitHubClient*"}},
	"Figma":           {apps: []string{"Figma"}, caches: []string{"com.figma.Desktop*"}},
	"Unreal Engine":   {dirs: []string{"/Users/Shared/Epic Games/UE_*", "$R/Epic/UnrealEngine"}},
	"Unity":           {apps: []string{"Unity Hub"}, dirs: []string{"/Applications/Unity", "~/Library/Unity"}},
	"Xcode and Swift": {apps: []string{"Xcode*"}},
	"Homebrew":        {},
}

// macSpecs are programs that only exist on a Mac.
var macSpecs = []appSpec{
	{name: "Xcode and Swift", dirs: []string{"~/Library/Developer/Xcode", "~/Library/Developer/CoreSimulator", "/Library/Developer/CommandLineTools", "/Library/Developer/CoreSimulator"}, parts: []appPart{
		{"DerivedData/*", "Build output per project", model.SafeEasy, "Built again the next time you open the project", ""},
		{"Archives", "Archived builds", model.SafeCareful, "Releases you made. You need them to read crash reports from users", ""},
		{"* DeviceSupport", "Device support files", model.SafeEasy, "Copied again when you connect the device", ""},
		{"Devices", "Simulated devices", model.SafeInfo, "Remove them in Xcode, or run xcrun simctl delete unavailable", ""},
		{"Caches", "Simulator cache", model.SafeEasy, again, ""},
	}},
	{name: "Homebrew", dirs: []string{"/opt/homebrew", "/usr/local/Cellar", "/usr/local/Caskroom"}, parts: []appPart{
		{"Cellar/*", "Installed packages", model.SafeInfo, "Remove it with brew uninstall", ""},
	}},
	{name: "OrbStack"},
}
