import { PROVIDERS } from './providers.generated.js';

const UA = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36';
const BLOCKED_PROVIDERS = ['moviebox'];
const manifestCache = new Map();
const streamCache = new Map();
const proxyStore = new Map();
const quietConsole = { log() {}, info() {}, debug() {}, warn() {}, error() {} };

const json = (status, data, extraHeaders = {}) => new Response(JSON.stringify(data), {
  status,
  headers: {
    'Content-Type': 'application/json; charset=utf-8',
    'Access-Control-Allow-Origin': '*',
    'Cache-Control': 'no-store',
    ...extraHeaders
  }
});

const isBlockedProvider = (...values) => values.some(v => {
  const s = String(v || '').toLowerCase().replace(/[^a-z0-9]+/g, '');
  return BLOCKED_PROVIDERS.some(b => s === b || s.includes(b));
});

function assertSafeUrl(raw) {
  const u = new URL(raw);
  if (u.protocol !== 'https:') throw new Error('Only HTTPS source URLs are supported');
  const h = u.hostname.toLowerCase();
  if (h === 'localhost' || h === '::1' || /^127\./.test(h) || /^10\./.test(h) || /^192\.168\./.test(h) || /^172\.(1[6-9]|2\d|3[01])\./.test(h)) {
    throw new Error('Private network source URLs are not allowed');
  }
  return u;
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
  const mod = PROVIDERS[url];
  if (mod) return mod;
  throw new Error('Provider not bundled for Cloudflare Worker. Add its manifest to DEFAULT_SOURCES and run npm run build:worker.');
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

function pruneProxyStore() {
  if (proxyStore.size <= 5000) return;
  const cutoff = Date.now() - 30 * 60_000;
  for (const [key, value] of proxyStore) if (value.t < cutoff || proxyStore.size > 4500) proxyStore.delete(key);
}

function storeProxy(entry, origin) {
  const token = crypto.randomUUID();
  proxyStore.set(token, { ...entry, origin, t: Date.now() });
  pruneProxyStore();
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

function normalizeStream(raw, scraper, repoName, origin) {
  const headers = safeHeaders(raw.headers);
  const rawUrl = String(raw.url || '');
  const magnet = torrentMagnet(rawUrl, raw);
  const torrent = Boolean(magnet);
  const url = torrent ? rawUrl : storeProxy({ url: rawUrl, headers }, origin);
  const detail = [raw.title, raw.quality, raw.size].filter(Boolean).join(' • ');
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
  const results = await mapLimit(scrapers, 12, async sc => {
    const mod = await loadProvider(`${base}/${String(sc.filename || '').replace(/^\//, '')}`);
    if (typeof mod.getStreams !== 'function') throw new Error(`${sc.id}: no getStreams export`);
    const raw = await withTimeout(mod.getStreams(tmdbId, providerType, s || null, e || null), 12_000, sc.id);
    if (!Array.isArray(raw)) return [];
    const list = raw
      .filter(x => x && x.url && !isBlockedProvider(x.name, x.provider, x.source, x.title))
      .map(x => normalizeStream(x, sc, mf.name || 'Nuvio', origin));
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
    if (t.startsWith('#')) return t.replace(/URI="([^"]+)"/g, (_, uri) => {
      try { return `URI="${proxy(new URL(uri, baseUrl).toString())}"`; } catch { return `URI="${uri}"`; }
    });
    if (!t) return line;
    try { return proxy(new URL(t, baseUrl).toString()); } catch { return line; }
  }).join('\n');
}

async function handleStream(request, url) {
  const type = url.searchParams.get('type');
  const imdbId = url.searchParams.get('id');
  const s = url.searchParams.get('s') || null;
  const e = url.searchParams.get('e') || null;
  const sources = (url.searchParams.get('sources') || url.searchParams.get('source') || '').split(',').filter(Boolean);
  if (!['movie', 'series'].includes(type) || !imdbId || !sources.length) return json(400, { error: 'type, id and sources are required' });
  const cacheKey = `${type}|${imdbId}|${s}|${e}|${sources.join(',')}`;
  const cached = streamCache.get(cacheKey);
  if (cached && Date.now() - cached.t < 60_000) return json(200, cached.v);
  const origin = new URL(request.url).origin;
  const results = await mapLimit(sources, 4, source => scrapeSource({ source, type, imdbId, s, e, origin }));
  const body = {
    streams: results.flatMap(r => r.status === 'fulfilled' ? r.value.streams : []),
    errors: results.flatMap(r => r.status === 'rejected' ? [String(r.reason?.message || r.reason)] : r.value.errors)
  };
  streamCache.set(cacheKey, { t: Date.now(), v: body });
  if (streamCache.size > 100) streamCache.delete(streamCache.keys().next().value);
  return json(200, body);
}

function handleStreamLive(request, url) {
  const type = url.searchParams.get('type');
  const imdbId = url.searchParams.get('id');
  const s = url.searchParams.get('s') || null;
  const e = url.searchParams.get('e') || null;
  const sources = (url.searchParams.get('sources') || url.searchParams.get('source') || '').split(',').filter(Boolean);
  if (!['movie', 'series'].includes(type) || !imdbId || !sources.length) return json(400, { error: 'type, id and sources are required' });

  const encoder = new TextEncoder();
  let closed = false;
  let heartbeat;
  const stream = new ReadableStream({
    async start(controller) {
      const send = data => { if (!closed) controller.enqueue(encoder.encode(`data: ${JSON.stringify(data)}\n\n`)); };
      heartbeat = setInterval(() => { if (!closed) controller.enqueue(encoder.encode(': keepalive\n\n')); }, 15_000);
      const origin = new URL(request.url).origin;
      let count = 0;
      const pending = [];
      let flushing = false, firstWaveSent = false, firstWaveTimer = null;
      const flush = (force = false) => {
        if (flushing || closed || !pending.length) return;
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
        await Promise.all(sources.map(source => scrapeSource({
          source, type, imdbId, s, e, origin,
          onBatch: list => { pending.push(...list); flush(); }
        }).catch(err => send({ error: String(err?.message || err) }))));
        while (pending.length && !closed) {
          await new Promise(resolve => setTimeout(resolve, 1200));
          flush();
        }
        send({ done: true, count });
      } catch (err) {
        send({ error: String(err?.message || err), done: true, count });
      } finally {
        clearInterval(heartbeat);
        clearTimeout(firstWaveTimer);
        if (!closed) controller.close();
      }
    },
    cancel() { closed = true; clearInterval(heartbeat); }
  });

  return new Response(stream, {
    headers: {
      'Content-Type': 'text/event-stream; charset=utf-8',
      'Cache-Control': 'no-cache, no-transform',
      'Connection': 'keep-alive',
      'Access-Control-Allow-Origin': '*'
    }
  });
}

async function handleProxy(request, url) {
  const token = url.pathname.slice('/api/proxy/'.length);
  const entry = proxyStore.get(token);
  if (!entry) return json(404, { error: 'Unknown or expired stream' });
  entry.t = Date.now();

  const headers = { ...entry.headers };
  const range = request.headers.get('range');
  if (range) headers.range = range;
  let upstream = await withTimeout(fetch(entry.url, { headers, redirect: 'follow' }), 30_000, 'Stream fetch');
  if (upstream.status >= 400) return json(502, { error: `Upstream HTTP ${upstream.status}` });

  let contentType = upstream.headers.get('content-type') || 'application/octet-stream';
  let isPlaylist = /mpegurl|m3u8/i.test(contentType) || /\.m3u8(\?|$)/i.test(entry.url);
  if (!isPlaylist && /html/i.test(contentType)) {
    const direct = new URL(upstream.url).searchParams.get('link');
    if (direct && /^https?:/i.test(direct)) {
      try { await upstream.body?.cancel(); } catch {}
      upstream = await withTimeout(fetch(direct, { headers, redirect: 'follow' }), 30_000, 'Resolved stream fetch');
      if (upstream.status >= 400) return json(502, { error: `Resolved HTTP ${upstream.status}` });
      contentType = upstream.headers.get('content-type') || 'application/octet-stream';
      isPlaylist = /mpegurl|m3u8/i.test(contentType) || /\.m3u8(\?|$)/i.test(direct);
    }
  }
  if (!isPlaylist && /html|json|text\/plain/i.test(contentType)) {
    try { await upstream.body?.cancel(); } catch {}
    return json(415, { error: 'Source returned a web page, not a playable stream' });
  }

  const outHeaders = {
    'Content-Type': contentType,
    'Accept-Ranges': upstream.headers.get('accept-ranges') || 'bytes',
    'Access-Control-Allow-Origin': '*',
    'Cache-Control': 'no-store'
  };
  const contentRange = upstream.headers.get('content-range');
  if (contentRange) outHeaders['Content-Range'] = contentRange;

  if (isPlaylist) {
    const body = rewritePlaylist(await upstream.text(), upstream.url || entry.url, entry);
    return new Response(body, { status: upstream.status, headers: outHeaders });
  }

  const length = upstream.headers.get('content-length');
  if (length) outHeaders['Content-Length'] = length;
  return new Response(upstream.body, { status: upstream.status, headers: outHeaders });
}

async function handleProbe(url) {
  const token = (url.searchParams.get('u') || '').split('/api/proxy/').pop();
  const entry = proxyStore.get(token);
  if (!entry) return json(200, { ms: 0, health: 'UNWATCHABLE', ok: false, status: 404, type: '' });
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
    const health = ok ? (ms <= 150 ? 'EXCELLENT' : ms <= 350 ? 'AVERAGE' : 'POOR') : 'UNWATCHABLE';
    return json(200, { ms, health, ok, status, type });
  } catch (err) {
    return json(200, { ms: Date.now() - started, health: 'UNWATCHABLE', ok: false, status: 0, type: '', error: String(err?.message || err) });
  }
}

async function handleRefresh(request, url) {
  const raw = String(url.searchParams.get('u') || '');
  const token = raw.split('/api/proxy/').pop()?.split('?')[0] || '';
  const entry = proxyStore.get(token);
  if (!entry) return json(404, { error: 'Unknown or expired stream' });
  entry.t = Date.now();
  return json(200, { url: storeProxy({ url: entry.url, headers: entry.headers }, new URL(request.url).origin) });
}

async function handleApi(request) {
  const url = new URL(request.url);
  if (url.pathname === '/api/nuvio/stream') return handleStream(request, url);
  if (url.pathname === '/api/nuvio/stream-live') return handleStreamLive(request, url);
  if (url.pathname === '/api/probe') return handleProbe(url);
  if (url.pathname === '/api/nuvio/refresh') return handleRefresh(request, url);
  if (url.pathname.startsWith('/api/proxy/')) return handleProxy(request, url);
  if (url.pathname.startsWith('/api/torrent/')) return json(501, { error: 'Torrent streaming is not available in Cloudflare Worker mode. Use the Node server for WebTorrent.' });
  if (url.pathname.startsWith('/api/transcode/')) return json(501, { error: 'Local FFmpeg transcode is not available in Cloudflare Worker mode. Use the Node server for transcoding.' });
  return json(404, { error: 'Not found' });
}

async function serveAsset(request, env) {
  const url = new URL(request.url);
  let res = await env.ASSETS.fetch(request);
  if (res.status !== 404) return res;
  const acceptsHtml = (request.headers.get('accept') || '').includes('text/html');
  const isFile = /\.[a-z0-9]+$/i.test(url.pathname);
  if (request.method === 'GET' && acceptsHtml && !isFile) {
    const indexReq = new Request(new URL('/index.html', url.origin), request);
    res = await env.ASSETS.fetch(indexReq);
  }
  return res;
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.pathname.startsWith('/api/')) {
      try { return await handleApi(request); }
      catch (err) { return json(500, { error: String(err?.message || err) }); }
    }
    return serveAsset(request, env);
  }
};
