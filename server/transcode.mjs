/* Browser-compatible HLS transcoding for sources Android players can read
   directly (MKV, HEVC, Dolby Vision, high-bitrate REMUX, torrent files).
   ffmpeg is streamed from the local proxy/torrent endpoints, then exposed as a
   master HLS playlist with every audio track so hls.js can switch languages. */
import { spawn } from 'node:child_process';
import { createRequire } from 'node:module';
import { randomUUID } from 'node:crypto';
import { createReadStream } from 'node:fs';
import { mkdir, mkdtemp, readFile, readdir, rm, stat } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const require = createRequire(import.meta.url);
const FFMPEG = (() => { try { return require('ffmpeg-static'); } catch { return null; } })();
const sessions = new Map();
const MAX_SESSIONS = 3;
const IDLE_TTL = 10 * 60_000;

function json(res, status, body) {
  const data = JSON.stringify(body);
  res.statusCode = status;
  res.setHeader('Content-Type', 'application/json; charset=utf-8');
  res.setHeader('Access-Control-Allow-Origin', '*');
  res.setHeader('Cache-Control', 'no-store');
  res.end(data);
}

function safeInput(raw, origin) {
  const u = new URL(String(raw || ''), origin);
  if (u.protocol !== 'http:') throw new Error('Only local proxy streams can be transcoded');
  const local = new URL(origin);
  if (u.hostname !== local.hostname || u.port !== local.port) throw new Error('Only local proxy streams can be transcoded');
  if (!/^\/api\/(proxy\/|torrent\/stream$)/.test(u.pathname)) throw new Error('Unsupported transcode input');
  return u.toString();
}

/* ffmpeg itself is the demuxer/ffprobe here: asking it for input info without an
   output prints the stream table, which gives us exact audio languages. */
function probeStreams(input, timeout = 30_000) {
  return new Promise((resolve, reject) => {
    const child = spawn(FFMPEG, ['-hide_banner', '-i', input], { stdio: ['ignore', 'ignore', 'pipe'] });
    let log = '';
    let done = false;
    const finish = (err, value) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      try { child.kill('SIGKILL'); } catch {}
      err ? reject(err) : resolve(value);
    };
    const timer = setTimeout(() => finish(new Error('Stream metadata timed out')), timeout);
    child.stderr.on('data', chunk => { log = (log + chunk.toString()).slice(-20_000); });
    child.on('close', () => {
      const lines = log.split(/\r?\n/);
      const audio = lines.map(line => {
        const m = /Stream #0:(\d+)(?:\[[^\]]+\])?(?:\(([a-z]{2,3})\))?: Audio:\s*([^,]+)/i.exec(line);
        if (!m) return null;
        return { index: +m[1], lang: (m[2] || 'und').toLowerCase(), codec: m[3].trim(), label: /\(default\)/i.test(line) ? 'default' : '' };
      }).filter(Boolean);
      if (!audio.length && !/Stream #0:\d+.*Video:/i.test(log)) return finish(new Error(`No playable streams found: ${log.slice(-1200)}`));
      // The growing HLS playlist makes <video>.duration grow one 2s chunk at a
      // time. Capture the real media duration here so the UI can show the true
      // runtime and count down to the actual end of the episode.
      const dm = /Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)/i.exec(log);
      const duration = dm ? ((+dm[1] * 3600) + (+dm[2] * 60) + (+dm[3])) : 0;
      finish(null, { audio, duration, log });
    });
    child.on('error', err => finish(err));
  });
}

function varName(s, i) {
  const lang = /^[a-z]{2,3}$/i.test(s.lang || '') ? s.lang.toUpperCase() : `TRACK${i + 1}`;
  return `${lang}${i + 1}`;
}

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));

/* ffmpeg diagnostics are only useful if we surface them where the failure
   happens, including spawn failures and signal termination. */
function exited(child) {
  if (child.spawnError) return `Transcoder failed to start: ${child.spawnError.message}`;
  if (child.exitCode != null) return `Transcoder exited (${child.exitCode})`;
  if (child.signalCode) return `Transcoder killed (${child.signalCode})`;
  return null;
}

function withLog(err, log) {
  const detail = String(log || '').trim().slice(-2000);
  return detail ? `${String(err?.message || err)} — ffmpeg: ${detail}` : String(err?.message || err);
}

async function waitForFiles(files, child, timeout = 45_000) {
  const started = Date.now();
  while (Date.now() - started < timeout) {
    const dead = exited(child);
    if (dead) throw new Error(dead);
    let ready = true;
    for (const f of files) {
      try { if (!(await stat(f)).size) { ready = false; break; } }
      catch { ready = false; break; }
    }
    if (ready) return;
    await sleep(150);
  }
  throw new Error(`Timed out waiting for HLS playlists: ${files.join(', ')}`);
}

async function hasSegment(dir, variantDirs) {
  for (const name of variantDirs) {
    let entries;
    try { entries = await readdir(join(dir, name)); } catch { continue; }
    if (entries.some(f => /^seg\d+\.ts$/i.test(f))) return true;
  }
  return false;
}

async function playlistHasSegment(file) {
  const body = await readFile(file, 'utf8').catch(() => '');
  return /#EXTINF/.test(body) && /^[^\s#][^\n]*\.ts\s*$/m.test(body);
}

function killSession(session) {
  try { session.child?.kill('SIGKILL'); } catch {}
  sessions.delete(session.token);
  const dir = session.dir;
  setTimeout(() => { rm(dir, { recursive: true, force: true }).catch(() => {}); }, 5000);
}

function prune() {
  const now = Date.now();
  for (const session of sessions.values()) if (now - session.touch > IDLE_TTL) killSession(session);
  while (sessions.size > MAX_SESSIONS) killSession(sessions.values().next().value);
}

async function startSession(req, res, url) {
  if (!FFMPEG) return json(res, 501, { error: 'ffmpeg is not available' });

  const origin = `${req.headers['x-forwarded-proto'] || 'http'}://${req.headers.host || 'localhost:5173'}`;
  let input;
  try { input = safeInput(url.searchParams.get('u'), origin); }
  catch (err) { return json(res, 400, { error: String(err.message || err) }); }

  let meta;
  try { meta = await probeStreams(input); }
  catch (err) { return json(res, 502, { error: String(err.message || err) }); }

  const wantedHeight = Number(url.searchParams.get('h')) || 1080;
  const height = Math.round(Math.max(360, Math.min(1080, wantedHeight)) / 2) * 2;
  const token = randomUUID();
  let dir;
  try { dir = await mkdtemp(join(tmpdir(), 'movio-xc-')); }
  catch (err) { return json(res, 500, { error: String(err.message || err) }); }

  // ffmpeg writes the path it is given into the playlists. On Windows, node's
  // join() produces backslashes, which hls.js treats as invalid URI escapes and
  // reports levelParsingError, so always hand ffmpeg forward-slash paths.
  const root = dir.replace(/\\/g, '/');
  const master = `${root}/master.m3u8`;
  const audio = meta.audio;
  const videoName = 'video';
  const videoDir = `v${videoName}`;
  const audioNames = audio.map((a, i) => varName(a, i));
  const variantDirs = [videoDir, ...audioNames.map(n => `v${n}`)];
  const videoPlaylist = `${root}/${videoDir}/index.m3u8`;

  /* ffmpeg expands %v itself (vvideo, vENG1, ...); pre-create those exact
     directories instead of the old, unused v0 placeholder. */
  try {
    for (const name of variantDirs) await mkdir(join(dir, name), { recursive: true });
  } catch (err) {
    await rm(dir, { recursive: true, force: true }).catch(() => {});
    return json(res, 500, { error: String(err.message || err) });
  }

  const maps = ['-map', '0:v:0'];
  audio.forEach((_, i) => maps.push('-map', `0:a:${i}`));
  const baseArgs = [
    '-hide_banner', '-loglevel', 'warning', '-nostdin',
    '-i', input,
    '-sn', '-dn', ...maps,
    '-c:v', 'libx264', '-preset', 'ultrafast', '-crf', '23',
    '-vf', `scale=-2:${height}`,
    '-pix_fmt', 'yuv420p', '-g', '60', '-keyint_min', '60', '-sc_threshold', '0'
  ];
  // Short segments are what make HLS start like a live stream: the player can
  // show the first frame after ~2s instead of waiting for a 4s chunk.
  const hlsArgs = ['-f', 'hls', '-hls_time', '2', '-hls_list_size', '0', '-hls_flags', 'independent_segments'];

  let args;
  let hlsUrl;
  if (audio.length) {
    const variants = [
      `v:0,agroup:audio,name:${videoName},default:yes`,
      ...audio.map((a, i) => `a:${i},agroup:audio,name:${audioNames[i]},language:${/^[a-z]{2,3}$/i.test(a.lang) ? a.lang : 'und'}${i === 0 ? ',default:yes' : ''}`)
    ].join(' ');
    args = [
      ...baseArgs,
      '-c:a', 'aac', '-b:a', '128k', '-ac', '2',
      '-var_stream_map', variants,
      '-master_pl_name', 'master.m3u8',
      ...hlsArgs,
      '-hls_segment_filename', `${root}/v%v/seg%06d.ts`,
      `${root}/v%v/index.m3u8`
    ];
    hlsUrl = `/api/transcode/${token}/master.m3u8`;
  } else {
    args = [
      ...baseArgs,
      '-an',
      ...hlsArgs,
      '-hls_segment_filename', `${root}/${videoDir}/seg%06d.ts`,
      videoPlaylist
    ];
    hlsUrl = `/api/transcode/${token}/${videoDir}/index.m3u8`;
  }

  const child = spawn(FFMPEG, args, { stdio: ['ignore', 'ignore', 'pipe'] });
  child.spawnError = null;
  child.on('error', err => { child.spawnError = err; });
  let log = '';
  child.stderr.on('data', chunk => { log = (log + chunk.toString()).slice(-8000); });
  const session = { token, dir, child, input, touch: Date.now(), audio, log: () => log };
  child.on('exit', code => { session.exitCode = code; });
  sessions.set(token, session);
  prune();

  try {
    /* With %v the video rendition lives in vvideo, not in the first audio
       rendition; the master playlist only exists in multi-variant mode. */
    await waitForFiles(audio.length ? [master, videoPlaylist] : [videoPlaylist], child);

    let ready = false;
    const started = Date.now();
    while (Date.now() - started < 30_000) {
      const dead = exited(child);
      if (dead) throw new Error(dead);
      if ((await playlistHasSegment(videoPlaylist)) && (await hasSegment(dir, variantDirs))) { ready = true; break; }
      await sleep(150);
    }
    if (!ready) throw new Error('Timed out waiting for the first HLS segment');

    session.touch = Date.now();
    return json(res, 200, {
      token,
      hlsUrl,
      duration: meta.duration || 0,
      audio: audio.map((a, i) => ({ index: i, lang: a.lang, codec: a.codec, label: varName(a, i) })),
      statusUrl: `/api/transcode/status?token=${token}`
    });
  } catch (err) {
    killSession(session);
    return json(res, 502, { error: withLog(err, log), detail: log.slice(-2000) });
  }
}

async function serveFile(res, file, type, session) {
  try {
    const info = await stat(file);
    session.touch = Date.now();
    res.statusCode = 200;
    res.setHeader('Content-Type', type);
    res.setHeader('Content-Length', info.size);
    res.setHeader('Accept-Ranges', 'bytes');
    res.setHeader('Cache-Control', 'no-store');
    res.setHeader('Access-Control-Allow-Origin', '*');
    const stream = createReadStream(file);
    stream.on('error', () => { if (!res.writableEnded) res.destroy(); });
    res.on('close', () => { if (!res.writableEnded) stream.destroy(); });
    stream.pipe(res);
  } catch {
    json(res, 404, { error: 'Transcode file is not ready' });
  }
}

export async function handleTranscode(req, res, url) {
  if (url.pathname === '/api/transcode/start') return startSession(req, res, url);
  if (url.pathname === '/api/transcode/status') {
    const session = sessions.get(url.searchParams.get('token'));
    if (!session) return json(res, 200, { ready: false, error: 'Unknown session' });
    session.touch = Date.now();
    return json(res, 200, { ready: true, running: session.child.exitCode == null, audio: session.audio, log: session.log().slice(-500) });
  }
  if (url.pathname === '/api/transcode/stop') {
    const session = sessions.get(url.searchParams.get('token'));
    if (session) killSession(session);
    return json(res, 200, { stopped: true });
  }

  const m = /^\/api\/transcode\/([a-f0-9-]{36})\/(master\.m3u8|v[A-Za-z0-9_-]+\/index\.m3u8|v[A-Za-z0-9_-]+\/seg\d+\.ts)$/i.exec(url.pathname);
  if (!m) return json(res, 404, { error: 'Not found' });
  const session = sessions.get(m[1]);
  if (!session) return json(res, 404, { error: 'Unknown or expired transcode session' });
  const file = join(session.dir, m[2]);
  const type = m[2].endsWith('.m3u8') ? 'application/vnd.apple.mpegurl' : 'video/mp2t';
  return serveFile(res, file, type, session);
}

setInterval(prune, 60_000).unref?.();
