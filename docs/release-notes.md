**Faster.** This version fixes speed problems in 2.8.0.

- **First scan:** 2 to 3 times faster on Linux and macOS in our tests, and at least 5 times faster on Windows.
- **Docker:** the scan no longer waits for it. Containers and images appear a moment later.
- **Many similar items:** with several hundred downloads of about the same size in one app, the window stayed empty after the scan. It now shows them.
- **Window:** Libraries, Docker, Clean up and Search react faster with long lists, and a scan leaves some of the processor free for other work.

New in 2.8: [Libraries](https://github.com/AkashV31/pc-akinator/blob/main/docs/user-guide.md), to check, update and install Python and Node.js packages.

| System | File |
| --- | --- |
| Windows 10 or 11 | `PC-Akinator.exe` |
| macOS 13 or later, Apple and Intel | `PC-Akinator-mac.zip` |
| Linux, 64-bit Intel or AMD | `pc-akinator-linux` |

The files are not signed, so Windows and macOS warn you the first time. The [README](https://github.com/AkashV31/pc-akinator#download) explains how to open them. `SHA256SUMS.txt` lists a checksum for each file.
