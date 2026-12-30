# Security

PC Akinator reads files that other programs wrote, and it can delete things. This page says how it keeps both safe.

## No administrator rights

It refuses to start as administrator or with sudo. Any program you run can change the files this app reads, so extra rights could be misused. On a PC where User Account Control is off, Windows gives every program those rights, so the app warns you and asks first.

## What it reads

- Nothing from your projects, packages or containers is ever run or installed.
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

## The window

- The page is served on `127.0.0.1`, so other computers can't reach it.
- Each start makes a new random key that every request needs. Web pages can't use the app. On macOS and Linux, connections from other users of the computer are dropped.
- The page can only load files that are built into the program.

## Internet

The app makes no internet connections of its own and sends no usage data. Its window uses a browser engine. On Linux, a Chrome-type window is started with the internet switched off. If the page opens in your normal browser instead, or on Windows, where the window is part of Microsoft Edge, the browser may contact its maker on its own.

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
