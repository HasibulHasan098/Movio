import { createRequire } from 'node:module';
import { randomUUID } from 'node:crypto';
import { Readable } from 'node:stream';
import { handleTorrentStream, handleTorrentStatus } from './torrent.mjs';
import { handleTranscode } from './transcode.mjs';

const require = createRequire(import.meta.url);
const moduleCache = new Map();
const manifestCache = new Map();
const streamCache = new Map();
const proxyStore = new Map();
const UA = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36';
const quietConsole = { log() {}, info() {}, debug() {}, warn() {}, error() {} };

/* Sources blocked permanently: MovieBox is unreliable and was getting auto-picked. */
const BLOCKED_PROVIDERS = ['moviebox'];
const isBlockedProvider = (...values) => values.some(v => {
  const s = String(v || '').toLowerCase().replace(/[^a-z0-9]+/g, '');
  return BLOCKED_PROVIDERS.some(b => s === b || s.includes(b));
});

function sendJson(res, status, data) {
  const body = JSON.stringify(data);
  res.statusCode = status;
  res.setHeader('Content-Type', 'application/json; charset=utf-8');
  res.setHeader('Access-Control-Allow-Origin', '*');
  res.setHeader('Cache-Control', 'no-store');
  res.end(body);
}

function assertSafeUrl(raw) {
  const u = new URL(raw);
  if (u.protocol !== 'https:') throw new Error('Only HTTPS source URLs are supported');
  const h = u.hostname.toLowerCase();
  if (h === 'localhost' || h === '::1' || /^127\./.test(h) || /^10\./.test(h) || /^192\.168\./.test(h) || /^172\.(1[6-9]|2\d|3[01])\./.test(h)) {
    throw new Error('Private network source URLs are not allowed');
  }
  return u;
}

function originFor(req) {
  const proto = req.headers['x-forwarded-proto'] || 'http';
  return `${proto}://${req.headers.host || 'localhost:5173'}`;
}

function withTimeout(promise, ms, label) {
  let timer;
  const timeout = new Promise((_, reject) => { timer = setTimeout(() => reject(new Error(`${label} timed out`)), ms); });
  return Promise.race([Promise.resolve(promise), timeout]).finally(() => clearTimeout(timer));
}

async function mapLimit(items, limit, fn) {
  const results = new Array(items.length);
  let cursor = 0;
  const workers = Array.from({ length: Math.min(limit, items.length) }, async () => {
    while (cursor < items.length) {
      const i = cursor++;
      try { results[i] = { status: 'fulfilled', value: await fn(items[i]) }; }
      catch (reason) { results[i] = { status: 'rejected', reason }; }
    }
  });
  await Promise.all(workers);
  return results;
}

async function fetchManifest(url) {
  assertSafeUrl(url);
  const cached = manifestCache.get(url);
  if (cached && Date.now() - cached.t < 5 * 60_000) return cached.v;
  const r = await withTimeout(fetch(url), 10_000, 'Manifest fetch');
  if (!r.ok) throw new Error(`Manifest HTTP ${r.status}`);
  const j = await r.json();
  if (!Array.isArray(j.scrapers)) throw new Error('Not a Nuvio provider manifest');
  manifestCache.set(url, { t: Date.now(), v: j });
  return j;
}

async function loadProvider(url) {
  const cached = moduleCache.get(url);
  if (cached) return cached;
  assertSafeUrl(url);
  const r = await withTimeout(fetch(url), 10_000, 'Provider fetch');
  if (!r.ok) throw new Error(`Provider HTTP ${r.status}`);
  const code = await r.text();
  const mod = { exports: {} };
  new Function('module', 'exports', 'require', 'console', code)(mod, mod.exports, require, quietConsole);
  moduleCache.set(url, mod.exports);
  return mod.exports;
}

async function tmdbIdFor(type, imdbId) {
  const r = await withTimeout(fetch(`https://v3-cinemeta.strem.io/meta/${type}/${encodeURIComponent(imdbId)}.json`), 8_000, 'Metadata fetch');
  if (!r.ok) throw new Error(`Metadata HTTP ${r.status}`);
  const j = await r.json();
  const id = j.meta?.moviedb_id || j.meta?.tmdb_id;
  if (!id) throw new Error('No TMDB ID for this title');
  return id;
}

function safeHeaders(headers = {}) {
  const out = {};
  for (const [k, v] of Object.entries(headers || {})) {
    const key = k.toLowerCase();
    if (['user-agent', 'referer', 'origin', 'accept', 'authorization', 'cookie'].includes(key) || key.startsWith('x-')) out[key] = String(v);
  }
  out['user-agent'] ||= UA;
  return out;
}

function storeProxy(entry, origin) {
  const token = randomUUID();
  proxyStore.set(token, { ...entry, origin, t: Date.now() });
  if (proxyStore.size > 5000) {
    const cutoff = Date.now() - 30 * 60_000;
    for (const [key, value] of proxyStore) if (value.t < cutoff || proxyStore.size > 4500) proxyStore.delete(key);
  }
  return `${origin}/api/proxy/${token}`;
}

function torrentMagnet(rawUrl, raw) {
  if (/^magnet:/i.test(rawUrl)) return rawUrl;
  const hash = String(raw.infoHash || raw.hash || '').match(/^([a-z0-9]{32}|[a-f0-9]{40}|[a-f0-9]{64})$/i)?.[1];
  if (!hash) return null;
  const q = new URLSearchParams();
  if (raw.name || raw.title) q.set('dn', String(raw.name || raw.title).slice(0, 180));
  const trackers = Array.isArray(raw.trackers) ? raw.trackers : (raw.trackers ? String(raw.trackers).split(',') : []);
  for (const tr of trackers.filter(t => /^(udp|https?):/i.test(String(t))).slice(0, 12)) q.append('tr', String(tr));
  const suffix = q.toString();
  return `magnet:?xt=urn:btih:${hash.toLowerCase()}${suffix ? `&${suffix}` : ''}`;
}

function torrentUrl(magnet, raw, origin, meta) {
  const q = new URLSearchParams({ m: magnet });
  const idx = raw.fileIdx ?? raw.index;
  if (idx != null && idx !== '' && Number.isFinite(+idx) && +idx >= 0) q.set('f', String(idx));
  if (raw.name || raw.title) q.set('n', String(raw.name || raw.title).slice(0, 180));
  if (meta?.s) q.set('s', String(meta.s));
  if (meta?.e) q.set('e', String(meta.e));
  return `${origin}/api/torrent/stream?${q}`;
}

function normalizeStream(raw, scraper, repoName, origin, meta = {}) {
  const headers = safeHeaders(raw.headers);
  const rawUrl = String(raw.url || '');
  // Torrents are streamed through the local WebTorrent loopback server, the same
  // shape Euthopiar gets from libtorrent: a normal HTTP URL for <video>.
  const magnet = torrentMagnet(rawUrl, raw);
  const torrent = Boolean(magnet);
  const url = torrent ? torrentUrl(magnet, raw, origin, meta) : storeProxy({ url: rawUrl, headers }, origin);
  const detail = [raw.title, raw.quality, raw.size].filter(Boolean).join(' • ');
  // Euthopiar reads resolution from StreamSource.resolutionLabel. Nuvio scrapers
  // usually only put it in the title, so promote it here for the shared scorer.
  const resText = `${raw.title || ''} ${raw.quality || ''} ${raw.resolution || ''}`;
  const resMatch = resText.match(/\b(4k|2160p?|1440p?|2k|1080p?|720p?|480p?|360p?)\b/i);
  return {
    name: raw.name || raw.provider || scraper.name || scraper.id,
    title: detail || `${scraper.name || scraper.id} stream`,
    resolutionLabel: raw.resolutionLabel || raw.resolution || raw.quality || (resMatch ? resMatch[1].toUpperCase() : ''),
    url,
    torrent,
    magnet,
    infoHash: raw.infoHash || undefined,
    fileIdx: Number.isFinite(raw.fileIdx) ? raw.fileIdx : (Number.isFinite(raw.index) ? raw.index : undefined),
    seeders: Number(raw.seeders ?? raw.seeds) || 0,
    matchScore: Number.isFinite(raw.matchScore) ? raw.matchScore : undefined,
    hls: /\.m3u8(\?|$)/i.test(rawUrl) || /hls|mpegurl/i.test(String(raw.type || raw.format || '')),
    dash: /\.mpd(\?|$)/i.test(rawUrl) || /dash|mpd/i.test(String(raw.type || raw.format || '')),
    subtitles: (Array.isArray(raw.subtitles) ? raw.subtitles : []).filter(x => x && x.url).map(x => ({
      url: storeProxy({ url: x.url, headers: safeHeaders(x.headers || raw.headers) }, origin),
      lang: x.language || x.lang || x.name || 'Unknown',
      label: x.name || x.language || x.lang || 'Subtitle'
    })),
    _key: rawUrl,
    _source: scraper.name || scraper.id,
    _repo: repoName
  };
}

async function scrapeSource({ source, type, imdbId, s, e, origin, onBatch }) {
  const meta = { type, imdbId, s, e };
  const mf = await fetchManifest(source);
  const providerType = type === 'series' ? 'tv' : 'movie';
  const scrapers = (mf.scrapers || []).filter(x =>
    x.enabled !== false
    && (x.supportedTypes || []).includes(providerType)
    && !isBlockedProvider(x.id, x.name)
  );
  if (!scrapers.length) return { streams: [], errors: [] };

  const tmdbId = await tmdbIdFor(type, imdbId);
  const base = source.replace(/\/manifest\.json.*$/, '').replace(/\/$/, '');
  const results = await mapLimit(scrapers, 16, async sc => {
    const mod = await loadProvider(`${base}/${String(sc.filename || '').replace(/^\//, '')}`);
    if (typeof mod.getStreams !== 'function') throw new Error(`${sc.id}: no getStreams export`);
    const raw = await withTimeout(mod.getStreams(tmdbId, providerType, s || null, e || null), 12_000, sc.id);
    if (!Array.isArray(raw)) return [];
    const list = raw
      .filter(x => x && x.url && !isBlockedProvider(x.name, x.provider, x.source, x.title))
      .map(x => normalizeStream(x, sc, mf.name || 'Nuvio', origin, meta));
    // Emit each provider as soon as it finishes so playback can start before the
    // slow scrapers time out. The full JSON endpoint still collects everything.
    if (list.length) { try { onBatch?.(list, { scraper: sc.id, source }); } catch {} }
    return list;
  });

  return {
    streams: results.flatMap(r => r.status === 'fulfilled' ? r.value : []),
    errors: results.filter(r => r.status === 'rejected').map(r => String(r.reason?.message || r.reason)).slice(0, 8)
  };
}

function rewritePlaylist(body, baseUrl, entry) {
  const proxy = u => storeProxy({ url: u, headers: entry.headers }, entry.origin);
  return body.split(/\r?\n/).map(line => {
    const t = line.trim();
    // HLS carries relative URIs in more than segment lines: EXT-X-MEDIA audio
    // and subtitle renditions, EXT-X-KEY, EXT-X-MAP, I-frame playlists, etc.
    // Every one must be resolved against the real manifest and proxied, or
    // hls.js resolves it against /api/proxy/<token>/ and gets a 404.
    if (t.startsWith('#')) return t.replace(/URI="([^"]+)"/g, (_, uri) => {
      try { return `URI="${proxy(new URL(uri, baseUrl).toString())}"`; } catch { return `URI="${uri}"`; }
    });
    if (!t) return line;
    try { return proxy(new URL(t, baseUrl).toString()); } catch { return line; }
  }).join('\n');
}

async function handleStream(req, res, url) {
  const q = url.searchParams;
  const type = q.get('type');
  const imdbId = q.get('id');
  const s = q.get('s') || null;
  const e = q.get('e') || null;
  const sources = (q.get('sources') || q.get('source') || '').split(',').filter(Boolean);
  if (!['movie', 'series'].includes(type) || !imdbId || !sources.length) {
    return sendJson(res, 400, { error: 'type, id and sources are required' });
  }

  const cacheKey = `${type}|${imdbId}|${s}|${e}|${sources.join(',')}`;
  const cached = streamCache.get(cacheKey);
  if (cached && Date.now() - cached.t < 60_000) return sendJson(res, 200, cached.v);

  const origin = originFor(req);
  const results = await mapLimit(sources, 4, source => scrapeSource({ source, type, imdbId, s, e, origin }));
  const body = {
    streams: results.flatMap(r => r.status === 'fulfilled' ? r.value.streams : []),
    errors: results.flatMap(r => r.status === 'rejected' ? [String(r.reason?.message || r.reason)] : r.value.errors)
  };
  streamCache.set(cacheKey, { t: Date.now(), v: body });
  if (streamCache.size > 100) streamCache.delete(streamCache.keys().next().value);
  sendJson(res, 200, body);
}

/* Server-sent stream: sources are pushed as each scraper finishes, so the
   browser can start on the first good source instead of waiting for all. */
async function handleStreamLive(req, res, url) {
  const q = url.searchParams;
  const type = q.get('type');
  const imdbId = q.get('id');
  const s = q.get('s') || null;
  const e = q.get('e') || null;
  const sources = (q.get('sources') || q.get('source') || '').split(',').filter(Boolean);
  if (!['movie', 'series'].includes(type) || !imdbId || !sources.length) {
    return sendJson(res, 400, { error: 'type, id and sources are required' });
  }

  res.statusCode = 200;
  res.setHeader('Content-Type', 'text/event-stream; charset=utf-8');
  res.setHeader('Cache-Control', 'no-cache, no-transform');
  res.setHeader('Connection', 'keep-alive');
  res.setHeader('X-Accel-Buffering', 'no');
  res.setHeader('Access-Control-Allow-Origin', '*');
  res.flushHeaders?.();

  let closed = false;
  req.on('close', () => { closed = true; });
  const send = data => { if (!closed) res.write(`data: ${JSON.stringify(data)}\n\n`); };
  const heartbeat = setInterval(() => { if (!closed) res.write(': keepalive\n\n'); }, 15_000);
  let count = 0;
  const pending = [];
  let flushing = false, firstWaveSent = false, firstWaveTimer = null;

  // Euthopiar-style fast start: collect up to 30 sources (with a short grace
  // period for slow providers), then drain the rest in the background.
  const flush = (force = false) => {
    if (flushing || closed || !pending.length) return;
    // Wait a short grace period for the first providers, but never keep the
    // browser waiting just because the first wave has fewer than 30 sources.
    if (!firstWaveSent && !force && pending.length < 30) {
      if (!firstWaveTimer) firstWaveTimer = setTimeout(() => { firstWaveTimer = null; flush(true); }, 700);
      return;
    }
    clearTimeout(firstWaveTimer); firstWaveTimer = null;
    flushing = true;
    const take = count < 30 ? Math.min(30 - count, pending.length) : Math.min(30, pending.length);
    const batch = pending.splice(0, take);
    count += batch.length;
    firstWaveSent = true;
    send({ streams: batch, count });
    flushing = false;
    if (pending.length) setTimeout(flush, 1200);
  };

  try {
    const origin = originFor(req);
    await Promise.all(sources.map(source => scrapeSource({
      source, type, imdbId, s, e, origin,
      onBatch: list => { pending.push(...list); flush(); }
    }).catch(err => send({ error: String(err?.message || err) }))));
    while (pending.length && !closed) {
      await new Promise(resolve => setTimeout(resolve, 1200));
      flush();
    }
    send({ done: true, count });
  } finally {
    clearInterval(heartbeat);
    clearTimeout(firstWaveTimer);
    if (!closed) res.end();
  }
}

async function handleProxy(req, res, url) {
  const token = url.pathname.slice('/api/proxy/'.length);
  const entry = proxyStore.get(token);
  if (!entry) return sendJson(res, 404, { error: 'Unknown or expired stream' });
  entry.t = Date.now();

  const headers = { ...entry.headers };
  if (req.headers.range) headers.range = req.headers.range;
  let upstream = await withTimeout(fetch(entry.url, { headers, redirect: 'follow' }), 30_000, 'Stream fetch');
  if (upstream.status >= 400) return sendJson(res, 502, { error: `Upstream HTTP ${upstream.status}` });

  let contentType = upstream.headers.get('content-type') || 'application/octet-stream';
  let isPlaylist = /mpegurl|m3u8/i.test(contentType) || /\.m3u8(\?|$)/i.test(entry.url);
  // HubCloud-style link generators finish at a page whose final URL carries the
  // real media in ?link=. Follow it once so these scrapers become playable.
  if (!isPlaylist && /html/i.test(contentType)) {
    const direct = new URL(upstream.url).searchParams.get('link');
    if (direct && /^https?:/i.test(direct)) {
      try { await upstream.body?.cancel(); } catch {}
      upstream = await withTimeout(fetch(direct, { headers, redirect: 'follow' }), 30_000, 'Resolved stream fetch');
      if (upstream.status >= 400) return sendJson(res, 502, { error: `Resolved HTTP ${upstream.status}` });
      contentType = upstream.headers.get('content-type') || 'application/octet-stream';
      isPlaylist = /mpegurl|m3u8/i.test(contentType) || /\.m3u8(\?|$)/i.test(direct);
    }
  }
  // Anything still serving a page (or an API error) is not playable in the browser.
  if (!isPlaylist && /html|json|text\/plain/i.test(contentType)) {
    try { await upstream.body?.cancel(); } catch {}
    return sendJson(res, 415, { error: 'Source returned a web page, not a playable stream' });
  }
  res.statusCode = upstream.status;
  res.setHeader('Content-Type', contentType);
  res.setHeader('Accept-Ranges', upstream.headers.get('accept-ranges') || 'bytes');
  res.setHeader('Access-Control-Allow-Origin', '*');
  const range = upstream.headers.get('content-range');
  if (range) res.setHeader('Content-Range', range);

  if (isPlaylist) {
    const body = rewritePlaylist(await upstream.text(), upstream.url || entry.url, entry);
    res.setHeader('Content-Length', Buffer.byteLength(body));
    res.end(body);
    return;
  }

  const length = upstream.headers.get('content-length');
  if (length) res.setHeader('Content-Length', length);
  if (!upstream.body) { res.end(); return; }
  const pipe = Readable.fromWeb(upstream.body);
  pipe.on('error', () => { if (!res.writableEnded && !res.destroyed) res.destroy(); });
  res.on('close', () => { if (!res.writableEnded) pipe.destroy(); });
  pipe.pipe(res);
}

/* Link-generator pages can expire the direct URL behind an existing proxy
   token. Re-wrap the same upstream entry in a fresh token so the next request
   resolves a new link instead of replaying the stale 401/403 response. */
async function handleRefreshProxy(req, res, url) {
  const raw = String(url.searchParams.get('u') || '');
  const token = raw.split('/api/proxy/').pop()?.split('?')[0] || '';
  const entry = proxyStore.get(token);
  if (!entry) return sendJson(res, 404, { error: 'Unknown or expired stream' });
  entry.t = Date.now();
  const refreshed = storeProxy({ url: entry.url, headers: entry.headers }, originFor(req));
  return sendJson(res, 200, { url: refreshed });
}

async function handleProbe(req, res, url) {
  const token = (url.searchParams.get('u') || '').split('/api/proxy/').pop();
  const entry = proxyStore.get(token);
  if (!entry) return sendJson(res, 200, { ms: 0, health: 'UNWATCHABLE', ok: false, status: 404, type: '' });
  entry.t = Date.now();
  const started = Date.now();
  try {
    let upstream = await withTimeout(fetch(entry.url, { headers: { ...entry.headers, range: 'bytes=0-255' } }), 6000, 'Probe');
    let type = (upstream.headers.get('content-type') || '').toLowerCase();
    let status = upstream.status;
    if (/html/i.test(type)) {
      const direct = new URL(upstream.url).searchParams.get('link');
      if (direct && /^https?:/i.test(direct)) {
        try { await upstream.body?.cancel(); } catch {}
        upstream = await withTimeout(fetch(direct, { headers: { ...entry.headers, range: 'bytes=0-255' } }), 6000, 'Probe resolved');
        type = (upstream.headers.get('content-type') || '').toLowerCase();
        status = upstream.status;
      }
    }
    try { await upstream.body?.cancel(); } catch {}
    const ms = Date.now() - started;
    const isPlaylist = /mpegurl|m3u8/i.test(type) || /\.m3u8(\?|$)/i.test(entry.url);
    const isMedia = /video|audio|octet-stream|mp4|mkv|webm|mp2t|mpeg/.test(type);
    const ok = (status === 200 || status === 206) && (isPlaylist || isMedia);
    // A slow first byte is still playable: never discard a valid media stream just
    // because it took longer than 700ms to respond.
    const health = ok ? (ms <= 150 ? 'EXCELLENT' : ms <= 350 ? 'AVERAGE' : 'POOR') : 'UNWATCHABLE';
    sendJson(res, 200, { ms, health, ok, status, type });
  } catch (err) {
    sendJson(res, 200, { ms: Date.now() - started, health: 'UNWATCHABLE', ok: false, status: 0, type: '', error: String(err?.message || err) });
  }
}

export async function handleApi(req, res) {
  const url = new URL(req.url, 'http://localhost');
  try {
    if (url.pathname === '/api/nuvio/stream') return await handleStream(req, res, url);
    if (url.pathname === '/api/nuvio/stream-live') return await handleStreamLive(req, res, url);
    if (url.pathname === '/api/probe') return await handleProbe(req, res, url);
    if (url.pathname === '/api/nuvio/refresh') return await handleRefreshProxy(req, res, url);
    if (url.pathname === '/api/torrent/stream') return await handleTorrentStream(req, res, url);
    if (url.pathname === '/api/torrent/status') return handleTorrentStatus(req, res, url);
    if (url.pathname.startsWith('/api/transcode/')) return await handleTranscode(req, res, url);
    if (url.pathname.startsWith('/api/proxy/')) return await handleProxy(req, res, url);
    sendJson(res, 404, { error: 'Not found' });
  } catch (err) {
    if (!res.headersSent) sendJson(res, 500, { error: String(err?.message || err) });
    else res.destroy();
  }
}

export function nuvioMiddleware(req, res, next) {
  if (!req.url?.startsWith('/api/')) return next();
  handleApi(req, res).catch(err => { if (!res.headersSent) sendJson(res, 500, { error: String(err?.message || err) }); else res.destroy(); });
}
