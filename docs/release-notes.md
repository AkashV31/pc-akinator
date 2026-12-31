**New:** a security check of everything you have installed, and a watch that tells you about big downloads.

- **Security check:** on the Libraries page, **Check everything** looks up every Python and Node.js package it found, also those brought along by others. It shows the versions that are known to be harmful or to have security problems, where they are, and what to do.
- **Watch for big downloads:** turn it on with **Watch** at the bottom left. A small icon stays next to the clock and tells you when a project or app has grown by 1 GB, or the size you choose. It is off until you turn it on.
- **Shared files:** when tools such as uv give several projects the same files, sizes now stay the same from scan to scan, and every project stays in the list (macOS and Linux).
- **Many small items** are grouped by name, so each one is a few clicks away.

**Also fixed since 2.8.0:**

- **First scan:** 2 to 3 times faster on Linux and macOS in our tests, and at least 5 times faster on Windows.
- **Docker:** the scan no longer waits for it. The Docker page says when it is still being read.
- **Empty window:** with several hundred downloads of about the same size in one app, no bubbles appeared after the scan. Now they do.
- **Window:** Libraries, Docker, Clean up and Search react faster with long lists.

The [user guide](https://github.com/AkashV31/pc-akinator/blob/main/docs/user-guide.md) explains the security check and the watch.

| System | File |
| --- | --- |
| Windows 10 or 11 | `PC-Akinator.exe` |
| macOS 13 or later, Apple and Intel | `PC-Akinator-mac.zip` |
| Linux, 64-bit Intel or AMD | `pc-akinator-linux` |

The files are not signed, so Windows and macOS warn you the first time. The [README](https://github.com/AkashV31/pc-akinator#download) explains how to open them. `SHA256SUMS.txt` lists a checksum for each file.
