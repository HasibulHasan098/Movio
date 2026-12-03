# Builds Movio.exe (portable) and Movio-Setup-<version>.exe (installer) into dist/.
# Needs only the Go toolchain. Run from the repo root:  .\build.ps1 [-Version 2.0.0]
param([string]$Version = "2.0.0")
$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "0"
$flags = "-s -w -H windowsgui -X main.version=$Version -X movio/internal/util.Version=$Version"

New-Item -ItemType Directory -Force dist, installer/payload | Out-Null

go run ./tools/mksyso assets/movio.ico rsrc_windows_amd64.syso $Version "Movio"
go build -trimpath -ldflags $flags -o dist/Movio.exe .
Copy-Item dist/Movio.exe installer/payload/Movio.exe -Force

go run ./tools/mksyso assets/movio.ico installer/rsrc_windows_amd64.syso $Version "Movio Setup"
go build -trimpath -ldflags $flags -o "dist/Movio-Setup-$Version.exe" ./installer

Get-ChildItem dist | Select-Object Name, @{n='MB'; e={[math]::Round($_.Length/1MB, 1)}}
