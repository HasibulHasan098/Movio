# Building Movio

You only need the [Go toolchain](https://go.dev/dl/) (the version in `go.mod`) on Windows. No C compiler is required.

```powershell
git clone https://github.com/HasibulHasan098/Movio.git
cd Movio
.\build.ps1            # writes dist\Movio.exe and dist\Movio-Setup-3.2.0.exe
.\build.ps1 -Version 1.2.0
```

`build.ps1` does three things:

1. Generates the Windows resource (icon, version info, manifest) for `Movio.exe` with `tools/mksyso`.
2. Builds `dist\Movio.exe` and copies it into `installer\payload`.
3. Generates the installer resource and builds `dist\Movio-Setup-<version>.exe`.

To build just the app: `go build -ldflags "-H windowsgui" .`

The version number is injected with `-X movio/internal/util.Version=<version>` (the installer uses `-X main.version`).

## Dev helpers

Movio can render any screen headlessly to a PNG, which is how the README screenshots are made:

```powershell
$env:MOVIO_SHOT = "home.png"; $env:MOVIO_SHOTW = 1600; $env:MOVIO_SHOTH = 1000
.\dist\Movio.exe home            # also: browse:movie, title:movie:tt1375666, title:series:tt0903747, settings, library
```

| Variable | Effect |
| --- | --- |
| `MOVIO_LOG=file` | Write a debug log |
| `MOVIO_SHOT`, `MOVIO_SHOTW`, `MOVIO_SHOTH`, `MOVIO_SHOTWAIT` | Render a route to a PNG |
| `MOVIO_SRCTEST=movie:tt0816692` | Print the ranked sources for a title |
| `MOVIO_CACHE_MB=64` | Override the 1 GB torrent cache limit (testing) |
| `MOVIO_FAKEVER=0.0.1` | Pretend to be an older version to test the updater |
| `MOVIO_SHOTUPD=1` | Show the update card in a screenshot |

Frame a screenshot for the README: `go run ./tools/frame in.png out.png`. Regenerate the banner: `go run ./tools/banner`.

## Android app

The Android app lives in `android/` (Kotlin, Jetpack Compose, Media3). The ranking, matching and torrent code is the desktop's own Go code, built into a library with gomobile (`mobilecore/` is the bridge).

Needs: JDK 17, the Android SDK and NDK (`ANDROID_HOME`), Go, and gomobile (`go install golang.org/x/mobile/cmd/gomobile@latest`).

```powershell
.\android\gocore\build.ps1             # builds android\app\libs\rankcore.aar (arm64 + 32-bit ARM) and copies libc++_shared.so for both ABIs into jniLibs
cd android
.\gradlew :app:assembleRelease         # writes app\build\outputs\apk\release\app-release.apk
```

`rankcore.aar` and `libc++_shared.so` are build outputs and are not kept in git. `build.ps1` swaps `go.mod` for `android/gocore/gomobile.mod` while it runs and puts the desktop one back, so the desktop module files never change. The APK carries both `arm64-v8a` and `armeabi-v7a` native code, so the one file installs on phones and on 32-bit TVs (an arm64-only APK fails on those TVs with `INSTALL_FAILED_NO_MATCHING_ABIS`). The release APK is signed with the debug key; use your own key for a store build.

## Releasing

1. Bump the default `Version` in `internal/util/util.go`, the installer's `version`, `build.ps1`, and `versionName` / `versionCode` in `android/app/build.gradle.kts`, and add an entry to [`CHANGELOG.md`](../CHANGELOG.md).
2. Run `.\build.ps1 -Version x.y.z`, then build the APK as above and copy it to `Movio-x.y.z.apk`.
3. Create a GitHub release tagged `vx.y.z` and attach `Movio-Setup-x.y.z.exe` and `Movio-x.y.z.apk`. The Windows updater looks for an asset named `Movio-Setup-*.exe` and the Android updater for `*.apk` on the latest release.

## Layout

See [ARCHITECTURE.md](ARCHITECTURE.md).
