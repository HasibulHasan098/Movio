# Building Movio

You only need the [Go toolchain](https://go.dev/dl/) (the version in `go.mod`) on Windows. No C compiler is required.

```powershell
git clone https://github.com/HasibulHasan098/Movio.git
cd Movio
.\build.ps1            # writes dist\Movio.exe and dist\Movio-Setup-1.0.0.exe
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

## Releasing

1. Bump the default `Version` in `internal/util/util.go` and the installer's `version`, and add an entry to [`CHANGELOG.md`](../CHANGELOG.md).
2. Run `.\build.ps1 -Version x.y.z`.
3. Create a GitHub release tagged `vx.y.z` and attach `Movio-Setup-x.y.z.exe` and `Movio.exe`. The in-app updater looks for an asset named `Movio-Setup-*.exe` on the latest release.

## Layout

See [ARCHITECTURE.md](ARCHITECTURE.md).
