# Builds dist\tools.exe (a GUI application, without a console).
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

# Windows resources: manifest (visual styles, DPI awareness), icons, version info.
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
if ($LASTEXITCODE) { exit $LASTEXITCODE }

go test ./...
if ($LASTEXITCODE) { exit $LASTEXITCODE }

go build -trimpath -ldflags '-H windowsgui -s -w' -o dist\tools.exe .
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Write-Host 'dist\tools.exe'
