# Movio FAQ

## Is Movio free? Does it have ads?
Movio is free and open source (MIT). It has no ads, pop-ups, analytics or accounts.

## What is Movio, exactly?
A native Windows app (Go interface, embedded mpv player) for browsing movies, series and anime and playing them from sources you configure. It hosts and stores no media.

## Where does the content come from?
From the sources you enable under **Settings → Sources**: Nuvio provider repositories and Stremio addons. Movio searches them, scores and ranks the results and plays the best one. See [SOURCES.md](SOURCES.md). Movio is not affiliated with any source; you are responsible for using only sources you have the right to use.

## Which Windows versions are supported?
Windows 10 and 11, 64-bit. No administrator rights are needed.

## How do I install and uninstall it?
Run `Movio-Setup-x.y.z.exe` from the [latest release](../../../releases/latest). Uninstall from *Settings → Apps → Movio* or run `Movio.exe --uninstall`.

## Why can't Windows Search or Raycast find Movio?
Movio installs a Start menu shortcut, registers an App Paths entry and carries its own version information (product name "Movio"), so launchers list it as a normal app. If you installed an older build, run the new installer once so the entries are created, then wait a few seconds for the launcher to re-index.

## Does it update itself?
At launch Movio checks the latest GitHub release. If a newer version exists, a card appears with **Update now** and **Later**. Updating downloads the installer, installs silently and restarts Movio.

## Where is my data stored?
Profiles, watchlist, playlists, progress and settings are in `%AppData%\Movio\data.json`. Use **Settings → Backup → Export** to save a copy. Nothing is sent anywhere.

## How much disk space does torrent streaming use?
The torrent cache is kept at or below 1 GB. When it fills, the oldest already-watched pieces are deleted and new pieces are stored. The whole cache is removed when playback stops and when you close Movio (and again at the next start after a crash). It lives in `%TEMP%\movio-cache`.

## How do I get subtitles?
Open the player's subtitle panel. Embedded tracks are listed, and Movio can fetch subtitles from the OpenSubtitles addon. Size and delay can be adjusted.

## The trailer only plays in low quality. Why?
YouTube only serves the combined video-and-audio stream (360p) in full to apps like Movio; the HD streams are cut off after a short prefix. Movio uses the stream that plays completely.

## Playback fails or a source is slow. What can I do?
Open the **Sources** panel in the player and pick another source, or change the preferred quality in *Settings*. Movio switches to the next-best source automatically if one fails. If every source fails, check your internet connection and that your provider repositories are reachable.

## Is Movio safe to install?
Movio is open source, so anyone can read its code on GitHub, and it sends no analytics. The installer is not code-signed yet, so Windows SmartScreen may ask you to confirm before it runs (choose *More info*, then *Run anyway*).

## Does Movio work on Android, Mac, Linux or iPhone?
Android, yes: Movio 3.0 has an Android app for phones, tablets and Android TV (Android 8.0 or newer, 64-bit ARM). Download Movio-x.y.z.apk from the latest release and allow installs from your browser or file manager. Mac, Linux and iPhone: not at the moment. The Windows app is for Windows 10 and 11, 64-bit.

## Is Movio an alternative to Stremio or Netflix?
Movio is its own app with a built-in player. It reads Stremio addon manifests and Nuvio provider repositories as sources, but it is not made by or affiliated with Stremio, Nuvio or Netflix.

## How do I report a bug?
Open an [issue](../../../issues/new/choose). Include your Windows version, Movio version and, if possible, a log: set the environment variable `MOVIO_LOG=movio.log` before starting Movio.

## How can I contribute?
See [CONTRIBUTING.md](../CONTRIBUTING.md).
