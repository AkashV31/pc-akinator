# Contributing

[How it works](how-it-works.md) shows where everything is. You need Go 1.27.5 or later, and nothing else for Windows and Linux. The Mac app is built on a Mac with the Xcode command line tools.

## Run it

```sh
go run ./cmd/pc-akinator
```

The page is built into the program, so start it again after a change in `ui/`.

## Test it

```sh
go vet ./...
go test ./...
```

After every push, GitHub runs the tests on Windows, macOS and Linux. It also opens the real app on Windows and macOS with `scripts/try-windows.ps1` and `scripts/try-mac.sh`.

The tests build a sample home folder and never touch your own files. The tests for libraries start a small made-up registry on your computer. With `PC_AKINATOR_ONLINE=1` they also ask the real ones, without installing anything. On a Mac, the test for removing moves one small sample folder to your Trash, and on Windows to your Recycle Bin.

## Add another app

Add a line to `appSpecs` in `internal/scanner/applist.go`:

```go
{name: "My Tool", ai: true, dirs: []string{"~/.mytool", "$R/MyTool"}, parts: []appPart{
	{"cache", "Cache", model.SafeEasy, "Made again automatically", ""},
	{"chats", "Chats", model.SafeCareful, "They can't be opened again after this", ""},
}},
```

| In a path | Windows | macOS | Linux |
| --- | --- | --- | --- |
| `~` | home folder | home folder | home folder |
| `$R` | `AppData\Roaming` | `~/Library/Application Support` and `~/.config` | `~/.config` |
| `$L` | `AppData\Local` | `~/Library/Caches` | not used |
| `$S` | `~/.local/share` | `~/.local/share` | `~/.local/share` |
| `$P` | Program Files | not used | `/opt` |

Mac programs and folders with other names go in `applist_mac.go`.

Pick the safety level with care. `SafeEasy` means that a tool brings it back on its own, `SafeCareful` that it may be lost for good, and `SafeInfo` that people can't remove it here. Whatever isn't described shows as "Everything else" and can't be removed.

Package caches and model folders are in `caches.go` and `models.go`.

A logo is optional. Add it to `ui/logos/logos.svg` as two `<symbol>`s that hold only shapes: `mono-mytool` in `currentColor`, for the bubbles, and `logo-mytool` in its own colors, for the lists. Leave the second out for a black logo. Then add the app's name to `LOGOS` in `ui/js/logos.js`. Use a drawing that its license lets you share, and note where it came from in `ui/logos/LICENSE.txt`.

## Make a release

1. Change the version in `cmd/pc-akinator/main.go` and `packaging/windows/winres.json`, and delete `cmd/pc-akinator/rsrc_windows_amd64.syso`. `scripts/build.sh` makes it again.
2. Update `docs/release-notes.md`, and the README, the guides and the pictures in `docs/images` where something changed.
3. Push, and wait until the tests pass. Each run keeps pictures of the real app on Windows and macOS under **Artifacts**.
4. On GitHub, choose **Releases > Draft a new release**, type a new tag such as `v2.10.0`, and publish. GitHub tests and builds everything again, and adds the files and the notes a few minutes later. Pushing a tag does the same.
