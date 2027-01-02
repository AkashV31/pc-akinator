# PC Akinator

**Find out what your AI and development projects downloaded, and get the space back.**

[![Test and build](https://github.com/AkashV31/pc-akinator/actions/workflows/test.yml/badge.svg)](https://github.com/AkashV31/pc-akinator/actions/workflows/test.yml)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

Every `pip install`, model download and Docker build leaves gigabytes behind, and it is easy to forget which project asked for them. PC Akinator finds them all and shows them as bubbles: the bigger the bubble, the more space it takes. It runs on Windows, macOS and Linux.

![Apps as bubbles, sized by the space they take](docs/images/bubbles.png)

## Download

Get the file for your system from the [latest release](https://github.com/AkashV31/pc-akinator/releases/latest). There is nothing to install.

| System | File | First start |
| --- | --- | --- |
| Windows 10 or 11 | `PC-Akinator.exe` | Double-click it. If Windows says it protected your PC, choose **More info**, then **Run anyway**. |
| macOS 13 or later | `PC-Akinator-mac.zip` | Unzip it, move the app to Applications and open it. When macOS blocks it, go to **System Settings > Privacy & Security** and choose **Open Anyway**. |
| Linux, 64-bit Intel or AMD | `pc-akinator-linux` | `chmod +x pc-akinator-linux && ./pc-akinator-linux` |

The warnings appear because the files are not signed with a paid certificate. Start the app normally, not as administrator or with sudo: it doesn't need those rights and refuses them.

## What it does

- **Bubbles for everything.** Click an app to see what it stores, then go down into its folders. Group by app, project, type or date. Well-known apps show their logo.
- **Links downloads to projects.** It reads your code to see which project uses which model, environment or container.
- **What's new.** Shows what was downloaded or grew since an earlier scan, and tells you when 1 GB or more was added.
- **Libraries.** Lists the Python and Node.js packages of every project. Update one, pick an exact version, install a new one, or go back to what you had. Each package is checked first.
- **Security check.** Looks up every installed library, also those brought along by others, and shows which versions are known to be harmful or to have security problems.
- **Watch for big downloads.** If you turn it on, a small icon stays next to the clock and tells you when a project or app has grown a lot.
- **Forgotten projects.** Lists what projects still hold that you haven't edited for months.
- **Duplicates.** Finds the same model file or package version stored more than once.
- **Docker.** Shows containers by size, with the project each one belongs to, and deletes them for you.
- **Search.** Type `torch` to see every project that has it.
- **Careful cleanup.** You tick, you confirm, and things go to the Recycle Bin or Trash first.
- **Your colors.** Four palettes, each light or dark.

![Libraries of a project, with updates and security problems](docs/images/libraries.png)

| Forgotten projects | Duplicates |
| --- | --- |
| ![Projects not edited for three months](docs/images/forgotten.png) | ![The same package in several projects](docs/images/duplicates.png) |
| **What's new** | **Over time** |
| ![Downloads since the last scan](docs/images/whats-new.png) | ![Total at each scan](docs/images/over-time.png) |
| **Docker** | **Clean up** |
| ![Containers inside the bubble of their project](docs/images/docker.png) | ![Ticked bubbles, ready to remove](docs/images/clean-up.png) |
| **Search** | **Dark setting** |
| ![Projects, containers and files that match a word](docs/images/search.png) | ![The same bubbles on a dark background](docs/images/dark.png) |

The pictures show made-up sample projects.

## What it covers

| | |
| --- | --- |
| AI agents and apps | Claude Code, Claude desktop, Cursor, Windsurf, Antigravity, Codex, ChatGPT, Gemini CLI, GitHub Copilot, OpenCode, Cline, Continue, Kiro, Trae, LM Studio, Ollama, ComfyUI and more |
| AI models and data | Hugging Face, Ollama, LM Studio, PyTorch, Whisper, Keras, Kaggle, and model files inside your projects |
| Projects | Python and Conda environments, `node_modules`, build output, large data files |
| Development apps | Docker, VS Code, JetBrains, Android Studio, Visual Studio, Xcode, Postman, databases, WSL |
| Languages and packages | pip, uv, Poetry, npm, Yarn, pnpm, Bun, Cargo, Go, Gradle, Maven, NuGet, Homebrew, CocoaPods |

Tools it doesn't know are listed too, when their hidden folder is larger than 20 MB.

## Privacy and safety

Scans stay on your computer, and the app quits when you close its window (up to a minute later), unless you turn on the watch. It goes online only when you check, look up or change libraries: then it sends their names and versions to PyPI or npm, and to the OSV security list. Before installing, it compares checksums and stops at packages known to be harmful. No check can prove that a package is safe. It refuses to remove system folders, your home folder or a project itself. [Security](docs/security.md) explains the details.

## Build it yourself

You need [Go](https://go.dev/dl/) 1.27.5 or later.

```sh
git clone https://github.com/AkashV31/pc-akinator
cd pc-akinator
go test ./...
scripts/build.sh        # Windows and Linux, into dist/
scripts/build-mac.sh    # macOS, on a Mac
```

## Documentation

- [User guide](docs/user-guide.md): every page of the app, and answers to common questions
- [How it works](docs/how-it-works.md): how the code is organised and what happens in a scan
- [Security](docs/security.md): what the app can and can't do
- [Contributing](docs/contributing.md): add support for another app, run the tests, make a release

## License

[Apache License 2.0](LICENSE). The Nunito font, the logos and the changed copy of go-webview2 have their own licenses, in `ui/fonts`, `ui/logos` and `third_party/go-webview2`.

The logos and names of apps are trademarks of their owners. They only show what something belongs to. PC Akinator is not connected to or approved by any of them.
