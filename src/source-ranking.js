/* Port of Euthopiar's "perfect source" logic: transport dedup -> tier sort -> health probe -> best score.
   Kept framework-free so the browser player can use the same rules as the Android app. */
import { scoreStream } from './match-scorer.js';
import { apiUrl } from './api.js';

export const HEALTH = {
  EXCELLENT: { label: 'Excellent', color: '#4caf50', max: 150 },
  AVERAGE: { label: 'Average', color: '#ffc107', max: 350 },
  POOR: { label: 'Poor', color: '#ff9800', max: 700 },
  UNWATCHABLE: { label: 'Unwatchable', color: '#f44336', max: Infinity }
};

export const healthFor = ms => {
  if (!Number.isFinite(ms) || ms < 0) return null;
  if (ms <= 150) return 'EXCELLENT';
  if (ms <= 350) return 'AVERAGE';
  if (ms <= 700) return 'POOR';
  return 'UNWATCHABLE';
};

export function parseResolutionHeight(label) {
  const s = String(label || '').toLowerCase();
  if (/4k|2160|uhd/.test(s)) return 2160;
  if (/1440|2k|qhd/.test(s)) return 1440;
  if (/1080|fhd/.test(s)) return 1080;
  if (/720|hd/.test(s)) return 720;
  if (/480|sd/.test(s)) return 480;
  if (/360/.test(s)) return 360;
  return Number((s.match(/(\d{3,4})p/) || [])[1]) || 0;
}

export function heightForPref(value) {
  const s = String(value || '').toLowerCase();
  if (/4k|2160/.test(s)) return 2160;
  if (/2k|1440/.test(s)) return 1440;
  if (/720/.test(s)) return 720;
  if (/480/.test(s)) return 480;
  return 1080;
}

function parseSizeGb(value) {
  const m = String(value || '').match(/([\d.]+)\s*(gb|mb|tb|g|m|t)\b/i);
  if (!m) return 0;
  const n = Number(m[1]) || 0;
  const unit = m[2].toLowerCase();
  if (unit.startsWith('t')) return n * 1024;
  if (unit.startsWith('m')) return n / 1024;
  return n;
}

const TRANSIENT = new Set(['token', '_t', 'expires', 'auth', 'sign', 'signature', 'key', 'timestamp', 'session', 'sig', 'h', 'ip']);
export function normalizeKey(url) {
  const raw = String(url || '').trim();
  const i = raw.indexOf('?');
  const base = (i < 0 ? raw : raw.slice(0, i)).toLowerCase().replace(/\/+$/, '');
  if (i < 0) return base;
  const query = raw.slice(i + 1).split('&').filter(p => !TRANSIENT.has(p.split('=')[0].toLowerCase())).sort().join('&');
  return query ? `${base}?${query}` : base;
}

const HEX_HASH_RE = /^[a-f0-9]{40,64}$/i;
const BASE32_HASH_RE = /^[a-z2-7]{32}$/i;
const decodeBase32ToHex = value => {
  const s = String(value || '').toUpperCase();
  let bits = 0n;
  let buffer = 0n;
  const bytes = [];
  for (const c of s) {
    const v = c >= 'A' && c <= 'Z' ? c.charCodeAt(0) - 65 : c >= '2' && c <= '7' ? c.charCodeAt(0) - 50 + 26 : -1;
    if (v < 0) return '';
    buffer = (buffer << 5n) | BigInt(v);
    bits += 5n;
    if (bits >= 8n) {
      bits -= 8n;
      bytes.push(Number((buffer >> bits) & 255n));
    }
  }
  if (bytes.length !== 20 || bits !== 0n) return '';
  return bytes.map(b => b.toString(16).padStart(2, '0')).join('');
};
// Kotlin canonicalP2pInfoHash: Base32 info hashes become their 40-char hex form.
const canonicalHash = value => {
  const s = String(value || '').trim();
  if (BASE32_HASH_RE.test(s)) return decodeBase32ToHex(s);
  if (HEX_HASH_RE.test(s)) return s.toLowerCase();
  return '';
};
const isHash = s => Boolean(canonicalHash(s));
const hashFrom = x => {
  const raw = String(x?._key || x?.url || x?.magnet || x?.magnetUrl || '').trim();
  const candidate = String(x?.infoHash || x?.hash || x?.info_hash || x?.btih || '').trim()
    || ((raw.match(/(?:^|[?&])xt=urn:btih:([a-z0-9]+)/i)
      || raw.match(/(?:^|[?&])xt=urn:btmh:1220([a-z0-9]+)/i)
      || raw.match(/[?&](?:btmh:1220|hash=|info_hash=|infoHash=|btih=)([a-z0-9]+)/i) || [])[1] || '')
    || (/^(?:magnet:\?xt=urn:btih:|magnet:\?xt=urn:btmh:1220|torrent:\/\/|torrent:)([a-z0-9]+)/i.exec(raw) || [])[1]
    || raw;
  return { raw, hash: canonicalHash(candidate) };
};
const fileIndexOf = x => {
  const raw = String(x?._key || x?.url || '');
  const m = raw.match(/[?&](?:f|index|indices|ind|fileIdx|fileidx|so)=(\d+)/i)
    || /^torrent:(?:\/\/)?[a-z0-9]+\/(\d+)/i.exec(raw);
  return Number(x?.fileIdx ?? x?.index ?? (m ? m[1] : 0)) || 0;
};
// Kotlin's extractP2pStreamRequest also recognises hashes embedded in an HTTP
// URL/query and native P2P daemon loopback URLs. Probe those like torrents
// without misclassifying our own same-origin /api/proxy stream URLs.
const isLoopbackP2pUrl = raw => {
  if (!/^https?:\/\/(?:127\.|localhost|\[::1\])/i.test(String(raw || ''))) return false;
  return /[?&](?:magnet|torrent|hash|info_hash|infoHash|btih|fileidx|indices|ind|so|tr)=|[?&]xt=urn:btih:|\/api\/torrent\//i.test(String(raw));
};
const isP2pRequest = x => {
  const { raw, hash } = hashFrom(x);
  return Boolean(hash) || /^(magnet:|torrent:|torrent:\/\/)/i.test(raw)
    || /\/api\/torrent\/(?:stream|status)/i.test(raw) || isLoopbackP2pUrl(raw);
};
const transportKey = x => {
  const { raw, hash } = hashFrom(x);
  if (hash) return `torrent:${hash}:${fileIndexOf(x)}`;
  if (/^magnet:/i.test(raw)) return `torrent:${raw.toLowerCase()}:${fileIndexOf(x)}`;
  return `url:${normalizeKey(raw)}`;
};

function releaseTier(text) {
  const s = String(text).toLowerCase();
  if (/remux/.test(s)) return 0;
  if (/dovi|dolby vision|\bdv\b/.test(s)) return 1;
  if (/hdr/.test(s)) return 2;
  if (/web-dl|webrip/.test(s)) return 3;
  if (/bluray|bdrip/.test(s)) return 4;
  return 5;
}

function matchConfidence(x, hint, opts = {}) {
  if (opts.hints) {
    const result = scoreStream(opts.hints, {
      ...x,
      _source: x._source || x.name || x._repo || '',
      magnet: x.magnet || x.magnetUrl || x.url
    });
    x.matchAccepted = result.accepted;
    x.matchReason = result.reason;
    return result.score;
  }
  if (Number.isFinite(x.matchScore)) { x.matchAccepted = true; return x.matchScore; }
  if (x._source && x._source !== 'Nuvio') { x.matchAccepted = true; return 0.9; }
  if (!hint) { x.matchAccepted = true; return 0.9; }
  const norm = s => String(s || '').toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
  const words = norm(hint).split(/\s+/).filter(w => w.length > 2 && !/^\d{4}$/.test(w));
  const text = norm(`${x.title || ''} ${x.name || ''}`);
  if (!words.length || !text) { x.matchAccepted = true; return 0.7; }
  const hits = words.filter(w => text.includes(w)).length;
  x.matchAccepted = true;
  return Math.min(1, hits / words.length);
}

/* Exact port of PlayerViewModel.scoreServerForInitialAutoPlay, including the
   broader Kotlin torrent/debrid classification. */
export function isDebrid(x) {
  if (!x) return false;
  const text = `${x.name || ''} ${x.title || ''} ${x._source || ''} ${x.streamType || ''}`.toLowerCase();
  return Boolean(x.debrid || x.isDebrid || /debrid|realdebrid|premiumize|torbox|alldebrid/.test(text));
}
export function isTorrent(x) {
  if (!x) return false;
  if (x.torrent || x.isTorrent || x.p2p || x.infoHash || x.magnetUrl
    || x.streamType === 'torrent' || x.streamType === 'p2p') return true;
  return isP2pRequest(x);
}

export function scoreSource(x, prefHeight = 1080, failed = new Set(), opts = {}) {
  let score = 0;
  const health = x.health || null;
  // Kotlin gates torrent health scoring on the debrid account, not on the
  // individual label mentioning a debrid service.
  const debridActive = Boolean(opts.hasDebrid ?? x._debridActive);
  const cached = debridActive && Boolean(x.isCached || x.cached);
  if (health === 'UNWATCHABLE' || failed.has(x.id)) score -= 1000;
  else if (!isTorrent(x) || debridActive) {
    score += health ? ({ EXCELLENT: 320, AVERAGE: 300, POOR: 150 }[health] ?? 250) : 250;
  } else {
    const seeders = Number(x.seeders) || 0;
    score += seeders >= 50 ? 150 : seeders >= 25 ? 100 : seeders >= 10 ? 50 : seeders >= 3 ? 20 : -50;
  }
  if (cached) score += 150; // cached debrid bonus from Euthopiar's dedup sort
  if (x.matchAccepted === false) score -= 500; // wrong title/season/episode can never auto-play

  const match = Number(x.matchScore) || 0;
  if (match >= 0.8) score += 200;
  else if (match >= 0.65) score += 100;
  else if (match > 0) score += match * 100;

  const height = parseResolutionHeight(x.resolutionLabel || x.quality || '');
  const combined = `${x.name || ''} ${x.title || ''}`.toLowerCase();
  const isRemux = /remux/.test(combined);
  const isDvOnly = /(dovi|\bdv\b|dolby vision)/.test(combined) && !/hdr/.test(combined);
  const sizeGb = parseSizeGb(x.label) || parseSizeGb(x.name) || parseSizeGb(x.title) || 0;
  if (isRemux && (sizeGb > 20 || sizeGb === 0)) score -= 40;
  if (isDvOnly) score -= 30;

  const scale = prefHeight >= 2160
    ? { 2160: 220, 1440: 160, 1080: 120, 720: 80, 480: 40, 0: 90 }
    : prefHeight === 1440
      ? { 1440: 220, 1080: 150, 2160: 130, 720: 90, 480: 50, 0: 100 }
      : prefHeight === 720
        ? { 720: 220, 1080: 130, 480: 110, 1440: 70, 2160: 70, 0: 100 }
        : prefHeight === 480
          ? { 480: 220, 720: 140, 360: 110, 1080: 90, 2160: 40, 0: 90 }
          : { 1080: 200, 720: 130, 2160: 110, 480: 80, 0: 115 };
  score += scale[height] ?? (height > 2160 ? (scale[2160] || 40) : 50);
  return score;
}

/* Euthopiar's "start now" check: a verified, preferred-quality stream can begin
   playback immediately instead of waiting for the 450ms readiness window. */
export function isPrimeCandidate(x, prefHeight = 1080, isFirst = false, opts = {}) {
  if ((Number(x.matchScore) || 0) < 0.75) return false;
  if (x.matchAccepted === false) return false;
  const debridActive = Boolean(opts.hasDebrid ?? x._debridActive);
  const seeders = Number(x.seeders) || 0;
  if (isTorrent(x) && !debridActive && seeders < 3 && !isFirst) return false;
  const height = parseResolutionHeight(x.resolutionLabel || x.quality || '');
  if (height <= 0) return false;
  const matches = prefHeight >= 2160 ? height >= 2160 : height === prefHeight;
  if (!matches || x.health === 'UNWATCHABLE') return false;
  const combined = `${x.name || ''} ${x.title || ''}`.toLowerCase();
  if (/remux/.test(combined)) {
    const sizeGb = parseSizeGb(x.label) || parseSizeGb(x.name) || parseSizeGb(x.title) || 0;
    if (sizeGb > 20 || sizeGb === 0) return false;
  }
  return true;
}

/* Exact port of deduplicateAndSortServers, adapted to direct streams. */
export function rankSources(streams, opts = {}) {
  const pref = heightForPref(opts.preferredQuality);
  const hint = opts.titleHint || '';
  const failed = opts.failed || new Set();
  const debridActive = Boolean(opts.hasDebrid || opts.debrid);
  const list = (streams || []).map((x, i) => {
    const y = {
      ...x,
      id: x.id || x._key || x.url || `s${i}`,
      seeders: x.seeders || 0,
      _debridActive: debridActive,
      addonNames: x.addonNames || [x._source || x.name || 'Source'].filter(Boolean)
    };
    y.matchScore = matchConfidence(y, hint, { ...opts, hasDebrid: debridActive });
    // Android clears fake cached flags when no debrid account is active.
    if (!debridActive && (y.isCached || y.cached)) {
      y._rawCached = true; y.isCached = false; y.cached = false;
    }
    return y;
  });
  if (!list.length) return list;

  // Tier 1 — merge identical transports, keep richest metadata.
  const groups = new Map();
  for (const x of list) {
    const key = transportKey(x);
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(x);
  }
  const MERGE_KEYS = ['size', 'isCached', 'isTorrent', 'hdrType', 'codec', 'audioBadge', 'audioFormat', 'sourceType', 'languageBadge', 'streamTypeBadge', 'primaryServer', 'subServer', 'description', 'technicalTags'];
  const cacheRank = x => (debridActive && (x.isCached || x.cached) ? 1 : 0);
  const deduped = [...groups.values()].map(group => {
    if (group.length === 1) return group[0];
    // Kotlin: cached debrid first, then seeders, then longest label.
    const best = group.reduce((a, b) => {
      const ac = cacheRank(a), bc = cacheRank(b);
      if (bc !== ac) return bc > ac ? b : a;
      const as = Number(a.seeders) || 0, bs = Number(b.seeders) || 0;
      if (bs !== as) return bs > as ? b : a;
      return String(b.title || b.name || '').length >= String(a.title || a.name || '').length ? b : a;
    });
    const merged = {
      ...best,
      addonNames: [...new Set(group.flatMap(x => x.addonNames))].filter(Boolean),
      seeders: Math.max(...group.map(x => x.seeders || 0)),
      subtitles: best.subtitles?.length ? best.subtitles : (group.find(x => x.subtitles?.length)?.subtitles || [])
    };
    for (const key of MERGE_KEYS) {
      const found = group.find(x => x[key] != null && x[key] !== '');
      if (found != null) merged[key] = found[key];
    }
    return merged;
  });

  // Tier 2 — match tier -> distance from the wanted quality -> release type -> score.
  // Higher-than-needed sources are penalised so a 1080p pick never starts on a
  // 4K remux just because 4K sorts first alphabetically.
  const scores = new Map(deduped.map(x => [x.id, scoreSource(x, pref, failed, { hasDebrid: debridActive })]));
  const resTier = x => {
    const h = parseResolutionHeight(`${x.resolutionLabel || ''} ${x.quality || ''} ${x.title || ''}`);
    if (!h) return 9;
    if (pref >= 2160) return h >= 2160 ? 0 : (2160 - h) / 360;
    if (h === pref) return 0;
    if (h > pref) return 1 + (h - pref) / 720;
    return 2 + (pref - h) / 360;
  };
  return deduped.sort((a, b) => {
    const matchTier = x => x.matchAccepted === false ? 3 : x.matchScore >= 0.8 ? 0 : x.matchScore >= 0.65 ? 1 : 2;
    // Cold torrents stay available but never outrank a working direct source
    // in the recommended list; strong swarms and cached debrid are allowed up.
    const torrentTier = x => (!isTorrent(x) || debridActive) ? 0 : (Number(x.seeders) || 0) >= 10 ? 1 : (Number(x.seeders) || 0) >= 3 ? 2 : 3;
    return matchTier(a) - matchTier(b)
      || torrentTier(a) - torrentTier(b)
      || resTier(a) - resTier(b)
      || releaseTier(`${a.name} ${a.title}`) - releaseTier(`${b.name} ${b.title}`)
      || (scores.get(b.id) || 0) - (scores.get(a.id) || 0)
      || b.matchScore - a.matchScore
      || b.seeders - a.seeders
      || String(a.name).localeCompare(String(b.name));
  });
}

/* Range-probe a source. Unlike a plain HEAD this forces the origin to send bytes,
   so link-generator HTML pages and dead links are rejected before playback. */
export async function probeSource(url, timeout = 5000, meta = {}) {
  // Magnets are probed by the P2P engine, not by HTTP HEAD. Seed count is the
  // closest browser-side signal, so keep healthy torrents out of UNWATCHABLE.
  if (isTorrent({ ...meta, url, torrent: meta.torrent })) {
    // Euthopiar never HTTP-probes torrents; seed count is the only fast signal.
    const seeders = Number(meta.seeders) || 0;
    return { ms: seeders >= 10 ? 250 : 500, health: seeders >= 10 ? 'AVERAGE' : 'POOR', ok: true, status: 0, type: 'torrent' };
  }
  if (/\/api\/proxy\//.test(String(url))) {
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), timeout + 3000);
    try {
      const r = await fetch(apiUrl(`/api/probe?u=${encodeURIComponent(url)}`), { signal: ctl.signal });
      const j = await r.json();
      return { ms: j.ms ?? timeout, health: j.health || 'UNWATCHABLE', ok: !!j.ok, status: j.status || 0, type: j.type || '' };
    } catch {
      return { ms: timeout, health: 'UNWATCHABLE', ok: false, status: 0, type: '' };
    } finally {
      clearTimeout(timer);
    }
  }
  const started = performance.now();
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), timeout);
  try {
    const r = await fetch(url, { headers: { Range: 'bytes=0-255' }, signal: ctl.signal });
    const type = (r.headers.get('content-type') || '').toLowerCase();
    let head = '', bytes = new Uint8Array();
    if (r.body?.getReader) {
      const reader = r.body.getReader();
      const { value } = await reader.read();
      bytes = value || new Uint8Array();
      head = new TextDecoder().decode(bytes).slice(0, 128).trimStart();
      try { await reader.cancel(); } catch {}
    }
    const ms = Math.round(performance.now() - started);
    const isPlaylist = /mpegurl|m3u8/.test(type) || head.startsWith('#EXTM3U');
    const magic = [0x1a, 0x45, 0xdf, 0xa3].every((b, i) => bytes[i] === b)
      || String.fromCharCode(...bytes.slice(4, 8)) === 'ftyp'
      || head.startsWith('ftyp');
    const isMedia = /video|audio|octet-stream|mp4|mkv|webm|mp2t|mpeg/.test(type) || magic;
    const ok = (r.ok || r.status === 206) && (isPlaylist || isMedia) && !/html|json|text\/plain/.test(type);
    // Slow-but-valid media is still watchable; Euthopiar's >700ms cutoff only
    // applies to metadata probes, not to a confirmed byte range.
    const health = ok ? (ms <= 150 ? 'EXCELLENT' : ms <= 350 ? 'AVERAGE' : 'POOR') : 'UNWATCHABLE';
    return { ms, health, ok, status: r.status, type };
  } catch {
    return { ms: timeout, health: 'UNWATCHABLE', ok: false, status: 0, type: '' };
  } finally {
    clearTimeout(timer);
  }
}

/* Probe at most `limit` sources at `concurrency` at a time (app probes top 8). */
export async function probeTop(list, limit = 8, concurrency = 3, onProbe, cache = new Map()) {
  const targets = list.slice(0, limit);
  let cursor = 0;
  const workers = Array.from({ length: Math.min(concurrency, targets.length) }, async () => {
    while (cursor < targets.length) {
      const x = targets[cursor++];
      const key = x._key || x.url;
      let result = cache.get(key);
      if (!result) {
        result = await probeSource(x.url, 5000, x);
        cache.set(key, result);
      }
      Object.assign(x, result);
      onProbe?.(x);
    }
  });
  await Promise.all(workers);
  return list;
}
