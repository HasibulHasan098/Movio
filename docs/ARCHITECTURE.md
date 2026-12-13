# Architecture

Movio is a single Go module (`movio`) with no cgo. The interface is [Gio](https://gioui.org); playback is libmpv loaded at runtime into a native child window.

```
main.go                 entry point (calls ui.Run)
assets/                 embedded files (libmpv.gz, icons.json, logo, JS bundles)
installer/              setup wizard that embeds Movio.exe
tools/                  banner, frame, mklogo, mksyso (dev helpers)
internal/
  ui/         interface: app, router, pages, player, dialogs
  sources/    find, score and rank streams (Nuvio engine, providers, matching)
  catalog/    titles and images (Cinemeta) + user data store (profiles, watchlist, progress)
  p2p/        torrent streaming + rolling 1 GB cache
  proxy/      loopback server for stream proxying
  mpv/        libmpv binding
  winapi/     Win32 helpers (video child window, fullscreen, icon, efficiency mode)
  gfx/        SVG icon renderer and squircle clip
  uninstall/  uninstaller
  util/       logging, HTTP client, data dir, version
```

## Package dependencies

```
main → ui → { sources, catalog, p2p, proxy, mpv, winapi, gfx, uninstall, util }
sources → { catalog, proxy, util }       p2p → { proxy, sources, util }
catalog → util   proxy → util   mpv → util   winapi → util
```

There are no cycles: lower packages never import `ui`.

## The interface (`internal/ui`)

Go cannot split one type's methods across packages, so the UI is one package organised by component, one file per area:

| Files | Component |
| --- | --- |
| `app.go`, `clk.go`, `theme.go`, `widgets.go`, `forms.go`, `icons.go`, `fonts.go` | App state, click handling, colours, shared widgets |
| `router.go`, `loaders.go`, `app_layout.go`, `nav.go`, `chrome.go` | Routing, data loading, top bar and window controls |
| `home.go`, `browse.go`, `library.go`, `settings.go`, `legal.go`, `cards.go` | Pages and cards |
| `title.go`, `title_hero.go`, `title_about.go`, `trailer.go` | Title page and trailer popup |
| `player*.go`, `sources_panel.go`, `stremio.go` | Player, controls, panels, source feed and failover |
| `modal.go`, `updater.go` | Dialogs and the auto-updater |
| `run.go`, `devtools.go` | Window loop and dev/test hooks |

Immediate mode: each frame `layoutApp` draws the current route. Background work (network, scraping) runs in goroutines and asks for a redraw with `a.inv()`.

## Video

libmpv renders into a native child window created on a dedicated message-pump thread (`winapi`), positioned over the player area. Gio cannot draw on top of it, so panels shrink the video rectangle instead of overlapping it.

## Sources and playback flow

`ui/player_core.go` starts a search in `sources`, feeds ranked results into the player as they arrive, probes the top candidates, starts the best one and fails over when needed. Torrent sources are served from `p2p` through the loopback `proxy` server.

## Data

`catalog.DB` is the process-wide store, persisted to `%AppData%\Movio\data.json`. Images are cached in memory (small LRU) and decoded off the UI thread.

## Android app (`android/`)

A separate Kotlin app (Jetpack Compose UI, Media3 ExoPlayer) that follows the desktop layout screen by screen. It carries no Go code: the ranking and title matching are `sources/Rank.kt`, the same rules as the desktop's `internal/sources`. Torrent results play through `TorrentEngine.kt`: a native torrent library downloads the file and serves it on a local address that the player opens like any link. Provider scripts run in QuickJS (`sources/JsEngine.kt`), one engine per provider, on a small fixed pool of low-priority threads. `PlayModel.kt` is the Android counterpart of `ui/player_core.go`: it feeds ranked sources into the player, probes the best ones, starts one and fails over. `ResponseFixDataSource.kt` corrects wrong Content-Type headers before ExoPlayer parses a stream. Android TV is the same app with remote (D-pad) focus handling (`ui/Tv.kt`).
