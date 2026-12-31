# Opens the built Windows app on sample projects, checks that its window works,
# and saves pictures in dist/try. Used on GitHub, where nobody is looking.
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$out = New-Item -ItemType Directory -Force dist/try
$app = Resolve-Path dist/PC-Akinator.exe
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Runtime.InteropServices;
public static class Win {
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr w, int how);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr w);
  [DllImport("user32.dll")] public static extern IntPtr PostMessage(IntPtr w, uint m, IntPtr a, IntPtr b);
  [DllImport("user32.dll")] public static extern IntPtr GetDlgItem(IntPtr w, int id);
}
'@
function Picture($name) {
  $b = [System.Windows.Forms.SystemInformation]::VirtualScreen
  $i = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  try { [System.Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size); $i.Save("$out\$name.png") } catch { "no picture: $_" }
}
function Until($seconds, $what, $test) {
  for ($n = 0; $n -lt $seconds * 2; $n++) { if (& $test) { return }; Start-Sleep -Milliseconds 500 }
  Picture failed; throw "did not happen: $what"
}
# GitHub's machines run everything as administrator, so the app first asks if that is all right.
function Accept {
  Until 20 'the question about administrator rights' { [Win]::FindWindow('#32770', 'PC Akinator') -ne 0 }
  [void][Win]::PostMessage([Win]::FindWindow('#32770', 'PC Akinator'), 0x111, [IntPtr]6, [IntPtr]0) # Yes
}

$home2 = Join-Path $env:RUNNER_TEMP 'home'
$env:USERPROFILE = $home2; $env:LOCALAPPDATA = "$home2\AppData\Local"; $env:APPDATA = "$home2\AppData\Roaming"
function Big($mb, $path) { $p = Join-Path $home2 $path; New-Item -ItemType Directory -Force (Split-Path $p) | Out-Null; $f = [IO.File]::Create($p); $f.SetLength($mb * 1MB); $f.Close() }
Big 60 'AppData\Roaming\Claude\vm_bundles\disk'
Big 40 'AppData\Local\pip\cache\x'
Big 90 '.cache\huggingface\hub\models--openai--whisper-small\blobs\a'
Big 70 'Desktop\Dev\chat-bot\.venv\Lib\site-packages\torch\x.pyd'
Set-Content "$home2\Desktop\Dev\chat-bot\.venv\pyvenv.cfg" ''
Set-Content "$home2\Desktop\Dev\chat-bot\app.py" 'load("openai/whisper-small")'

$first = Start-Process $app -PassThru
Until 20 'the question about administrator rights' { [Win]::FindWindow('#32770', 'PC Akinator') -ne 0 }
Picture administrator
Accept
Until 60 'the window' { [Win]::FindWindow('webview', 'PC Akinator') -ne 0 }
$state = "$env:LOCALAPPDATA\PC-Akinator\state.json"
Until 400 'a finished scan' { (Test-Path $state) -and (Select-String -Quiet -SimpleMatch '"scan":{' $state) }
Start-Sleep 5
Picture window

$window = [Win]::FindWindow('webview', 'PC Akinator')
[void][Win]::ShowWindow($window, 6) # minimise
Until 10 'minimising' { [Win]::IsIconic($window) }
$second = Start-Process $app -PassThru
Accept
Until 20 'the second copy handing over' { $second.HasExited }
Until 10 'the first window coming back' { -not [Win]::IsIconic($window) }
if ($first.HasExited) { throw 'the first copy quit' }
Picture second-start
[void][Win]::PostMessage($window, 0x10, [IntPtr]0, [IntPtr]0) # close
Until 30 'quitting when the window closes' { $first.HasExited }

# The background watch: it remembers what is there, notices a big download, and
# opens the app when its message is clicked.
$data = "$env:LOCALAPPDATA\PC-Akinator"
$version = (Select-String -Path cmd/pc-akinator/main.go -Pattern '^var version = "(.*)"').Matches.Groups[1].Value
function Watch($on) {
  @{ on = $on; limit = 200MB; signIn = $false; exe = "$app"; version = $version } | ConvertTo-Json | Set-Content "$data\watch.new"
  Move-Item -Force "$data\watch.new" "$data\watch.json"
}
Watch $true
$watcher = Start-Process $app '--watch' -PassThru
Until 20 'the icon of the watch' { [Win]::FindWindow('PCAkinatorWatch', 'PC Akinator watch') -ne 0 }
Until 300 'the first look' { Test-Path "$data\watch-notes.json" }
Start-Sleep 5
Big 400 'Desktop\Dev\chat-bot\.venv\Lib\site-packages\cuda\x.pyd'
Until 300 'noticing the download' { (Get-Content -Raw "$data\watch-notes.json") -match '"name":"chat-bot"' }
(Get-Content -Raw "$data\watch-notes.json") -replace '^.*"news":', 'News: '
Start-Sleep 3
Picture watch
[void][Win]::PostMessage([Win]::FindWindow('PCAkinatorWatch', 'PC Akinator watch'), 0x8001, [IntPtr]1, [IntPtr]0x405) # a click on the message
Accept
Until 60 'the window' { [Win]::FindWindow('webview', 'PC Akinator') -ne 0 }
Watch $false
Until 20 'the watch stopping' { $watcher.HasExited }
[void][Win]::PostMessage([Win]::FindWindow('webview', 'PC Akinator'), 0x10, [IntPtr]0, [IntPtr]0)
'The Windows app opens, scans, stays single, watches and quits.'
