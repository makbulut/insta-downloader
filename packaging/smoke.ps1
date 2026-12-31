# Checks the real exe: the hidden browser runs, and the window opens and draws.
$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force smoke | Out-Null
$exe = Resolve-Path dist/InstaDownloader.exe

# Instagram may refuse a data centre, so only a working browser is required.
$env:INSTA_DOWNLOADER_FETCH_DIR = Join-Path $env:RUNNER_TEMP 'fetch'
$p = Start-Process $exe '--fetch','DhkBMRDFPog' -PassThru -RedirectStandardOutput smoke/fetch.json
if (-not $p.WaitForExit(60000)) { $p.Kill(); throw 'hidden browser hung' }
$post = Get-Content -Raw smoke/fetch.json | ConvertFrom-Json
Write-Host "fetch: $(@($post.media).Count) item(s), complete=$($post.complete)"

# The same steps as the window: preview a post and a reel, then save them.
$env:INSTA_DOWNLOADER_NO_WINDOW = '1'
$p = Start-Process $exe -PassThru -RedirectStandardOutput smoke/url.txt
Start-Sleep 3
$base = (Get-Content smoke/url.txt -TotalCount 1).Trim()
foreach ($link in 'https://www.instagram.com/p/DhkBMRDFPog/', 'https://www.instagram.com/reel/DhUFHRIBttP/') {
  $r = Invoke-RestMethod "${base}api/preview" -Method Post -Body (@{ url = $link } | ConvertTo-Json)
  if ($r.error) { Write-Host "::warning::$link not available here: $($r.error) $($r.detail)"; continue }
  $body = @{ post = $r.post; items = @(0..($r.items.Count - 1)) } | ConvertTo-Json
  $saved = Invoke-RestMethod "${base}api/save" -Method Post -Body $body
  if ($saved.error) { throw "save failed: $($saved.error)" }
  Write-Host "saved $($r.items.Count) item(s) of $link"
  Get-ChildItem $saved.folder -File | Where-Object Name -Match 'DhkBMRDFPog|DhUFHRIBttP' | ForEach-Object { Write-Host "  $($_.Name) $($_.Length)" }
}
$p.Kill()
Remove-Item Env:INSTA_DOWNLOADER_NO_WINDOW

$p = Start-Process $exe -PassThru
Start-Sleep 12
$p.Refresh()
if ($p.HasExited) { throw "app exited with $($p.ExitCode)" }
if ($p.MainWindowTitle -ne 'Insta Downloader') { throw "no window: '$($p.MainWindowTitle)'" }
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
[System.Drawing.Graphics]::FromImage($bmp).CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
$bmp.Save("$PWD/smoke/window.png")
$p.CloseMainWindow() | Out-Null
if (-not $p.WaitForExit(10000)) { $p.Kill(); throw 'app did not close' }
