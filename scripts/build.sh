#!/bin/sh
# Builds the Windows and Linux versions. Needs only Go; runs on any system (Git Bash on Windows).
set -e
cd "$(dirname "$0")/.."
mkdir -p dist
# Icon, version and settings of the .exe. Delete this file after changing the version in packaging/windows.
[ -f cmd/pc-akinator/rsrc_windows_amd64.syso ] || go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --in packaging/windows/winres.json --out cmd/pc-akinator/rsrc
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/PC-Akinator.exe ./cmd/pc-akinator
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/pc-akinator-linux ./cmd/pc-akinator
