# Changelog

All notable changes to Movio. The format follows [Keep a Changelog](https://keepachangelog.com), and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

### Added
- Title pages show round photos of the cast and director (found through IMDb) in a row under the banner, with the key facts in plain columns instead of a big box.
- Picture-in-picture: shrink the player into a small window in the screen corner that stays on top of other apps. Controls appear when the pointer is over it; drag the picture to move it, drag the right or bottom edge to resize it, double-click or use the expand button to go back.
- The episodes panel has a season switcher.
- Hover names on every player control.
- Netflix-style player: the controls are drawn over the picture (fade, red seek bar, ten-second buttons, volume, title, subtitles, audio, speed, sources, episodes, mini player and fullscreen).

### Fixed
- The picture-in-picture window starts smaller and can be made much smaller (down to a small thumbnail); its controls adapt to the width.
- Player clicks no longer depend on polling the mouse: the player receives normal mouse events, so no click is missed.
- The small picture-in-picture window now moves and resizes like a normal window: drag the picture to move it, drag any edge or corner to resize it, with the usual resize cursors. Windows handles it itself instead of the app imitating it.
- The small picture-in-picture window now reacts to clicks on its controls even when another app is the active one; it has back and forward 10 seconds, mute, speed and next episode, and every edge and corner resizes it.
- Player icons (next episode, picture-in-picture, fullscreen and others) looked pressed all the time; only the icon of an open panel is highlighted now.
- The small window shows resize and move cursors, and is lighter on the CPU.
- Banners on Home, Browse and title pages are a little shorter than before.
- Player controls lagged while clicking and dragging: the overlay is now only sent to the player when it changes and the mouse is read faster while you click or drag.
- The player controls never overlap when the side panel is open: what does not fit is left out.
- Player buttons reacted only to a second click: quick clicks fell between two checks of the mouse. Every click is now caught, and the controls refresh faster.

### Changed
- The whole app follows Netflix more closely: pure black background, Netflix red and grey, a wordmark and plain text tabs in a top bar that fades from black, a full-width billboard with Play and More Info, picture-only cards with details on hover, plain row headings, and pill-shaped buttons whose corner radius is half their height with superellipse curvature.

## [1.0.3] - 2026-12-02

### Added
- A Netflix-style look: a floating rounded banner with the artwork's colour glowing behind the page, a top bar that is transparent at the top and fills in as you scroll, wide 16:9 thumbnail rows with progress bars, and a featured banner on the Movies, Series and Anime pages.
- The Euthopiar provider repository (Movy, Bingr, 4KHDHub, Net77 and more) is included by default; providers marked anime-capable also answer movie and series requests.
- Emoji are drawn in colour in source names, titles and menus.
- Streams offered in several languages (for example Castle [Hindi] or [Tamil]) show the language and stay as separate rows.
- Posters missing from the main poster service are found through IMDb, TVmaze and the iTunes store; titles without art anywhere are listed last in search.

### Changed
- Faster, more resilient source loading: DNS-over-HTTPS, shared metadata requests, provider health tiers, cached catalog answers and a quicker switch when a source does not start.
- The Browse grid fills the page width, the player bars are black with the episode shown, and section headings have a red accent bar.
- The "AD-FREE" tag is gone from the top bar.

### Fixed
- The unavailable-sources count follows the selected quality filter.
- Search ranks titles with artwork first.

## [1.0.2] - 2026-12-02

### Fixed
- Source list: every usable source is shown (no more hidden behind "Check all sources"), the rest are checked in the background a few at a time, and a slow answer is retried before a source is marked unavailable. Links served as matroska or other uncommon video types are no longer rejected.
- Provider scripts are cached on disk and fetched a few at a time, so providers (such as Castle) no longer fail with "timed out" when many start at once; `Buffer.isBuffer` is now available to provider scripts.
- Fewer duplicate requests: identical metadata requests share one answer, and stale search answers are dropped.
- Sources start quickly (the first ones appear in about 1.5 seconds); scripts stay cached on disk and are warmed in the background after a short delay.
- Pressing Enter in the search box always shows the list of results instead of jumping into a title.

### Changed
- Search results are a detailed list: poster, title, year, type, IMDb rating, runtime, genres, description and cast.

## [1.0.1] - 2026-12-01

### Added
- In-app trailer popup on title pages (YouTube resolved in Go, played by a second libmpv instance).
- Auto-updater: checks GitHub releases at launch and offers a one-click update.
- Left/right scroll arrows on card rows.
- Redesigned title page (poster, logo art, rating, About panel) and a series page that shows the season selector and episodes first.
- Redesigned settings page with section cards and a clear gear icon in the top bar.
- Rolling torrent cache: stays under 1 GB, deletes the oldest watched pieces, and is removed when playback stops, when the app closes and at the next start.
- Windows version information, manifest and App Paths entry so Start, Windows Search and launchers such as Raycast show Movio as a real app.
- Documentation: FAQ, sources guide, build guide, architecture, contributing, security policy, third-party notices and MIT license.

### Changed
- Code reorganised into packages under `internal/` and one file per component.
- Banners and the hero picker use poster art; full-quality backdrops and title logos.

### Fixed
- Posters and thumbnails stayed blank (WebP images were not decoded); failed image downloads are now retried.
- Provider manifests are refreshed in the background at launch and every 30 minutes.
- Trailer popup is just the video with a Close button (no header bar).
- Side panels (Sources, Audio, Subtitles, …) did not open in fullscreen.

## [1.0.0]

First native release: Go interface, embedded libmpv with hardware decoding, Nuvio and Stremio sources with ranking and failover, torrent streaming, profiles, watchlist and playlists, wizard installer and uninstaller.
