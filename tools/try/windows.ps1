# Installs the planner on Windows as a user would, opens it from the Start menu, and takes pictures of it.
# For a computer that is thrown away afterwards (.github/workflows/package.yml):
#
#	tools/try/windows.ps1 dist shots
param([string]$Dist, [string]$Shots)
$ErrorActionPreference = 'Stop'
if (-not $env:CI) { throw 'This installs programs and changes the hosts file. It is only for CI.' }
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$null = New-Item -ItemType Directory -Force $Shots
$Shots = (Resolve-Path $Shots).Path
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Runtime.InteropServices;
public static class Native {
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr w);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr w, IntPtr dc, uint flags);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr w, out Rect r);
  public struct Rect { public int Left, Top, Right, Bottom; }
}
'@
$null = [Native]::SetProcessDPIAware()

function Say($text) { Write-Host "`n== $text" }
function Shoot($name) {
  $b = [Windows.Forms.SystemInformation]::VirtualScreen
  $picture = [Drawing.Bitmap]::new($b.Width, $b.Height)
  [Drawing.Graphics]::FromImage($picture).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size)
  $picture.Save("$Shots\$name.png")
  $picture
}
# The window alone, even if something else covers it, such as the settings that a new Windows 11 asks for.
function Portray($window, $name) {
  $r = [Native+Rect]::new()
  $null = [Native]::GetWindowRect($window, [ref]$r)
  $picture = [Drawing.Bitmap]::new($r.Right - $r.Left, $r.Bottom - $r.Top)
  $to = [Drawing.Graphics]::FromImage($picture)
  $dc = $to.GetHdc()
  $null = [Native]::PrintWindow($window, $dc, 2) # 2: also what the graphics card has drawn
  $to.ReleaseHdc($dc)
  $picture.Save("$Shots\$name.png")
  $picture, $r
}
function Fail($text) { $null = Shoot 'windows-failed'; throw $text }
function Wait-For($seconds, $what, [scriptblock]$test) {
  $clock = [Diagnostics.Stopwatch]::StartNew()
  while ($clock.Elapsed.TotalSeconds -lt $seconds) {
    try { if (& $test) { return $clock.Elapsed.TotalSeconds } } catch {}
    Start-Sleep -Milliseconds 100
  }
  Fail "$what (waited $seconds seconds)"
}
function Planner { Get-Process course-query -ErrorAction SilentlyContinue }
# $null -ne 0 is true, so a planner that is not there yet has to be told apart from one with a window.
$window = { $p = Planner; $p -and $p.MainWindowHandle -ne 0 }
$answers = { (Invoke-RestMethod http://127.0.0.1:8765/api/status -TimeoutSec 3).semester -eq '1152' }

Get-ComputerInfo OsName, OsBuildNumber, OsArchitecture | Format-List
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }

# No test asks the school for anything: it finds the courses of today already there.
Add-Content "$env:SystemRoot\System32\drivers\etc\hosts" "`n127.0.0.1 querycourse.ntust.edu.tw"
$cache = New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\course-query"
$courses = [IO.File]::ReadAllText("$PSScriptRoot\courses.json").Replace('NOW', (Get-Date -Format 'yyyy-MM-ddTHH:mm:sszzz'))
[IO.File]::WriteAllText("$cache\latest.json", $courses)

Say 'Installing'
$setup = Get-ChildItem "$Dist\course-query-setup-*-$arch.exe"
$done = Start-Process $setup /S -PassThru -Wait
if ($done.ExitCode) { throw "the installer failed: $($done.ExitCode)" }
$folder = "$env:LOCALAPPDATA\Programs\course-query"
$exe = "$folder\course-query.exe"
$shortcut = "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\臺科大課程查詢.lnk"
foreach ($file in $exe, $shortcut) { if (-not (Test-Path $file)) { Fail "$file is missing" } }
(Get-Item $exe).VersionInfo | Format-List ProductName, FileDescription, ProductVersion, FileVersion

Say 'Opening it from the Start menu'
explorer.exe $shortcut
$answered = Wait-For 60 'the planner does not answer' $answers
$shown = Wait-For 60 'no window' $window
Write-Host ('It answered after {0:n1} s, and the window came {1:n1} s later' -f $answered, $shown)
$planner = Planner
if ($planner.MainWindowTitle -ne '臺科大課程查詢') { Fail "the window is called '$($planner.MainWindowTitle)'" }
# A console window would be a conhost or a Windows Terminal that belongs to the planner.
$consoles = Get-CimInstance Win32_Process -Filter "ParentProcessId=$($planner.Id)" | Where-Object Name -in conhost.exe, OpenConsole.exe, WindowsTerminal.exe
if ($consoles) { Fail "a console opened with it: $($consoles.Name)" }
$null = Wait-For 60 'no web view' { Get-Process msedgewebview2 }
$null = [Native]::SetForegroundWindow($planner.MainWindowHandle)
Start-Sleep 8
$null = Shoot 'windows'
$picture, $r = Portray $planner.MainWindowHandle 'windows-window'
$screen = [Windows.Forms.Screen]::PrimaryScreen.WorkingArea
Write-Host "The window is at $($r.Left),$($r.Top) to $($r.Right),$($r.Bottom) on a screen of $screen"
# Windows counts an invisible border of some pixels as a part of the window, except at the top.
if ($r.Top -lt $screen.Top -or $r.Left -lt $screen.Left - 16 -or $r.Right -gt $screen.Right + 16) { Fail 'the window is larger than the screen' }
# A page that did not draw is one flat colour.
$seen = @{}
foreach ($y in 100..($picture.Height - 100)) { foreach ($x in 1..99) { $seen[$picture.GetPixel($picture.Width * $x / 100, $y).ToArgb()] = 1 } }
Write-Host "$($seen.Count) colours in the window"
if ($seen.Count -lt 30) { Fail 'the window is blank' }

Say 'Using the commands beside it'
$found = cmd /c "`"$exe`" search 測試"
$found
if ($LASTEXITCODE -or -not ($found -match 'CS1000301')) { Fail 'the search found nothing' }
& $exe plan add CS1000301
if ($LASTEXITCODE) { Fail 'the course was not added' }
& $exe show NOPE
if ($LASTEXITCODE -ne 1) { Fail 'the terminal did not wait for the command' }
Start-Sleep 2
$null = Shoot 'windows-added'

Say 'Opening it again brings up the same window'
explorer.exe $shortcut
Start-Sleep 4
if (@(Planner).Count -ne 1) { Fail "$(@(Planner).Count) planners" }

Say 'Opening it right after closing it gives a new one'
$old = (Planner).Id
$null = (Planner).CloseMainWindow()
explorer.exe $shortcut
$null = Wait-For 30 'no new window' { @(Planner).Count -eq 1 -and (Planner).Id -ne $old -and (& $window) -and (& $answers) }
Start-Sleep 2
if (-not (Planner)) { Fail 'the new one has ended' }

Say 'Closing the window stops it'
$null = (Planner).CloseMainWindow()
$null = Wait-For 15 'still running after its window was closed' { -not (Planner) }
$saved = "$env:APPDATA\course-query\plan-1152.json"
if (-not (Select-String -Quiet CS1000301 $saved)) { Fail 'the timetable was not saved' }

Say 'Another port is used if the usual one is taken'
function Occupy($port) { $l = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, $port); $l.Start(); $l }
$others = @(Occupy 8765)
explorer.exe $shortcut
$null = Wait-For 30 'the planner is not on the next port' { (Invoke-RestMethod http://127.0.0.1:8766/api/status -TimeoutSec 3).semester -eq '1152' }
$null = Wait-For 30 'no window on the next port' $window
if ((Get-Content "$env:APPDATA\course-query\running.lock") -ne '8766') { Fail 'the lock does not have the port' }
& $exe status
if ($LASTEXITCODE) { Fail 'the commands do not find the port' }
& $exe -port 9000
if (@(Planner).Count -ne 1) { Fail "$(@(Planner).Count) planners, on different ports" }
$null = (Planner).CloseMainWindow()
$null = Wait-For 15 'still running after its window was closed' { -not (Planner) }

Say 'It explains that no port is free'
$others += 8766, 8767, 18765, 28765 | ForEach-Object { Occupy $_ }
explorer.exe $shortcut
$null = Wait-For 30 'no dialog' $window
Start-Sleep 2
$null = Shoot 'windows-port'
$null = (Planner).CloseMainWindow()
$null = Wait-For 15 'the dialog did not close' { -not (Planner) }
$others | ForEach-Object { $_.Stop() }

Say 'Uninstalling'
Start-Process "$folder\Uninstall.exe" /S -Wait
$null = Wait-For 30 'the program is still there' { -not (Test-Path $exe) -and -not (Test-Path $shortcut) }
if (-not (Test-Path $saved)) { Fail 'the timetable went with the program' }
Say 'All good'
exit 0 # and not what the last command said, which was to fail
