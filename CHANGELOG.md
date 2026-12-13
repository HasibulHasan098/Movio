# Changelog

All notable changes to Movio. The format follows [Keep a Changelog](https://keepachangelog.com), and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

## [3.4.0] - 2026-12-13

### Added
- Torrent sources play on Android again. A native torrent engine (Nuvio Engine, GPL-3.0) downloads the file and serves it on a local address; the player opens it like any link. The Android app is now GPL-3.0 (see `android/LICENSE`).
- Yoru's repo and All-in-One-Nuvio are on by default, next to the built-in verified manifest, on both Windows and Android. A fresh search now covers about 107 providers.

### Changed
- Faster start: the player starts the first good source after a 450 ms collection window, without waiting for its link test. The test keeps running and a bad link fails over.
- Providers run ten at a time on low priority threads. Proven providers start at once, untried ones 150 ms later, known-empty ones 400 ms later. A provider that fails twice gets a shorter timeout.

### Removed
- The Go ranking bridge and all Go native code on Android. Ranking is Kotlin now, so the APK lost about 79 MB of native libraries.

## [3.3.8] - 2026-12-13

### Fixed
- The source list is ordered by picture quality again. From 3.3.2 on, a 360p link from a favoured provider sat above a 1080p link from another provider. The provider order now decides between links of the same quality.
- The priority order you set now changes the source list and the stream the player picks, not only the search order. Before, the saved list was ignored when the results were ordered.
- The Priority tab shows every provider of every plugin when it opens. MovieBox (the freekz script) and others were missing until a search had already run.
- Old provider IDs (for example "moviebox" and "adimoviebox") are dropped from your saved order, so only real providers are listed.

### Changed
- Providers and their scripts load in full at start, and the JS engine stays warm between searches. Second and later searches reuse the parsed providers instead of downloading and parsing them again.
- Phone: the warm-up starts after 1.2 s instead of 12 s, and 10 JS engines stay ready instead of 3.
- Removed the debug scripts (check_bingr.js, check_bingr2.js, check_sources.js, file) from the repository.
## [3.3.7] - 2026-12-12

### Added
- The PC Sources page matches Android: Plugins, Addons and Priority, with a switch for each plugin and each provider.
- Movio's own verified manifest is the default source on PC, as on Android.

### Changed
- One plugin is on by default. More can be turned on; the app warns that it can be slow.
- Only plugins and providers that are on are searched when a video starts.
- The priority set in Settings now sets the provider search order.

### Fixed
- VidLink streams play again. Its video server rejects a Referer and a browser User-Agent; the app now sends neither.
- StreamFlix no longer lists a made-up "(Fallback)" stream when its websocket fails.
- The PC Sources list no longer lags when a plugin opens or closes.
- A plugin added with an older save file could show every switch as off after a restart.

## [3.3.6] - 2026-12-12

- Bingr domain updated to `bingr.ac` (new domain; old `bingr.st` was the previous one — same API, same sealed-token format). Both PC and Android patches updated.
- Created `manifest.json`: Movio's own curated provider list with 27 entries. Priority 0–7 are the six goated sources (MovieBox/freekz, Bingr, 7Movies, CTG, Castle, FMovies) plus DesiFlix and Movix VF. Movy and MovieBlast are disabled (upstream broken) and re-enable automatically when their backends recover.

## [3.3.5] - 2026-12-12

MovieBox providers work again, plus MovieBlast, DesiFlix and Movix VF join the priority list. MovieBlast's CDN (`spacemb.site`) is currently offline so it is demoted past unknowns — it auto-promotes back when the CDN returns.

### Fixed
- **MovieBox providers unblocked.** The Android and PC engines used to block every provider whose ID or name contained "moviebox". That killed the real MovieBox providers from Yoru's and DeadlyRocket's repos (they use cloud-mb.xyz, not the ad server). Only streams from `aoneroom.com/other/` are now blocked.

### Changed
- **Expanded priority order.** MovieBlast (rank 6), DesiFlix (rank 7) and Movix VF (rank 8) now run before all unknown providers; Movy is kept at rank 9 so its slot applies the moment its upstream API unblocks. 7Movies moves to rank 2 (it shares Bingr's engine and returns streams consistently).

## [3.3.4] - 2026-12-12

The APK gets much smaller and a few more providers come back on the desktop.

### Changed
- **A far smaller APK, same speed.** The Go ranking/torrent library inside the APK is built with debug symbols stripped, which cuts the two biggest files in the APK by about a third; nothing about runtime behaviour changes. Both CPU kinds (64-bit phones, 32-bit TVs) still install from the one APK.
- **Two more desktop providers run.** `process` and the 'binary'/'ascii' buffer aliases Node scripts expect are provided by the desktop engine; providers that died on them (vidsrc, xdmovies) now execute like on the phone.

### Fixed
- Provider failures that are really script-environment gaps now stop silently emptying a source: the same plain-Java atob/btoa/TextDecoder shims and WebCrypto subset shipped in 3.3.3 keep covering the rest.

## [3.3.3] - 2026-12-12

Bingr and FMovies come back, on the phone and the desktop alike, and the goated six sit at the top of the source list.

### Fixed
- **Bingr streams return again.** The desktop engine's `atob` shim used an encoding its buffer rejects ("Unknown encoding: binary"), so Bingr's payload unseal — and every provider touching that shim — silently returned nothing. The shim is now plain JavaScript. The Bingr patch also gets more time per request (8 s page, 7 s API), which the slower mobile network needs.
- **FMovies streams return on the desktop.** Its Vidnest/Vidrock backends decrypt links with WebCrypto (`crypto.subtle`); the desktop engine had none, so the provider came back empty while the phone worked. The desktop prelude now carries the same SHA-256 / AES-GCM subset the phone ships.
- **Slow provider CDNs no longer stall.** The scraper's HTTP client stopped forcing HTTP/2: vidly.pro, promox.vidnest.fun and api.videasy.net hang on h2 ("timeout awaiting response headers") while HTTP/1.1 answers, which is why Bingr and FMovies links vanished. A real Bingr patch failure now surfaces as a provider error instead of an empty list.
- 7Movies (the same Vidbolt engine as Bingr) returns streams again for the same reasons.

### Changed
- **Smoother playback.** Windows stops forcing "Efficiency mode" (power throttling plus a below-normal priority) while a video or trailer plays; throttled decode is what made playback feel laggy, and the power saving returns as soon as the player closes. The Android player now renders through a SurfaceView instead of a TextureView even with the glass look on, so video frames are composited by the display hardware instead of the UI thread.

### Known
- Movy's own API (`api.wecollege.net/seed`) currently answers 403 to any non-browser client, so Movy returns no streams on both platforms until that upstream block lifts; its priority slot stays and applies the moment it answers.

## [3.3.2] - 2026-12-12

The six proven-best sources are now tried and ranked before every other provider, on Windows and Android alike: MovieBox, Bingr, Movy, CTG, Castle and FMovies (in that order), so their links arrive first and head the source list.

### Changed
- **Goated sources first, everywhere.** The provider run order on both apps starts with those six (the Bingr and MovieBox patches run before anything else), and the ranking gives them the top six priority slots ahead of all other providers, torrents included.
- The provider patches are renamed to `goated_source_patchs_*` (MovieBox dub handling and the Bingr stream resolver), on the desktop engine and inside the Android APK.

## [3.3.1] - 2026-12-11

Android gets calmer transitions, visible focus rings on white buttons, and remote-friendly onboarding and player controls. The Windows app is unchanged apart from the version number.

### Changed
- **Restrained motion and page transitions.** Removed oversized slide/rise/scale page bounces and search-row cascade springs in favour of fast, critically damped transitions.
- **TV-remote-friendly onboarding.** Added D-pad Back navigation between steps, automatic initial focus, quick preset name chips so typing isn't required on TV, wider 10-foot layout, and isolated focus from the background rail.

### Fixed
- **Selection box on white buttons.** TV focus rings now draw a dark separator gap inside a crisp white outer border so focused white buttons (Play, active pills, chips, dialogs) stay clearly visible.
- **Remote focus across the app.** Added focus rings and initial focus to player panels, Sources panel, Download sheet, Quick Menu, Update dialog, and text inputs; fixed bringing up player controls with D-pad Up/Down.

## [3.3.0] - 2026-12-11

Android gets motion physics everywhere, a single splash screen, and live streaming search results. The Windows app is unchanged apart from the version number.

### Added
- **Motion physics.** Page changes slide, rise and settle on springs that know which way you came from; buttons and cards dip and spring back under your finger; search results cascade in as they arrive.
- **Streaming search.** Results now appear while the search is still running — movies, series and JustWatch results stream in and re-rank as each batch lands, instead of waiting for everything.
- **Animated icons where they matter.** The search and settings buttons, the title page action buttons and the player transport controls now play their icon animation and do their job on the same tap. The bottom bar's icons pop and light up as the glass lens (or the selection) moves between tabs.

### Changed
- **One splash screen.** The duplicate system splash is gone; only the in-app Movio splash shows at launch.

### Fixed
- **Install on TV works on 32-bit TVs.** The Android download now carries both 64-bit and 32-bit native code in one APK, so it installs on phones and on older TVs alike. If a TV still can't run the APK, the phone now says so clearly before sending it instead of failing mid-install.

## [3.2.0] - 2026-12-10

Put Movio on your TV from your phone. The Windows app is unchanged.

### Added
- **Install on TV (Android phone).** Settings, Install on TV finds a TV on your Wi-Fi, pairs with the code the TV shows, then sends this phone's copy of Movio to the TV and opens it. No computer needed. Turn on Wireless debugging (older TVs: Network debugging) in the TV's Developer options once. You can also type the TV's address. The page is hidden on a TV.

## [3.1.2] - 2026-12-10

A more comfortable details page on Android TV. The Windows app is unchanged.

### Fixed
- **Play was missing on some TV and landscape screens.** The details page was a fixed height, so on a short screen the buttons fell off the bottom. It now grows to fit.

### Changed
- **The side rail stays visible on the details page** on TV and in landscape.
- **Smaller text and buttons** on the TV details page, and no Trailer button there.
- **A Back button** at the top left of the TV details page, which the remote can focus.

## [3.1.1] - 2026-12-10

A small fix for Android downloads. The Windows app is unchanged.

### Changed
- **Deleting a download now asks first.** The trash button on a download, and on a whole saved series, shows a warning that the video will be removed from the phone's storage, with Cancel and Delete.

## [3.1.0] - 2026-12-10

Android TV gets proper remote control. The Windows app is unchanged.

### Added
- **Android TV home buttons.** Home now has Search and Settings buttons at the top right that the remote can focus, so Settings is no longer hard to reach.
- **Menu key opens Settings** on a remote. Back on a main page moves focus to the side rail; Back again leaves.
- **The Android update prompt is now a pop-up** in the middle of the screen, on a dimmed background, instead of a card in the corner.
- **A TV title page.** The title page is laid out for the couch: big logo, a short story, and large Play, My list, Trailer, Playlist and Download buttons, with Play focused first.

### Changed
- **Liquid glass is off on Android TV.** The toggle stays on phones and tablets; on TV it says it is not available.
- The Android download is `Movio-3.1.0.apk`. Release screenshots on the website and README were retaken from the current build.
## [3.0.0] - 2026-12-10

Movio is now on Android. The Windows app looks and works the same.

### Added
- **Movio for Android**, for phones, tablets and Android TV (Android 8.0 or newer, 64-bit ARM). It copies the desktop layout: Home with the hero banner, Continue Watching, Top 10 and genre rows; Movies, Series and Anime pages; search with filters; title pages with cast, trailer popup, seasons and episodes; My List with named playlists; profiles and the first-run welcome with "Picked for you".
- The Android player (Media3 ExoPlayer) has audio and subtitle tracks, OpenSubtitles, speed, aspect ratio, skip intro, picture-in-picture, screenshots and resume. Android TV works with a remote (D-pad) and a keyboard.
- Sources on Android use the same ranking code as the desktop (shared through gomobile): Nuvio providers, Stremio addons and torrents, scored, probed and failed over the same way.
- Trakt and Simkl sync, recommendations, a "Coming up" row and watch-time stats, downloads for offline viewing, and an in-app updater that installs the latest APK from GitHub.
- An optional liquid-glass look for the Android interface (Settings).

### Changed
- The desktop code is split by platform (Windows-only parts are in `_windows.go` files), so ranking, catalog and source logic can be shared with the Android app. There are no visible changes in the Windows app.
- Release assets are now `Movio-Setup-x.y.z.exe` (Windows) and `Movio-x.y.z.apk` (Android).

## [2.4.0] - 2026-12-08

### Added
- First-run welcome: asks your name, the kinds of titles, genres (picture tiles) and, optionally, countries, then builds "Picked for you" rows on Home.
- Every profile has its own name and taste. Adding or switching to a new profile opens the welcome for it.
- Sharper posters on cards (TMDB w780 / larger metahub art).

### Changed
- Settings is now a sidebar (Profiles, Playback, Sync, Sources, Data and privacy) with Profiles first, showing each profile's real name and taste.

## [2.3.1] - 2026-12-06

### Fixed
- Continue Watching no longer shuffles its cards back and forth: ties in the order are broken the same way every time, and a resume point is no longer re-sent to Trakt and re-imported in a loop.
- Trakt sync now uses Trakt's own Continue Watching list (up next), so a show resumes at the same episode the Trakt site shows. Watched history picks the furthest episode instead of the newest timestamp, and a failed upload shows the service's error instead of "up to date".
- The window is now truly maximized (snapping, Win+Up and the maximize button agree) instead of being resized by hand.

### Changed
- Signing in to Trakt or Simkl opens the page with your code already filled in, so you only approve.

## [2.3.0] - 2026-12-05

### Added
- **Next episodes load instantly.** While a series episode plays, Movio finds and tests the sources of the next two episodes on the source that is playing, and repeats this in every episode.

### Fixed
- My List no longer runs off the right edge: Watchlist, History and playlists wrap into a grid that fills each line.

## [2.2.4] - 2026-12-05

### Fixed
- The last card of the Top 10 row flickered when using the right arrow: the big rank number changed width on hover and moved the card.

## [2.2.3] - 2026-12-05

### Fixed
- Simkl now tracks playback like Trakt: "watching now" when you press play, a saved resume point when you pause, and your position or the watched mark when you close the player.
- Movio no longer sends progress on a timer (the services ask apps not to).

## [2.2.2] - 2026-12-04

### Fixed
- The watch-time card in Settings showed zeros: it now also counts what you watched in Movio.
- The Back button's hover tip no longer runs off the top of the window.

## [2.2.1] - 2026-12-04

### Fixed
- "Update check failed (HTTP 403)": the update check no longer uses GitHub's rate-limited API, so it works on shared networks and VPNs.

## [2.2.0] - 2026-12-04

### Added
- **Faster start.** Movio remembers which source you use most and tries it first for every title, then searches the rest only if needed.
- **Check for updates** button in Settings.
- Sync keeps running while a video plays (also in the small window), and your resume point is sent to Trakt every few minutes.

### Changed
- The Skip Intro / Skip Recap / Next Episode button now matches the Play button's look.

### Fixed
- Skip Recap no longer jumps to the end of the episode, and the button goes away once used.
- Recaps and intros that start at 0:00 in TheIntroDB are found, recaps missing from IntroDB are filled in from TheIntroDB, and a show's opening credits no longer trigger "Next Episode" at the start.

## [2.1.0] - 2026-12-03

### Added
- **Skip Intro, Skip Recap and Next Episode** buttons in the player, shown on the timeline while the intro, recap or end credits play (keys `S` and `N`). Times come from the IntroDB and TheIntroDB community databases, or from chapters inside the file; with no data, no button appears.
- **Personal rows from Trakt** on Home: Recommended for You and Coming Up (the next episodes of shows you follow, with air times), and your total watch time in Settings.
- Trakt now learns when you start watching a title ("watching now").
- **Continuous sync that follows the services' guides.** Movio checks a tiny "anything new?" stamp every few minutes while it is in front and downloads only what changed. Resume points from Trakt and Simkl (their Continue Watching) now come into Movio and resume at the right spot. Simkl sign-in now asks for write access, and Simkl watched episodes are pulled correctly. A failed sync now shows the service's error instead of "up to date".

### Changed
- The production Trakt app key is used for sign-in. If you connected Trakt with an earlier test build, Disconnect and Connect again.
- Titles you remove from My List stay removed after a sync, and the removal is sent to Trakt again if it was missed; removing from the My List page now also removes it on Trakt.

## [2.0.0] - 2026-12-03

### Added
- **Sync with Trakt and Simkl.** Connect with a one-time code on the service's own site (no password in Movio, sign-in survives updates). Finished films and episodes, what you watched before signing in, where you stopped (Trakt) and My List are kept in step automatically at launch and every 20 minutes, in both directions, without duplicating plays. Sync now, switches for what is sent, and backups never contain your sign-in.
- Right-click any card (Top 10, Continue Watching, rows, grids) for a quick menu: Play or Resume, Details, My List, Add to playlist, Open on IMDb, Remove.
- A visible Back button in the top bar, and keyboard shortcuts: Esc / Backspace / Alt+Left back, `/` or Ctrl+K search, 1-5 for Home, Movies, Series, Anime and My List, `,` Settings, Enter/P play, L list, T trailer on a title page, arrows to change the home banner and `?` for the full list.
- Smooth motion everywhere: pages ease in, pictures fade in, the title page banner settles with a slow zoom and its details rise in one after another, and buttons and cards respond to the pointer with eased hovers.

### Changed
- A new bento Settings page: tiles for Playback, Sync, Sources and Profiles with their current state on each, and small tiles for Backup, Clear data and Privacy. Much less text.
- A bento title page: Story, Rating, Genres, Released, Runtime and Directed by (Seasons for series) as separate tiles under the banner.
- Pictures are saved on disk (up to 500 MB, oldest removed first), so posters and banners no longer download again; up to 10 big banners stay in memory (was 4) and banners have their own download lane. TMDB answers are saved too and opened title pages are remembered for 30 minutes, so reopening a title is instant.
- The title page opens with the same banner already shown on the home billboard or card, and resting the pointer on a card pre-loads its page.
- Main sections (logo, tabs, number keys) are starting points: Back no longer walks through a long trail of the same pages.

## [1.0.9] - 2026-12-03

### Added
- A quality button in the player (it shows the playing quality) opens the Video quality list; it prefers the same provider's stream at the quality you pick.
- The player's Episodes list shows each episode's real 16:9 frame with its watch progress and marks the one playing; the title page shows bigger frames too.
- Audio selector: besides the playing stream's own audio tracks it lists the same provider's other dubs by language and switches to one at the same spot.

### Changed
- The source list shows one row per provider: all its qualities and dubs are folded into it, named `Provider [Multi]` when it carries several audio languages. Choose quality and audio with the player buttons. Identical rows are merged.
- Language tags are no longer repeated in the source descriptions.
- Settings is regrouped into cards (Playback & look, Sources, Profiles, Data & privacy) with a clear title and explanation for every setting and pill selectors for quality and card size.

## [1.0.8] - 2026-12-03

### Added
- A new look modelled on the big streaming sites: a taller billboard with real TMDB backdrops and title logos that melts smoothly into the page, Continue Watching starting inside the fade, a Top 10 row with large outlined rank numbers, wide Continue Watching cards with progress, uppercase section headings and dark translucent buttons.
- Movie and series pages in the same style: backdrop with logo, a rating chip, genres, "Main characters" and "More like this", and episode lists with real episode stills.
- Movies, Series and Anime pages are poster grids with a backdrop header and genre/year filters, like the web sites.
- Brand-new titles are filled in from TMDB (cast, episodes, artwork) when the catalog does not have them yet.

### Changed
- Home trending, Top 10 and the billboard follow TMDB's daily and weekly lists through a keyless mirror, so they match what the big sites show; JustWatch and the catalog remain the fallback.
- Trending Movies no longer repeats a title already in the Top 10, and no row, billboard or "More like this" list shows the same title or poster twice.
- Episodes without a picture of their own show a numbered tile instead of repeating the show's backdrop.
- Card and banner corners are properly rounded; the "Surprise me" button is gone.
- README and website screenshots retaken with the newest 2026 releases on a textured backdrop.

### Fixed
- Brand-new titles no longer show a black banner or grey episode pictures.

## [1.0.7] - 2026-12-02

### Added
- The source you pick by hand is remembered (provider and audio language). The next film opens on it by asking only that provider, so it starts fast without searching every server; the other servers are searched only when you open the source list or the remembered one fails. The next episode likewise stays on the provider that was playing.

### Fixed
- MovieBox dubs: MovieBox lists every dub as its own entry (Hindi, English, Spanish, Tamil and more) but only one original and one Hindi entry were used, and other dubs were labelled English. Now the best entry of every language is used and each source carries its own language tag.

## [1.0.6] - 2026-12-02

### Changed
- Going to the next episode starts on the same provider the last episode played from (it waits a few seconds for it to answer) instead of picking a new server.

### Fixed
- Picture-in-picture shows its controls only while the pointer is over the small window; they no longer stay on after the pointer leaves, when paused or while loading.
- Moving to the next episode in picture-in-picture keeps the small window, and the small window no longer shows the "Choose another source" and "Episodes" buttons.

## [1.0.5] - 2026-12-02

### Added
- Search finds far more: besides the catalog (20 films and 20 series) it asks JustWatch's public search, which covers films, series and anime, and lists up to 80 results.
- Top 10 Today, Trending Movies and Trending Series follow JustWatch's daily popularity ranking (no key needed); the catalog's ranking is the fallback.

### Changed
- Source ranking: direct links always come before torrents (a torrent needs time to find peers and buffer), however good the torrent's match is. Torrents sit at the bottom, best-seeded first.
- The Freekz provider, which really uses MovieBox's own API, is shown as "MovieBox". The old MovieBox provider (which only returned an ad) stays blocked, and the "download the app" ad video is dropped from any provider.
- The mouse pointer hides together with the player controls when they auto-hide, and comes back when you move the mouse.
- The TMDB key setting is gone: trending needs no key. Top 10 rows list only released titles that have a poster.

### Fixed
- The film no longer plays for a second and then restarts on another server: the automatic "upgrade to a better source" after the start and the speed-test switch are gone. A source is chosen once; failover on errors and picking a source by hand still work.
- The automatic pick prefers English, original or untagged audio over other dubs (another dub is chosen only when there is no such source), and at the same picture quality English sources rank first.
- While a source is still opening or buffering (for example a torrent) the player showed no controls, so you could not pick another source. A "Choose another source" button (and "Episodes" for series) now stays on screen until the film starts.

## [1.0.4] - 2026-12-02

### Added
- Picture-in-picture: the player can shrink into a small always-on-top window in the corner of the screen. It moves and resizes like a normal window (drag the picture, drag any edge, with the usual cursors), shrinks down to a small thumbnail, shows its controls (play, back and forward 10 seconds, mute, speed, next episode, expand, close) when the pointer is over it, and a double click brings back the full player.
- Netflix-style player: the controls are drawn over the picture with a fade, a red seek bar, ten-second buttons, volume, the title, and subtitles, audio, speed, sources, episodes, picture-in-picture and fullscreen buttons. Every control shows its name on hover, and what does not fit the width is left out instead of overlapping.
- The episodes panel in the player has a season switcher.
- Title pages show round photos of the cast and director (found through IMDb) in a row under the banner, with the key facts in plain columns instead of a big box.

### Changed
- The whole app follows Netflix more closely: pure black background, Netflix red and grey, a wordmark and plain text tabs in a top bar that fades from black, a full-width billboard with Play and More Info, picture-only cards with details on hover, plain row headings, and pill-shaped buttons whose corner radius is half their height with superellipse curvature.
- Banners on Home, Browse and title pages are slightly shorter and the page content starts higher.
- Player clicks and drags use normal mouse events, so no click is missed and the controls follow the pointer without lag.

### Fixed
- Player buttons reacted only to a second click.
- Player icons (next episode, picture-in-picture, fullscreen and others) looked pressed all the time; only the icon of an open panel is highlighted now.

## [1.0.3] - 2026-12-02

### Added
- A Netflix-style look: a floating rounded banner with the artwork's colour glowing behind the page, a top bar that is transparent at the top and fills in as you scroll, wide 16:9 thumbnail rows with progress bars, and a featured banner on the Movies, Series and Anime pages.
- The community provider repository (Movy, Bingr, 4KHDHub, Net77 and more) is included by default; providers marked anime-capable also answer movie and series requests.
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
