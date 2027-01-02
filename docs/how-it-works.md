# How it works

PC Akinator is one Go program. It scans the disk, then shows the result in a window whose page is built into the program. The page talks to the program over a connection that never leaves the computer.

## Folders

```
cmd/pc-akinator     starts the app, and prints the report for --scan
internal/
  scanner           finds things, measures them and links them to projects
  model             what a scan finds: items, projects, Docker, duplicates
  packages          libraries: looks them up, checks them, and installs exact versions
  docker            containers, images and volumes, through Docker's own API
  cleanup           removes items, after the last safety checks
  storage           saves the last scan, the history and the settings
  server            answers the page's requests
  watch             the background watch: when to scan, and what grew
  tray              its icon and messages on Windows, macOS and Linux
  window            opens the window on Windows, macOS and Linux
  system            everything else that differs between the three systems
  testhome          builds a sample home folder for the tests
ui/                 the page: scripts in js/, styles, fonts and logos
packaging/          icons and app details for Windows and macOS
scripts/            building, and opening the real app in automatic tests
third_party/        a changed copy of go-webview2; CHANGES.md says why
docs/               what you are reading
```

Files that end in `_windows.go`, `_darwin.go` or `_linux.go` are only built for that system.

## A scan

`scanner.Full` runs these steps:

1. **Known places** (`caches.go`, `models.go`, `installed.go`, `apps.go`). Package caches, model folders and the data of each app in `applist.go`. Large hidden folders that no rule knows are added too.
2. **Projects** (`projects.go`). Walks through the chosen folders. A folder with `.git`, `package.json`, `requirements.txt` or similar is a project. Environments, `node_modules`, build output and model files inside belong to it.
3. **Links** (`scan.go`, `links.go`). Reads source files to see which shared models they mention, and works out which project an AI chat or editor folder is about.
4. **Sizes** (`size.go`). Measures everything in parallel. Linux and macOS have a fast way to read a folder (`folder_*.go` in `system`). Links are never followed, and nothing is counted twice. On macOS and Linux a file can have several names; it counts for the oldest item that has it.
5. **Duplicates** (`duplicates.go`). Packages are matched by name and version from 5 MB. Model files are matched from 20 MB by size and samples, and compared in full later, when you open them in the app.
6. **Docker** (`internal/docker`). Asks Docker for its containers, images and volumes, and links them to projects. The window asks for this after the scan, because Docker can take minutes to add up its sizes.

Each finding is an `Item` with a path, size, project, a note on how to get it back, and a safety level: `easy`, `careful` or `info`. Only the first two can be removed.

## Changing libraries

`internal/packages` reads an environment without starting anything in it. A change has two steps:

1. **Plan** (`plan.go`). pip makes a dry run, or npm works out a new `package-lock.json` in an empty folder. Every package in the result is then checked against PyPI or npm and against OSV. If a list can't be reached, there is no plan.
2. **Apply.** The window can only send back the plan's number. Python packages are installed with `--no-deps --require-hashes`, so exactly the checked files are used. For Node.js the checked `package-lock.json` is put in place, and npm compares each download with its checksums.

The versions from before are kept, so that a change can be taken back.

The security check (`audit.go`) reads every environment, also the copies of packages inside others, and looks up each different version once. It fails as a whole when a list can't be reached.

## The watch

`pc-akinator --watch` is a second, small process with its own lock, so it doesn't stand in the way of the window. The window writes `watch.json` (on or off, and from which size). The watch reads that file every two seconds, and writes what it remembers and what it noticed to `watch-notes.json`. It stops when it is turned off, and when a newer version of the app takes over.

`watch.go` decides when to scan, `growth.go` compares the sizes. A scan for the watch leaves out installed programs and the search for duplicates.

## The window

| System | Window |
| --- | --- |
| Windows | WebView2, which is part of Windows 10 and 11. Without it, Edge or the default browser. |
| macOS | WKWebView, the web view built into macOS |
| Linux | Chrome, Chromium, Edge or Brave as an app window, otherwise the default browser |

The page is plain HTML, CSS and JavaScript, without a framework or a build step. The scripts in `ui/js` load in this order:

| Script | Job |
| --- | --- |
| `base.js` | the app's state, building elements, calling the server |
| `looks.js` | palettes, light and dark |
| `bubbles.js` | places the bubbles and fits their names |
| `logos.js` | which app or Docker image has which logo |
| `data.js` | turns the scan into bubbles that open into each other |
| `widgets.js` | lists, charts and buttons that several pages use |
| `insights.js` | What's new, Forgotten, Duplicates, Over time |
| `search.js` | search results |
| `libraries.js` | the Libraries page, and the steps of a change |
| `audit.js` | the security check of everything that is installed |
| `pages.js` | the other pages |
| `dialogs.js` | dialogs, including confirming a removal |
| `frame.js` | the sidebar, and drawing the open page |
| `main.js` | loads the data, runs scans, listens to keyboard and mouse |

## Saved data

`state.json` in the app's data folder holds the last scan, a list of sizes for earlier scans, the removal history, the changes to libraries and the settings. `packages` beside it holds the old `package.json` and `package-lock.json` of each change. The last 30 scans are kept, and before that one a week. When `model.ScanVersion` goes up, an old saved scan is dropped and the app scans again.
