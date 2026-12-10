# Rebuilds android/app/libs/rankcore.aar from the desktop's own ranking code (internal/sources) with gomobile.
# Needs: Go, gomobile (go install golang.org/x/mobile/cmd/gomobile@latest) and the Android NDK.
# gomobile wants golang.org/x/mobile in go.mod; the desktop's go.mod is left alone: the module file is swapped for the
# build (android/gocore/gomobile.mod) and put back afterwards.
$ErrorActionPreference = 'Stop'
$root = Resolve-Path "$PSScriptRoot\..\.."
Set-Location $root
if (-not $env:ANDROID_NDK_HOME) { $env:ANDROID_NDK_HOME = (Get-ChildItem "$env:ANDROID_HOME\ndk" -Directory | Sort-Object Name | Select-Object -Last 1).FullName }
$gm = "$env:USERPROFILE\go\bin\gomobile.exe"
Copy-Item go.mod "$env:TEMP\go.mod.orig" -Force; Copy-Item go.sum "$env:TEMP\go.sum.orig" -Force
try {
    Copy-Item android\gocore\gomobile.mod go.mod -Force; Copy-Item android\gocore\gomobile.sum go.sum -Force
    New-Item -ItemType Directory -Force android\app\libs | Out-Null
    & $gm bind -target=android/arm64 -androidapi 26 -javapkg app.movio.core '-ldflags=-checklinkname=0' -o android\app\libs\rankcore.aar ./mobilecore
} finally {
    Copy-Item "$env:TEMP\go.mod.orig" go.mod -Force; Copy-Item "$env:TEMP\go.sum.orig" go.sum -Force
}
