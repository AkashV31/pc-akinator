#!/bin/bash
# Opens the built Mac app on sample projects, checks that its window works, and
# saves pictures in dist/try. Used on GitHub, where nobody is looking.
set -eu
cd "$(dirname "$0")/.."
out="$PWD/dist/try"
home=$(mktemp -d)
mkdir -p "$out"
big() { mkdir -p "$(dirname "$home/$2")"; mkfile "$1" "$home/$2"; }
big 60m "Library/Application Support/Claude/vm_bundles/disk"
big 40m "Library/Caches/pip/x"
big 90m ".cache/huggingface/hub/models--openai--whisper-small/blobs/a"
big 70m "Desktop/Dev/chat-bot/.venv/lib/python3.13/site-packages/torch/x.so"
big 50m "Library/Developer/Xcode/DerivedData/Weather-abc/x"
touch "$home/Desktop/Dev/chat-bot/.venv/pyvenv.cfg"
echo 'load("openai/whisper-small")' > "$home/Desktop/Dev/chat-bot/app.py"
app="$PWD/dist/PC Akinator.app/Contents/MacOS/pc-akinator"
state="$home/Library/Application Support/PC-Akinator/state.json"

file "$app"
HOME="$home" "$app" & pid=$!
for _ in $(seq 400); do [ -f "$state" ] && grep -q '"scan":{' "$state" && break; sleep 1; done
grep -q '"scan":{' "$state" || { echo "the window did not start a scan"; screencapture -x "$out/failed.png" || true; exit 1; }
sleep 5
screencapture -x "$out/window.png" || echo "no picture"

HOME="$home" "$app" & second=$! # a second start must hand over to the first and quit
for _ in $(seq 20); do kill -0 $second 2>/dev/null || break; sleep 1; done
if kill -0 $second 2>/dev/null; then echo "a second copy kept running"; exit 1; fi
kill -0 $pid || { echo "the first copy quit"; exit 1; }
sleep 2
screencapture -x "$out/second-start.png" || true
kill $pid
sleep 1

# The background watch: it remembers what is there, notices a big download, and
# opens the app when that is opened in Finder.
data=$(dirname "$state")
version=$("$app" --version | sed 's/.* //')
watch() { echo "{\"on\":$1,\"limit\":209715200,\"signIn\":false,\"exe\":\"$app\",\"version\":\"$version\"}" > "$data/watch.new"; mv "$data/watch.new" "$data/watch.json"; }
watch true
HOME="$home" "$app" --watch & watcher=$!
for _ in $(seq 400); do [ -f "$data/watch-notes.json" ] && break; sleep 1; done
[ -f "$data/watch-notes.json" ] || { echo "the first look of the watch did not end"; exit 1; }
big 400m "Desktop/Dev/chat-bot/.venv/lib/python3.13/site-packages/cuda/x.so"
for _ in $(seq 200); do grep -q '"name":"chat-bot"' "$data/watch-notes.json" && break; sleep 1; done
grep -o '"news":.*' "$data/watch-notes.json"
grep -q '"name":"chat-bot"' "$data/watch-notes.json" || { echo "the watch did not notice the download"; date; df -m "$home"; ls -la "$data"; exit 1; }
sleep 3
screencapture -x "$out/watch.png" || true
open "dist/PC Akinator.app"
sleep 8
pgrep -fl "PC Akinator.app/Contents/MacOS"
[ "$(pgrep -f "PC Akinator.app/Contents/MacOS" | wc -l)" -ge 2 ] || { echo "the window did not open while the watch was on"; exit 1; }
watch false
for _ in $(seq 20); do kill -0 $watcher 2>/dev/null || break; sleep 1; done
if kill -0 $watcher 2>/dev/null; then echo "the watch did not stop"; exit 1; fi
pkill -f "PC Akinator.app/Contents/MacOS"
sleep 2

# The signed app, opened the way Finder does it.
open -n "dist/PC Akinator.app"
sleep 10
pgrep -f "PC Akinator.app/Contents/MacOS" || { echo "open did not start the app"; exit 1; }
osascript -e 'tell application id "io.github.akashv31.pc-akinator" to quit' || pkill -f "PC Akinator.app/Contents/MacOS"
sleep 3
if pgrep -f "PC Akinator.app/Contents/MacOS"; then echo "it did not quit"; exit 1; fi
echo "The Mac app opens, scans, stays single, watches and quits."
