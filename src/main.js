import './style.css';
import './player.css';
import { DEFAULT_SOURCES } from '../sources.js';
import { apiUrl } from './api.js';
import { createPlayer } from './player.js';
import { showLoading, updateLoading, hideLoading } from './loader.js';
import { setIcon, hydrateIcons } from './icons.js';
/* Movio — ad-free movie/series/anime site. No ads, no trackers. All user data stays in localStorage. */
(() => {
'use strict';
const CINE = 'https://v3-cinemeta.strem.io';
const TMDB = 'https://api.themoviedb.org/3';
const $ = (s, r = document) => r.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const app = $('#app');

/* ---------- storage ---------- */
const load = (k, d) => { try { return JSON.parse(localStorage.getItem(k)) ?? d; } catch { return d; } };
const save = (k, v) => localStorage.setItem(k, JSON.stringify(v));
let settings = Object.assign({ tmdbKey: '', addons: [], size: 'balanced', quality: 'Auto', profiles: ['Main'], profile: 'Main', setup: false }, load('movio_settings', {}));
if (!Array.isArray(settings.addons)) settings.addons = [];
for (const s of DEFAULT_SOURCES) {
  const found = settings.addons.find(a => a.url === s.url);
  if (found) found.kind ||= s.kind;
  else settings.addons.push({ ...s });
}
const saveSettings = () => { save('movio_settings', settings); document.body.className = 'size-' + settings.size; };
const dkey = () => 'movio_data_' + settings.profile;
const data = () => Object.assign({ watchlist: [], playlists: {}, progress: {} }, load(dkey(), {}));
const saveData = d => save(dkey(), d);
// A series can have one progress row per episode. Legacy builds also wrote a
// duplicate summary row under the bare id; treat both as one title everywhere.
const latestProgress = (d, id) => (Object.entries(d.progress || {})
  .filter(([k]) => k === id || k.startsWith(`${id}:`))
  .map(([, p]) => p)
  .sort((a, b) => (b?.at || 0) - (a?.at || 0))[0]) || null;
saveSettings();

/* ---------- helpers ---------- */
const cache = new Map();
async function jget(url, ttl = 600000) {
  const c = cache.get(url);
  if (c && Date.now() - c.t < ttl) return c.v;
  const r = await fetch(url);
  if (!r.ok) throw new Error(r.status);
  const v = await r.json();
  cache.set(url, { t: Date.now(), v });
  return v;
}
function toast(m) { const t = $('#toast'); t.textContent = m; t.hidden = false; clearTimeout(toast.t); toast.t = setTimeout(() => t.hidden = true, 2200); }
const mini = m => ({ id: m.id, type: m.type, name: m.name, poster: m.poster, background: m.background, imdbRating: m.imdbRating, year: m.year || m.releaseInfo });
function modal(html, onclose) {
  const m = $('#modal'); m.innerHTML = `<div class="mbox">${html}</div>`; m.hidden = false;
  const close = () => { m.hidden = true; m.innerHTML = ''; onclose && onclose(); };
  m.onclick = e => { if (e.target === m) close(); };
  m.querySelectorAll('[data-close]').forEach(b => b.onclick = close);
  return { close, el: m };
}
const closeModal = () => { $('#modal').hidden = true; $('#modal').innerHTML = ''; };
const GENRES = ['Action','Adventure','Animation','Comedy','Crime','Documentary','Drama','Family','Fantasy','History','Horror','Mystery','Romance','Sci-Fi','Thriller','War','Western'];

/* Search engines return loose matches first (movie results before series), so
   "Farzi" could surface "Ek Farzi Love Story" before the actual 2023 series.
   Rank exact title matches first, then prefixes, then looser token matches. */
const normTitle = s => String(s || '').toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
function titleRelevance(m, text) {
  const q = normTitle(text), name = normTitle(m?.name || m?.title);
  if (!q || !name) return 0;
  if (name === q) return 1000;
  if (name.startsWith(q + ' ')) return 800;
  if (name.endsWith(' ' + q)) return 700;
  if (name.includes(q)) return 600;
  const words = q.split(' ').filter(w => w.length > 1);
  const hits = words.filter(w => name.split(' ').includes(w)).length;
  return hits ? (hits / words.length) * 400 - Math.abs(name.length - q.length) : 0;
}
function rankResults(list, text) {
  return list.map((m, i) => ({ m, i, score: titleRelevance(m, text) }))
    .sort((a, b) => b.score - a.score || a.i - b.i)
    .map(x => x.m);
}

/* ---------- catalog / meta (Stremio Cinemeta + optional TMDB) ---------- */
async function catalog(type, { genre, search, skip = 0, id = 'top' } = {}) {
  const extra = [genre && `genre=${encodeURIComponent(genre)}`, search && `search=${encodeURIComponent(search)}`, skip && `skip=${skip}`].filter(Boolean).join('&');
  const j = await jget(`${CINE}/catalog/${type}/${id}${extra ? '/' + extra : ''}.json`);
  return j.metas || [];
}
async function meta(type, id) { return (await jget(`${CINE}/meta/${type}/${id}.json`)).meta; }
// With a TMDB key, "Trending Today" uses TMDB's real daily trending; otherwise Cinemeta popularity.
async function trending(type) {
  if (settings.tmdbKey) {
    try {
      const t = type === 'movie' ? 'movie' : 'tv';
      const j = await jget(`${TMDB}/trending/${t}/day?api_key=${encodeURIComponent(settings.tmdbKey)}`);
      const out = [];
      for (const r of j.results.slice(0, 12)) {
        const ex = await jget(`${TMDB}/${t}/${r.id}/external_ids?api_key=${encodeURIComponent(settings.tmdbKey)}`);
        if (ex.imdb_id) out.push({ id: ex.imdb_id, type, name: r.title || r.name, poster: r.poster_path && 'https://image.tmdb.org/t/p/w500' + r.poster_path,
          background: r.backdrop_path && 'https://image.tmdb.org/t/p/w1280' + r.backdrop_path, imdbRating: r.vote_average ? r.vote_average.toFixed(1) : '', description: r.overview,
          year: (r.release_date || r.first_air_date || '').slice(0, 4) });
      }
      if (out.length) return out;
    } catch {}
  }
  return catalog(type);
}

/* ---------- cards ---------- */
function cardHTML(m, o = {}) {
  const pg = o.pg ? `<div class="pg" style="width:${Math.min(100, o.pg)}%"></div>` : '';
  const href = o.href || `#/title/${m.type}/${m.id}`;
  return `<a class="card ${o.num ? 'top' : ''}" href="${href}" title="${esc(m.name)}">
    ${o.num ? `<span class="num">${o.num}</span>` : ''}
    ${o.remove ? `<button class="x" data-rm="${esc(m.id)}" aria-label="Remove"><span data-icon="close" data-size="14" aria-hidden="true"></span></button>` : ''}
    <div class="p" style="background-image:url('${esc(m.poster || '')}')">${m.imdbRating ? `<span class="imdb"><span data-icon="star" data-size="13" data-color="#000" aria-hidden="true"></span> ${esc(m.imdbRating)}</span>` : ''}${pg}</div>
    <div class="t">${esc(m.name)}</div><div class="s">${esc(o.sub ?? (m.year || m.releaseInfo || ''))}</div></a>`;
}
const rail = (title, metas, o = {}) => metas.length ? `<section class="row"><h2>${esc(title)}</h2><div class="rw"><button class="ar l" data-dir="-1" aria-label="Scroll left"><span data-icon="arrowLeft" data-size="20" aria-hidden="true"></span></button><div class="rail">${metas.map((m, i) => cardHTML(m, o.top ? { num: i + 1 } : {})).join('')}</div><button class="ar r" data-dir="1" aria-label="Scroll right"><span data-icon="arrowRight" data-size="20" aria-hidden="true"></span></button></div></section>` : '';

/* ---------- router ---------- */
let heroTimer, activeStreamSource = null, activePlayer = null;
function setNav(r) { document.querySelectorAll('#nav nav a').forEach(a => a.classList.toggle('on', a.dataset.r === r)); }
function closeStreamSource() { try { activeStreamSource?.close?.(); } catch {} activeStreamSource = null; }
function closePlayer() { try { activePlayer?.destroy?.(); } catch {} activePlayer = null; }
window.addEventListener('scroll', () => $('#nav').classList.toggle('solid', scrollY > 30));
async function route() {
  clearInterval(heroTimer);
  closeStreamSource();
  closePlayer();
  closeModal();
  const h = location.hash.slice(1) || '/';
  const [path, qs] = h.split('?');
  const p = path.split('/').filter(Boolean).map(decodeURIComponent);
  const q = new URLSearchParams(qs || '');
  scrollTo(0, 0);
  showLoading('Getting things ready…', 'Opening Movio');
  try {
    if (!p.length) return await home();
    if (p[0] === 'search') return await searchPage(q);
    if (p[0] === 'title') return await details(p[1], p[2]);
    if (p[0] === 'watch') return await watch(p[1], p[2], p[3], p[4]);
    if (p[0] === 'library') return library();
    if (p[0] === 'settings') return settingsPage();
    if (p[0] === 'privacy' || p[0] === 'terms' || p[0] === 'dmca') return legalPage(p[0]);
    location.hash = '#/';
  } catch (e) {
    app.innerHTML = `<div class="page"><div class="note">Couldn't load this page (${esc(e.message)}). Check your connection and <a href="" onclick="location.reload()"><u>try again</u></a>.</div></div>`;
  } finally {
    hydrateIcons();
    hideLoading();
  }
}
window.addEventListener('hashchange', route);

/* ---------- home ---------- */
async function home() {
  setNav('home');
  const d = data();
  app.innerHTML = `<div id="hero" class="hero"></div><div id="rows"></div>`;
  const byPop = l => l.some(m => m.popularities) ? [...l].sort((x, y) => ((y.popularities?.trakt || 0) + (y.popularities?.moviedb || 0)) - ((x.popularities?.trakt || 0) + (x.popularities?.moviedb || 0))) : l;
  const [tm, ts] = (await Promise.all([trending('movie'), trending('series')])).map(byPop);
  // hero
  // Banner = what is actually trending right now: rank movies + series together by live popularity
  // (Trakt/TMDB popularity from Cinemeta, normalised per type), keep only titles with artwork + a synopsis.
  const pop = m => (m.popularities?.trakt || 0) + (m.popularities?.moviedb || m.popularity || 0);
  const norm = list => { const mx = Math.max(1, ...list.map(pop)); return list.map((m, i) => ({ m, s: list.some(pop) ? pop(m) / mx : 1 - i / list.length })); };
  const heroes = [...norm(tm), ...norm(ts)].sort((a, b) => b.s - a.s).map(x => x.m)
    .filter(m => m.background && m.description).slice(0, 7)
    .map(m => ({ ...m, background: m.background.replace('/background/medium/', '/background/large/') }));
  heroes.forEach(m => { const i = new Image(); i.src = m.background; });
  let hi = 0;
  const hero = $('#hero');
  const paint = async () => {
    const m = heroes[hi];
    hero.style.backgroundImage = `url('${m.background}')`;
    hero.innerHTML = `<div class="in"><div class="meta" style="margin-bottom:6px">Trending #${hi + 1}</div><h1>${esc(m.name)}</h1><div class="meta">${m.imdbRating ? `<span class="imdb">IMDb ${esc(m.imdbRating)}</span>` : ''}<span>${esc(m.year || m.releaseInfo || '')}</span><span>${m.type === 'movie' ? 'Movie' : 'Series'}</span>${m.genres?.length ? `<span>${m.genres.slice(0, 3).map(esc).join(' · ')}</span>` : ''}</div>
      <p>${esc(m.description || '')}</p><div class="btns"><a class="btn" href="#/${m.type === 'movie' ? `watch/movie/${m.id}` : `title/series/${m.id}`}"><span data-icon="play" data-size="17" aria-hidden="true"></span> Play</a><a class="btn alt" href="#/title/${m.type}/${m.id}">Details</a></div></div>
      <div class="dots">${heroes.map((_, i) => `<button class="dot ${i === hi ? 'on' : ''}" data-i="${i}" aria-label="Show ${esc(heroes[i].name)}" style="background-image:url('${esc(heroes[i].background || heroes[i].poster)}')"></button>`).join('')}</div>`;
    hero.querySelectorAll('.dots .dot').forEach(i => i.onclick = () => { hi = +i.dataset.i; paint(); });
  };
  if (heroes.length) { paint(); heroTimer = setInterval(() => { hi = (hi + 1) % heroes.length; paint(); }, 8000); } else hero.style.display = 'none';
  // continue watching
  const latestByTitle = new Map();
  for (const p of Object.values(d.progress || {})) {
    const id = p?.mini?.id;
    if (!id || !p.d || p.t / p.d >= 0.95 || p.t <= 10) continue;
    const prev = latestByTitle.get(id);
    if (!prev || (p.at || 0) > (prev.at || 0)) latestByTitle.set(id, p);
  }
  const cw = [...latestByTitle.values()].sort((a, b) => (b.at || 0) - (a.at || 0)).slice(0, 20);
  let html = '';
  if (cw.length) html += `<section class="row"><h2>Continue Watching</h2><div class="rail">${cw.map(p => cardHTML(p.mini, { pg: p.t / p.d * 100, sub: p.s ? `S${p.s} · E${p.e}` : 'Resume', href: `#/watch/${p.mini.type}/${p.mini.id}${p.s ? `/${p.s}/${p.e}` : ''}` })).join('')}</div></section>`;
  html += rail('Top 10 Today', tm.slice(0, 10), { top: true });
  html += rail('Trending Movies', tm);
  html += rail('Trending Series', ts);
  if (d.watchlist.length) html += rail('My List', d.watchlist);
  $('#rows').innerHTML = html;
  // lazy rails
  const lazy = [['Anime & Animation', 'series', 'Animation'], ...GENRES.filter(g => g !== 'Animation').slice(0, 10).map(g => [g + ' Movies', 'movie', g]), ['Drama Series', 'series', 'Drama'], ['Crime Series', 'series', 'Crime'], ['Comedy Series', 'series', 'Comedy']];
  const io = new IntersectionObserver(es => es.forEach(async e => {
    if (!e.isIntersecting) return; io.unobserve(e.target);
    const [t, ty, g] = e.target.dataset.l.split('|');
    try { e.target.outerHTML = rail(t, await catalog(ty, { genre: g })) || ''; } catch { e.target.remove(); }
  }), { rootMargin: '400px' });
  for (const [t, ty, g] of lazy) { const s = document.createElement('div'); s.className = 'skel'; s.dataset.l = [t, ty, g].join('|'); s.style.margin = '22px 4%'; $('#rows').append(s); io.observe(s); }
}

/* ---------- search / browse ---------- */
let sTimer;
$('#navsearch').onsubmit = async e => {
  e.preventDefault();
  const v = $('#q').value.trim();
  if (!v) return;
  // Pressing Enter on an exact title opens that title directly; loose searches
  // still show the results page so nothing is guessed on the user's behalf.
  const lists = await Promise.all(['movie', 'series'].map(t => catalog(t, { search: v }).catch(() => [])));
  const seen = new Set();
  const matches = lists.flat().filter(m => m && m.id && !seen.has(m.id) && seen.add(m.id));
  const best = rankResults(matches, v)[0];
  if (best && titleRelevance(best, v) >= 800) location.hash = `#/title/${best.type || (best.id && best.id.startsWith('tt') ? 'movie' : 'series')}/${best.id}`;
  else location.hash = `#/search?q=${encodeURIComponent(v)}`;
};
$('#q').oninput = () => { clearTimeout(sTimer); const v = $('#q').value.trim(); if (v.length > 2) sTimer = setTimeout(() => location.hash = `#/search?q=${encodeURIComponent(v)}`, 450); };
async function searchPage(q) {
  const type = q.get('type') || 'all', text = q.get('q') || '', genre = q.get('genre') || '', year = q.get('year') || '';
  setNav(!text && ['movie','series','anime'].includes(type) ? (type === 'movie' ? 'movies' : type) : '');
  const title = text ? `Results for “${text}”` : { movie: 'Movies', series: 'Series', anime: 'Anime', all: 'Browse' }[type];
  app.innerHTML = `<div class="page"><h1>${esc(title)}</h1>
    <div class="chips">${['all','movie','series','anime'].map(t => `<a class="chip ${t === type ? 'on' : ''}" href="#/search?${new URLSearchParams({ ...(text && { q: text }), type: t, ...(genre && { genre }), ...(year && { year }) })}">${{ all: 'All', movie: 'Movies', series: 'Series', anime: 'Anime' }[t]}</a>`).join('')}</div>
    <form class="filters" id="ff"><select name="genre"><option value="">Any genre</option>${GENRES.map(g => `<option ${g === genre ? 'selected' : ''}>${g}</option>`).join('')}</select>
    <input name="year" type="number" min="1900" max="2100" placeholder="Year" value="${esc(year)}" style="width:100px"><button class="btn alt">Apply</button></form>
    <div id="res"><div class="skel"></div></div></div>`;
  $('#ff').onsubmit = e => { e.preventDefault(); const f = new FormData(e.target); location.hash = '#/search?' + new URLSearchParams({ ...(text && { q: text }), type, ...(f.get('genre') && { genre: f.get('genre') }), ...(f.get('year') && { year: f.get('year') }) }); };
  const isAnime = type === 'anime';
  const types = type === 'all' ? ['movie', 'series'] : isAnime ? ['series', 'movie'] : [type];
  const skips = isAnime && !text ? [0, 50, 100, 150, 200] : [0];
  const jobs = types.flatMap(t => skips.map(skip => catalog(t, { search: text || undefined, skip, genre: isAnime ? 'Animation' : (!text ? genre || undefined : undefined) }).catch(() => [])));
  let all = (await Promise.all(jobs)).flat();
  const seenIds = new Set(); all = all.filter(m => !seenIds.has(m.id) && seenIds.add(m.id));
  const gs = m => m.genres || m.genre || [];
  if (isAnime) all = all.filter(m => gs(m).includes('Animation') && /japan/i.test(m.country || ''));
  if (genre && (text || isAnime)) all = all.filter(m => gs(m).includes(genre));
  if (year) all = all.filter(m => String(m.year || m.releaseInfo || '').startsWith(year));
  if (text) all = rankResults(all, text);
  $('#res').innerHTML = all.length ? `<div class="grid">${all.map(m => cardHTML(m)).join('')}</div>` : `<div class="empty">Nothing found. Try different filters.</div>`;
}

/* ---------- details ---------- */
async function details(type, id) {
  setNav('');
  app.innerHTML = '<div class="page"><div class="skel"></div></div>';
  const m = await meta(type, id);
  const d = data();
  const inWL = d.watchlist.some(x => x.id === m.id);
  const eps = (m.videos || []).filter(v => v.season > 0 || type !== 'movie');
  const seasons = [...new Set(eps.map(v => v.season))].sort((a, b) => (a || 99) - (b || 99));
  const last = latestProgress(d, m.id);
  const trailer = (m.trailers || m.trailerStreams || [])[0];
  const ytid = trailer && (trailer.source || trailer.ytId);
  const playHref = type === 'movie' ? `#/watch/movie/${m.id}` : `#/watch/series/${m.id}/${last?.s || seasons[0] || 1}/${last?.e || 1}`;
  app.innerHTML = `<div class="det" style="background-image:url('${esc(m.background || m.poster || '')}')"><div class="in">
    ${m.logo ? `<img class="tl" src="${esc(m.logo)}" alt="${esc(m.name)}" style="max-width:340px;max-height:110px">` : `<h1>${esc(m.name)}</h1>`}
    <div class="meta">${m.imdbRating ? `<span class="imdb">IMDb ${esc(m.imdbRating)}</span>` : ''}<span>${esc(m.releaseInfo || m.year || '')}</span>${m.runtime ? `<span>${esc(m.runtime)}</span>` : ''}${m.genres ? `<span>${m.genres.map(esc).join(' · ')}</span>` : ''}</div>
    <p class="ov">${esc(m.description || '')}</p>
    <div class="btns"><a class="btn" href="${playHref}"><span data-icon="play" data-size="17" aria-hidden="true"></span> ${last && last.t > 10 ? 'Resume' : 'Play'}</a>
      ${ytid ? `<button class="btn alt" id="tr"><span data-icon="playCircle" data-size="17" aria-hidden="true"></span> Trailer</button>` : ''}
      <button class="btn alt" id="wl"><span data-icon="${inWL ? 'check' : 'add'}" data-size="16" aria-hidden="true"></span> <span data-wltext>${inWL ? 'In Watchlist' : 'Watchlist'}</span></button>
      <button class="btn alt" id="pl"><span data-icon="add" data-size="16" aria-hidden="true"></span> Playlist</button>
      <a class="btn alt" target="_blank" rel="noopener noreferrer" href="https://www.imdb.com/title/${esc(m.imdb_id || m.id)}/">IMDb <span data-icon="link" data-size="16" aria-hidden="true"></span></a></div></div></div>
    ${(m.cast || []).length ? `<div class="sec"><h3>Cast</h3><div class="cast">${m.cast.map(c => `<span>${esc(c)}</span>`).join('')}</div></div>` : ''}
    ${(m.director || []).length ? `<div class="sec"><h3>Director</h3><div class="cast">${m.director.map(c => `<span>${esc(c)}</span>`).join('')}</div></div>` : ''}
    ${type === 'series' && seasons.length ? `<div class="sec"><h3>Episodes</h3><div class="chips" style="padding:0" id="ssn">${seasons.map(s => `<a class="chip ${s === (last?.s || seasons[0]) ? 'on' : ''}" data-s="${s}">${s === 0 ? 'Specials' : 'Season ' + s}</a>`).join('')}</div><div class="eps" id="eps"></div></div>` : ''}
    <section class="row" id="more"></section>`;
  const renderEps = s => {
    $('#eps').innerHTML = eps.filter(v => v.season === s).sort((a, b) => a.episode - b.episode).map(v => {
      const pr = d.progress[`${m.id}:${v.season}:${v.episode}`];
      return `<a class="ep" href="#/watch/series/${m.id}/${v.season}/${v.episode}"><div class="th" style="background-image:url('${esc(v.thumbnail || '')}')"></div>
        <div class="tx"><b>${v.episode}. ${esc(v.name || v.title || 'Episode ' + v.episode)}</b><small>${esc(v.overview || v.description || '')}</small></div>${pr ? `<div class="pg" style="width:${pr.t / pr.d * 100}%"></div>` : ''}</a>`;
    }).join('') || '<div class="empty">No episodes listed.</div>';
  };
  if ($('#ssn')) {
    renderEps(last?.s || seasons[0]);
    $('#ssn').onclick = e => { const a = e.target.closest('[data-s]'); if (!a) return; $('#ssn .on')?.classList.remove('on'); a.classList.add('on'); renderEps(+a.dataset.s); };
  }
  if ($('#tr')) $('#tr').onclick = () => { const mo = modal(`<div class="tr"><iframe src="https://www.youtube-nocookie.com/embed/${encodeURIComponent(ytid)}?autoplay=1&rel=0" allow="autoplay; encrypted-media; fullscreen" allowfullscreen></iframe></div><p style="margin-top:10px"><button class="btn alt" data-close>Close</button></p>`); };
  $('#wl').onclick = () => {
    const dd = data(); const i = dd.watchlist.findIndex(x => x.id === m.id);
    if (i >= 0) dd.watchlist.splice(i, 1); else dd.watchlist.unshift(mini(m));
    saveData(dd);
    const added = i < 0;
    setIcon($('#wl [data-icon]'), added ? 'check' : 'add');
    $('#wl [data-wltext]').textContent = added ? 'In Watchlist' : 'Watchlist';
    toast(added ? 'Added to watchlist' : 'Removed from watchlist');
  };
  $('#pl').onclick = () => playlistPicker(m);
  // similar: same first genre
  if (m.genres?.[0]) catalog(type, { genre: m.genres[0] }).then(r => { $('#more').outerHTML = rail('More like this', r.filter(x => x.id !== m.id)); }).catch(() => {});
}
function playlistPicker(m) {
  const d = data(); const names = Object.keys(d.playlists);
  const mo = modal(`<h3>Add to playlist</h3><div style="margin:10px 0">${names.map(n => `<label class="li" style="display:flex;gap:8px;padding:6px 0"><input type="checkbox" data-n="${esc(n)}" ${d.playlists[n].some(x => x.id === m.id) ? 'checked' : ''}> ${esc(n)}</label>`).join('') || '<div class="empty" style="padding:0">No playlists yet.</div>'}</div>
    <form id="npf" style="display:flex;gap:8px"><input name="n" placeholder="New playlist name" style="flex:1;height:32px;background:var(--s2);border:1px solid var(--s3);border-radius:16px;padding:0 14px;outline:0"><button class="btn">Create</button></form>
    <p style="margin-top:12px"><button class="btn alt" data-close>Done</button></p>`);
  mo.el.onchange = e => { const n = e.target.dataset.n; if (!n) return; const dd = data(); dd.playlists[n] = dd.playlists[n].filter(x => x.id !== m.id); if (e.target.checked) dd.playlists[n].push(mini(m)); saveData(dd); };
  $('#npf').onsubmit = e => { e.preventDefault(); const n = new FormData(e.target).get('n').trim(); if (!n) return; const dd = data(); dd.playlists[n] ||= []; if (!dd.playlists[n].some(x => x.id === m.id)) dd.playlists[n].push(mini(m)); saveData(dd); toast(`Added to “${n}”`); mo.close(); };
}

/* ---------- watch / player (Stremio addons + Nuvio provider repos) ---------- */
const addonBase = u => u.replace(/\/manifest\.json.*$/, '').replace(/\/$/, '');
const isNuvio = a => a.kind === 'nuvio' || /nuvio/i.test(a.url);
async function fetchStreams(type, vid, ep = {}) {
  const jobs = settings.addons.filter(a => !isNuvio(a)).map(async a => {
    try {
      const r = await Promise.race([fetch(`${addonBase(a.url)}/stream/${type}/${encodeURIComponent(vid)}.json`), new Promise((_, rj) => setTimeout(() => rj('timeout'), 12000))]);
      const j = await r.json();
      return (j.streams || []).map(s => ({ ...s, _addon: a.name }));
    } catch { return []; }
  });

  const nuvio = settings.addons.filter(isNuvio);
  if (nuvio.length) {
    const q = new URLSearchParams({ type, id: ep.id || vid, s: ep.s || '', e: ep.e || '', sources: nuvio.map(a => a.url).join(',') });
    jobs.push((async () => {
      try {
        const r = await fetch(apiUrl(`/api/nuvio/stream?${q}`));
        if (!r.ok) return [];
        if (!(r.headers.get('content-type') || '').includes('json')) return [{ name: 'Nuvio', title: 'Adapter unavailable — run Movio with npm start or npm run dev', url: '' }];
        const j = await r.json();
        return (j.streams || []).map(s => ({ ...s, _addon: s._source || s._repo || 'Nuvio' }));
      } catch { return [{ name: 'Nuvio', title: 'Adapter unavailable — run Movio with npm start or npm run dev', url: '' }]; }
    })());
  }
  return (await Promise.all(jobs)).flat();
}

/* Live variant: each Nuvio provider batch is handed to the player immediately,
   so playback starts on the first good source instead of waiting for all repos. */
function fetchStreamsLive(type, vid, ep, onBatch) {
  fetchStreamsLive.announced = false;
  const jobs = settings.addons.filter(a => !isNuvio(a)).map(async a => {
    try {
      const r = await Promise.race([fetch(`${addonBase(a.url)}/stream/${type}/${encodeURIComponent(vid)}.json`), new Promise((_, rj) => setTimeout(() => rj('timeout'), 12000))]);
      const j = await r.json();
      const list = (j.streams || []).map(s => ({ ...s, _addon: a.name }));
      if (list.length) onBatch(list);
    } catch {}
  });

  const nuvio = settings.addons.filter(isNuvio);
  if (nuvio.length) {
    jobs.push(new Promise(resolve => {
      const q = new URLSearchParams({ type, id: ep.id || vid, s: ep.s || '', e: ep.e || '', sources: nuvio.map(a => a.url).join(',') });
      if (typeof EventSource === 'undefined') {
        fetch(apiUrl(`/api/nuvio/stream?${q}`)).then(r => r.json()).then(j => {
          const list = (j.streams || []).map(s => ({ ...s, _addon: s._source || s._repo || 'Nuvio' }));
          if (list.length) onBatch(list);
        }).catch(() => {}).finally(resolve);
        return;
      }
      const es = new EventSource(apiUrl(`/api/nuvio/stream-live?${q}`));
      activeStreamSource = es;
      const finish = () => { es.close(); if (activeStreamSource === es) activeStreamSource = null; resolve(); };
      es.onmessage = ev => {
        try {
          const j = JSON.parse(ev.data);
          if (j.streams?.length) {
            onBatch(j.streams.map(s => ({ ...s, _addon: s._source || s._repo || 'Nuvio' })));
            if (!fetchStreamsLive.announced) {
              fetchStreamsLive.announced = true;
              updateLoading('Starting playback…', 'Ranking the first sources', 'play');
            }
          }
          if (j.done || j.error) finish();
        } catch {}
      };
      es.onerror = finish;
    }));
  }
  return Promise.allSettled(jobs);
}
const SUB_ADDON = 'https://opensubtitles-v3.strem.io';
async function watch(type, id, s, e) {
  setNav('');
  s = s && +s; e = e && +e;
  updateLoading('Loading title info…', 'Checking metadata');
  const m = await meta(type, id);
  const vid = type === 'movie' ? id : `${id}:${s}:${e}`;
  const label = type === 'movie' ? m.name : `${m.name} · S${s}E${e}`;
  const eplist = (m.videos || []).filter(v => v.season > 0).sort((a, b) => a.season - b.season || a.episode - b.episode);
  const idx = eplist.findIndex(v => v.season === s && v.episode === e);
  const next = idx >= 0 ? eplist[idx + 1] : null;
  const pkey = type === 'movie' ? id : `${id}:${s}:${e}`;
  updateLoading('Finding the best source…', label);
  app.innerHTML = `<div class="watch"><div class="meta" style="margin-bottom:10px"><a href="#/title/${type}/${id}"><span data-icon="arrowLeft" data-size="16" aria-hidden="true"></span> ${esc(label)}</a>${next ? `<a class="chip" href="#/watch/series/${id}/${next.season}/${next.episode}">Next episode <span data-icon="arrowRight" data-size="16" aria-hidden="true"></span></a>` : ''}</div>
    <div id="pv"></div></div>`;
  hydrateIcons(app);

  const dd = data();
  const resume = dd.progress[pkey]
    || (type === 'series' && dd.progress[id]?.s === s && dd.progress[id]?.e === e ? dd.progress[id] : null);
  const player = createPlayer({
    mount: $('#pv'),
    streams: [],
    waiting: true,
    title: label,
    subtitle: type === 'series' ? `S${s} · E${e}` : (m.year || ''),
    poster: m.background || m.poster,
    preferredQuality: settings.quality || 'Auto',
    hints: {
      type: type === 'movie' ? 'movie' : 'series',
      titles: [m.name, m.originalTitle, m.original_name, ...(m.alternativeTitles || []), ...(m.aliases || [])].filter(x => typeof x === 'string' && x),
      year: Number((String(m.releaseInfo || m.year || m.released || '').match(/(?:19|20)\d{2}/) || [])[0]) || undefined,
      premiereYear: Number((String(m.released || m.first_air_date || '').match(/(?:19|20)\d{2}/) || [])[0]) || undefined,
      season: type === 'series' ? s : undefined,
      episode: type === 'series' ? e : undefined,
      seasonTitle: m.videos?.find(v => v.season === s && v.episode === e)?.name,
      seasonNames: Object.fromEntries((m.videos || []).filter(v => v.season === s && v.name).map(v => [v.episode, v.name]))
    },
    resume,
    toast,
    onBack: () => { location.hash = `#/title/${type}/${id}`; },
    onNext: next ? () => { location.hash = `#/watch/series/${id}/${next.season}/${next.episode}`; } : null,
    onNoSources: () => { location.hash = '#/settings'; },
    onProgress: ({ t, d }) => {
      const dd = data();
      dd.progress[pkey] = { t, d, at: Date.now(), mini: mini(m), s, e };
      // Old versions also stored a series summary under the bare id, which made
      // Continue Watching show the same title twice. Keep only episode keys.
      if (type === 'series') delete dd.progress[id];
      saveData(dd);
    }
  });
  activePlayer = player;

  let firstBatch;
  const gotFirst = new Promise(resolve => { firstBatch = resolve; });
  let received = false;
  const feed = list => {
    player.addStreams(list);
    if (!received) { received = true; firstBatch(); }
  };
  const pending = fetchStreamsLive(type, vid, { id, s, e }, feed).catch(() => {});
  pending.then(() => { if (!received) firstBatch(); });
  await Promise.race([gotFirst, new Promise(resolve => setTimeout(resolve, 6000))]);

  try {
    const j = await (await fetch(`${SUB_ADDON}/subtitles/${type}/${encodeURIComponent(vid)}.json`)).json();
    player.setExternalSubtitles((j.subtitles || []).slice(0, 80).map(x => ({ label: x.lang || x.id || 'Subtitle', lang: x.lang || '', url: x.url })));
  } catch {}
}

/* ---------- library ---------- */
function library() {
  setNav('library');
  const d = data();
  const cw = Object.values(d.progress).filter(p => p.mini).sort((a, b) => b.at - a.at);
  const seen = new Set(), cwu = cw.filter(p => !seen.has(p.mini.id) && seen.add(p.mini.id));
  let html = `<div class="page"><h1>Library <small style="font-size:14px;color:var(--mut)">· profile: ${esc(settings.profile)}</small></h1>`;
  html += `<section class="row"><h2>Watchlist</h2>${d.watchlist.length ? `<div class="grid">${d.watchlist.map(m => cardHTML(m, { remove: 'wl' })).join('')}</div>` : '<div class="empty">Nothing here yet. Tap “+ Watchlist” on any title.</div>'}</section>`;
  html += `<section class="row"><h2>History</h2>${cwu.length ? `<div class="grid">${cwu.map(p => cardHTML(p.mini, { pg: p.t / p.d * 100, sub: p.s ? `S${p.s} · E${p.e}` : '', href: `#/watch/${p.mini.type}/${p.mini.id}${p.s ? `/${p.s}/${p.e}` : ''}` })).join('')}</div>` : '<div class="empty">Nothing watched yet.</div>'}</section>`;
  for (const [n, list] of Object.entries(d.playlists)) html += `<section class="row"><h2>${esc(n)} <button class="chip" data-delpl="${esc(n)}">delete</button></h2>${list.length ? `<div class="grid">${list.map(m => cardHTML(m)).join('')}</div>` : '<div class="empty">Empty playlist.</div>'}</section>`;
  app.innerHTML = html + '</div>';
  app.onclick = ev => {
    const rm = ev.target.closest('[data-rm]');
    if (rm) { ev.preventDefault(); const dd = data(); dd.watchlist = dd.watchlist.filter(x => x.id !== rm.dataset.rm); saveData(dd); library(); }
    const dp = ev.target.closest('[data-delpl]');
    if (dp && confirm(`Delete playlist “${dp.dataset.delpl}”?`)) { const dd = data(); delete dd.playlists[dp.dataset.delpl]; saveData(dd); library(); }
  };
}

/* ---------- legal pages ---------- */
const LEGAL_PAGES = {
  privacy: {
    title: 'Privacy Policy',
    lede: 'Movio is a local-first media discovery interface. Your library data stays on this device.',
    sections: [
      ['What is stored', `<p>Your watchlist, playlists, playback progress, profiles, and settings are saved in this browser's local storage. Movio does not upload that data to a server.</p>`],
      ['Network requests', `<p>When you open a title or start playback, Movio requests catalog metadata and stream information from the sources configured in Settings. Those providers may see your IP address and ordinary request metadata, and their own privacy policies apply.</p>`],
      ['No ads or analytics', `<p>Movio does not include ad SDKs, trackers, or analytics. Metadata providers such as Stremio Cinemeta and TMDB may log requests made on their behalf.</p>`],
      ['Your controls', `<p>You can remove sources in Settings, switch or delete profiles, and clear this site's browser storage at any time to erase locally saved data.</p>`]
    ]
  },
  terms: {
    title: 'Terms of Service',
    lede: 'By using Movio you agree to use it only as a media discovery and playback interface.',
    sections: [
      ['No hosted media', `<p>Movio does not host, upload, or store movies, series, anime, or torrent files. Playback links are supplied by third-party sources you add or by publicly available provider repositories.</p>`],
      ['Availability', `<p>Sources can appear, change, expire, or disappear without notice. Movio cannot guarantee that a listed stream will work, that metadata is accurate, or that any provider will remain available.</p>`],
      ['Your responsibility', `<p>You are responsible for complying with copyright law, local regulations, and the terms of any third-party source you use. Do not use Movio to access content you do not have the right to view.</p>`],
      ['Third-party services', `<p>External providers and metadata services are independent of Movio. Their terms, privacy policies, and availability govern their services.</p>`]
    ]
  },
  dmca: {
    title: 'DMCA & Copyright Notice',
    lede: 'Movio respects intellectual property rights and does not host or store media files.',
    sections: [
      ['Open internet sources', `<p>Catalog metadata and stream links are collected from publicly available sources on the open internet and from providers configured by the user. Movio only displays and organizes links; it does not copy or serve the media itself.</p>`],
      ['Submitting a notice', `<p>If you believe a listed link points to content that infringes your rights, send a notice through the contact channel published by the operator of this Movio instance. Include:</p><ul><li>Your name and contact details</li><li>Identification of the copyrighted work</li><li>The exact title, source, and link or URL involved</li><li>A good-faith statement that the use is not authorized by you or the law</li><li>Your physical or electronic signature</li></ul>`],
      ['Review and action', `<p>We may remove or disable access to a link we control after reviewing a valid notice. Content hosted by a third party should also be reported directly to that host or provider.</p>`],
      ['Not legal advice', `<p>This page is an informational notice, not legal advice. Rights holders and users should seek their own legal guidance where needed.</p>`]
    ]
  }
};
function legalPage(kind) {
  const page = LEGAL_PAGES[kind];
  if (!page) return (location.hash = '#/');
  setNav('');
  app.innerHTML = `<div class="page legal">
    <a class="back" href="#/">Back to home</a>
    <h1>${page.title}</h1>
    <p class="lede">${page.lede}</p>
    ${page.sections.map(([heading, body]) => `<section><h2>${heading}</h2>${body}</section>`).join('')}
    <p>Also see: <a href="#/privacy">Privacy Policy</a> · <a href="#/terms">Terms of Service</a> · <a href="#/dmca">DMCA</a>.</p>
  </div>`;
}

/* ---------- settings ---------- */
function settingsPage() {
  setNav('');
  const render = () => {
    app.innerHTML = `<div class="page"><h1>Settings</h1>
    <div class="panel"><h3>Sources</h3><p class="h">Movio hosts no media. Add the manifest URL of a Stremio-compatible source addon or Nuvio provider repo you have the right to use. Nuvio repos need the local adapter: run <code>npm start</code> (or <code>npm run dev</code>). Direct HTTP/HLS and P2P magnet streams are playable; the first 30 sources arrive first and the rest load in the background.</p>
      ${settings.addons.map((a, i) => `<div class="li"><div><b>${esc(a.name)} ${a.kind === 'nuvio' ? '<span class="imdb" style="background:var(--ok)">Nuvio</span>' : ''}</b><div class="sm">${esc(a.url)}</div></div><button class="chip" data-rma="${i}">Remove</button></div>`).join('') || '<div class="empty" style="padding:6px 0">No sources added.</div>'}
      <form id="af"><input type="url" name="u" placeholder="https://example.com/manifest.json" required><button class="btn red" style="margin-top:6px">Add source</button></form></div>
    <div class="panel"><h3>TMDB (optional)</h3><p class="h">Add your own free TMDB API key for real daily-trending rows. Stored only in this browser.</p><input type="password" id="tk" placeholder="TMDB API key" value="${esc(settings.tmdbKey)}"><button class="btn alt" id="tks">Save</button></div>
    <div class="panel"><h3>Card size</h3><div class="chips" style="padding:0">${['compact','balanced','flagship'].map(s => `<a class="chip ${settings.size === s ? 'on' : ''}" data-size="${s}">${s[0].toUpperCase() + s.slice(1)}</a>`).join('')}</div></div>
    <div class="panel"><h3>Preferred playback quality</h3><p class="h">Used to rank sources and pick the best one automatically.</p><div class="chips" style="padding:0">${['Auto','4K','2K','1080p','720p','480p'].map(s => `<a class="chip ${(settings.quality || 'Auto') === s ? 'on' : ''}" data-quality="${s}">${s}</a>`).join('')}</div></div>
    <div class="panel"><h3>Profiles</h3>${settings.profiles.map(p => `<div class="li"><span>${esc(p)} ${p === settings.profile ? '<span class="imdb" style="background:var(--ok)">active</span>' : ''}</span><span>${p !== settings.profile ? `<button class="chip" data-use="${esc(p)}">Switch</button>` : ''}${settings.profiles.length > 1 ? `<button class="chip" data-delp="${esc(p)}">Delete</button>` : ''}</span></div>`).join('')}
      <form id="pf" style="display:flex;gap:8px;margin-top:8px"><input type="text" name="n" placeholder="New profile name" style="margin:0"><button class="btn alt">Add</button></form></div>
    <div class="panel"><h3>Backup</h3><p class="h">Export or restore your profile data (watchlist, playlists, progress) and settings.</p>
      <button class="btn alt" id="ex">Export</button> <label class="btn alt">Import<input type="file" id="im" accept="application/json" hidden></label></div>
    <div class="panel"><h3>Privacy</h3><p class="h">Movio is ad-free: no ads, no pop-ups, no analytics, no tracking cookies. Your data never leaves your browser.</p><button class="btn alt" id="clr">Clear all local data</button></div></div>`;
    $('#af').onsubmit = async ev => { ev.preventDefault(); const u = new FormData(ev.target).get('u').trim();
      if (settings.addons.some(a => a.url === u)) { toast('Source already added'); return; }
      try { const mf = await (await fetch(u)).json(); const nuvio = Array.isArray(mf.scrapers); if (!nuvio && !(mf.id && (mf.resources || []).length)) throw 0; settings.addons.push({ url: u, name: mf.name || mf.id, kind: nuvio ? 'nuvio' : 'stremio' }); saveSettings(); toast('Source added'); render(); } catch { toast('Not a valid addon or Nuvio manifest'); } };
    $('#tks').onclick = () => { settings.tmdbKey = $('#tk').value.trim(); saveSettings(); cache.clear(); toast('Saved'); };
    $('#ex').onclick = () => { const out = { settings, data: Object.fromEntries(settings.profiles.map(p => [p, load('movio_data_' + p, {})])) }; const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([JSON.stringify(out)], { type: 'application/json' })); a.download = 'movio-backup.json'; a.click(); };
    $('#im').onchange = async ev => { try { const j = JSON.parse(await ev.target.files[0].text()); settings = Object.assign(settings, j.settings); Object.entries(j.data || {}).forEach(([p, v]) => save('movio_data_' + p, v)); saveSettings(); toast('Restored'); render(); } catch { toast('Invalid backup file'); } };
    $('#clr').onclick = () => { if (confirm('Delete all Movio data in this browser?')) { Object.keys(localStorage).filter(k => k.startsWith('movio_')).forEach(k => localStorage.removeItem(k)); location.reload(); } };
    $('#pf').onsubmit = ev => { ev.preventDefault(); const n = new FormData(ev.target).get('n').trim(); if (n && !settings.profiles.includes(n)) { settings.profiles.push(n); saveSettings(); render(); } };
    app.onclick = ev => {
      const t = ev.target.closest('button,a'); if (!t) return;
      if (t.dataset.rma) { settings.addons.splice(+t.dataset.rma, 1); saveSettings(); render(); }
      else if (t.dataset.size) { settings.size = t.dataset.size; saveSettings(); render(); }
      else if (t.dataset.quality) { settings.quality = t.dataset.quality; saveSettings(); render(); }
      else if (t.dataset.use) { settings.profile = t.dataset.use; saveSettings(); render(); }
      else if (t.dataset.delp && confirm('Delete this profile and its data?')) { localStorage.removeItem('movio_data_' + t.dataset.delp); settings.profiles = settings.profiles.filter(p => p !== t.dataset.delp); if (settings.profile === t.dataset.delp) settings.profile = settings.profiles[0]; saveSettings(); render(); }
    };
  };
  render();
}

/* ---------- first-run walkthrough ---------- */
function walkthrough() {
  if (settings.setup) return;
  const steps = [['Welcome to Movio', 'Movies, series & anime — ad-free, with no pop-ups or trackers. Browse, search, build a watchlist and pick up where you left off.'],
    ['Add your sources', 'Two Nuvio source repos are included by default. In Settings → Sources you can remove them or add Stremio-compatible addons you are allowed to use.'],
    ['Make it yours', 'Create profiles, pick a card size, add a TMDB key for live trending, and back everything up any time.']];
  let i = 0;
  settings.setup = true; saveSettings();
  const show = () => {
    modal(`<h2>${steps[i][0]}</h2><p style="margin:10px 0 18px;color:#ddd">${steps[i][1]}</p><div class="btns"><button class="btn red" id="nx">${i < 2 ? 'Next' : 'Get started'}</button>${i === 1 ? '<a class="btn alt" href="#/settings" id="gs">Open Settings</a>' : ''}<button class="btn alt" data-close>Skip</button></div>`, () => { settings.setup = true; saveSettings(); });
    $('#nx').onclick = () => { if (++i < steps.length) show(); else { closeModal(); settings.setup = true; saveSettings(); } };
  };
  show();
}

route();
walkthrough();
})();

// Netflix-style: solid nav bar once the page is scrolled
addEventListener('scroll', () => document.body.classList.toggle('scrolled', scrollY > 20), { passive: true });

document.addEventListener('click', e => {
  const b = e.target.closest('.ar'); if (!b) return;
  const r = b.parentElement.querySelector('.rail');
  r.scrollBy({ left: +b.dataset.dir * r.clientWidth * 0.85, behavior: 'smooth' });
});
