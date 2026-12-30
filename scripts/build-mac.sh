#!/bin/sh
# Builds the Mac app for Apple and Intel processors. Run it on a Mac with Go and the Xcode command line tools.
set -e
cd "$(dirname "$0")/.."
version=$(sed -n 's/^var version = "\(.*\)"/\1/p' cmd/pc-akinator/main.go)
app="dist/PC Akinator.app"
rm -rf "$app" dist/icon.iconset
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" dist/icon.iconset
for arch in arm64 amd64; do
	CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "-s -w" -o "dist/mac-$arch" ./cmd/pc-akinator
done
lipo -create -output "$app/Contents/MacOS/pc-akinator" dist/mac-arm64 dist/mac-amd64
sed "s/VERSION/$version/" packaging/macos/Info.plist > "$app/Contents/Info.plist"
for n in 16 32 128 256 512; do
	sips -z $n $n packaging/macos/icon.png --out "dist/icon.iconset/icon_${n}x$n.png" >/dev/null
	sips -z $((n * 2)) $((n * 2)) packaging/macos/icon.png --out "dist/icon.iconset/icon_${n}x$n@2x.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/icon.icns" dist/icon.iconset
codesign --force --sign - "$app" # no Apple certificate: this only seals the app against changes
codesign --verify --strict "$app"
rm -rf dist/PC-Akinator-mac.zip dist/mac-arm64 dist/mac-amd64 dist/icon.iconset
ditto -c -k --keepParent "$app" dist/PC-Akinator-mac.zip
