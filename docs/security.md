# Security

PC Akinator reads files that other programs wrote, and it can delete things. This page says how it keeps both safe.

## No administrator rights

It refuses to start as administrator or with sudo. Any program you run can change the files this app reads, so extra rights could be misused. On a PC where User Account Control is off, Windows gives every program those rights, so the app warns you and asks first.

## What it reads

- A scan never runs anything from your projects, packages or containers.
- Links are not followed when it measures or opens folders.
- Paths found in project files, chats and Docker labels are not trusted. Paths on other computers are ignored, because on Windows just looking at one sends your sign-in there.
- Files that are only in the cloud are not downloaded.

## What it removes

Nothing is removed until you tick it and confirm. Before each removal it checks again, and refuses:

- system folders, Program Files and Applications
- your home folder, a project, or any folder that holds one
- a folder that holds something marked "Check first" or "View only"
- something that turned into a link, or changed since the scan
- a path the last scan didn't find

The Recycle Bin or Trash is the default. Docker and Ollama delete permanently, and the app says so first.

## Installing libraries

Installing is the one thing that brings new code onto your computer, so it has its own rules:

- **You see the plan first.** It lists every package that would change, also the ones that come along.
- **Known harmful packages are stopped.** Each version is looked up in OSV, which includes the OpenSSF list of harmful packages, and in the security lists of PyPI and npm. If a list can't be reached, nothing is installed.
- **Checksums.** Every file has to match the checksum that PyPI or npm publishes.
- **No code runs while installing.** Python packages need a ready-made file (a wheel), and npm runs without install scripts.
- **Only PyPI and npm.** Links, git addresses, and other registries named by a project are refused.
- **Warnings** for names one letter away from a popular package, versions less than a week old, packages less than two months old, and rarely used npm packages.
- **Trust.** Changing a project starts its own Python, or npm inside it. The app asks once for each project whether you trust it.

What this can't do: a harmful package that nobody has reported yet passes these checks, and its code runs when your project uses it. Proof of where a package was built is shown as PyPI or npm reports it. The app doesn't verify the signature itself.

## The watch

The background watch is off until you turn it on.

- It runs as you, never as administrator. It only reads, and doesn't go online or open a connection that others could use.
- **Start it when I sign in** adds one entry, which goes away when you turn it off: `PC Akinator watch` under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` on Windows, `~/Library/LaunchAgents/io.github.akashv31.pc-akinator.watch.plist` on macOS, and `~/.config/autostart/pc-akinator-watch.desktop` on Linux.
- That entry starts the program from where it is now. Keep it in a folder that only you can change, not in one that is shared.

## The window

- The page is served on `127.0.0.1`, so other computers can't reach it.
- Each start makes a new random key that every request needs. Web pages can't use the app. On macOS and Linux, connections from other users of the computer are dropped.
- The page can only load files that are built into the program.

## Internet

The app sends no usage data. It goes online only on the Libraries page, when you check, look up or change something. The security check looks up everything that is installed. The app then sends package names and versions to `pypi.org`, `registry.npmjs.org`, `api.npmjs.org` and `api.osv.dev`. pip and npm download the files.

The app's window uses a browser engine. On Linux, a Chrome-type window is started with the internet switched off. If the page opens in your normal browser instead, or on Windows, where the window is part of Microsoft Edge, the browser may contact its maker on its own.

## Windows libraries

Windows libraries are only loaded from System32, never from the folder the program is in. A harmful file placed beside it, for example in Downloads, is not used.

## The files are not signed

Windows and macOS warn about that on the first start. Each release has a `SHA256SUMS.txt`. To check that your download is the file from the release, compare:

```
certutil -hashfile PC-Akinator.exe SHA256        (Windows)
shasum -a 256 PC-Akinator-mac.zip                (macOS)
sha256sum pc-akinator-linux                      (Linux)
```

## Report a problem

Please open an [issue](https://github.com/AkashV31/pc-akinator/issues). Don't put private details or a working attack in it; just say that you found a security problem.
