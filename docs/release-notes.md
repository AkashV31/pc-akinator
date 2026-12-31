**Faster and lighter.** The sizes and lists are the same as in 2.9.0.

- **Scan:** about a third faster on Linux in our tests, and up to twice as fast on macOS. Windows was already quick, and stays about the same.
- **Bubbles:** with hundreds of small items in one app, such as chats or editor workspaces, bubbles open about four times as fast.
- **Memory:** the app gives back what a scan needed as soon as it is done.
- **Watch:** its checks use the faster scan too, so they take less of the processor.

New in 2.9: a [security check of installed libraries and a watch for big downloads](https://github.com/AkashV31/pc-akinator/releases/tag/v2.9.0).

| System | File |
| --- | --- |
| Windows 10 or 11 | `PC-Akinator.exe` |
| macOS 13 or later, Apple and Intel | `PC-Akinator-mac.zip` |
| Linux, 64-bit Intel or AMD | `pc-akinator-linux` |

The files are not signed, so Windows and macOS warn you the first time. The [README](https://github.com/AkashV31/pc-akinator#download) explains how to open them. `SHA256SUMS.txt` lists a checksum for each file.
