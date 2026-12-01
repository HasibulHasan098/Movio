<p align="center">
  <img src="docs/banner.png" alt="Movio - ad-free movies, series and anime" width="100%">
</p>

<p align="center">
  A light, native Windows app for finding and watching movies, series and anime.<br>
  No ads, no trackers, no browser engine: the interface and backend are written in Go, and playback uses an embedded libmpv.
</p>

<p align="center">
  <a href="../../releases/latest"><b>Download</b></a> &nbsp;·&nbsp;
  <a href="#features">Features</a> &nbsp;·&nbsp;
  <a href="#build-from-source">Build</a> &nbsp;·&nbsp;
  <a href="#how-sources-work">Sources</a>
</p>

---

## Screenshots

| Home | Title page |
| --- | --- |
| ![Home](docs/home.png) | ![Title](docs/title.png) |

| Browse | Player and sources |
| --- | --- |
| ![Browse](docs/browse.png) | ![Player](docs/player.png) |

## Features

**Browse and discover**
- Netflix-style home: hero banner with a thumbnail picker, Top 10, genre rows, *Continue Watching* and *My Watchlist*.
- Movies, Series and Anime pages with genre and year filters; live search as you type (Enter on an exact title opens it).
- Title pages with logo art, cast, director, trailer, IMDb link, seasons and episodes with progress bars, and *More like this*.
- Library with watchlist, history and named playlists; profiles with separate data; backup and restore.

**Player**
- [libmpv](https://mpv.io) with hardware decoding (D3D11), driven from Go and embedded in the exe.
- Audio and subtitle tracks, OpenSubtitles subtitles, subtitle size and delay, speed, aspect, sleep timer, screenshots.
- Auto-hiding controls, true fullscreen (covers the taskbar), click to pause, double-click for fullscreen, resume where you left off, auto-next episode.
- Custom top bar and window controls instead of the default title bar.

**Sources, ranked for you**
- Uses the same sources as the web version of Movio: two [Nuvio](https://github.com/yoruix/nuvio-providers) provider repos, plus any Stremio addon you add.
- Every result is scored against the title (season, episode, year, sequels), de-duplicated, health-probed and ranked. The best one starts automatically; if it fails, Movio switches to the next.
- A readable Sources panel: quality, health, latency, size, codec, HDR, audio and seeders, with filters and sorting.
- Torrent sources stream through a built-in pure-Go torrent engine.

**Small and quick**
- About 35 MB of memory on the home page; the JavaScript runtime used for source scripts is released after every search.
- Single file install, no administrator rights, no dependencies.
- Updates itself: on launch Movio checks the latest GitHub release and offers a one-click update.

## Install

1. Download **Movio-Setup-x.y.z.exe** from the [latest release](../../releases/latest).
2. Run it: a short wizard lets you pick the folder and shortcuts, shows progress, and can launch Movio when done. Default location is `%LOCALAPPDATA%\Programs\Movio`.

<p align="center"><img src="docs/installer.png" alt="Movio setup" width="640"></p>
3. Uninstall from *Settings → Apps*, or run `Movio.exe --uninstall`.

A portable `Movio.exe` is also attached to each release. Silent install: `Movio-Setup-x.y.z.exe /S`.

Requires Windows 10 or 11 (64-bit). Movio unpacks libmpv to `%AppData%\Movio\bin` on first run and keeps your data in `%AppData%\Movio\data.json`.

## Keyboard and mouse

| Key | Action | Key | Action |
| --- | --- | --- | --- |
| `Space` | Play / pause | `F` | Fullscreen |
| `←` `→` | Seek 10 s | `Esc` | Leave fullscreen / go back |
| `↑` `↓` | Volume | `M` | Mute |

Click the video to play or pause, double-click for fullscreen.

## How sources work

Movio hosts and stores no media. When you press play it asks the sources you configured under **Settings → Sources**:

- **Nuvio provider repos** (default: *Yoru's Repo* and *All-in-One-Nuvio*). Their provider scripts run in an embedded JavaScript interpreter ([goja](https://github.com/dop251/goja)) inside Movio.
- **Stremio addons**: paste an addon URL or `manifest.json`.

Add only sources you have the right to use. You are responsible for complying with the law and the terms of every source.

## Build from source

You only need the [Go toolchain](https://go.dev/dl/) (the version in `go.mod`) on Windows.

```powershell
git clone https://github.com/HasibulHasan098/Movio.git
cd Movio
.\build.ps1            # writes dist\Movio.exe and dist\Movio-Setup-1.0.0.exe
```

`go build -ldflags "-H windowsgui" .` builds just the app.

### Project layout

| Path | What it is |
| --- | --- |
| `main.go` | Entry point (calls `ui.Run`) |
| `internal/ui` | The Gio interface, one file per component: `home`, `browse`, `library`, `settings`, `title*`, `player*`, `sources_panel`, `trailer`, `updater`, `nav`, `modal`, `router`, `theme`, `widgets` |
| `internal/sources` | Finds and ranks streams: Nuvio engine and providers (`engine`, `providers`, `streams`, `scrape`), title matching, scoring and ranking |
| `internal/catalog` | Titles and images (`meta`) and user data: watchlist, progress, profiles (`store`) |
| `internal/p2p` | Torrent streaming and the rolling 1 GB cache |
| `internal/proxy` | Local loopback server that proxies streams for the player |
| `internal/mpv` | libmpv binding (embedded, unpacked on first run) |
| `internal/winapi` | Win32 helpers: video child window, fullscreen, window icon |
| `internal/gfx` | SVG icon set and squircle clip |
| `internal/uninstall`, `internal/util` | Uninstaller; shared helpers and version |
| `assets/` | Embedded files: libmpv (compressed), logo and icon, icon set, cheerio/crypto-js bundle |
| `installer/` | The setup program (embeds `Movio.exe`) |
| `tools/` | Dev helpers: `banner`, `mklogo`, `mksyso` |
| `docs/` | README images |

### Dev helpers

Movio can render any screen headlessly to a PNG, which is how the screenshots above were made:

```powershell
$env:MOVIO_SHOT = "home.png"; .\dist\Movio.exe home                 # also: browse:movie, title:movie:tt0816692, settings, library
$env:MOVIO_SRCTEST = "movie:tt0816692"; .\dist\Movio.exe            # print the ranked sources for a title
$env:MOVIO_LOG = "movio.log"                                        # write a debug log
```

## Credits and third-party software

- [mpv / libmpv](https://mpv.io) (GPL/LGPL) for playback; the embedded build is from [shinchiro/mpv-winbuild-cmake](https://github.com/shinchiro/mpv-winbuild-cmake).
- [Gio](https://gioui.org) for the UI, [goja](https://github.com/dop251/goja) for the script runtime, [anacrolix/torrent](https://github.com/anacrolix/torrent) for torrents.
- Metadata from Stremio Cinemeta, subtitles from the OpenSubtitles Stremio addon, posters from Metahub.
- [cheerio](https://cheerio.js.org) and [crypto-js](https://github.com/brix/crypto-js) are bundled for provider scripts; icons come from the Movio web app's icon set.
- Source providers are third-party projects and are not affiliated with Movio.

## Author

Made and maintained by [Hasibul Hasan](https://github.com/HasibulHasan098), the main contributor.

## Disclaimer

Movio is a media discovery and playback interface. It does not host, upload or store any content, and it ships with no media. Availability, accuracy and legality of third-party sources are outside the project's control.
