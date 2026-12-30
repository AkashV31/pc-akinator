# PC Akinator

Shows what your AI and development projects have downloaded, which project each download belongs to, and lets you remove what you no longer need. No installer, for Windows 10/11, macOS 13 or later (Apple and Intel) and Linux (64-bit Intel or AMD).

![Every app is a bubble sized by the space it takes](docs/bubbles.png)

| What's new since the last scan | The same thing stored twice |
| --- | --- |
| ![New downloads as bubbles](docs/whats-new.png) | ![Duplicate packages and models](docs/duplicates.png) |

The pictures show made-up sample projects.

## Start it

Get the file for your system from the [latest release](https://github.com/AkashV31/pc-akinator/releases/latest).

- Windows: double-click `PC-Akinator.exe`. The file is not signed, so Windows may show "Windows protected your PC" the first time.
- macOS: unzip `PC-Akinator-mac.zip` and move PC Akinator to Applications. It is not signed with an Apple certificate, so macOS blocks the first start. Then open System Settings > Privacy & Security, scroll down and choose Open Anyway. macOS also asks before it lets the app look in some folders. Folders you refuse are left out.
- Linux: `chmod +x pc-akinator-linux`, then `./pc-akinator-linux`. It opens in a Chrome or Chromium window if you have one, otherwise in your browser.
- Without a screen: `pc-akinator-linux --scan [folder]` prints a list. Add `--json` for JSON.

Only one copy runs at a time. Starting it again brings back the window that is already open, or opens another one on the same data.

## Use it

- Every app is a bubble, and its area is the space it takes. Very small ones are drawn a little larger so you can click them.
- Click a bubble to open it: app, then what it stores, then its folders and files. Go back with the path at the top, Back or Esc.
- Click any folder path to open it in File Explorer, in Finder, or in your file manager on Linux.
- Insights has four views. What's new compares scans. Forgotten lists projects you have not edited for a while, and shared models only they mention. Duplicates finds the same model or package version stored more than once. Over time draws the total at each scan.
- Search finds projects, packages, models and containers. Search for a package to see which projects have it. Ctrl+K opens it from any page.
- When the last scan is about a day old, opening the window starts a new one. If 1 GB or more was added, a line above the bubbles says so. Nothing runs while the app is closed.
- Colors, at the bottom left, has four palettes and a light or dark setting.
- Switch the bubbles to projects, types or when they were added.
- Docker shows each container inside the bubble of the project it belongs to. Click one to delete it.
- Clean up shows what can be removed. Click bubbles to tick them, then press Remove.

## What it covers

- Projects: Python environments, `node_modules`, build output, model files and large data files.
- AI models: Hugging Face, Ollama, LM Studio, PyTorch, Whisper, Keras and others. A shared model is linked to each project whose code mentions it.
- AI agents: Claude Code, Claude desktop, Cursor, Windsurf, Antigravity, Codex, Gemini CLI, Copilot, OpenCode, Cline, Continue, Qwen Code, Kiro, Trae and others.
- Development apps: Docker, VS Code, JetBrains, Android Studio, Visual Studio, Postman, databases, languages and package managers.
- On a Mac also Xcode, simulators, Homebrew, CocoaPods, Swift packages and OrbStack.
- Unknown tools: any hidden folder over 20 MB in your home folder is listed for information.

## How removal stays safe

- Nothing is removed until you select it and confirm. The Recycle Bin or Trash is the default. Docker and Ollama always delete permanently.
- "Check first" marks things you may not be able to get back, such as your own models and past chats.
- View-only items can't be removed here, because deleting them by hand would break an app.
- It refuses to touch your home folder, a project folder, or any folder that holds one.
- The package list of every Python environment you remove is kept in History.

## Security

- It never needs administrator or root rights and refuses to start with them. Files it reads can be changed by any program you run, so those rights could be misused.
- It loads Windows libraries only from System32, never from the folder it is in.
- It never downloads or runs anything from the projects, containers and packages it lists, and makes no internet connections itself.
- Its window is a browser. On a Mac it is the web view built into macOS. On Linux, a Chrome-type window is started with the internet switched off. If the page opens in your normal browser instead, or on Windows, where the window is part of Microsoft Edge, the browser may contact its maker on its own.
- Its window talks to it on 127.0.0.1 with a random token for each start. Web pages can't use it, and on Linux and macOS other users of the computer are refused.
- Folder names in project files and Docker images are not trusted: paths on other computers are ignored.
- It refuses to remove Windows, Program Files, and the system folders of Linux and macOS, also when a link leads there.

## Limits

- On a Mac, an app opened from Finder does not see settings made in your terminal, such as `HF_HOME`. If you moved a download folder that way, start PC Akinator from the terminal.
- On a Mac, files that are only in iCloud are never downloaded and not counted.
- Duplicate packages are matched by name and version, and only from 5 MB. Model and data files are matched from 20 MB by size and samples, then compared in full before you can tick one there.
- On Windows, `uv` and `pnpm` can share one copy of a file between folders. Such files are counted in each folder.
- A project link for a shared model means its name appears in the code. A name built at run time is missed.
- Everything the app finds stays on your computer. Its data is in `%LOCALAPPDATA%\PC-Akinator`, `~/Library/Application Support/PC-Akinator` or `~/.local/share/pc-akinator`.

## Change it

The code is Go with a plain HTML interface in `ui/`. Apps are described in the table in `apps.go`; add a line there to support another one. Mac programs are in `macapps.go`. Run `go test ./...`, then `./build.sh` for Windows and Linux, or `macos/build.sh` on a Mac. GitHub runs the tests on all three systems after every push.

The font is Nunito, built into the app under the SIL Open Font License (`ui/font-license.txt`).

## License

Apache License 2.0, see `LICENSE`. The font and the changed copy of go-webview2 in `third_party/` have their own licenses beside them.
