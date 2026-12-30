# Installs dist\tools.exe, starts it at each Windows sign-in (hidden, through a
# shortcut in the Startup folder), then starts it now.
param([string] $Destination = (Join-Path $env:LOCALAPPDATA 'Programs\Tools'))
$ErrorActionPreference = 'Stop'

$source = Join-Path $PSScriptRoot 'dist\tools.exe'
if (-not (Test-Path $source)) { throw "$source not found: run .\build.ps1 first." }
$target = Join-Path $Destination 'tools.exe'

$running = Get-Process -Name tools -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $target }
if ($running) { throw "$target is running: quit it (notification icon menu, Quit), then try again." }

New-Item -ItemType Directory -Force $Destination | Out-Null
Copy-Item $source $target -Force

$link = Join-Path ([Environment]::GetFolderPath('Startup')) 'Tools.lnk'
$shortcut = (New-Object -ComObject WScript.Shell).CreateShortcut($link)
$shortcut.TargetPath = $target
$shortcut.Arguments = '-tray'
$shortcut.WorkingDirectory = $Destination
$shortcut.Description = 'Tools: keep awake and FlashAlert'
$shortcut.Save()

Start-Process $target -ArgumentList '-tray' -WorkingDirectory $Destination
Write-Host "Installed $target; startup shortcut: $link"
