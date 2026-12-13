# Third-party notices

Movio's own source code is MIT licensed (see [LICENSE](LICENSE)). It uses and, in the release builds, bundles the following open-source components. Each keeps its own license.

| Component | Used for | License |
| --- | --- | --- |
| [mpv / libmpv](https://mpv.io) (build from [shinchiro/mpv-winbuild-cmake](https://github.com/shinchiro/mpv-winbuild-cmake)) | Video and audio playback. Bundled as `libmpv-2.dll` (compressed) and unpacked at first run | GPL-2.0-or-later / LGPL-2.1-or-later, depending on the build options of the bundled binary. Source: <https://github.com/mpv-player/mpv> |
| [Gio](https://gioui.org) | Native user interface | MIT or Unlicense |
| [goja](https://github.com/dop251/goja) and [goja_nodejs](https://github.com/dop251/goja_nodejs) | JavaScript runtime for Nuvio provider scripts | MIT |
| [anacrolix/torrent](https://github.com/anacrolix/torrent) | Torrent streaming (desktop) | MPL-2.0 |
| [Nuvio Engine](https://github.com/NuvioMedia/nuvio-engine) 0.1.6 | Torrent streaming on Android (libtorrent 2.0.12) | GPL-3.0-or-later (see [`android/LICENSE`](android/LICENSE)). The Android app as a whole is therefore distributed under GPL-3.0-or-later. |
| [kkdai/youtube](https://github.com/kkdai/youtube) | Resolving YouTube trailers | MIT |
| [cheerio](https://cheerio.js.org) | HTML parsing for provider scripts (bundled) | MIT |
| [crypto-js](https://github.com/brix/crypto-js) | Crypto helpers for provider scripts (bundled) | MIT |
| [golang.org/x/*](https://pkg.go.dev/golang.org/x) | Go supplementary libraries | BSD-3-Clause |

The exact list of Go modules and versions is in [`go.mod`](go.mod) and [`go.sum`](go.sum).

## Data sources

- Metadata: Stremio Cinemeta. Subtitles: the OpenSubtitles Stremio addon. Posters and backdrops: Metahub.
- Stream providers are community projects (for example [yoruix/nuvio-providers](https://github.com/yoruix/nuvio-providers)). They are not part of Movio and are not affiliated with it.

## Trademarks

Names such as Netflix, Stremio, Nuvio, IMDb, YouTube and Windows belong to their owners and are used only to describe compatibility or inspiration. Movio is not affiliated with or endorsed by them.
