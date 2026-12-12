# Rebuilds android/app/libs/rankcore.aar from the desktop's own ranking code (internal/sources) with gomobile.
# Needs: Go, gomobile (go install golang.org/x/mobile/cmd/gomobile@latest) and the Android NDK.
# Builds for 64-bit and 32-bit ARM: phones are arm64, but many Android TVs are still armeabi-v7a, and an
# arm64-only APK fails on them with INSTALL_FAILED_NO_MATCHING_ABIS.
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
    # -s -w strips symbol/debug names from libgojni.so (~30% smaller APK); runtime speed is unchanged.
    & $gm bind '-target=android/arm64,android/arm' -androidapi 26 -javapkg app.movio.core '-ldflags=-s -w -checklinkname=0' -o android\app\libs\rankcore.aar ./mobilecore
    # libc++_shared.so for both ABIs (the Go library and the app's other native code link it); build output, kept out of git
    $sysroot = "$env:ANDROID_NDK_HOME\toolchains\llvm\prebuilt\windows-x86_64\sysroot\usr\lib"
    foreach ($abi in @(@("arm64-v8a", "aarch64-linux-android"), @("armeabi-v7a", "arm-linux-androideabi"))) {
        New-Item -ItemType Directory -Force "android\app\src\main\jniLibs\$($abi[0])" | Out-Null
        Copy-Item "$sysroot\$($abi[1])\libc++_shared.so" "android\app\src\main\jniLibs\$($abi[0])\libc++_shared.so" -Force
    }
} finally {
    Copy-Item "$env:TEMP\go.mod.orig" go.mod -Force; Copy-Item "$env:TEMP\go.sum.orig" go.sum -Force
}
