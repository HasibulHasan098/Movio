<p align="center">
  <img src="docs/banner.png" alt="Movio - ad-free movies, series and anime app for Windows and Android" width="100%">
</p>

<h1 align="center">Movio</h1>

<p align="center">
  <b>A fast, ad-free movie, series and anime app for Windows and Android.</b><br>
  Native apps, hardware-decoded player, ranked sources, 1 GB rolling torrent cache. No browser engine, no ads, no trackers.
</p>

<p align="center">
  <a href="../../releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/HasibulHasan098/Movio?style=flat-square&color=e50914"></a>
  <a href="../../releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/HasibulHasan098/Movio/total?style=flat-square"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue?style=flat-square"></a>
  <img alt="Platform: Windows 10/11" src="https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-0078d4?style=flat-square">
  <img alt="Platform: Android 8+ and Android TV" src="https://img.shields.io/badge/platform-Android%208%2B%20%7C%20Android%20TV-3ddc84?style=flat-square">
  <img alt="Built with Go and Kotlin" src="https://img.shields.io/badge/built%20with-Go%20%7C%20Kotlin-00add8?style=flat-square">
</p>

<p align="center">
  <a href="../../releases/latest"><b>Download</b></a> &nbsp;·&nbsp;
  <a href="https://hasibulhasan098.github.io/Movio/">Website</a> &nbsp;·&nbsp;
  <a href="#features">Features</a> &nbsp;·&nbsp;
  <a href="#install">Install</a> &nbsp;·&nbsp;
  <a href="#providers">Providers</a> &nbsp;·&nbsp;
  <a href="docs/FAQ.md">FAQ</a> &nbsp;·&nbsp;
  <a href="docs/SOURCES.md">Sources</a> &nbsp;·&nbsp;
  <a href="docs/BUILDING.md">Build</a> &nbsp;·&nbsp;
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

---

## What is Movio?

Movio is an app for browsing and watching movies, TV series and anime on **Windows** and, since 3.0, on **Android phones, tablets and Android TV**. It looks like the streaming apps you know (hero banner, Top 10, genre rows, continue watching) but it is a small native program, not a website in a wrapper.

- **Windows:** the interface and backend are written in Go, video plays in an embedded [mpv](https://mpv.io) player with hardware decoding, and the whole app is one file of about 80 MB that uses roughly 35 MB of memory on the home page.
- **Android and Android TV:** written in Kotlin with Jetpack Compose, playing with Media3 ExoPlayer. It follows the desktop layout, ranks sources with the same rules as the desktop and plays torrents through a native engine.

It is built for people who want a clean, ad-free player with sensible defaults: Movio scores every available source against the title, checks which ones are healthy, and starts the best one automatically.

<p align="center">
  <img src="docs/home.jpg" alt="Movio home page with hero banner, Top 10 and rows" width="100%">
</p>

## Features

**Browse and discover**
- A Netflix-style Home: full-width billboard with Play and More Info, wide *Continue Watching* thumbnails with progress bars, *My Watchlist*, Top 10 and genre rows with scroll arrows.
- A first-run welcome that asks your name and the kinds of titles, genres and countries you like, then builds *Picked for you* rows. Every profile has its own taste.
- Movies, Series and Anime pages with genre and year filters; live search as you type (<kbd>Ctrl</kbd>+<kbd>K</kbd> on Windows).
- Title pages with logo art, round cast and director photos, IMDb rating, an **in-app trailer popup**, seasons and episodes with progress bars, and *More like this*.
- Library with watchlist, history and named playlists; separate profiles; backup and restore.

**Player**
- Windows: [libmpv](https://mpv.io) with D3D11 hardware decoding, embedded in the exe. Android: Media3 ExoPlayer.
- Controls drawn over the picture; audio and subtitle tracks, OpenSubtitles, subtitle size and delay (Windows), speed, aspect ratio, sleep timer, screenshots, skip intro.
- Picture-in-picture on both: a small always-on-top window on Windows, the system picture-in-picture on Android.
- True fullscreen, auto-hiding controls, resume where you left off, auto-next episode.

**Sources, ranked for you**
- [Nuvio](https://github.com/yoruix/nuvio-providers) provider repositories plus any Stremio addon you add. See [Providers](#providers) for a list of community repositories you can paste in.
- Every result is scored against the title (season, episode, year, sequels), de-duplicated, health-probed and ranked. If the best one fails Movio switches to the next. See [docs/SOURCES.md](docs/SOURCES.md).
- Torrent sources stream through a built-in engine. On Windows the cache stays under 1 GB (oldest watched pieces are deleted as you watch) and is removed when you stop or close the app; on Android a native engine downloads into the app cache (up to 3 GB).
- The next two episodes are searched and tested while the current one plays, so they start at once.

**On Android and Android TV**
- The same Home, Movies, Series, Anime, search, title pages, My List and profiles as the desktop app, laid out for a touch screen, and for a remote (D-pad) on Android TV.
- Downloads for offline viewing, Trakt and Simkl sync, recommendations, a *Coming up* row, watch-time stats, and an in-app updater.
- An optional liquid-glass look in Settings.
- Source ranking and title matching are Kotlin, with the same rules as the desktop app. Torrents play through a native torrent engine that serves the file on a local address.

**Light and private**
- About 35 MB of memory on the Windows home page, low CPU, GPU video decoding, Windows efficiency mode.
- No ads, no analytics, no accounts. Your data stays on your device.
- Both apps check GitHub releases and offer a one-click update.

## Screenshots

| Title page | Series and episodes |
| --- | --- |
| ![Title page](docs/title.jpg) | ![Series page](docs/series.jpg) |

| Browse | Settings |
| --- | --- |
| ![Browse](docs/browse.jpg) | ![Settings](docs/settings.jpg) |

| My List | Player |
| --- | --- |
| ![My List](docs/library.jpg) | ![Player](docs/player.webp) |

| Picture-in-picture | Installer |
| --- | --- |
| ![Picture-in-picture](docs/pip.webp) | ![Installer](docs/installer.png) |

These are from the Windows app.

## Install

**Windows**

1. Download **Movio-Setup-x.y.z.exe** from the [latest release](../../releases/latest).
2. Run it. The wizard lets you pick the folder and shortcuts. Movio installs per user (no administrator rights) to `%LOCALAPPDATA%\Programs\Movio`, adds a Start menu entry (so Windows Search and launchers like Raycast find it), and appears in *Settings → Apps*.
3. Uninstall from *Settings → Apps* or run `Movio.exe --uninstall`.

Silent install: `Movio-Setup-x.y.z.exe /S`.

Requires Windows 10 or 11 (64-bit). Movio unpacks libmpv to `%AppData%\Movio\bin` on first run and keeps your data in `%AppData%\Movio\data.json`.

**Android and Android TV**

1. Download **Movio-x.y.z.apk** from the [latest release](../../releases/latest) on your phone or TV.
2. Open it and allow installs from that app (browser or file manager) when Android asks.
3. Open Movio. Later versions are offered inside the app (*Settings → About → Check for updates*).

Requires Android 8.0 or newer on a 64-bit ARM device. The APK is not from Google Play and is not signed with a store key, so Android may show a warning.

## Providers

Movio has no content of its own. It reads **provider repositories** (the [Nuvio](https://github.com/yoruix/nuvio-providers) plugin format) and **Stremio addons**, asks every enabled provider for the title you opened, then scores and tests what comes back.

**Built in.** Three repositories are enabled on a fresh install: Yoru's repo, All-in-One-Nuvio and Movio's verified provider manifest (Movy, Bingr, 4KHDHub, MoviesDrive and more).

**Add more.** Open *Settings → Sources*, paste a manifest link and save. The repositories below are community-made and listed in the [Nuvio Plugin Library](https://nuvioplugin.com) (checked on 2026-12-10). Some are general, some focus on one language. Repositories change and providers stop working from time to time; Movio skips the ones that fail.

| Repository | By | Focus | Providers | Manifest link |
| --- | --- | --- | --- | --- |
| Yoru *(built in)* | yoruix | Core multi-language provider: 4KHDHub, UHDMovies, MoviesMod, MovieBox, StreamFlix, VIDEASY, Vidlink, HDHub4u, anime sources and more | 26 | `https://raw.githubusercontent.com/yoruix/nuvio-providers/refs/heads/main/manifest.json` |
| All-in-One-Nuvio *(built in)* | D3adlyRocket | Multi-language; the largest list: HiAnime, AnimeKai, MoviesDrive, Purstream, Kisskh, OnlyKDrama and more | 45 | `https://raw.githubusercontent.com/D3adlyRocket/All-in-One-Nuvio/refs/heads/main/manifest.json` |
| Providers | TheARCreactorGUY | Movy, Bingr, 4KHDHub, Net77 and more | not listed | `https://raw.githubusercontent.com/TheARCreactorGUY/Plugins/main/manifest.json` |
| Phisher | phisher98 | Multi-language: MoviesDrive, HiAnime, XDMovies | 3 | `https://raw.githubusercontent.com/phisher98/phisher-nuvio-providers/refs/heads/main/manifest.json` |
| Michat88 | michat88 | Multi-language: Vidrock, Vidsrc, Xprime, Watch32, Hdrezka, Idlix and more | 30 | `https://raw.githubusercontent.com/michat88/nuvio-providers/refs/heads/main/manifest.json` |
| Spidey | Abinanthankv | Tamil: TamilMV, Tamilblasters, Tamilian, Moviesda, Isaidub and more | 10 | `https://raw.githubusercontent.com/Abinanthankv/NuvioRepo/refs/heads/master/manifest.json` |
| Nvmindl | nvmindl | Arabic: FaselHD, WitAnime, AnimeCloud, Kirmzi, Cineby | 5 | `https://raw.githubusercontent.com/nvmindl/nuvio-providers/refs/heads/main/manifest.json` |
| Saimuelbr | saimuelbr | Portuguese (Brazil): Fembed, FSHD | 2 | `https://raw.githubusercontent.com/saimuelbr/saimuel-nuvio-repo/refs/heads/main/manifest.json` |
| Easystreams | realbestia1 | Italian: Guardoserie, GuardaHD, AnimeUnity, AnimeSaturn, StreamingCommunity | 8 | `https://raw.githubusercontent.com/realbestia1/nuvio-providers-it/refs/heads/main/manifest.json` |
| Gowaru | Gowaru | French anime and movies: Anime-Sama, VoirAnime, Vostfree, FRAnime and more | 9 | `https://raw.githubusercontent.com/Gowaru/gowaru-nuvio-providers/refs/heads/main/manifest.json` |
| MoonCrown | mooncrown04 | Turkish: SinemaCx, FullHdFilmizlesene, JetFilmizle, DiziYou and more | 18 | `https://raw.githubusercontent.com/mooncrown04/nuviotr/refs/heads/main/manifest.json` |
| KennethJYS | KennethJYS | Latino Spanish: LaMovie, CineCalidad, Embed69, SeriesMetro and more | 6 | `https://raw.githubusercontent.com/KennethJYS/Nuvio-Providers-Latino/refs/heads/main/manifest.json` |

**Stremio addons** also work: add the addon's `manifest.json` link in the same place. Movio asks each addon for streams the same way Stremio does.

The list is only a convenience and does not mean Movio, or the repositories' authors, endorse any site a provider reads from. Add only sources you have the right to use. How results are found, scored and ranked is explained in [docs/SOURCES.md](docs/SOURCES.md).

## Keyboard and mouse

| Key | Action | Key | Action |
| --- | --- | --- | --- |
| `Space` | Play / pause | `F` | Fullscreen |
| `←` `→` | Seek 10 s | `Esc` | Leave fullscreen / go back / close dialogs |
| `↑` `↓` | Volume | `M` | Mute |
| `Ctrl` `K` | Focus search | | |

Click the video to play or pause, double-click for fullscreen. On Android TV use the remote's D-pad and OK button; on a phone, tap the video to show or hide the controls.

## Documentation

| Document | What's in it |
| --- | --- |
| [docs/FAQ.md](docs/FAQ.md) | Common questions: ads, cost, sources, subtitles, updates, privacy, Android |
| [docs/SOURCES.md](docs/SOURCES.md) | How sources are found, scored and ranked; adding your own |
| [docs/BUILDING.md](docs/BUILDING.md) | Build the Windows and Android apps, dev helpers, release process |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Code layout and how the pieces fit |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to report bugs and send changes |
| [CHANGELOG.md](CHANGELOG.md) | What changed in each version |
| [docs/PRIVACY.md](docs/PRIVACY.md) | Privacy policy: what is stored, what is sent to Trakt and Simkl |
| [SECURITY.md](SECURITY.md) | Reporting vulnerabilities |
| [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) | Open-source components and their licenses |

## Build from source

Windows: install the [Go toolchain](https://go.dev/dl/) and run `.\build.ps1`. Android: see the Android section of [docs/BUILDING.md](docs/BUILDING.md) (JDK 17, Android SDK).

## Credits

- [mpv / libmpv](https://mpv.io) for playback on Windows (build from [shinchiro/mpv-winbuild-cmake](https://github.com/shinchiro/mpv-winbuild-cmake)).
- [Media3 ExoPlayer](https://developer.android.com/media/media3), [Jetpack Compose](https://developer.android.com/compose), [OkHttp](https://square.github.io/okhttp/) and [Coil](https://coil-kt.github.io/coil/) for the Android app.
- [Gio](https://gioui.org) for the Windows UI, [goja](https://github.com/dop251/goja) for the script runtime, [anacrolix/torrent](https://github.com/anacrolix/torrent) for torrents, [kkdai/youtube](https://github.com/kkdai/youtube) for trailers.
- Provider repositories by their authors, listed in the [Nuvio Plugin Library](https://nuvioplugin.com).
- Metadata from Stremio Cinemeta and JustWatch, subtitles from the OpenSubtitles Stremio addon, posters from Metahub and TMDB.
- Full list in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Author

Made and maintained by [Hasibul Hasan](https://github.com/HasibulHasan098), the main contributor.

## License

Movio's source code is released under the [MIT License](LICENSE). Third-party components keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Trakt notice

Movio uses Trakt but is not endorsed or certified by Trakt.

## Disclaimer

Movio is a media discovery and playback interface. It does not host, upload or store any content, and it ships with no media. Availability, accuracy and legality of third-party sources are outside the project's control. Add only sources you have the right to use, and follow the laws and terms that apply to you.

<sub>Keywords: ad-free movie app for Windows and Android, Android TV streaming app, free streaming app, anime player, TV series app, Stremio alternative, Nuvio, libmpv player, ExoPlayer, Go and Kotlin app, torrent streaming, Netflix-style interface.</sub>
