/* Movio player — browser port of Euthopiar's full player surface.
   Same source logic, dock, panels, icons, motion tokens and audio-track system,
   adapted to hls.js / dash.js / <video> instead of ExoPlayer. */
import { HEALTH, scoreSource, rankSources, probeTop, isPrimeCandidate, isTorrent, isDebrid, heightForPref, parseResolutionHeight } from './source-ranking.js';
import { setEIcon, hydrateIcons } from './icons.js';
import { apiUrl } from './api.js';

const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const fmt = t => {
  if (!Number.isFinite(t) || t < 0) return '0:00';
  const h = Math.floor(t / 3600), m = Math.floor((t % 3600) / 60), s = Math.floor(t % 60);
  return (h ? `${h}:${String(m).padStart(2, '0')}` : `${m}`) + `:${String(s).padStart(2, '0')}`;
};
const plain = s => String(s ?? '').replace(/[\p{Extended_Pictographic}\u{1F1E6}-\u{1F1FF}\uFE0F\u200D]/gu, '').replace(/\s{2,}/g, ' ').trim();
const sourceName = x => plain(x?._source || x?.name || x?._repo || 'Source');
const sourceDetail = x => plain(x?.title || x?.name || '');
const icon = (name, size = 20, extra = '') => `<span class="${extra}" data-eicon="${name}" data-size="${size}" aria-hidden="true"></span>`;
const isHls = x => Boolean(x && (x.hls || /\.m3u8(\?|$)/i.test(x.url || '')));
const isDash = x => Boolean(x && (x.dash || /\.mpd(\?|$)/i.test(x.url || '')));
const scripts = {};
const loadScript = src => scripts[src] ||= new Promise((res, rej) => {
  const el = document.createElement('script');
  el.src = src; el.onload = res; el.onerror = rej; document.head.append(el);
});
const parseSizeGb = value => {
  const m = String(value || '').match(/([\d.]+)\s*(gb|mb|tb|g|m|t)\b/i);
  if (!m) return 0;
  const n = Number(m[1]) || 0;
  return /^t/i.test(m[2]) ? n * 1024 : /^m/i.test(m[2]) ? n / 1024 : n;
};
const sizeText = value => {
  const gb = parseSizeGb(value);
  return gb >= 1 ? `${gb.toFixed(gb < 10 ? 1 : 0)} GB` : gb > 0 ? `${Math.round(gb * 1024)} MB` : '';
};
const qualityLabel = h => h >= 2160 ? '4K' : h >= 1440 ? '1440p' : h >= 1080 ? '1080p' : h >= 720 ? '720p' : h >= 480 ? '480p' : 'Auto';
const qualityFull = h => h >= 2160 ? '4K Ultra HD' : h >= 1440 ? '1440p Quad HD' : h >= 1080 ? '1080p Full HD' : h >= 720 ? '720p HD' : h >= 480 ? '480p SD' : 'Auto (Adaptive)';
const qualityIcon = h => h >= 2160 ? 'quality4k' : h >= 1440 ? 'quality2k' : h >= 1080 ? 'qualityFhd' : h >= 720 ? 'qualityHd' : h >= 480 ? 'qualitySd' : 'qualityAll';
const healthDot = s => {
  const h = s.health && HEALTH[s.health] ? s.health : null;
  const color = h ? HEALTH[h].color : '#9a968d';
  return `<i class="pv-status-dot" style="background:${color}"></i>`;
};
const healthText = s => {
  const h = s.health && HEALTH[s.health] ? s.health : null;
  return h ? HEALTH[h].label : 'Checking…';
};
const shiftVtt = (text, ms) => {
  if (!ms) return text;
  const off = ms / 1000;
  return text.replace(/(\d{2,}):(\d{2}):(\d{2})[.,](\d{3})/g, (_, h, m, sec, msPart) => {
    const total = (+h * 3600) + (+m * 60) + (+sec) + (+msPart / 1000) + off;
    if (total < 0) return '00:00:00.000';
    const hh = String(Math.floor(total / 3600)).padStart(2, '0');
    const mm = String(Math.floor(total % 3600 / 60)).padStart(2, '0');
    const ss = String(Math.floor(total % 60)).padStart(2, '0');
    const mmm = String(Math.round((total % 1) * 1000)).padStart(3, '0');
    return `${hh}:${mm}:${ss}.${mmm}`;
  });
};
// Android players can decode MKV/HEVC/DV directly; browsers cannot. Send those
// through the local HLS transcoder instead of letting <video> fail silently.
const needsTranscode = x => {
  if (!x || isHls(x) || isDash(x) || x._transcodeUrl) return false;
  const s = `${x._key || ''} ${x.title || ''} ${x.name || ''} ${x.quality || ''} ${x.type || ''}`.toLowerCase();
  if (/\.(mkv|avi|mov|m2ts|ts)(\?|$)|\bmkv\b|matroska|x-matroska|video\/mkv|x265|hevc|dovi|dolby vision|10bit/i.test(s)) return true;
  return Boolean(x.torrent) && !/\.(mp4|webm|m4v)(\?|$)/i.test(s);
};
const tokenOf = u => (String(u || '').match(/\/api\/transcode\/([a-f0-9-]{36})\//i) || [])[1];

export function createPlayer(opts = {}) {
  const root = opts.mount;
  const allStreams = Array.isArray(opts.streams) ? [...opts.streams] : [];
  const failed = new Set();
  let pref = heightForPref(opts.preferredQuality || 'Auto');
  const debridActive = Boolean(opts.hasDebrid || opts.debrid);
  const rankStreams = () => rankSources(allStreams.filter(x => x && x.url), {
    preferredQuality: pref, titleHint: opts.title, hints: opts.hints, hasDebrid: debridActive, failed
  });
  let streams = rankStreams();
  let unavailable = allStreams.filter(x => !x || !x.url);
  let started = false;
  const toast = opts.toast || (() => {});
  const uid = Math.random().toString(36).slice(2, 8);
  const id = s => `pv-${uid}-${s}`;

  const state = {
    i: 0, panel: null, auto: true, smartFailover: true, speed: 1, muted: false, volume: 1,
    brightness: 1, levels: [], quality: 'auto', subs: [], activeSub: 'off', subSize: 18,
    subBg: false, subColor: '#ffffff', subOffset: 0, audioTracks: [], activeAudio: 'auto',
    preferredAudio: '', dialogueBoost: 'off', nightDrc: false, sleep: 'off', sleepUntil: 0,
    seekInterval: 10, dockExpanded: false, sourceCategory: 'all', sourceSort: 'best',
    switching: false, nextShown: false, locked: false, controls: true, retries: 0, explicit: false,
    upgraded: false, showAllSources: false, showUnavailable: false, autoMuted: false, acc: null,
    p2pEnabled: opts.p2pEnabled !== false
  };
  let hls, dash, seekTo = Number(opts.resume?.t) || 0;
  // Transcoded HLS playlists grow one segment at a time, so <video>.duration is
  // only the buffered length. Keep the real runtime from the transcode probe
  // (or the saved progress) for the time display and the Up-next countdown.
  let knownDuration = Number(opts.resume?.d) || 0;
  let stallTimer, hideTimer, switchTimer, torrentTimer, fastStartTimer, sleepTimer, hudTimer, tapTimer, holdTimer, waitTimer;
  let lastSave = 0, destroyed = false, playbackStart = 0, videoFrameRendered = false;
  let loadSeq = 0, activeTranscode = null, lastTap = 0, dragging = false, dragStart = 0, dragBase = 0;
  let bandwidthChecked = false, measuredMbps = 0, starveTicks = 0, lastBandwidthTick = 0;
  let continuousStart = 0, boostApplied = false, authRefreshTried = false;
  let switchingPill = false, switchPillBase = 0;
  let externalSubs = [], deferredProbe = false;
  const probedCache = new Map();

  root.innerHTML = `<div class="pv pv-fit" tabindex="0">
    <div class="pv-backdrop" data-backdrop${opts.poster ? ` style="background-image:url('${esc(opts.poster)}')"` : ''}></div>
    <video id="${id('v')}" playsinline preload="auto"></video>
    <div class="pv-shade"></div>
    <div class="pv-top">
      <button class="pv-ico" data-act="back" title="Back" aria-label="Back">${icon('back', 22)}</button>
      <div class="pv-heading"><b>${esc(opts.title || 'Playing')}</b><small>${esc(opts.subtitle || '')}</small></div>
      <span class="pv-live" data-live hidden>LIVE</span>
      <div class="pv-tools">
        <button class="pv-ico" data-act="pip" title="Picture in Picture" aria-label="Picture in Picture" hidden>${icon('pip', 20)}</button>
        <button class="pv-ico" data-act="cast" title="Cast and external playback" aria-label="Cast and external playback" hidden>${icon('cast', 20)}</button>
        <button class="pv-ico" data-act="fs" title="Fullscreen" aria-label="Fullscreen">${icon('fullscreen', 20)}</button>
        <button class="pv-ico" data-act="lock" title="Lock Player" aria-label="Lock Player">${icon('unlock', 20)}</button>
      </div>
    </div>
    <div class="pv-formats" data-formats></div>
    <div class="pv-mid">
      <button class="pv-mid-btn" data-act="prev" title="Previous Episode" aria-label="Previous Episode" hidden>${icon('skipPrev', 26)}</button>
      <button class="pv-mid-btn" data-act="back10" title="Rewind 10 seconds" aria-label="Rewind 10 seconds">${icon('back10', 26)}</button>
      <div class="pv-play-wrap"><button class="pv-mid-play" data-act="play" title="Play" aria-label="Play"><span class="data-playicon" data-playicon data-eicon="play" data-size="32" aria-hidden="true"></span></button><i class="pv-arc" data-arc hidden></i></div>
      <button class="pv-mid-btn" data-act="fwd10" title="Forward 10 seconds" aria-label="Forward 10 seconds">${icon('forward10', 26)}</button>
      <button class="pv-mid-btn" data-act="next" title="Next Episode" aria-label="Next Episode" hidden>${icon('skipNext', 26)}</button>
    </div>
    <div class="pv-p2p" data-p2p hidden><i></i><span data-p2ptext></span></div>
    <div class="pv-bottom">
      <div class="pv-info-row">
        <div class="pv-info-left"><span class="pv-origin" data-origin>Movio</span><span data-source></span></div>
        <div class="pv-info-right">
          <button class="pv-pillbtn" data-act="quality" title="Video Quality" aria-label="Video Quality"><span data-qicon data-eicon="qualityFhd"></span><span data-qlabel>Auto</span></button>
          <div class="pv-acc" data-acc="speed"><button class="pv-pillbtn" data-act="speed-toggle" title="Playback Speed" aria-label="Playback Speed">${icon('speed', 16)}<span data-speedlabel>Speed</span></button><div class="pv-acc-menu" hidden>${[0.5, 0.75, 1, 1.25, 1.5, 2].map(r => `<button data-act="speed-opt" data-r="${r}">${r === 1 ? '1x' : r + 'x'}</button>`).join('')}</div></div>
        </div>
      </div>
      <div class="pv-times"><span data-cur>0:00</span><span data-dur>0:00</span></div>
      <div class="pv-track" data-track><i class="pv-buf"></i><i class="pv-played"></i><i class="pv-thumb"></i></div>
      <div class="pv-dock">
        <button class="pv-dock-btn" data-act="audio" data-dock="audio" title="Audio Tracks" aria-label="Audio Tracks">${icon('audio', 22)}<i class="pv-dot"></i></button>
        <button class="pv-dock-btn" data-act="subtitles" data-dock="subtitles" title="Subtitles" aria-label="Subtitles">${icon('subtitles', 22)}<i class="pv-dot"></i></button>
        <button class="pv-dock-btn" data-act="quality" data-dock="quality" title="Video Quality" aria-label="Video Quality"><span data-eicon="qualityFhd" data-dockquality></span><i class="pv-dot"></i></button>
        <button class="pv-dock-btn" data-act="sources" data-dock="sources" title="Stream Sources" aria-label="Stream Sources">${icon('sources', 22)}<i class="pv-dot"></i></button>
        <button class="pv-dock-btn" data-act="episodes" data-dock="episodes" title="Episodes" aria-label="Episodes" hidden>${icon('episodes', 22)}<i class="pv-dot"></i></button>
        <button class="pv-dock-btn" data-act="settings" data-dock="settings" title="Player Settings" aria-label="Player Settings">${icon('tuning', 22)}<i class="pv-dot"></i></button>
        <span class="pv-divider"></span>
        <div class="pv-dock-extra">
          <button class="pv-dock-btn" data-act="pip" title="Picture in Picture" aria-label="Picture in Picture" hidden>${icon('pip', 22)}</button>
          <button class="pv-dock-btn" data-act="external" title="Open in external player" aria-label="Open in external player">${icon('external', 22)}</button>
          <button class="pv-dock-btn" data-act="cast" title="Cast to Device" aria-label="Cast to Device" hidden>${icon('cast', 22)}</button>
          <button class="pv-dock-btn" data-act="info" data-dock="info" title="Info" aria-label="Info">${icon('info', 22)}<i class="pv-dot"></i></button>
        </div>
        <button class="pv-dock-btn pv-expander" data-act="dock-expand" title="Expand dock" aria-label="Expand dock">${icon('chevron', 22)}</button>
        <button class="pv-timecode" data-act="toggle-time" title="Toggle elapsed / remaining time" aria-label="Toggle elapsed / remaining time" data-time>0:00 / 0:00</button>
      </div>
    </div>
    <div class="pv-spinner" data-spin hidden><i class="pv-arc big"></i><span data-spintxt>Starting playback…</span></div>
    <div class="pv-fail" data-pill hidden><i class="pv-arc small"></i><span data-pilltext></span></div>
    <div class="pv-notice" data-notice hidden></div>
    <div class="pv-hud" data-hud hidden><span data-hudicon data-eicon="volumeHigh"></span><b data-hudtext></b></div>
    <div class="pv-unlock" data-unlock hidden><button class="pv-unlock-btn" data-act="unlock" aria-label="Unlock Player">${icon('unlock', 24)}</button></div>
    <div class="pv-next" data-next hidden><small data-nexttime>Up next</small><b>${esc(opts.title || 'Playing')}</b><button class="pv-btn" data-act="next">Play now ${icon('play', 15)}</button></div>
    <div class="pv-error" data-error hidden><b>This source isn't working</b><p data-errtext>Try another source.</p><div><button class="pv-btn" data-act="retry">Try another source</button><button class="pv-btn alt" data-act="sources">Try another source</button><button class="pv-btn alt" data-act="back">Go back</button></div></div>
    <aside class="pv-panel" data-panel hidden><div class="pv-panel-head"><b data-ptitle>Options</b><button class="pv-ico" data-act="close-panel" aria-label="Close">${icon('close', 19)}</button></div><div class="pv-panel-body" data-pbody></div></aside>
  </div>`;
  // Gesture / scrub overlays (Euthopiar: seek ripple, edge slider capsules, 2X pill, scrub badge)
  (root.querySelector('.pv') || root).insertAdjacentHTML('beforeend', `
    <div class="pv-ripple l" hidden><span data-eicon="back10" data-size="28"></span><b></b></div>
    <div class="pv-ripple r" hidden><span data-eicon="forward10" data-size="28"></span><b></b></div>
    <div class="pv-pill2x" hidden><span data-eicon="fastForward" data-size="16"></span>2X</div>
    <div class="pv-slider l" hidden><i></i><svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="#fff" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg></div>
    <div class="pv-slider r" hidden><i></i><span data-eicon="volumeHigh" data-size="18"></span></div>
    <div class="pv-scrub" hidden><b>0:00</b><small>+0:00</small></div>`);
  hydrateIcons(root);

  const q = s => root.querySelector(s);
  const stage = q('.pv');
  const v = q('#' + id('v'));
  const spin = q('[data-spin]'), pill = q('[data-pill]'), notice = q('[data-notice]');
  const arc = q('[data-arc]'), hud = q('[data-hud]'), unlock = q('[data-unlock]');
  const nextBox = q('[data-next]'), errorBox = q('[data-error]'), panel = q('[data-panel]');
  const track = q('[data-track]'), curEl = q('[data-cur]'), durEl = q('[data-dur]');
  let showRemaining = false;
  const realDuration = () => {
    const s = streams[state.i];
    const d = Number(s?._duration || s?.duration) || knownDuration;
    return Number.isFinite(d) && d > 0 ? d : 0;
  };
  const displayDuration = () => realDuration() || (Number.isFinite(v.duration) ? v.duration : 0);

  const matchesPref = x => {
    const h = parseResolutionHeight(x?.resolutionLabel || x?.quality || '');
    return h > 0 && (pref >= 2160 ? h >= 2160 : h === pref);
  };
  const scoreOf = x => scoreSource(x, pref, failed, { hasDebrid: debridActive });

  /* Bandwidth tiers mirror typical bitrates: 4K ~25Mbps, 2K ~12Mbps,
     1080p ~6Mbps, 720p ~3Mbps, 480p ~1.2Mbps. Auto is uncapped; a specific
     user choice acts as a ceiling so speed can only downgrade from it. */
  const BANDWIDTH_TIERS = [[2160, 25], [1440, 12], [1080, 6], [720, 3], [480, 1.2]];
  const qualityForMbps = mbps => (BANDWIDTH_TIERS.find(([, min]) => mbps >= min) || [480])[0];
  const qualityCap = () => {
    const s = String(opts.preferredQuality || '').toLowerCase();
    if (/4k|2160/.test(s)) return 2160;
    if (/2k|1440/.test(s)) return 1440;
    if (/720/.test(s)) return 720;
    if (/480/.test(s)) return 480;
    return 2160; // Auto follows the measured connection
  };
  // Direct HTTP/HLS sources start faster than a cold torrent. Only let a
  // torrent into the automatic pool when it has a real swarm or there is no
  // usable direct source at all; it stays available in the Sources panel.
  function autoPool() {
    const p2pAllowed = state.p2pEnabled || debridActive;
    const alive = streams.filter(x => x && !failed.has(x.id) && x.ok !== false
      && x.health !== 'UNWATCHABLE' && x.matchAccepted !== false
      && (!isTorrent(x) || p2pAllowed));
    const direct = alive.filter(x => !isTorrent(x));
    if (direct.length) return direct;
    return alive.filter(x => !isTorrent(x) || (Number(x.seeders) || 0) >= 10 || isDebrid(x));
  }
  // Before playback starts, a browser-playable source always beats a torrent
  // that needs peer discovery + local transcode, even if the torrent has a
  // higher nominal resolution. Torrents remain available as a fallback.
  function fastStartCandidates() {
    const alive = autoPool();
    const direct = alive.filter(x => !needsTranscode(x));
    return direct.length ? direct : alive;
  }
  function bestScored(except) {
    return autoPool().filter(x => x !== except)
      .reduce((a, b) => (!a || scoreOf(b) >= scoreOf(a) ? b : a), null);
  }

  // Euthopiar's exact one-shot upgrade rules, only before the first window has
  // settled and only when the user has not picked a source.
  function maybeUpgrade() {
    if (destroyed || state.explicit || state.upgraded || !started || !playbackStart) return;
    if (videoFrameRendered && Date.now() - playbackStart > 8000) return;
    const cur = streams[state.i];
    const best = bestScored(cur);
    if (!best || best === cur) return;
    const curMatch = Number(cur.matchScore) || 0;
    const newMatch = Number(best.matchScore) || 0;
    const should = (!matchesPref(cur) && matchesPref(best) && scoreOf(best) >= scoreOf(cur) + 45 && newMatch >= 0.75)
      || (curMatch < 0.8 && newMatch >= 0.8 && scoreOf(best) >= scoreOf(cur) + 60);
    if (!should) return;
    state.upgraded = true;
    showPill(`Upgraded source · ${sourceName(best)} · ${healthText(best)}`);
    load(streams.indexOf(best), v.currentTime || seekTo);
  }
  function probeAndUpgrade(list, limit = 8, concurrency = 3) {
    return probeTop(list, limit, concurrency, x => {
      if (state.panel === 'sources') renderPanel();
      // Euthopiar's prime-candidate shortcut: a verified preferred-quality
      // source can start before the readiness window expires.
      if (!playbackStart && !state.explicit && x.ok === true && fastStartCandidates().includes(x)
        && isPrimeCandidate(x, pref, streams[0] === x, { hasDebrid: debridActive })) beginPlayback(streams.indexOf(x));
      if (x === streams[state.i] || x.health) maybeUpgrade();
    }, probedCache).then(() => maybeUpgrade());
  }

  /* Measure real throughput on the first few local proxy sources. A short
     ranged read is enough to estimate Mbps without waiting for the movie. */
  async function measureBandwidth() {
    const candidates = streams.filter(s => s && /\/api\/(proxy\/|torrent\/stream)/.test(String(s.url))).slice(0, 3);
    if (!candidates.length) return null;
    const samples = await Promise.allSettled(candidates.map(async s => {
      const ctl = new AbortController();
      const timer = setTimeout(() => ctl.abort(), 4500);
      try {
        const started = performance.now();
        const r = await fetch(s.url, { headers: { Range: 'bytes=0-1048575' }, signal: ctl.signal, cache: 'no-store' });
        if (!r.ok && r.status !== 206) return 0;
        if (!r.body?.getReader) return 0;
        const reader = r.body.getReader();
        let bytes = 0;
        while (bytes < 524288 && performance.now() - started < 3200) {
          const { value, done } = await reader.read();
          if (done) break;
          bytes += value?.byteLength || 0;
        }
        try { await reader.cancel(); } catch {}
        const secs = Math.max(0.25, (performance.now() - started) / 1000);
        return bytes > 16384 ? (bytes * 8) / secs / 1e6 : 0;
      } catch { return 0; } finally { clearTimeout(timer); }
    }));
    const values = samples.filter(x => x.status === 'fulfilled' && x.value > 0).map(x => x.value).sort((a, b) => a - b);
    return values.length ? values[Math.floor(values.length / 2)] : null;
  }

  const currentRequiredMbps = () => {
    if (hls && Number(hls.currentLevel) >= 0 && hls.levels?.[hls.currentLevel]?.bitrate) return hls.levels[hls.currentLevel].bitrate / 1e6;
    const h = parseResolutionHeight(streams[state.i]?.resolutionLabel || streams[state.i]?.quality || '');
    return ({ 2160: 25, 1440: 12, 1080: 6, 720: 3, 480: 1.2 })[h] || 0;
  };
  // Android's watchdog: boost the EWMA after 90s of uninterrupted playback and
  // step quality down after five consecutive seconds of bandwidth starvation.
  function trackBandwidthHealth() {
    if (!measuredMbps || v.paused || !videoFrameRendered) { starveTicks = 0; return; }
    const required = currentRequiredMbps();
    if (required && measuredMbps < required * 0.15) {
      if (++starveTicks < 5) return;
      starveTicks = 0;
      const cur = streams[state.i];
      const lower = autoPool().filter(x => x !== cur && parseResolutionHeight(x.resolutionLabel || x.quality || '') < parseResolutionHeight(cur?.resolutionLabel || cur?.quality || ''))
        .sort((a, b) => scoreOf(b) - scoreOf(a))[0];
      if (lower) {
        state.upgraded = true;
        showPill(`Lowered quality · ${sourceName(lower)}`);
        load(streams.indexOf(lower), v.currentTime || seekTo);
      } else if (hls && Number(hls.currentLevel) > 0) {
        hls.currentLevel = hls.currentLevel - 1;
        showPill('Lowered quality for slow connection');
      }
    } else starveTicks = 0;
    if (!boostApplied && continuousStart && Date.now() - continuousStart >= 90_000) {
      boostApplied = true;
      measuredMbps = Math.max(measuredMbps, currentRequiredMbps() * 1.4);
    }
  }

  async function applyNetworkQuality() {
    if (bandwidthChecked || destroyed || state.explicit || !streams.length) return;
    bandwidthChecked = true;
    const mbps = await measureBandwidth();
    if (destroyed) return;
    if (mbps) measuredMbps = mbps;
    if (!mbps || state.explicit) return;
    const wanted = Math.min(qualityForMbps(mbps), qualityCap());
    if (wanted === pref) return;
    const oldId = streams[state.i]?.id;
    const previous = new Map(streams.map(x => [x.id, x]));
    pref = wanted;
    streams = rankStreams();
    for (const s of streams) {
      const old = previous.get(s.id);
      if (old) Object.assign(s, { health: old.health, ms: old.ms, ok: old.ok, status: old.status, type: old.type });
    }
    state.i = Math.max(0, streams.findIndex(x => x.id === oldId));
    const usable = autoPool();
    const target = usable.find(matchesPref) || usable[0];
    if (!target) return;
    state.upgraded = true; // one-shot: never jump to 4K after this decision
    state.retries = 0;
    clearTimeout(fastStartTimer);
    delete target._transcodeUrl; // re-transcode at the newly chosen height
    showPill(`Quality · ${qualityLabel(wanted)} · ${mbps.toFixed(1)} Mbps`);
    load(streams.indexOf(target), v.currentTime || seekTo);
  }

  function beginPlayback(i) {
    clearTimeout(fastStartTimer);
    playbackStart = Date.now();
    videoFrameRendered = false;
    load(i);
  }
  // A later provider batch can arrive after the initial 1.2s grace (anime
  // repos often do). Recompute the pick instead of giving up after one timer.
  function tryFastStart() {
    if (destroyed || playbackStart || state.explicit || !streams.length) return;
    const alive = fastStartCandidates();
    const confirmed = alive.filter(x => x.ok === true);
    const pool = confirmed.length ? confirmed : alive;
    const best = pool.reduce((a, b) => (!a || scoreOf(b) >= scoreOf(a) ? b : a), null)
      || streams.find(x => !failed.has(x.id) && x.ok !== false && x.matchAccepted !== false && !needsTranscode(x));
    if (best) beginPlayback(streams.indexOf(best));
  }
  function start() {
    if (started || !streams.length) return;
    started = true;
    showSpinner(true, 'Starting playback…');
    // Probe first so dead 403/HTML links never get picked on the first pass.
    // The short grace keeps startup close to live while the top 8 are checked.
    probeAndUpgrade(streams, 8, 3);
    q('[data-spintxt]').textContent = 'Checking the fastest sources…';
    fastStartTimer = setTimeout(tryFastStart, 1200);
    applyNetworkQuality();
  }
  if (!streams.length && opts.waiting) {
    showSpinner(true, 'Searching sources…');
  } else if (!streams.length) {
    showError('No playable sources are configured. Add a source in Settings.', true);
  } else start();
  if (document.pictureInPictureEnabled && v.requestPictureInPicture) {
    q('[data-act="pip"]').hidden = false;
    q('.pv-dock-extra [data-act="pip"]').hidden = false;
  }
  if (v.remote?.prompt) {
    q('[data-act="cast"]').hidden = false;
    q('.pv-dock-extra [data-act="cast"]').hidden = false;
  }
  if (opts.onNext) q('[data-act="next"]').hidden = false;
  if (opts.onPrev) q('[data-act="prev"]').hidden = false;
  if (opts.onNext || opts.onPrev) q('[data-dock="episodes"]').hidden = false;
  applyCueStyles();
  syncControls();

  function showSpinner(on, text) {
    if (destroyed) return;
    spin.hidden = !on;
    arc.hidden = !on;
    if (text) q('[data-spintxt]').textContent = text;
  }
  function showP2P(text) {
    const box = q('[data-p2p]');
    box.hidden = !text;
    if (text) q('[data-p2ptext]').textContent = text;
  }
  function watchTorrent(magnet) {
    clearInterval(torrentTimer);
    if (!magnet) { showP2P(''); return; }
    const url = `/api/torrent/status?m=${encodeURIComponent(magnet)}`;
    q('[data-spintxt]').textContent = 'Searching DHT & trackers for peers…';
    showP2P('Searching DHT & trackers for peers…');
    const started = Date.now();
    let lastProgress = 0, ticks = 0;
    torrentTimer = setInterval(async () => {
      if (destroyed) return clearInterval(torrentTimer);
      try {
        const j = await (await fetch(url)).json();
        const progress = Number(j.progress) || 0;
        const peers = Number(j.peers || 0), seeds = Number(j.seeds || 0);
        const speed = Number(j.speed || 0);
        const pct = Math.round(progress * 100);
        const phase = !j.ready ? 'Searching DHT & trackers for peers…'
          : progress < 0.03 ? `Preparing stream index · ${seeds} seeds`
            : `Pre-buffering video pieces · ${pct}%`;
        const speedText = speed > 1024 * 1024 ? `${(speed / 1024 / 1024).toFixed(1)} MB/s` : speed > 1024 ? `${Math.round(speed / 1024)} KB/s` : '';
        const text = `${phase}${peers + seeds ? ` · ${peers} peers · ${seeds} seeds` : ''}${speedText ? ` · ↓ ${speedText}` : ''}`;
        if (!spin.hidden) q('[data-spintxt]').textContent = text;
        showP2P(text);
        // Euthopiar's 8s dead-swarm breaker with web-seed/HTTP-seed guards so a
        // working torrent is not killed just because DHT reports zero peers.
        if (Date.now() - started >= 8000 && !peers && !seeds && progress <= lastProgress + 0.001 && speed < 50 * 1024) {
          clearInterval(torrentTimer);
          fail('Dead torrent swarm (no seeds or peers)');
          return;
        }
        lastProgress = Math.max(lastProgress, progress);
        if (++ticks > 240) clearInterval(torrentTimer);
      } catch {}
    }, 1500);
  }
  function showPill(text) {
    q('[data-pilltext]').textContent = text;
    pill.hidden = false;
    clearTimeout(showPill.t);
    showPill.t = setTimeout(() => { pill.hidden = true; }, 2500);
  }
  function showNotice(text) {
    notice.textContent = text; notice.hidden = false;
    clearTimeout(showNotice.t);
    showNotice.t = setTimeout(() => { notice.hidden = true; }, 4200);
  }
  function showHud(glyph, text) {
    setEIcon(q('[data-hudicon]'), glyph);
    q('[data-hudtext]').textContent = text;
    hud.hidden = false;
    clearTimeout(hudTimer);
    hudTimer = setTimeout(() => { hud.hidden = true; }, 750);
  }
  function showError(text, noSources) {
    q('[data-errtext]').textContent = text;
    errorBox.querySelector('[data-act="retry"]').hidden = Boolean(noSources);
    errorBox.hidden = false;
    showSpinner(false);
    showP2P('');
  }
  function hideError() { errorBox.hidden = true; }
  function failoverCandidate(opts = {}) {
    let alive = autoPool();
    // Decoder failures usually mean a 4K/HEVC source the browser cannot handle.
    if (opts.avoid4k) {
      const lower = alive.filter(x => parseResolutionHeight(x.resolutionLabel || x.quality || '') < 2160);
      if (lower.length) alive = lower;
    }
    const confirmed = alive.filter(x => x.ok === true);
    const pool = confirmed.length ? confirmed : alive;
    return pool.sort((a, b) => scoreOf(b) - scoreOf(a))[0]
      || streams.find(x => x && !failed.has(x.id) && x.ok !== false && x.matchAccepted !== false);
  }

  // Browsers only allow unmuted playback after a user gesture. If autoplay had
  // to start muted, the first real tap/key restores sound instead of leaving
  // the player silently stuck forever.
  function unmuteAuto() {
    if (!state.autoMuted) return;
    state.autoMuted = false;
    state.muted = false;
    v.muted = false;
    showHud('volumeHigh', 'SOUND ON');
  }
  // `fromUser` is only true for a real click/key press, where the browser
  // allows unmuted playback. Automatic starts are muted up front so they never
  // depend on an async retry after the user gesture has already expired.
  function attemptPlay(fromUser = false) {
    if (destroyed) return;
    if (v.error || !v.src || v.networkState === v.NETWORK_NO_SOURCE) {
      fail('Source failed to load');
      return;
    }
    if (!fromUser && !state.autoMuted) {
      state.autoMuted = true;
      state.muted = true;
      v.muted = true;
      showNotice('Tap anywhere to turn sound on');
    }
    const p = v.play();
    if (!p?.catch) return;
    p.catch(err => {
      if (destroyed || err?.name === 'AbortError') return;
      if (err?.name === 'NotAllowedError') {
        if (fromUser) showNotice('Tap again to allow sound');
        else {
          // An automatic unmuted start was blocked; muted autoplay is allowed.
          state.autoMuted = true;
          state.muted = true;
          v.muted = true;
          v.play().catch(() => {});
        }
        return;
      }
      // A broken/unsupported source should fail over, not ask for another tap.
      fail('Playback failed · ' + (err?.name || 'source error'));
    });
  }
  function updatePlayIcon() {
    const b = q('[data-act="play"]');
    setEIcon(q('[data-playicon]'), v.paused ? 'play' : 'pause');
    b.setAttribute('title', v.paused ? 'Play' : 'Pause');
    b.setAttribute('aria-label', v.paused ? 'Play' : 'Pause');
    b.classList.remove('pv-pop');
    void b.offsetWidth;
    b.classList.add('pv-pop');
  }
  function updateBadge() {
    const s = streams[state.i];
    q('[data-source]').textContent = s ? `${sourceName(s)} · ${sourceDetail(s)}`.slice(0, 110) : '';
    q('[data-origin]').textContent = s && isTorrent(s) ? 'P2P' : s ? 'Stream' : 'Movio';
    updateQualityPill();
    updateFormats();
  }
  function updateQualityPill() {
    const s = streams[state.i];
    const h = state.quality === 'auto'
      ? parseResolutionHeight(s?.resolutionLabel || s?.quality || '')
      : parseResolutionHeight(state.quality);
    setEIcon(q('[data-qicon]'), qualityIcon(h));
    setEIcon(q('[data-dockquality]'), qualityIcon(h));
    q('[data-qlabel]').textContent = state.quality === 'auto' ? qualityLabel(h) : state.quality;
    q('[data-speedlabel]').textContent = state.speed === 1 ? 'Speed' : `${state.speed}x`;
  }
  function updateFormats() {
    const s = streams[state.i];
    const text = `${s?.resolutionLabel || ''} ${s?.title || ''} ${s?.name || ''}`.toLowerCase();
    const h = parseResolutionHeight(s?.resolutionLabel || s?.quality || s?.title || '');
    const out = [];
    if (h) out.push(qualityLabel(h));
    if (/dovi|dolby vision/.test(text)) out.push('DOLBY VISION');
    else if (/hdr10\+/.test(text)) out.push('HDR10+');
    else if (/hdr10/.test(text)) out.push('HDR10');
    else if (/\bhdr\b/.test(text)) out.push('HDR');
    if (/atmos/.test(text)) out.push('DOLBY ATMOS');
    else if (/\b7\.1\b/.test(text)) out.push('7.1 SURROUND');
    else if (/\b5\.1\b/.test(text)) out.push('5.1 SURROUND');
    q('[data-formats]').innerHTML = out.map(x => `<span>${esc(x)}</span>`).join('');
  }
  function applyCueStyles() {
    const shell = root.querySelector('.pv');
    if (!shell) return;
    shell.style.setProperty('--sub-size', state.subSize + 'px');
    shell.style.setProperty('--sub-bg', state.subBg ? 'rgba(0,0,0,.72)' : 'transparent');
    shell.style.setProperty('--sub-color', state.subColor);
  }
  let scrubbing = false;
  function updateTime() {
    if (scrubbing) return;
    const d = displayDuration();
    curEl.textContent = fmt(v.currentTime);
    const remaining = Math.max(0, d - v.currentTime);
    durEl.textContent = showRemaining ? `-${fmt(remaining)}` : fmt(d);
    q('[data-time]').textContent = showRemaining ? `${fmt(v.currentTime)} / -${fmt(remaining)}` : `${fmt(v.currentTime)} / ${fmt(d)}`;
    q('.pv-played').style.width = (d ? v.currentTime / d * 100 : 0) + '%';
    q('.pv-thumb').style.left = (d ? v.currentTime / d * 100 : 0) + '%';
    const b = v.buffered;
    q('.pv-buf').style.width = (d && b.length ? b.end(b.length - 1) / d * 100 : 0) + '%';
  }
  function clearEngine() {
    clearInterval(torrentTimer);
    clearTimeout(waitTimer);
    showP2P('');
    if (hls) { try { hls.destroy(); } catch {} hls = null; }
    if (dash) { try { dash.reset(); } catch {} dash = null; }
    v.removeAttribute('src'); v.load();
    clearTimeout(stallTimer);
    state.levels = []; state.quality = 'auto';
    state.audioTracks = []; state.activeAudio = 'auto';
    state.subs = []; state.activeSub = 'off';
    state.nextShown = false; nextBox.hidden = true;
    videoFrameRendered = false; starveTicks = 0; boostApplied = false;
  }
  function ready() {
    clearInterval(torrentTimer);
    hideError(); showSpinner(false); showControls();
    const t = seekTo;
    if (t > 1 && Number.isFinite(v.duration) && t < v.duration - 2) {
      v.currentTime = t;
      showNotice(`Resumed from ${fmt(t)}`);
    }
    seekTo = 0;
    attemptPlay(false);
    updateTime(); updatePlayIcon();
  }
  async function ensurePlayUrl(s) {
    if (s._transcodeUrl) return s._transcodeUrl;
    const u = new URL(apiUrl('/api/transcode/start'), location.origin);
    u.searchParams.set('u', s.url);
    u.searchParams.set('h', String(pref));
    const r = await fetch(u);
    const j = await r.json().catch(() => ({}));
    if (!r.ok || !j.hlsUrl) throw new Error(j.error || 'Compatible stream unavailable');
    s._transcodeUrl = j.hlsUrl;
    s._transcodeAudio = j.audio || [];
    s._duration = Number(j.duration) || 0;
    if (s._duration) knownDuration = Math.max(knownDuration, s._duration);
    return j.hlsUrl;
  }
  function stopTranscode(token) {
    if (!token) return;
    fetch(apiUrl(`/api/transcode/stop?token=${encodeURIComponent(token)}`), { keepalive: true }).catch(() => {});
  }

  async function load(i, at = null) {
    if (destroyed || i < 0 || i >= streams.length) return;
    const seq = ++loadSeq;
    authRefreshTried = false;
    clearEngine(); hideError(); showSpinner(true, 'Starting playback…');
    state.i = i; if (at != null) seekTo = at;
    const s = streams[i];
    let src = s.url;
    if (needsTranscode(s) || s._transcodeUrl) {
      q('[data-spintxt]').textContent = s._transcodeUrl ? 'Starting compatible stream…' : 'Preparing a compatible stream…';
      try { src = await ensurePlayUrl(s); }
      catch (err) { if (seq === loadSeq) fail(String(err?.message || err)); return; }
      if (destroyed || seq !== loadSeq) return;
      const token = tokenOf(src);
      if (token && token !== activeTranscode) stopTranscode(activeTranscode);
      activeTranscode = token || activeTranscode;
      s.hls = true;
    } else {
      stopTranscode(activeTranscode);
      activeTranscode = null;
    }
    watchTorrent(s.torrent ? s.magnet : null);
    updateBadge(); collectSubs(); collectAudio();
    if (isHls(s) && window.MediaSource) startHls(src, seq).catch(err => { if (!destroyed && seq === loadSeq) fail('HLS · ' + (err?.message || 'player unavailable')); });
    else if (isDash(s)) startDash(src, seq).catch(err => { if (!destroyed && seq === loadSeq) fail('DASH · ' + (err?.message || 'player unavailable')); });
    else v.src = src;
  }
  async function refreshProxyUrl(s) {
    if (!s || !/\/api\/proxy\//.test(String(s.url || ''))) return null;
    try {
      const r = await fetch(apiUrl(`/api/nuvio/refresh?u=${encodeURIComponent(s.url)}`));
      if (!r.ok) return null;
      const j = await r.json();
      return j?.url && j.url !== s.url ? j.url : null;
    } catch { return null; }
  }
  async function startHls(url, seq) {
    try { await loadScript('https://cdn.jsdelivr.net/npm/hls.js@1/dist/hls.min.js'); }
    catch {
      if (destroyed || seq !== loadSeq) return;
      if (v.canPlayType('application/vnd.apple.mpegurl')) {
        v.src = url; v.addEventListener('loadedmetadata', ready, { once: true }); return;
      }
      throw new Error('hls.js unavailable');
    }
    if (destroyed || seq !== loadSeq) return;
    if (!window.Hls) throw new Error('hls.js unavailable');
    // Live-style load control: small forward buffer + fast fragment retries so
    // playback starts on the first segment instead of filling a 30s buffer.
    hls = new window.Hls({
      enableWorker: true,
      lowLatencyMode: true,
      maxBufferLength: 6,
      maxMaxBufferLength: 12,
      maxBufferSize: 12 * 1000 * 1000,
      backBufferLength: 20,
      capLevelToPlayerSize: true,
      fragLoadingMaxRetry: 6,
      fragLoadingRetryDelay: 250
    });
    hls.loadSource(url); hls.attachMedia(v);
    const E = window.Hls.Events;
    hls.on(E.MANIFEST_PARSED, (_, d) => {
      state.levels = (d.levels || []).map((l, i) => ({ i, label: l.height ? l.height + 'p' : (l.name || `Level ${i + 1}`) }));
      updateQualityPill();
      ready();
    });
    hls.on(E.AUDIO_TRACKS_UPDATED, () => { collectAudio(); if (state.panel === 'audio') renderPanel(); });
    hls.on(E.AUDIO_TRACK_SWITCHED, () => { if (state.panel === 'audio') renderPanel(); });
    hls.on(E.SUBTITLE_TRACKS_UPDATED, () => { collectSubs(); if (state.panel === 'subtitles') renderPanel(); });
    hls.on(E.ERROR, (_, d) => {
      if (!d.fatal) return;
      const status = d.networkDetails?.status || d.networkDetails?.response?.status;
      if ((status === 401 || status === 403) && !authRefreshTried) {
        authRefreshTried = true;
        refreshProxyUrl(streams[state.i]).then(fresh => {
          if (destroyed || seq !== loadSeq) return;
          if (!fresh) { fail('HLS · token refresh failed'); return; }
          const s = streams[state.i];
          s.url = fresh;
          delete s._transcodeUrl;
          showPill('Token refreshed · resuming playback');
          load(state.i, v.currentTime || seekTo);
        });
        return;
      }
      if (d.type === window.Hls.ErrorTypes.NETWORK_ERROR && state.retries < 3) {
        state.retries++;
        const at = v.currentTime;
        setTimeout(() => { if (!destroyed && hls) { hls.startLoad(); if (at > 0) v.currentTime = at; } }, 200);
        return;
      }
      fail('HLS · ' + (d.details || d.type));
    });
  }
  async function startDash(url, seq) {
    await loadScript('https://cdn.dashjs.org/latest/dash.all.min.js');
    if (destroyed || seq !== loadSeq) return;
    if (!window.dashjs) throw new Error('dash.js unavailable');
    dash = window.dashjs.MediaPlayer().create();
    dash.initialize(v, url, false);
    dash.on(window.dashjs.MediaPlayer.events.STREAM_INITIALIZED, ready);
    dash.on(window.dashjs.MediaPlayer.events.ERROR, () => fail('DASH stream error'));
  }
  function fail(reason) {
    if (destroyed || state.switching) return;
    clearInterval(torrentTimer);
    clearTimeout(stallTimer); showSpinner(false);
    const cur = streams[state.i];
    if (cur) { failed.add(cur.id); cur.health = 'UNWATCHABLE'; }
    const decoderProblem = /decode|decoder|format|unsupported|4k|hint|mediasource/i.test(String(reason || ''));
    const nxt = failoverCandidate({ avoid4k: decoderProblem });
    if (state.smartFailover && nxt && state.retries < 12) {
      state.switching = true; state.retries++;
      switchingPill = true; switchPillBase = v.currentTime || 0;
      showPill(`Switching · ${sourceName(nxt)} · ${reason}`);
      clearTimeout(switchTimer);
      switchTimer = setTimeout(() => { state.switching = false; load(streams.indexOf(nxt), v.currentTime || seekTo); }, 600);
    } else showError(reason);
  }

  function togglePlay(fromUser = false) {
    // While muted autoplay is active the centre control enables sound instead
    // of pausing — the video is already playing.
    if (fromUser && state.autoMuted) {
      unmuteAuto();
      if (v.paused) attemptPlay(true);
      return;
    }
    if (v.paused) attemptPlay(fromUser); else v.pause();
  }
  function seek(delta, quiet) {
    if (!Number.isFinite(v.duration)) return;
    v.currentTime = Math.min(v.duration, Math.max(0, v.currentTime + delta));
    if (delta && !quiet) showHud(delta > 0 ? 'forward10' : 'back10', `${delta > 0 ? '+' : '-'}${Math.abs(delta)}s`);
  }
  function cycleAcc(kind) {
    state.acc = state.acc === kind ? null : kind;
    root.querySelectorAll('[data-acc] .pv-acc-menu').forEach(m => { m.hidden = true; });
    if (state.acc) q(`[data-acc="${kind}"] .pv-acc-menu`).hidden = false;
  }
  function showControls() {
    if (destroyed || state.locked) return;
    root.classList.remove('pv-hide');
    clearTimeout(hideTimer);
    if (!v.paused && !state.panel && spin.hidden) hideTimer = setTimeout(() => root.classList.add('pv-hide'), 3500);
  }
  function toggleControls() { if (root.classList.contains('pv-hide')) showControls(); else if (!v.paused && !state.panel) root.classList.add('pv-hide'); }
  function togglePanel(kind) {
    state.panel = state.panel === kind ? null : kind;
    panel.hidden = !state.panel;
    state.acc = null;
    root.querySelectorAll('[data-acc] .pv-acc-menu').forEach(m => { m.hidden = true; });
    if (state.panel) renderPanel();
    syncControls();
    showControls();
  }
  function syncControls() {
    root.querySelectorAll('[data-dock]').forEach(b => b.classList.toggle('on', state.panel === b.dataset.dock));
    q('[data-dock="subtitles"]').classList.toggle('on', state.activeSub !== 'off');
    q('[data-dock="audio"]').classList.toggle('on', state.activeAudio !== 'auto');
    q('[data-dock="settings"]').classList.toggle('on', state.sleep !== 'off');
    root.classList.toggle('pv-expanded', state.dockExpanded);
    q('.pv-expander').title = state.dockExpanded ? 'Collapse dock' : 'Expand dock';
    q('[data-act="lock"]').setAttribute('aria-label', state.locked ? 'Unlock Player' : 'Lock Player');
    setEIcon(q('[data-act="lock"]'), state.locked ? 'lock' : 'unlock');
    syncFullscreen();
  }
  function syncFullscreen() {
    const btn = q('[data-act="fs"]');
    if (!btn) return;
    const forced = stage.classList.contains('pv-force-fullscreen');
    const on = document.fullscreenElement === stage || forced;
    stage.classList.toggle('pv-fullscreen', on);
    btn.title = on ? 'Exit Fullscreen' : 'Fullscreen';
    btn.setAttribute('aria-label', btn.title);
    setEIcon(btn, on ? 'fullscreenExit' : 'fullscreen');
  }
  function toggleFullscreen() {
    if (destroyed) return;
    if (document.fullscreenElement === stage || stage.classList.contains('pv-force-fullscreen')) {
      stage.classList.remove('pv-force-fullscreen');
      if (document.fullscreenElement === stage) document.exitFullscreen?.().catch(() => {});
    } else {
      // Some embedded browsers refuse the Fullscreen API. Keep the option
      // working by filling the viewport with the player stage instead.
      const request = stage.requestFullscreen || stage.webkitRequestFullscreen;
      const p = request?.call(stage);
      if (!request) stage.classList.add('pv-force-fullscreen');
      else if (p?.catch) p.catch(() => stage.classList.add('pv-force-fullscreen'));
    }
    syncFullscreen();
  }

  function collectSubs() {
    const current = streams[state.i]?.subtitles || [];
    const list = [{ id: 'off', label: 'Off', lang: '', kind: 'off' }];
    const hlsSubs = hls?.subtitleTracks || [];
    if (hlsSubs.length) hlsSubs.forEach((s, i) => list.push({ id: `hls-${i}`, label: s.name || s.label || `Track ${i + 1}`, lang: s.lang || '', kind: 'hls', index: i }));
    else {
      current.forEach((s, i) => list.push({ ...s, id: `stream-${state.i}-${i}`, label: s.label || s.lang || `Track ${i + 1}`, kind: 'external' }));
      externalSubs.forEach(s => list.push({ ...s, kind: 'external' }));
    }
    state.subs = list;
    if (!list.some(s => s.id === state.activeSub)) state.activeSub = 'off';
  }
  function collectAudio() {
    const list = [{ id: 'auto', label: 'Auto (Default)', lang: '', meta: 'Default track', kind: 'auto' }];
    const hlsAudio = hls?.audioTracks || [];
    const transAudio = streams[state.i]?._transcodeAudio || [];
    const nativeAudio = v.audioTracks ? Array.from(v.audioTracks) : [];
    if (hlsAudio.length) {
      hlsAudio.forEach((a, i) => list.push({
        id: `hls-${i}`, label: a.name || a.label || a.lang || `Track ${i + 1}`,
        lang: a.lang || a.language || '', meta: a.lang ? a.lang.toUpperCase() : 'Audio track', kind: 'hls', index: i
      }));
    } else if (transAudio.length) {
      transAudio.forEach((a, i) => list.push({
        id: `tr-${i}`, label: a.label || a.lang || `Track ${i + 1}`,
        lang: a.lang || '', meta: (a.lang || '').toUpperCase() || a.codec || 'Audio track', kind: 'transcode', index: i
      }));
    } else if (nativeAudio.length) {
      nativeAudio.forEach((a, i) => list.push({
        id: `native-${i}`, label: a.label || a.language || `Track ${i + 1}`,
        lang: a.language || '', meta: a.language ? a.language.toUpperCase() : 'Audio track', kind: 'native', index: i
      }));
    }
    state.audioTracks = list;
    if (!list.some(a => a.id === state.activeAudio)) state.activeAudio = 'auto';
    // Euthopiar remembers a preferred language and applies it whenever a new
    // source exposes that language, instead of forcing the user to re-pick.
    if (state.preferredAudio && state.activeAudio === 'auto') {
      const wanted = state.preferredAudio.toLowerCase();
      const match = list.find(a => a.id !== 'auto'
        && ((a.lang || '').toLowerCase() === wanted || (a.label || '').toLowerCase().includes(wanted)));
      if (match) {
        state.activeAudio = match.id;
        queueMicrotask(() => { if (!destroyed) selectAudio(match.id); });
      }
    }
  }
  function selectAudio(id) {
    const t = state.audioTracks.find(a => a.id === id) || state.audioTracks[0];
    if (!t) return;
    try {
      // hls.js uses -1 to DISABLE audio; Auto must select the default track (0).
      if (t.kind === 'hls' && hls) hls.audioTrack = id === 'auto' ? 0 : t.index;
      else if (t.kind === 'transcode' && hls?.audioTracks?.length) {
        const found = hls.audioTracks.findIndex(a => (a.lang || a.language || '') === t.lang || (a.name || '') === t.label);
        hls.audioTrack = found < 0 ? 0 : found;
      } else if (t.kind === 'native' && v.audioTracks) {
        Array.from(v.audioTracks).forEach((a, i) => { a.enabled = id === 'auto' ? (a.default || i === 0) : i === t.index; });
      }
      if (id === 'auto') { state.preferredAudio = ''; toast('Audio: Auto (Default)'); }
      else {
        state.preferredAudio = t.lang || t.label;
        toast(`Audio: ${t.label}`);
      }
      state.activeAudio = id;
      updateFormats();
      renderPanel(); syncControls();
    } catch { toast('Audio track unavailable on this source'); }
  }
  function selectSubtitle(sid) {
    const s = state.subs.find(x => x.id === sid);
    if (!s) return;
    state.activeSub = sid;
    v.querySelectorAll('track').forEach(t => t.remove());
    try { if (hls?.subtitleTracks?.length) hls.subtitleTrack = s.kind === 'hls' ? s.index : -1; } catch {}
    if (s.kind === 'external' && s.url) {
      fetch(s.url).then(r => r.text()).then(txt => {
        if (destroyed || state.activeSub !== sid) return;
        const vtt = shiftVtt(/^WEBVTT/.test(txt) ? txt : 'WEBVTT\n\n' + txt.replace(/\r/g, '').replace(/(\d+:\d+:\d+),(\d+)/g, '$1.$2'), state.subOffset);
        const tr = document.createElement('track');
        tr.kind = 'subtitles'; tr.label = s.label || s.lang || ''; tr.default = true;
        tr.src = URL.createObjectURL(new Blob([vtt], { type: 'text/vtt' }));
        v.append(tr); tr.track.mode = 'showing';
      }).catch(() => toast('Could not load subtitles'));
    }
    if (sid === 'off') toast('Subtitles turned off');
    else toast(`Subtitles: ${s.label}`);
    renderPanel(); syncControls();
  }

  const panelTitles = {
    audio: 'Audio Tracks', subtitles: 'Subtitles', quality: 'Video Quality', sources: 'Sources',
    speed: 'Playback Speed', settings: 'Player Settings', sleep: 'Sleep Timer', episodes: 'Episodes', info: 'Info'
  };
  const tick = on => on ? icon('check', 14, 'pv-tick') : '<i class="pv-tick"></i>';
  const section = s => `<div class="pv-section">${esc(s)}</div>`;
  const row = (html, active = false, extra = '') => `<button class="pv-opt ${active ? 'on' : ''}" ${extra}>${html}</button>`;

  const isDebridSource = s => isDebrid(s) && (debridActive || !isTorrent(s));
  const sizeOf = s => parseSizeGb(s.size || s.label || s.title || s.name) || 0;
  function sourceMatches(s, category = state.sourceCategory) {
    const c = category;
    if (c === 'all') return true;
    if (c === 'debrid') return Boolean(isDebridSource(s) || /\[(?:RD|TB|AD|PM)\+\]|\b(?:RD|TB|AD|PM)\+\b|REAL-?DEBRID|TORBOX|ALLDEBRID|PREMIUMIZE|\bDEBRID\b/i.test(`${s.name || ''} ${s.title || ''} ${sourceName(s)}`));
    if (c === 'p2p') return isTorrent(s) && !isDebridSource(s);
    return parseResolutionHeight(`${s.resolutionLabel || ''} ${s.quality || ''} ${s.serverName || ''} ${s.name || ''} ${s.title || ''}`) === parseResolutionHeight(c);
  }
  function sortedSources(list) {
    const arr = [...list];
    if (state.sourceSort === 'size') arr.sort((a, b) => sizeOf(b) - sizeOf(a));
    else if (state.sourceSort === 'size-asc') arr.sort((a, b) => (sizeOf(a) || Infinity) - (sizeOf(b) || Infinity));
    else if (state.sourceSort === 'seeders') arr.sort((a, b) => (b.seeders || 0) - (a.seeders || 0) || sizeOf(b) - sizeOf(a));
    else if (state.sourceSort === 'latency') arr.sort((a, b) => (a.ms ?? Infinity) - (b.ms ?? Infinity) || (b.seeders || 0) - (a.seeders || 0));
    return arr;
  }
  function sourceRow(s, hero = false, order = 0) {
    const i = streams.indexOf(s);
    const h = parseResolutionHeight(s.resolutionLabel || s.quality || s.title || '');
    const text = `${s.title || ''} ${s.name || ''}`;
    const hdr = /hdr10\+/i.test(text) ? 'HDR10+' : /hdr10/i.test(text) ? 'HDR10' : /\bhdr\b/i.test(text) ? 'HDR' : '';
    const codec = /x265|hevc/i.test(text) ? 'HEVC' : /h264|avc/i.test(text) ? 'H.264' : '';
    const audio = /atmos/i.test(text) ? 'ATMOS' : /\b5\.1\b/i.test(text) ? '5.1' : /\b7\.1\b/i.test(text) ? '7.1' : /multi/i.test(text) ? 'MULTI' : '';
    const badges = [hdr, codec, audio, sizeText(s.label || s.title || s.name)].filter(Boolean);
    if (isTorrent(s) && s.seeders) badges.push(`${s.seeders} seeders`);
    if (s.ms != null) badges.push(`<span class="pv-latency ${s.health === 'EXCELLENT' ? 'good' : s.health === 'AVERAGE' ? 'mid' : 'bad'}">${s.ms}ms</span>`);
    const names = (s.addonNames || [sourceName(s)]).slice(0, 2).map(plain).join(' · ');
    const detail = sourceDetail(s);
    const active = i === state.i;
    const label = hero ? (s.id === streams[0]?.id ? 'RECOMMENDED' : 'TOP MATCH') : active ? 'NOW PLAYING' : '';
    const meta = [`<span class="pv-health">${healthDot(s)}<small>${healthText(s)}</small></span>`, `<em class="pv-addon">${esc(names)}</em>`, ...badges.map(x => `<em>${x}</em>`)].join('');
    return `<button class="pv-opt src ${hero ? 'hero' : ''} ${active ? 'on' : ''} ${s.health === 'UNWATCHABLE' ? 'bad' : ''}" style="--i:${order}" data-act="source-pick" data-i="${i}" title="${esc([sourceName(s), detail, names, ...badges].filter(Boolean).join(' · '))}">
      <span class="src-main">
        <span class="src-title">${h ? `<i class="pv-res">${qualityLabel(h)}</i>` : ''}<b>${esc(sourceName(s))}</b>${label ? `<em class="${hero ? 'pv-best' : 'pv-now'}">${label}</em>` : ''}</span>
        <span class="src-detail">${esc(detail)}</span>
        <span class="pv-srcmeta">${meta}</span>
      </span>${tick(active)}
    </button>`;
  }
  function renderSources() {
    const cats = [
      ['all', 'All'], ['debrid', 'Debrid'], ['p2p', 'P2P'], ['4k', '4K'], ['1080p', '1080p'], ['720p', '720p']
    ];
    const dead = streams.filter(s => s.health === 'UNWATCHABLE' || failed.has(s.id));
    const usable = streams.filter(s => !dead.includes(s));
    const filtered = sortedSources(usable.filter(s => sourceMatches(s)));
    const visible = state.showAllSources ? filtered : filtered.slice(0, 8);
    const sortOpts = [['best', 'Best Match'], ['size', 'Size (Largest)'], ['size-asc', 'Size (Smallest)'], ['seeders', 'Seeders'], ['latency', 'Latency']];
    // Euthopiar's category chips count every discovered source, including the
    // ones currently hidden behind the unavailable-source toggle.
    const countFor = cat => streams.filter(s => sourceMatches(s, cat)).length;
    const shownDead = state.showUnavailable ? sortedSources(dead.filter(s => sourceMatches(s))) : [];
    return `<div class="pv-filters">${cats.map(([id, label]) => `<button class="pv-chip ${state.sourceCategory === id ? 'on' : ''}" data-act="source-filter" data-v="${id}">${label}<span>${countFor(id)}</span></button>`).join('')}</div>
      <div class="pv-sourcehead"><b>${filtered.length} source${filtered.length === 1 ? '' : 's'}</b><label>Sort <select data-sort>${sortOpts.map(([v, l]) => `<option value="${v}" ${state.sourceSort === v ? 'selected' : ''}>${l}</option>`).join('')}</select></label></div>
      ${visible.length ? visible.map((s, i) => sourceRow(s, i === 0, i)).join('') : `<p class="pv-hint">No sources found for this filter.</p>`}
      ${!state.showAllSources && filtered.length > 8 ? `<button class="pv-opt src-more" data-act="show-all-sources"><span><b>Check all sources</b><small>Show ${filtered.length - 8} more ranked sources</small></span></button>` : ''}
      ${dead.length ? `<button class="pv-opt src-more" data-act="toggle-unavailable"><span><b>${state.showUnavailable ? 'Hide' : 'Show'} ${dead.length} unavailable source${dead.length === 1 ? '' : 's'}</b><small>${state.showUnavailable ? 'Remove failed sources from this list' : 'Sources that failed a health check'}</small></span></button>` : ''}
      ${shownDead.map((s, i) => sourceRow(s, false, visible.length + i)).join('')}
      <div class="pv-searching" data-searching ${streams.length >= 32 ? 'hidden' : ''}><span>Finding more sources</span><i></i><i></i><i></i><small>${streams.length} found</small></div>`;
  }
  function renderAudio() {
    const tracks = state.audioTracks.length ? state.audioTracks : [{ id: 'auto', label: 'Auto (Default)', lang: '', meta: 'Default track', kind: 'auto' }];
    const levels = [['off', 'Off'], ['low', 'Low (+3 dB)'], ['medium', 'Medium (+6 dB)'], ['high', 'High (+9 dB)']];
    // Language choices come only from the current source's real tracks.
    const langs = [...new Set(tracks.filter(t => t.id !== 'auto').map(t => t.lang || t.label).filter(Boolean))].slice(0, 10);
    const prefRows = langs.length
      ? `<div class="pv-label">Remember this language for future sources</div><div class="pv-seg">${[['', 'Auto'], ...langs.map(l => [l, l.toUpperCase()])].map(([v, l]) => `<button class="${(state.preferredAudio || '') === v ? 'on' : ''}" data-act="prefer-audio" data-v="${esc(v)}">${esc(l)}</button>`).join('')}</div>`
      : `<p class="pv-hint">This source has no language metadata</p>`;
    return section('AVAILABLE AUDIO TRACKS')
      + tracks.map(t => row(`<span><b>${esc(t.label)}</b><small>${esc(t.meta || t.lang || 'Audio track')}</small></span>${tick(state.activeAudio === t.id)}`, state.activeAudio === t.id, `data-act="audio-track" data-id="${esc(t.id)}"`)).join('')
      + (tracks.length <= 1 ? `<p class="pv-hint">No additional audio tracks found</p>` : '')
      + section('PREFERRED LANGUAGE')
      + prefRows
      + section('AUDIO ENHANCEMENTS')
      + `<div class="pv-label">Dialogue Clarity Boost</div><div class="pv-seg">${levels.map(([v, l]) => `<button class="${state.dialogueBoost === v ? 'on' : ''}" data-act="dialogue-opt" data-v="${v}">${l}</button>`).join('')}</div>
         <button class="pv-opt" data-act="drc"><span><b>Night Mode DRC</b><small>Compresses dynamic range so loud sounds are tempered</small></span><em>${state.nightDrc ? 'On' : 'Off'}</em></button>`;
  }
  function renderSubtitles() {
    collectSubs();
    const tracks = state.subs;
    const off = tracks.find(t => t.id === 'off') || { id: 'off', label: 'Off', lang: '' };
    return section('SUBTITLE TRACKS')
      + row(`<span><b>${esc(off.label)}</b><small>Disable subtitles</small></span>${tick(state.activeSub === 'off')}`, state.activeSub === 'off', `data-act="sub-track" data-id="off"`)
      + tracks.filter(t => t.id !== 'off').map(t => row(`<span><b>${esc(t.label)}</b><small>${esc(t.lang || 'Subtitles')}</small></span>${tick(state.activeSub === t.id)}`, state.activeSub === t.id, `data-act="sub-track" data-id="${esc(t.id)}"`)).join('')
      + section('SUBTITLE SYNCHRONIZATION')
      + `<div class="pv-label">Offset <b>${state.subOffset} ms</b></div><div class="pv-seg">
          <button data-act="sub-offset" data-d="-250">-250ms</button><button data-act="sub-offset" data-d="-50">-50ms</button>
          <button data-act="sub-offset" data-d="0">Reset</button><button data-act="sub-offset" data-d="50">+50ms</button><button data-act="sub-offset" data-d="250">+250ms</button></div>
        <div class="pv-subsettings"><span>Size</span><button data-act="subsize" data-d="-2" aria-label="Smaller subtitles">${icon('back10', 14)}</button><button data-act="subsize" data-d="2" aria-label="Larger subtitles">${icon('forward10', 14)}</button><span>Background</span><button data-act="subbg">${state.subBg ? 'On' : 'Off'}</button></div>`;
  }
  function renderQuality() {
    const s = streams[state.i];
    const native = parseResolutionHeight(s?.resolutionLabel || s?.quality || s?.title || '');
    const levels = state.levels.length ? state.levels : (native ? [{ i: 0, label: qualityLabel(native) }] : []);
    const rows = [row(`<span><b>Auto (Adaptive)</b><small>Dynamically adapts to bandwidth</small></span>${tick(state.quality === 'auto')}`, state.quality === 'auto', `data-act="quality-level" data-q="auto"`)];
    if (levels.length && native) rows.push(row(`<span><b>${qualityFull(native)} (Current)</b><small>${native}p video stream</small></span>${tick(state.quality === qualityLabel(native))}`, state.quality === qualityLabel(native), `data-act="quality-level" data-q="${qualityLabel(native)}"`));
    levels.forEach(l => rows.push(row(`<span><b>${qualityFull(parseResolutionHeight(l.label))}</b><small>${esc(l.label)} video stream</small></span>${tick(state.quality === l.label)}`, state.quality === l.label, `data-act="quality-level" data-q="${esc(l.label)}"`)));
    // Kotlin exposes healthy same-addon sources at other resolutions as quality
    // choices. Rank them exactly like PlayerViewModel does for linked servers.
    const healthRank = x => x.health === 'EXCELLENT' ? 3 : x.health === 'AVERAGE' ? 2 : !x.health ? 1 : x.health === 'POOR' ? 0 : -1;
    const linked = streams.filter(x => x !== s && (x.addonNames || [sourceName(x)]).includes(sourceName(s)))
      .filter(x => parseResolutionHeight(x.resolutionLabel || x.quality || x.title || '') > 0 && parseResolutionHeight(x.resolutionLabel || x.quality || x.title || '') !== native)
      .sort((a, b) => healthRank(b) - healthRank(a) || (b.matchScore || 0) - (a.matchScore || 0) || (b.seeders || 0) - (a.seeders || 0))
      .slice(0, 6);
    const linkedRows = linked.map(x => {
      const h = parseResolutionHeight(x.resolutionLabel || x.quality || x.title || '');
      return row(`<span><b>${qualityFull(h)}</b><small>${esc(sourceName(x))} · ${healthText(x)}</small></span>`, false, `data-act="source-pick" data-i="${streams.indexOf(x)}"`);
    });
    return section('RESOLUTION') + rows.join('')
      + (linkedRows.length ? section('OTHER SERVER QUALITIES') + linkedRows.join('') : '');
  }
  function renderSpeed() {
    return section('PLAYBACK SPEED') + [0.5, 0.75, 1, 1.25, 1.5, 2].map(r =>
      row(`<span><b>${r === 1 ? '1.0x (Normal)' : r + 'x'}</b></span>${tick(state.speed === r)}`, state.speed === r, `data-act="speed-opt" data-r="${r}"`)).join('');
  }
  function renderSleep() {
    const opts = [['off', 'Off'], ['15', '15 minutes'], ['30', '30 minutes'], ['45', '45 minutes'], ['60', '60 minutes'], ['episode', 'End of episode']];
    return section('SLEEP TIMER') + opts.map(([v, l]) => row(`<span><b>${l}</b>${state.sleep === v && state.sleepUntil ? `<small>${Math.max(0, Math.ceil((state.sleepUntil - Date.now()) / 60000))}m remaining</small>` : ''}</span>${tick(state.sleep === v)}`, state.sleep === v, `data-act="sleep-opt" data-v="${v}"`)).join('');
  }
  function renderEpisodes() {
    if (!opts.onNext && !opts.onPrev) return `<p class="pv-hint">Episode navigation is not available for this title.</p>`;
    return section('EPISODES')
      + (opts.onPrev ? row(`<span><b>Previous Episode</b><small>Play the previous episode</small></span>`, false, 'data-act="prev"') : '')
      + row(`<span><b>Current Episode</b><small>${esc(opts.subtitle || opts.title || '')}</small></span>`, true, 'data-act="close-panel"')
      + (opts.onNext ? row(`<span><b>Next Episode</b><small>Play the next episode</small></span>`, false, 'data-act="next"') : '');
  }
  function renderSettings() {
    const seeks = [5, 10, 15, 30];
    const boosts = [['off', 'Off'], ['low', 'Low'], ['medium', 'Medium'], ['high', 'High']];
    return section('PLAYBACK PREFERENCES')
      + `<div class="pv-label">Double Tap Seek Interval<small>Number of seconds to skip on double tap</small></div><div class="pv-seg">${seeks.map(r => `<button class="${state.seekInterval === r ? 'on' : ''}" data-act="seek-int" data-r="${r}">${r}s</button>`).join('')}</div>
         <button class="pv-opt" data-act="smart-failover"><span><b>Smart Source Failover</b><small>Automatically switches to backup server if current stream stalls</small></span><em>${state.smartFailover ? 'On' : 'Off'}</em></button>
         ${section('CONTROLS & DISPLAY')}
         <button class="pv-opt" data-act="lock-gestures"><span><b>Lock Screen Gestures</b><small>Disables on-screen taps and gestures</small></span><em>${state.locked ? 'Locked' : 'Off'}</em></button>
         <button class="pv-opt" data-act="sleep"><span><b>Sleep Timer</b><small>Schedule playback shutdown</small></span>${icon('chevron', 18)}</button>
         ${section('AUDIO ENHANCEMENTS')}
         <div class="pv-label">Dialogue Clarity Boost<small>Enhances vocal frequencies for clearer speech</small></div><div class="pv-seg">${boosts.map(([v, l]) => `<button class="${state.dialogueBoost === v ? 'on' : ''}" data-act="dialogue-opt" data-v="${v}">${l}</button>`).join('')}</div>
         <button class="pv-opt" data-act="drc"><span><b>Night Mode DRC</b><small>Normalizes sudden loud sound effects</small></span><em>${state.nightDrc ? 'On' : 'Off'}</em></button>`;
  }
  function renderInfo() {
    const s = streams[state.i];
    const info = [
      ['Source', sourceName(s)], ['Details', sourceDetail(s)], ['Resolution', qualityLabel(parseResolutionHeight(s?.resolutionLabel || s?.quality || s?.title || ''))],
      ['Transport', s && isTorrent(s) ? 'P2P · WebTorrent' : 'HTTP / HLS'], ['Health', s ? healthText(s) : 'Unknown'], ['Preferred quality', opts.preferredQuality || '1080p']
    ];
    return section('STREAM INFO') + info.map(([k, val]) => `<div class="pv-kv"><span>${esc(k)}</span><b>${esc(val || '—')}</b></div>`).join('');
  }
  function renderPanel() {
    q('[data-ptitle]').textContent = panelTitles[state.panel] || 'Options';
    const body = q('[data-pbody]');
    const html = {
      sources: renderSources, audio: renderAudio, subtitles: renderSubtitles, quality: renderQuality,
      speed: renderSpeed, settings: renderSettings, sleep: renderSleep, episodes: renderEpisodes, info: renderInfo
    }[state.panel];
    body.innerHTML = html ? html() : '';
    hydrateIcons(body);
    syncControls();
  }

  function onPick(d) {
    const a = d.act || d.pick;
    if (a === 'source-pick') {
      const i = +d.i;
      clearTimeout(fastStartTimer);
      state.explicit = true; state.retries = 0;
      failed.delete(streams[i]?.id);
      if (streams[i]) streams[i].health = null;
      seekTo = v.currentTime || seekTo;
      load(i, seekTo); togglePanel(null);
    } else if (a === 'audio-track') selectAudio(d.id);
    else if (a === 'sub-track') selectSubtitle(d.id);
    else if (a === 'quality-level') {
      state.quality = d.q;
      if (hls) {
        const l = state.levels.find(x => x.label === d.q);
        hls.currentLevel = d.q === 'auto' ? -1 : (l ? l.i : -1);
      }
      toast(`Quality: ${d.q}`); updateQualityPill();
      if (state.panel === 'quality') renderPanel();
    } else if (a === 'speed-opt') {
      state.speed = +d.r; v.playbackRate = state.speed;
      q('[data-speedlabel]').textContent = state.speed === 1 ? 'Speed' : `${state.speed}x`;
      toast(`Speed: ${state.speed}x`);
      if (state.panel === 'speed') renderPanel();
    } else if (a === 'sleep-opt') {
      if (d.v === 'off') { state.sleep = 'off'; state.sleepUntil = 0; toast('Sleep timer turned off'); }
      else if (d.v === 'episode') { state.sleep = 'episode'; state.sleepUntil = 0; toast('Playback will stop at end of episode'); }
      else { state.sleep = d.v; state.sleepUntil = Date.now() + (+d.v * 60_000); toast(`Sleep timer set for ${d.v} minutes`); }
      if (state.panel === 'sleep') renderPanel();
      syncControls();
    } else if (a === 'prefer-audio') {
      state.preferredAudio = d.v || '';
      if (state.preferredAudio) {
        const wanted = state.preferredAudio.toLowerCase();
        const match = state.audioTracks.find(t => t.id !== 'auto'
          && ((t.lang || '').toLowerCase() === wanted || (t.label || '').toLowerCase().includes(wanted)));
        if (match) selectAudio(match.id);
        else toast(`Preferred language: ${wanted.toUpperCase()} — waiting for a matching source`);
      } else {
        state.activeAudio = 'auto';
        toast('Preferred language: Auto');
      }
      renderPanel();
    } else if (a === 'dialogue-opt') {
      state.dialogueBoost = d.v;
      toast(`Dialogue Boost: ${d.v}`);
      if (state.panel === 'audio' || state.panel === 'settings') renderPanel();
    } else if (a === 'drc') {
      state.nightDrc = !state.nightDrc;
      toast(state.nightDrc ? 'Night Mode DRC: On (Dialogue boosted, spikes limited)' : 'Night Mode DRC: Off');
      renderPanel();
    } else if (a === 'seek-int') { state.seekInterval = +d.r; renderPanel(); }
    else if (a === 'smart-failover') { state.smartFailover = !state.smartFailover; renderPanel(); }
    else if (a === 'source-filter') { state.sourceCategory = d.v; renderPanel(); }
    else if (a === 'sub-offset') {
      state.subOffset = +d.d === 0 ? 0 : Math.max(-30000, Math.min(30000, state.subOffset + (+d.d)));
      if (state.activeSub !== 'off') selectSubtitle(state.activeSub);
      else renderPanel();
    } else if (a === 'subsize') {
      state.subSize = Math.max(12, Math.min(36, state.subSize + (+d.d)));
      applyCueStyles(); renderPanel();
    } else if (a === 'subbg') { state.subBg = !state.subBg; applyCueStyles(); renderPanel(); }
  }

  root.addEventListener('click', ev => {
    const b = ev.target.closest('[data-act],[data-pick]');
    if (!b) {
      unmuteAuto();
      if (state.locked && !ev.target.closest('[data-unlock]')) unlock.hidden = false;
      return;
    }
    const d = { ...b.dataset };
    const a = d.act || d.pick;
    // Handle play first so a muted-autoplay click enables sound instead of
    // being unmuted too early and then pausing.
    if (a === 'play') { togglePlay(true); showControls(); return; }
    unmuteAuto();
    if (d.pick || ['source-pick', 'audio-track', 'sub-track', 'quality-level', 'speed-opt', 'sleep-opt', 'prefer-audio', 'dialogue-opt', 'drc', 'seek-int', 'smart-failover', 'source-filter', 'sub-offset', 'subsize', 'subbg'].includes(a)) {
      onPick(d); showControls(); return;
    }
    if (a === 'back10') seek(-10);
    else if (a === 'fwd10') seek(10);
    else if (a === 'prev') { if (state.panel) togglePanel(null); opts.onPrev?.(); }
    else if (a === 'next') { if (state.panel) togglePanel(null); opts.onNext?.(); }
    else if (a === 'back') opts.onBack ? opts.onBack() : history.back();
    else if (a === 'retry') {
      state.retries = 0; failed.delete(streams[state.i]?.id);
      if (streams[state.i]) streams[state.i].health = null;
      load(state.i, v.currentTime || seekTo);
    } else if (a === 'probe' || a === 'show-all-sources') {
      state.showAllSources = true; probeAndUpgrade(streams, streams.length, 3);
      toast('Checking all sources…'); if (state.panel === 'sources') renderPanel();
    } else if (a === 'toggle-unavailable') {
      state.showUnavailable = !state.showUnavailable;
      if (state.panel === 'sources') renderPanel();
    } else if (a === 'sources') {
      if (streams.length) togglePanel('sources');
      else opts.onNoSources ? opts.onNoSources() : (location.hash = '#/settings');
    } else if (['audio', 'subtitles', 'quality', 'sources', 'episodes', 'settings', 'sleep', 'info', 'speed'].includes(a)) togglePanel(a);
    else if (a === 'close-panel') togglePanel(null);
    else if (a === 'dock-expand') { state.dockExpanded = !state.dockExpanded; syncControls(); }
    else if (a === 'speed-toggle') cycleAcc('speed');
    else if (a === 'toggle-time') { showRemaining = !showRemaining; updateTime(); }
    else if (a === 'pip') v.requestPictureInPicture?.().catch(() => toast('Picture-in-picture unavailable'));
    else if (a === 'fs') toggleFullscreen();
    else if (a === 'lock' || a === 'lock-gestures') {
      state.locked = true; root.classList.add('pv-locked'); unlock.hidden = false; syncControls();
      if (state.panel) togglePanel(null);
    } else if (a === 'unlock') {
      state.locked = false; root.classList.remove('pv-locked'); unlock.hidden = true; syncControls(); showControls();
    } else if (a === 'cast') v.remote?.prompt?.().catch(() => toast('No cast devices found'));
    else if (a === 'external') {
      const s = streams[state.i];
      if (s?.url) window.open(s.url, '_blank', 'noopener,noreferrer');
      else toast('Video source not loaded yet');
    } else if (a === 'reset') { seekTo = 0; load(state.i, 0); }
    showControls();
  });
  root.addEventListener('change', ev => {
    if (ev.target.matches('[data-sort]')) { state.sourceSort = ev.target.value; renderPanel(); }
  });
  root.addEventListener('input', ev => {
    const vol = ev.target.closest('[data-vol]');
    if (vol) {
      state.volume = +vol.value; v.volume = state.volume;
      state.muted = state.volume === 0; v.muted = state.muted;
    }
  });
  // Scrubber: press-and-drag with expanding track/knob and a time + offset badge.
  const scrubBadge = q('.pv-scrub');
  const scrubAt = e => { const r = track.getBoundingClientRect(); return Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)); };
  const scrubPaint = (f, e) => {
    const d = v.duration || 0, t = f * d, delta = t - v.currentTime;
    q('.pv-played').style.width = f * 100 + '%'; q('.pv-thumb').style.left = f * 100 + '%';
    curEl.textContent = fmt(t);
    scrubBadge.hidden = false;
    scrubBadge.querySelector('b').textContent = fmt(t);
    scrubBadge.querySelector('small').textContent = `${delta < 0 ? '-' : '+'}${fmt(Math.abs(delta))}`;
    const r = root.getBoundingClientRect();
    scrubBadge.style.left = Math.max(48, Math.min(r.width - 48, e.clientX - r.left)) + 'px';
  };
  track.addEventListener('pointerdown', e => {
    if (!Number.isFinite(v.duration)) return;
    scrubbing = true; track.classList.add('drag'); track.setPointerCapture(e.pointerId);
    clearTimeout(hideTimer); scrubPaint(scrubAt(e), e);
  });
  track.addEventListener('pointermove', e => { if (scrubbing) scrubPaint(scrubAt(e), e); });
  const scrubEnd = e => {
    if (!scrubbing) return;
    scrubbing = false; track.classList.remove('drag'); scrubBadge.hidden = true;
    if (e.type !== 'pointercancel') v.currentTime = scrubAt(e) * v.duration;
    updateTime(); showControls();
  };
  track.addEventListener('pointerup', scrubEnd);
  track.addEventListener('pointercancel', scrubEnd);

  // Euthopiar gestures: tap = controls, double-tap = seek (taps within 700ms accumulate),
  // hold = 2X, vertical drag = brightness (left half) / volume (right half).
  const ripples = { l: q('.pv-ripple.l'), r: q('.pv-ripple.r') };
  const sliders = { l: q('.pv-slider.l'), r: q('.pv-slider.r') };
  const pill2x = q('.pv-pill2x');
  const BRI_MIN = 0.3, BRI_SPAN = 1.1;
  let tapSide = null, tapAcc = 0, accTimer, rippleTimer, sliderTimer, suppressClick = false;
  let gDown = false, gMode = null, gX = 0, gY = 0, gSide = 'r', gStart = 0;
  const sideOf = e => (e.clientX - root.getBoundingClientRect().left) < root.clientWidth / 2 ? 'l' : 'r';
  function rippleStep(side) {
    tapAcc += state.seekInterval;
    seek(side === 'l' ? -state.seekInterval : state.seekInterval, true);
    const el = ripples[side], other = ripples[side === 'l' ? 'r' : 'l'];
    other.hidden = true;
    el.querySelector('b').textContent = `${side === 'l' ? '-' : '+'}${tapAcc}s`;
    el.hidden = false; el.classList.remove('go'); void el.offsetWidth; el.classList.add('go');
    clearTimeout(rippleTimer); rippleTimer = setTimeout(() => { el.hidden = true; }, 650);
    clearTimeout(accTimer); accTimer = setTimeout(() => { tapSide = null; tapAcc = 0; }, 700);
  }
  v.addEventListener('click', e => {
    if (suppressClick) { suppressClick = false; return; }
    if (state.locked) { unlock.hidden = false; return; }
    const now = Date.now(), side = sideOf(e);
    if (tapSide && side === tapSide && now - lastTap < 700) { clearTimeout(tapTimer); lastTap = now; rippleStep(side); return; }
    if (now - lastTap < 300) { clearTimeout(tapTimer); lastTap = now; tapSide = side; tapAcc = 0; rippleStep(side); return; }
    lastTap = now; tapSide = null;
    tapTimer = setTimeout(() => { if (!gMode) toggleControls(); }, 300);
  });
  root.addEventListener('pointerdown', e => {
    if (state.locked || e.target !== v) return;
    gDown = true; gMode = null; gX = e.clientX; gY = e.clientY; gSide = sideOf(e);
    gStart = gSide === 'l' ? (state.brightness - BRI_MIN) / BRI_SPAN : v.muted ? 0 : state.volume;
    holdTimer = setTimeout(() => {
      if (gDown && gMode === null) { gMode = 'hold'; suppressClick = true; v.playbackRate = 2; pill2x.hidden = false; }
    }, 500);
  });
  const onPointerMove = e => {
    if (!gDown || destroyed) return;
    const dx = e.clientX - gX, dy = e.clientY - gY;
    if (gMode === null && Math.abs(dy) > 10 && Math.abs(dy) > Math.abs(dx)) { gMode = 'drag'; suppressClick = true; clearTimeout(holdTimer); clearTimeout(tapTimer); }
    if (gMode !== 'drag') return;
    const val = Math.max(0, Math.min(1, gStart + (gY - e.clientY) / (root.clientHeight * 0.8)));
    if (gSide === 'l') { state.brightness = BRI_MIN + val * BRI_SPAN; v.style.filter = `brightness(${state.brightness})`; }
    else { state.volume = val; v.volume = val; v.muted = val === 0; setEIcon(sliders.r.querySelector('[data-eicon]'), val === 0 ? 'volumeMute' : val < 0.5 ? 'volumeDown' : 'volumeHigh'); }
    const sl = sliders[gSide]; sl.hidden = false; sl.querySelector('i').style.height = val * 100 + '%';
    clearTimeout(sliderTimer);
  };
  window.addEventListener('pointermove', onPointerMove);
  const endDrag = () => {
    clearTimeout(holdTimer);
    if (gMode === 'hold') { v.playbackRate = state.speed; pill2x.hidden = true; }
    if (gMode === 'drag') { clearTimeout(sliderTimer); sliderTimer = setTimeout(() => { sliders.l.hidden = true; sliders.r.hidden = true; }, 600); }
    gDown = false; gMode = null;
    setTimeout(() => { suppressClick = false; }, 60);
  };
  window.addEventListener('pointerup', endDrag);
  window.addEventListener('pointercancel', endDrag);

  v.addEventListener('play', () => { hideError(); state.retries = 0; if (!continuousStart) continuousStart = Date.now(); updatePlayIcon(); showControls(); });
  v.addEventListener('pause', () => { updatePlayIcon(); showControls(); });
  function armStallWatchdog() {
    clearTimeout(stallTimer);
    if (v.paused) return;
    const cur = streams[state.i];
    const torrent = cur && isTorrent(cur);
    const startup = !videoFrameRendered;
    const is4k = parseResolutionHeight(cur?.resolutionLabel || cur?.quality || '') >= 2160;
    const sequential = /\/api\/(proxy|transcode)\//.test(String(cur?.url || ''));
    const live = Boolean(opts.isLive);
    let grace = live && startup ? 10_000 : torrent ? 14_000 : is4k && startup ? 25_000 : startup ? 15_000 : sequential ? 15_000 : 5_000;
    const maxGrace = live && startup ? 15_000 : torrent ? 40_000 : sequential ? 35_000 : is4k && startup ? 40_000 : is4k ? 20_000 : startup ? 30_000 : 15_000;
    const started = Date.now(), at = v.currentTime;
    let lastBuffered = v.buffered.length ? v.buffered.end(v.buffered.length - 1) : 0;
    const tick = async () => {
      if (destroyed || v.paused || v.readyState >= 3 || v.currentTime > at + 0.1) return;
      const elapsed = Date.now() - started;
      const buffered = v.buffered.length ? v.buffered.end(v.buffered.length - 1) : 0;
      const grew = buffered > lastBuffered + 0.25;
      lastBuffered = Math.max(lastBuffered, buffered);
      if (!torrent && (startup || sequential) && elapsed >= 6500 && buffered <= 0.25) { fail('No data received from source'); return; }
      if (torrent) {
        try {
          const j = await (await fetch(apiUrl(`/api/torrent/status?m=${encodeURIComponent(cur.magnet || cur.url)}`))).json();
          if ((Number(j.speed) || 0) > 50 * 1024 || (Number(j.progress) || 0) > 0 || Number(j.peers || 0) > 0) grace = Math.min(maxGrace, grace + 3000);
        } catch {}
      } else if (grew && (startup || sequential)) grace = Math.min(maxGrace, grace + 3000);
      else if (grew && buffered - at > 0.5) grace = Math.min(maxGrace, grace + 3000);
      if (elapsed >= grace) { fail('Buffering stalled'); return; }
      stallTimer = setTimeout(tick, 1000);
    };
    stallTimer = setTimeout(tick, 1000);
  }
  v.addEventListener('waiting', () => {
    // Live players ignore brief underruns instead of flashing a spinner.
    clearTimeout(waitTimer);
    waitTimer = setTimeout(() => { if (!destroyed && v.readyState < 3) showSpinner(true, 'Buffering…'); }, 400);
    armStallWatchdog();
  });
  v.addEventListener('playing', () => {
    clearTimeout(waitTimer);
    showSpinner(false); clearTimeout(stallTimer); updatePlayIcon();
    videoFrameRendered = true;
    continuousStart = Date.now();
    if (deferredProbe || streams.length <= 8) return;
    deferredProbe = true;
    probeAndUpgrade(streams.slice(8), streams.length, 3);
  });
  v.addEventListener('canplay', () => { clearTimeout(waitTimer); showSpinner(false); });
  v.addEventListener('timeupdate', () => {
    updateTime(); updateNextCard();
    // Clear a failover notice as soon as the replacement source is genuinely
    // playing; otherwise "Switching · ..." can linger after recovery.
    if (switchingPill && !state.switching && !v.paused && v.currentTime >= switchPillBase + 1) {
      switchingPill = false; clearTimeout(showPill.t); pill.hidden = true;
    }
    if (Date.now() - lastBandwidthTick >= 1000) { lastBandwidthTick = Date.now(); trackBandwidthHealth(); }
    if (state.sleep !== 'off') {
      if (state.sleep === 'episode') { /* handled on ended */ }
      else if (Date.now() >= state.sleepUntil) { v.pause(); state.sleep = 'off'; toast('Bedtime sleep timer: playback paused'); syncControls(); }
    }
    if (Number.isFinite(v.duration) && Date.now() - lastSave > 5000) {
      lastSave = Date.now(); opts.onProgress?.({ t: v.currentTime, d: displayDuration() });
    }
  });
  v.addEventListener('progress', updateTime);
  v.addEventListener('durationchange', updateTime);
  v.addEventListener('loadedmetadata', () => {
    const s = streams[state.i];
    if (isHls(s) || isDash(s)) return ready();
    ready();
    // Android's honeypot guard: a 1–95s "movie" is almost always a preview or
    // ad stub. Fail over instead of letting it play as the whole episode.
    const d = realDuration();
    if (state.smartFailover && !state.explicit && d >= 1 && d <= 95 && s) {
      failed.add(s.id); s.health = 'UNWATCHABLE';
      const nxt = failoverCandidate();
      if (nxt && state.retries < 12) {
        state.retries++;
        state.switching = true;
        showPill(`Short clip detected · ${sourceName(nxt)}`);
        clearTimeout(switchTimer);
        switchTimer = setTimeout(() => { state.switching = false; load(streams.indexOf(nxt), 0); }, 600);
      }
    }
  });
  v.addEventListener('error', () => fail('Source failed to load'));
  v.addEventListener('ended', () => {
    nextBox.hidden = true;
    if (state.sleep === 'episode') { v.pause(); state.sleep = 'off'; toast('Playback stopped at end of episode'); syncControls(); }
    opts.onEnded?.(); opts.onNext?.();
  });

  function updateNextCard() {
    const d = displayDuration();
    if (!opts.onNext || !d) return;
    // Use the real runtime, never the growing HLS playlist length, so the card
    // cannot pop up at "Up next in 146s" while chunks are still being produced.
    const left = Math.ceil(d - v.currentTime);
    if (left > 0 && left <= 10 && !state.nextShown) { state.nextShown = true; nextBox.hidden = false; }
    if (!nextBox.hidden) {
      q('[data-nexttime]').textContent = `Up next in ${Math.max(0, left)}s`;
      if (left <= 0) nextBox.hidden = true;
    }
  }
  function onKey(e) {
    if (destroyed || !root.isConnected || /INPUT|TEXTAREA|SELECT/.test(e.target.tagName)) return;
    if (state.locked) { unlock.hidden = false; return; }
    if (e.key === ' ') { e.preventDefault(); togglePlay(true); }
    else if (e.key === 'ArrowRight') { e.preventDefault(); seek(state.seekInterval); }
    else if (e.key === 'ArrowLeft') { e.preventDefault(); seek(-state.seekInterval); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); unmuteAuto(); state.volume = Math.min(1, v.volume + 0.1); v.volume = state.volume; state.muted = false; v.muted = false; }
    else if (e.key === 'ArrowDown') { e.preventDefault(); state.volume = Math.max(0, v.volume - 0.1); v.volume = state.volume; }
    else if (e.key === 'f') toggleFullscreen();
    else if (e.key === 'm') { v.muted = !v.muted; state.muted = v.muted; showHud(v.muted ? 'volumeMute' : 'volumeHigh', v.muted ? 'MUTED' : `${Math.round(v.volume * 100)}%`); }
    else if (e.key === 'n') opts.onNext?.();
    else if (e.key === 'a') togglePanel('audio');
    else if (e.key === 's') togglePanel('subtitles');
    else if (e.key === 'q') togglePanel('quality');
    else if (/^[0-9]$/.test(e.key) && Number.isFinite(v.duration)) v.currentTime = v.duration * (+e.key / 10);
    else if (e.key === 'Escape' && (document.fullscreenElement === stage || stage.classList.contains('pv-force-fullscreen'))) toggleFullscreen();
    else if (e.key === 'Escape' && state.panel) togglePanel(null);
    if (e.key !== ' ') unmuteAuto();
    showControls();
  }
  document.addEventListener('keydown', onKey);
  const onFullscreenChange = () => syncFullscreen();
  document.addEventListener('fullscreenchange', onFullscreenChange);
  const onOnline = () => {
    if (destroyed || !failed.size) return;
    failed.clear();
    for (const s of streams) if (s.health === 'UNWATCHABLE' && s.ok !== false) s.health = null;
    showNotice('Network restored — rechecking sources');
    probeAndUpgrade(streams, streams.length, 3);
    if (!errorBox.hidden && streams[state.i]) { hideError(); load(state.i, v.currentTime || seekTo); }
  };
  window.addEventListener('online', onOnline);

  function addStreams(list) {
    if (destroyed || !Array.isArray(list) || !list.length) return;
    const seen = new Set(allStreams.filter(x => x?.url).map(x => x._key || x.url));
    const fresh = [];
    for (const x of list) {
      if (!x?.url) continue;
      const key = x._key || x.url;
      if (seen.has(key)) continue;
      seen.add(key); allStreams.push(x); fresh.push(x);
    }
    if (!fresh.length && streams.length) return;
    const currentId = streams[state.i]?.id;
    const previous = new Map(streams.map(x => [x.id, x]));
    streams = rankStreams();
    for (const s of streams) {
      const old = previous.get(s.id);
      if (old) Object.assign(s, { health: old.health, ms: old.ms, ok: old.ok, status: old.status, type: old.type });
    }
    unavailable = allStreams.filter(x => !x || !x.url);
    state.i = Math.max(0, streams.findIndex(x => x.id === currentId));
    if (!started) {
      showSpinner(false);
      if (streams.length) { hideError(); start(); }
      return;
    }
    if (state.panel === 'sources') renderPanel();
    if (fresh.length) {
      const freshKeys = new Set(fresh.map(x => x._key || x.url));
      const targets = streams.filter(s => freshKeys.has(s._key || s.url));
      // Start as soon as any fresh source is confirmed, instead of waiting for
      // all eight probes (anime providers can be slow to first byte).
      probeTop(targets, 8, 3, () => {
        if (state.panel === 'sources') renderPanel();
        tryFastStart();
      }, probedCache).then(() => { tryFastStart(); maybeUpgrade(); });
    }
    if (!errorBox.hidden && streams[state.i] && !failed.has(streams[state.i].id)) {
      hideError(); load(state.i, v.currentTime || seekTo);
    }
  }

  return {
    addStreams,
    setExternalSubtitles(list) {
      externalSubs = (list || []).filter(x => x && x.url).map((x, i) => ({ id: `ext-${i}`, label: x.label || x.lang || `External ${i + 1}`, lang: x.lang || '', url: x.url }));
      collectSubs();
      if (state.panel === 'subtitles') renderPanel();
    },
    addSubtitles(list) {
      state.subs.push(...(list || []).filter(x => x && x.url).map((x, i) => ({ ...x, id: `extra-${i}`, label: x.label || x.lang || `Track ${i + 1}` })));
      if (state.panel === 'subtitles') renderPanel();
    },
    destroy() {
      destroyed = true;
      clearInterval(torrentTimer); clearTimeout(stallTimer); clearTimeout(hideTimer);
      clearTimeout(waitTimer); clearTimeout(switchTimer); clearTimeout(fastStartTimer); clearTimeout(hudTimer);
      clearTimeout(tapTimer); clearTimeout(holdTimer);
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('fullscreenchange', onFullscreenChange);
      window.removeEventListener('online', onOnline);
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('pointerup', endDrag);
      window.removeEventListener('pointercancel', endDrag);
      if (document.fullscreenElement === stage) document.exitFullscreen?.().catch(() => {});
      stage.classList.remove('pv-force-fullscreen');
      stopTranscode(activeTranscode); activeTranscode = null;
      clearEngine();
      root.innerHTML = '';
    }
  };
}
