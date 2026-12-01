# How sources work

Movio hosts and stores no media. When you press play it asks the sources you configured, then picks the best result.

## Where sources come from

- **Nuvio provider repositories**: collections of small JavaScript provider scripts. Defaults are *Yoru's Repo* and *All-in-One-Nuvio*. The scripts run inside Movio in an embedded JavaScript interpreter ([goja](https://github.com/dop251/goja)) with a small set of helpers (fetch, cheerio, crypto-js).
- **Stremio addons**: paste an addon URL or `manifest.json` under **Settings → Sources**.

Add only sources you have the right to use. Movio is not affiliated with any provider.

## From search to playback

1. **Collect.** Providers and addons are queried in parallel for the title, season and episode. Results arrive in batches so playback can start early.
2. **Normalize.** Each result becomes a `Src` with quality, size, codec, HDR, audio, language, seeders and a stable key. Duplicates (the same file behind different tokens or mirrors) are merged.
3. **Match.** Every result is scored against the requested title: fuzzy title similarity, year, sequel/numeral mismatches, and for series the exact season and episode. Wrong matches are rejected.
4. **Score.** A score combines match quality, resolution versus your preferred quality, release type, size sanity, seeders for torrents and recent failures.
5. **Probe.** The top candidates are health-probed (a small ranged request) to measure latency and drop dead links.
6. **Play and fail over.** The best source starts automatically. If it fails or stalls, Movio moves to the next candidate. If your connection is fast enough, it can upgrade to a higher quality in the background.

You can always open the **Sources** panel to see every result with its quality, health, latency, size, codec, HDR, audio and seeders, filter and sort them, and choose manually.

## Torrent sources

Torrent results stream through a built-in pure-Go engine: Movio downloads the pieces you need next and serves them to the player over a local loopback address. The cache is limited to 1 GB and cleaned automatically (see the [FAQ](FAQ.md)).

## Local proxy

Many streams need special headers or ranged requests. Movio serves them through a loopback-only proxy (`127.0.0.1`) so the player sees an ordinary file. Nothing is exposed to your network.

## Code

The logic lives in [`internal/sources`](../internal/sources) (`match.go`, `score.go`, `quality.go`, `rank.go`, `engine.go`, `providers.go`, `scrape.go`), [`internal/proxy`](../internal/proxy) and [`internal/p2p`](../internal/p2p).
