# Changelog

All notable changes to Movio. The format follows [Keep a Changelog](https://keepachangelog.com), and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

## [1.0.2] - 2026-12-02

### Fixed
- Source list: every usable source is shown (no more hidden behind "Check all sources"), the rest are checked in the background a few at a time, and a slow answer is retried before a source is marked unavailable. Links served as matroska or other uncommon video types are no longer rejected.
- Provider scripts are cached on disk and fetched a few at a time, so providers (such as Castle) no longer fail with "timed out" when many start at once; `Buffer.isBuffer` is now available to provider scripts.
- Fewer duplicate requests: identical metadata requests share one answer, and stale search answers are dropped.
- Sources start quickly (the first ones appear in about 1.5 seconds); scripts stay cached on disk and are warmed in the background after a short delay.
- Pressing Enter in the search box always shows the list of results instead of jumping into a title.
- Search ranks titles with artwork first and falls back to the catalog poster when the poster service has none.
- The unavailable-sources count follows the selected quality filter.
- Streams offered in several languages (for example Castle [Hindi] or [Tamil]) show the language and stay as separate rows.

### Added
- The Euthopiar provider repository (Movy, Bingr, 4KHDHub, Net77 and more) is included by default; providers marked anime-capable also answer movie and series requests.
- Emoji are drawn in colour in source names, titles and menus.

### Changed
- Search results are a detailed list: poster, title, year, type, IMDb rating, runtime, genres, description and cast.
- Faster, more resilient source loading: DNS-over-HTTPS, shared metadata requests, provider health tiers, cached catalog answers and quicker failover when a source does not start.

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
