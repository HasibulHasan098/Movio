/* Native-workalike P2P streaming for the browser.
   Euthopiar uses libtorrent + a loopback HTTP server; Movio uses WebTorrent in
   Node and exposes the same kind of loopback HTTP URL to <video>. */
import WebTorrent from 'webtorrent';

// Keep the WebTorrent engine lazy: importing this module from the Vite config
// during `vite build` must not open sockets and keep the build process alive.
let client;
function torrentClient() {
  if (!client) {
    client = new WebTorrent({ maxConns: 55, dht: true, tracker: true, webSeeds: true });
    client.on('error', err => console.error('[torrent] client error:', err?.message || err));
  }
  return client;
}
const active = new Map();
const VIDEO_EXT = /\.(mp4|mkv|webm|mov|m4v|avi|ogv|ts|m2ts)$/i;
const JUNK = /(^|[^a-z])(sample|trailer|teaser|ncop|nced|pv|menu|extra|bonus)([^a-z]|$)/i;
const DEFAULT_TRACKERS = [
  'udp://tracker.opentrackr.org:1337/announce',
  'udp://open.stealth.si:80/announce',
  'udp://tracker.torrent.eu.org:451/announce',
  'udp://explodie.org:6969/announce',
  'udp://tracker-udp.gbitt.info:80/announce'
];

function json(res, status, body) {
  const data = JSON.stringify(body);
  res.statusCode = status;
  res.setHeader('Content-Type', 'application/json; charset=utf-8');
  res.setHeader('Access-Control-Allow-Origin', '*');
  res.setHeader('Cache-Control', 'no-store');
  res.end(data);
}

function infoHashOf(magnet) {
  const u = new URL(magnet);
  const xt = u.searchParams.get('xt') || '';
  const m = /^urn:btih:([a-z0-9]+)$/i.exec(xt);
  if (!m) throw new Error('Magnet has no valid btih');
  const h = m[1].toLowerCase();
  if (![32, 40, 64].includes(h.length)) throw new Error('Unsupported info hash length');
  return h;
}

function cleanMagnet(raw, name) {
  const u = new URL(String(raw || ''));
  if (u.protocol !== 'magnet:') throw new Error('Only magnet torrents are supported');
  const hash = infoHashOf(u.toString());
  const trackers = [...new Set([...(u.searchParams.getAll('tr') || []), ...DEFAULT_TRACKERS])]
    .filter(t => /^(udp|https?):/i.test(t)).slice(0, 12);
  // WebTorrent's parser expects xt=urn:btih: and tr=udp:// to be literal. Using
  // URLSearchParams.set() percent-encodes the colons and breaks magnet parsing.
  const parts = [`magnet:?xt=urn:btih:${hash}`];
  const display = name || u.searchParams.get('dn');
  if (display) parts.push(`dn=${encodeURIComponent(String(display).slice(0, 180))}`);
  for (const t of trackers) parts.push(`tr=${encodeURIComponent(t).replace(/%3A/gi, ':').replace(/%2F/gi, '/')}`);
  return { url: parts.join('&'), hash };
}

function waitReady(torrent, timeout = 20000) {
  if (torrent.ready) return Promise.resolve(torrent);
  return new Promise((resolve, reject) => {
    const done = () => { cleanup(); resolve(torrent); };
    const fail = err => { cleanup(); reject(err); };
    const timer = setTimeout(() => fail(new Error('Torrent metadata timed out')), timeout);
    const cleanup = () => {
      clearTimeout(timer);
      torrent.off('ready', done);
      torrent.off('error', fail);
    };
    torrent.once('ready', done);
    torrent.once('error', fail);
  });
}

async function getTorrent(rawMagnet, name) {
  const { url, hash } = cleanMagnet(rawMagnet, name);
  let entry = active.get(hash);
  if (!entry) {
    const engine = torrentClient();
    let torrent = await engine.get(hash);
    if (!torrent) {
      torrent = engine.add(url, { maxWebConns: 12 });
      torrent.on('error', err => console.error(`[torrent] ${hash.slice(0, 8)} error:`, err?.message || err));
    }
    entry = { torrent, hash, active: 0, t: Date.now() };
    active.set(hash, entry);
  }
  entry.t = Date.now();
  await waitReady(entry.torrent);
  return entry;
}

function selectTargetFile(files, opts = {}) {
  if (!files?.length) return -1;
  const videos = files.map((file, i) => ({ file, i })).filter(x => VIDEO_EXT.test(x.file.name || '') && !JUNK.test(x.file.name || ''));
  const explicit = Number(opts.fileIdx);
  // Some scrapers send f=0 even when file 0 is an .lrc/.txt subtitle. Only trust
  // an explicit index when it actually points at a video (or no video exists).
  if (Number.isInteger(explicit) && explicit >= 0 && explicit < files.length
      && (VIDEO_EXT.test(files[explicit].name || '') || !videos.length)) return explicit;

  const pool = videos.length ? videos : files.map((file, i) => ({ file, i }));
  if (pool.length === 1) return pool[0].i;

  const season = Number(opts.season) > 0 ? String(Number(opts.season)).padStart(2, '0') : null;
  const episode = Number(opts.episode) > 0 ? String(Number(opts.episode)).padStart(2, '0') : null;
  const exact = season && episode ? pool.filter(x => {
    const n = String(x.file.name || '').toLowerCase();
    return new RegExp(`(s\\.?0?${Number(season)}[e.]?0?${Number(episode)}|${season}x${episode}|\\b${season}${episode}\\b|season\\s*${Number(season)}\\D+episode\\s*0?${Number(episode)}\\b)`, 'i').test(n);
  }) : [];
  const byEpisode = episode ? pool.filter(x => new RegExp(`(e\\.?0?${Number(episode)}\\b|\\bepisode\\s*0?${Number(episode)}\\b|\\b0?${Number(episode)}\\b)`, 'i').test(String(x.file.name || ''))) : [];
  const candidates = exact.length ? exact : byEpisode.length ? byEpisode : pool;
  return candidates.sort((a, b) => (b.file.length || 0) - (a.file.length || 0))[0].i;
}

function contentTypeFor(name) {
  const ext = String(name || '').split('.').pop().toLowerCase();
  return ({
    mp4: 'video/mp4', m4v: 'video/mp4', mov: 'video/quicktime',
    mkv: 'video/x-matroska', webm: 'video/webm', ogv: 'video/ogg',
    avi: 'video/x-msvideo', ts: 'video/mp2t', m2ts: 'video/mp2t'
  })[ext] || 'application/octet-stream';
}

function parseRange(header, length) {
  if (!header) return { start: 0, end: length - 1 };
  const m = /^bytes=(\d*)-(\d*)$/.exec(String(header).trim());
  if (!m || (!m[1] && !m[2])) return null;
  let start, end;
  if (m[1] && m[2]) { start = +m[1]; end = +m[2]; }
  else if (m[1]) { start = +m[1]; end = length - 1; }
  else { end = length - 1; start = Math.max(0, length - (+m[2] || 0)); }
  if (!Number.isFinite(start) || start >= length || end < start) return null;
  return { start, end: Math.min(end, length - 1) };
}

export async function handleTorrentStream(req, res, url) {
  const q = url.searchParams;
  const magnet = q.get('m') || q.get('u');
  if (!magnet) return json(res, 400, { error: 'magnet is required' });

  let entry;
  try {
    entry = await getTorrent(magnet, q.get('n') || '');
  } catch (err) {
    return json(res, 502, { error: String(err?.message || err) });
  }

  const torrent = entry.torrent;
  const rawIdx = q.get('f');
  const fileIdx = selectTargetFile(torrent.files, {
    fileIdx: rawIdx == null || rawIdx === '' ? undefined : rawIdx,
    season: q.get('s'), episode: q.get('e'), name: q.get('n')
  });
  const file = torrent.files[fileIdx];
  if (!file) return json(res, 404, { error: 'No playable file found in torrent' });

  const length = Math.max(0, Number(file.length) || 0);
  if (!length) return json(res, 502, { error: 'Torrent file has no length' });
  const range = parseRange(req.headers.range, length);
  if (!range) {
    res.statusCode = 416;
    res.setHeader('Content-Range', `bytes */${length}`);
    res.setHeader('Access-Control-Allow-Origin', '*');
    return res.end();
  }

  entry.active++;
  entry.t = Date.now();
  res.statusCode = range.start || range.end !== length - 1 ? 206 : 200;
  res.setHeader('Content-Type', contentTypeFor(file.name));
  res.setHeader('Accept-Ranges', 'bytes');
  res.setHeader('Content-Length', range.end - range.start + 1);
  res.setHeader('Content-Range', `bytes ${range.start}-${range.end}/${length}`);
  res.setHeader('Content-Disposition', `inline; filename="${String(file.name || 'stream').replace(/["\r\n]/g, '')}"`);
  res.setHeader('Access-Control-Allow-Origin', '*');
  res.setHeader('Cache-Control', 'private, max-age=0');
  if (req.method === 'HEAD') { entry.active--; return res.end(); }

  const stream = file.createReadStream({ start: range.start, end: range.end });
  let released = false;
  const release = () => {
    if (released) return;
    released = true;
    entry.active = Math.max(0, entry.active - 1);
    entry.t = Date.now();
  };
  res.on('close', () => { release(); if (!res.writableEnded) stream.destroy(); });
  res.on('finish', release);
  stream.on('error', err => {
    console.error('[torrent] stream error:', err?.message || err);
    if (!res.headersSent) json(res, 502, { error: String(err?.message || err) });
    else if (!res.writableEnded) res.destroy();
  });
  stream.pipe(res);
}

export function handleTorrentStatus(_req, res, url) {
  const magnet = url.searchParams.get('m') || url.searchParams.get('u');
  if (!magnet) return json(res, 400, { error: 'magnet is required' });
  let hash;
  try { hash = infoHashOf(magnet); } catch (err) { return json(res, 400, { error: String(err.message || err) }); }
  const entry = active.get(hash);
  if (!entry) return json(res, 200, { ready: false, peers: 0, seeds: 0, progress: 0 });
  const t = entry.torrent;
  return json(res, 200, {
    ready: Boolean(t.ready),
    name: t.name,
    file: t.files?.[selectTargetFile(t.files, {})]?.name || '',
    peers: Number(t.peers?.length || 0),
    seeds: Number(t.seeds?.length || 0),
    progress: Number((t.progress || 0).toFixed(4)),
    downloaded: Math.round(t.downloaded || 0),
    speed: Math.round(t.downloadSpeed || 0)
  });
}

setInterval(() => {
  const now = Date.now();
  for (const [hash, entry] of active) {
    if (!entry.active && now - entry.t > 10 * 60_000) {
      try { entry.torrent.destroy(); } catch {}
      active.delete(hash);
    }
  }
}, 60_000).unref?.();
