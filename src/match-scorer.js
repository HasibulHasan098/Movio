/* Browser port of Euthopiar's MatchScorer.kt.
   Scores every provider label against canonical metadata and rejects wrong
   titles/seasons/episodes before autoplay, while still leaving the source in
   the Sources panel for manual inspection. */

const WORD_TO_ARAB = {
  i: 1, one: 1, ii: 2, two: 2, iii: 3, three: 3, iv: 4, four: 4,
  v: 5, five: 5, vi: 6, six: 6, vii: 7, seven: 7, viii: 8, eight: 8,
  ix: 9, nine: 9, x: 10, ten: 10
};
const clamped = n => Math.max(0, Math.min(1, n));

function stripTechnicalTokens(input) {
  let s = String(input || '');
  s = s.replace(/^\[[^\]]+\]\s*/, '');
  s = s.replace(/\[[0-9a-fA-F]{8}\]/g, ' ');
  s = s.replace(/\b[1257]\.[01]\b/gi, ' ');
  s = s.replace(/\b(?:ddp?|eac3|ac3|aac|dts)[\s._-]?[1257][\s._-]?[01]\b/gi, ' ');
  s = s.replace(/\b\d+(?:\.\d+)?\s*(?:gbps|mbps|kbps|gb|mb|kb|gib|mib|kib|bit|fps|hz|ch)\b/gi, ' ');
  s = s.replace(/\b(?:h\.?26[45]|x26[45]|av1|mpeg[24]|hevc|avc)\b/gi, ' ');
  s = s.replace(/\b(?:2160|1440|1080|720|576|480|360)p?\b/gi, ' ');
  return s;
}

export function normalizeTitle(input) {
  let s = String(input || '').toLowerCase().trim();
  s = s.replace(/&/g, ' and ');
  s = stripTechnicalTokens(s);
  s = s.replace(/\((?:19|20)\d{2}\)/g, ' ');
  s = s.replace(/\[(?:19|20)\d{2}\]/g, ' ');
  s = s.replace(/\b(?:4k|uhd|fhd|hd|bluray|blu-ray|web-dl|webrip|brrip|dvdrip|hdtv|remux|hdr|sdr|aac|atmos|truehd|dovi|dv)\b/g, ' ');
  s = s.replace(/\b(part|chapter|vol|volume)\s+(?:i{1,3}|iv|v|vi{1,3}|ix|x|one|two|three|four|five|six|seven|eight|nine|ten)\b/g, (_, head, token) => {
    const n = WORD_TO_ARAB[token.toLowerCase()];
    return n ? `${head} ${n}` : `${head} ${token}`;
  });
  s = s.replace(/\b(?:i{1,3}|iv|v|vi{1,3}|ix|x|one|two|three|four|five|six|seven|eight|nine|ten)\b/g, m => WORD_TO_ARAB[m.toLowerCase()]?.toString() || m);
  s = s.replace(/[^\p{L}\p{Nd}\s]/gu, ' ');
  s = s.replace(/\bthe\b/g, ' ');
  return s.replace(/\s+/g, ' ').trim();
}

function jaroDistance(a, b) {
  const s1 = String(a || ''), s2 = String(b || '');
  if (!s1.length && !s2.length) return 1;
  if (!s1.length || !s2.length) return 0;
  const distance = Math.max(s1.length, s2.length) / 2 - 1;
  const m1 = new Array(s1.length).fill(false), m2 = new Array(s2.length).fill(false);
  let matches = 0;
  for (let i = 0; i < s1.length; i++) {
    const start = Math.max(0, i - distance), end = Math.min(i + distance + 1, s2.length);
    for (let j = start; j < end; j++) {
      if (m2[j] || s1[i] !== s2[j]) continue;
      m1[i] = true; m2[j] = true; matches++; break;
    }
  }
  if (!matches) return 0;
  let transpositions = 0, k = 0;
  for (let i = 0; i < s1.length; i++) {
    if (!m1[i]) continue;
    while (!m2[k]) k++;
    if (s1[i] !== s2[k]) transpositions++;
    k++;
  }
  const m = matches;
  return (m / s1.length + m / s2.length + (m - transpositions / 2) / m) / 3;
}

export function jaroWinkler(a, b) {
  const jaro = jaroDistance(a, b);
  if (jaro < 0.7) return jaro;
  let prefix = 0;
  const max = Math.min(4, Math.min(String(a).length, String(b).length));
  for (let i = 0; i < max; i++) {
    if (a[i] === b[i]) prefix++; else break;
  }
  return jaro + prefix * 0.1 * (1 - jaro);
}

function sequelSuffix(title) {
  const m = String(title).toLowerCase().trim().match(/(?:part\s+|chapter\s+|vol\s+|volume\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)$/);
  if (!m) return null;
  const token = m[1].toLowerCase();
  return WORD_TO_ARAB[token]?.toString() || token;
}
function baseTitle(title) {
  return String(title).toLowerCase().trim().replace(/\s+(?:part\s+|chapter\s+|vol\s+|volume\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)$/, '').trim();
}
function adjacentSequel(base, candidate) {
  const cleanBase = base.trim(), cleanCandidate = candidate.trim();
  if (cleanCandidate === cleanBase) return null;
  let remainder = null;
  if (cleanCandidate.startsWith(cleanBase + ' ')) remainder = cleanCandidate.slice(cleanBase.length).trim();
  else {
    const bt = cleanBase.split(' ').filter(Boolean), ct = cleanCandidate.split(' ').filter(Boolean);
    if (ct.length > bt.length && bt.every((w, i) => ct[i] === w)) remainder = ct.slice(bt.length).join(' ');
  }
  if (!remainder) return null;
  const m = remainder.match(/^(?:part\s+|chapter\s+|vol\s+|volume\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)\b/i);
  if (!m) return null;
  const token = m[1].toLowerCase();
  return WORD_TO_ARAB[token]?.toString() || token;
}

export function hasNumeralOrSubtitleMismatch(hintTitles, candidateTitle) {
  const normCandidate = normalizeTitle(candidateTitle);
  if (!normCandidate || !hintTitles?.length) return false;
  const targets = new Set(hintTitles.map(t => sequelSuffix(normalizeTitle(t))).filter(Boolean));
  for (const hint of hintTitles) {
    const base = baseTitle(normalizeTitle(hint));
    if (!base) continue;
    const found = adjacentSequel(base, normCandidate);
    if (found == null) continue;
    if (!targets.size || !targets.has(found)) return true;
  }
  return false;
}

const GENERIC_EXACT = new Set(`server stream default embed direct auto hls fast server vip server source vidmoly streamtape filemoon doodstream mixdrop superstream upcloud megacloud rabbitstream adaptive stream torrent direct stream voe streamwish luluvdo vidsrc player hubcloud gdflix pixeldrain gofile fsl vcloud gdrive drive fastcloud worker cf cloudflare r2 desiupload indiashare filepress drop mirror instant download 10gbps 1gbps backup main vip alpha beta fast line speed ultra high bandwidth cdn cloud`.split(' '));
const SCRAPER_TOKENS = new Set('4khdhub moviesdrive uhdmovies moviesmod hdhub4u katmoviehd vegamovies multimovies streamflix vidlink vixsrc vidzee primesrc consumet aniwave hianime gogoanime animepahe torrentio mediafusion comet annatar knightcrawler jackettio stremthru nuvio'.split(' '));

export function isGenericStreamLabel(text, scraperName, titleYearsOrNumbers = []) {
  const lower = String(text || '').toLowerCase().trim();
  if (!lower) return false;
  if (GENERIC_EXACT.has(lower) || SCRAPER_TOKENS.has(lower)) return true;
  const years = new Set(titleYearsOrNumbers.map(Number));
  let stripped = lower
    .replace(/\b(?:server|source|stream|link|mirror|worker|drop|direct|download|backup|main|alpha|beta)\s*\d*\b/g, ' ')
    .replace(/\b(?:hubcloud|gdflix|pixeldrain|gofile|fsl|vcloud|gdrive|drive|fastcloud|cf|cloudflare|r2|desiupload|indiashare|filepress|10gbps|1gbps|line|speed|ultra|high|bandwidth|cdn|cloud)\b/g, ' ')
    .replace(/\b(?:4k|2160p?|1440p?|1080p?|720p?|480p?|360p?|uhd|fhd|hd|sd|auto|hls|m3u8|embed|direct|fast|vip|normal|default|bluray|web-?dl|webrip|brrip|dvdrip|remux|hevc|x265|x264|avc|10bit|hdr|dovi|sdr|aac|atmos|truehd|ddp|multi|dual\s*audio|english|hindi|tamil|telugu|sub|dub|uncensored|seeds?|peers?)\b/g, ' ')
    .replace(/[💾👤👥]|size:?|\d+(?:\.\d+)?\s*(?:gbps|mbps|kbps|gb|mb|gib|mib|kb|kib|bit|fps|hz|ch)/gi, ' ')
    .replace(/(?<!\d)(?:19|20)\d{2}(?!\d)/g, m => (years.has(Number(m)) ? m : ' '));
  for (const token of SCRAPER_TOKENS) stripped = stripped.replace(new RegExp(`\\b${token}\\b`, 'g'), ' ');
  stripped = stripped.replace(/[^\p{L}\p{Nd}\s]/gu, ' ').replace(/\s+/g, ' ').trim();
  if (!stripped || GENERIC_EXACT.has(stripped) || SCRAPER_TOKENS.has(stripped)) return true;
  const words = stripped.split(' ').filter(Boolean);
  if (words.length && words.every(w => GENERIC_EXACT.has(w) || SCRAPER_TOKENS.has(w))) return true;
  if (scraperName) {
    const clean = String(scraperName).toLowerCase().trim();
    if (clean) {
      const remainder = stripped.replace(clean, '').trim();
      if (stripped === clean || remainder === '' || GENERIC_EXACT.has(remainder) || SCRAPER_TOKENS.has(remainder)) return true;
    }
  }
  return stripped.length < 3;
}

function hasTitleTokensBeyondTechSpecs(raw) {
  const cleaned = String(raw || '').toLowerCase()
    .replace(/\b(?:2160p?|1440p?|1080p?|720p?|576p?|480p?|360p?|4k|2k|uhd|fhd|hd|sd|cam|ts|hdts|hdrip)\b/g, ' ')
    .replace(/\b(?:web-?dl|webrip|bluray|blu-ray|bdrip|brrip|dvdrip|remux|hdtv|dash|hls|m3u8|mkv|mp4|avi|ts)\b/g, ' ')
    .replace(/\b(?:hdr10\+?|hdr|hlg|dovi|dolby\s*vision|dv|sdr|10bit|8bit|hevc|avc|av1|vp9|[hx]\.?265|[hx]\.?264)\b/g, ' ')
    .replace(/\b(?:ddp\d*(?:\.\d)?|dd\+?|dts-?hd(?:\s*ma)?|dts|atmos|truehd|eac3|ac3|aac|flac|opus|mp3|multi|dual\s*audio)\b/g, ' ')
    .replace(/(?:~?\d+(?:\.\d+)?\s*(?:gbps|mbps|kbps|gb|mb|gib|mib|kb|kib|fps|hz|ch))/g, ' ')
    .replace(/\b(?:source|audio|subtitles?|lang|server|mirror)\s*:/g, ' ')
    .replace(/[^\p{L}\p{Nd}\s]/gu, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  return cleaned.length >= 2;
}

function decodeMagnetDn(raw) {
  if (!/^magnet:/i.test(String(raw || ''))) return null;
  const m = String(raw).match(/[?&]dn=([^&]+)/i);
  if (!m) return null;
  try { return decodeURIComponent(m[1].replace(/\+/g, ' ')); } catch { return m[1].replace(/\+/g, ' '); }
}

function mediaLine(lines, scraperName, years) {
  return lines.find(line => {
    const l = String(line || '').trim();
    if (!l || isGenericStreamLabel(l, scraperName, years) || !hasTitleTokensBeyondTechSpecs(l)) return false;
    return /\.(mkv|mp4|avi|ts)(\?|$)/i.test(l)
      || /\bS\d{1,2}[\s._-]*E\d{1,3}\b/i.test(l)
      || (/\b(?:2160p|1080p|720p|bluray|web-?dl|remux)\b/i.test(l) && l.split(/[ ._]/).filter(Boolean).length >= 3);
  });
}

export function scoreStream(hints, stream = {}) {
  if (!hints || !hints.titles?.length) return { score: 0.9, accepted: true, reason: 'No metadata hints' };
  const type = String(hints.type || '').toLowerCase();
  const isMovie = type === 'movie';
  const rawTitles = [...new Set([...(hints.titles || []), hints.originalTitle, ...(hints.alternativeTitles || []), ...Object.values(hints.seasonNames || {}), hints.seasonTitle, hints.romajiTitle, hints.englishTitle, hints.nativeTitle].filter(Boolean))];
  const titleYearsOrNumbers = new Set(rawTitles.flatMap(t => String(t).match(/(?<!\d)(?:19|20)\d{2}(?!\d)/g) || []).map(Number));
  const scraperName = stream._source || stream.addonNames?.[0] || stream.name || '';
  const magnetDn = decodeMagnetDn(stream.magnet || stream.url);
  let filenameHint = String(stream.filename || magnetDn || '').trim() || null;
  if (!filenameHint) {
    const lines = [stream.title, stream.description].filter(Boolean).flatMap(x => String(x).split(/\r?\n/));
    filenameHint = mediaLine(lines, scraperName, [...titleYearsOrNumbers])?.trim() || null;
  }
  if (!filenameHint && stream.url && !/^magnet:/i.test(stream.url)) {
    try {
      const origin = typeof location !== 'undefined' ? location.origin : 'http://localhost';
      const seg = new URL(String(stream.url), origin).pathname.split('/').pop();
      if (seg && (/\.(mkv|mp4|avi|ts)(\?|$)/i.test(seg) || /1080p|2160p/i.test(seg))) filenameHint = decodeURIComponent(seg);
    } catch {}
  }
  const streamTitle = String(stream.title || stream.name || '').trim();
  const candidateText = [filenameHint, streamTitle, stream.description].filter(Boolean).join(' ').trim();
  if (!candidateText) return { score: 0.65, accepted: true, reason: 'Empty stream label' };

  const isTitleGeneric = streamTitle && isGenericStreamLabel(streamTitle, scraperName, [...titleYearsOrNumbers]);
  const isDnGeneric = !magnetDn || isGenericStreamLabel(magnetDn, scraperName, [...titleYearsOrNumbers]);
  if (isTitleGeneric && isDnGeneric) {
    const combined = [streamTitle, stream.description, filenameHint].filter(Boolean).join(' ');
    const wrongSe = combined.match(/\bS(\d{1,2})[\s._-]*E(\d{1,3})\b/i);
    if (isMovie && wrongSe) return { score: 0, accepted: false, reason: 'TV markers on movie' };
    if (!isMovie && wrongSe) {
      const sNum = Number(wrongSe[1]), eNum = Number(wrongSe[2]);
      if (hints.season && sNum !== Number(hints.season)) return { score: 0, accepted: false, reason: `Season mismatch S${sNum}` };
      if (hints.episode && eNum !== Number(hints.episode) && eNum !== Number(hints.absoluteEpisode || 0)) return { score: 0, accepted: false, reason: `Episode mismatch E${eNum}` };
    }
    const pure = /vidmoly|streamtape|filemoon|doodstream|server 1|server 2|^(auto|hls|default)$/i.test(streamTitle);
    return { score: pure ? 0.65 : 0.78, accepted: true, reason: pure ? 'Generic embed pass-through' : 'Host label trusted' };
  }

  let releaseCandidate = filenameHint;
  if (!releaseCandidate && !streamTitle.includes('\n')) releaseCandidate = streamTitle;
  if (!releaseCandidate) {
    releaseCandidate = streamTitle.split(/\r?\n/).map(x => x.trim()).find(line => line && !isGenericStreamLabel(line, scraperName, [...titleYearsOrNumbers]) && hasTitleTokensBeyondTechSpecs(line)) || streamTitle;
  }

  const rangeMatch = releaseCandidate.match(/\bS(\d{1,2})[\s._-]*E(\d{1,3})\s*[-~]\s*E?(\d{1,3})\b/i)
    || releaseCandidate.match(/\bE(?:pisode)?[\s._-]*(\d{1,3})\s*[-~]\s*E?(\d{1,3})\b/i)
    || releaseCandidate.match(/(?:\b|\[)(\d{1,3})\s*[-~]\s*(\d{1,3})(?:\b|\])/);
  let isRangeMatched = false;
  if (rangeMatch && !isMovie) {
    const season = rangeMatch[3] ? Number(rangeMatch[1]) : null;
    const start = Number(rangeMatch[3] ? rangeMatch[2] : rangeMatch[1]);
    const end = Number(rangeMatch[3] ? rangeMatch[3] : rangeMatch[2]);
    const ep = Number(hints.episode || 0), abs = Number(hints.absoluteEpisode || 0);
    if (start <= end && ((ep && ep >= start && ep <= end) || (abs && abs >= start && abs <= end))
      && (!season || !hints.season || season === Number(hints.season))) isRangeMatched = true;
  }
  const isCompletePack = /complete series|complete season|season complete|\b(?:complete|batch|full\s*season|all\s*episodes)\b/i.test(releaseCandidate);
  const seasonOnlyMatch = releaseCandidate.match(/\bS(?:eason)?\s*(\d{1,2})\b/i);
  const streamSeasonOnly = seasonOnlyMatch ? Number(seasonOnlyMatch[1]) : null;
  const hasExplicitEpisode = /\bE(\d{1,3})\b|\b(?:ep|episode)\s*(\d{1,3})\b/i.test(releaseCandidate);
  const isSeasonPack = !isMovie && (isCompletePack || (streamSeasonOnly != null && !hasExplicitEpisode))
    && (!hints.season || streamSeasonOnly == null || streamSeasonOnly === Number(hints.season));

  const seMatch = releaseCandidate.match(/\bS(\d{1,2})[\s._-]*E(\d{1,3})\b/i)
    || releaseCandidate.match(/\bSeason\s*(\d{1,2})\s*Episode\s*(\d{1,3})\b/i)
    || releaseCandidate.match(/\b(\d{1,2})x(\d{1,3})\b/i);
  const streamSeason = seMatch ? Number(seMatch[1]) : streamSeasonOnly;
  const codecNums = new Set([240, 360, 480, 576, 720, 1080, 1440, 2160, 264, 265]);
  const bracketNum = Number((releaseCandidate.match(/\[(\d{1,3})\]/) || [])[1] || 0) || null;
  const streamEpisode = seMatch ? Number(seMatch[2])
    : Number((releaseCandidate.match(/\b(?:ep|episode|e)[\s._-]*(\d{1,3})\b/i) || [])[1] || 0) || (bracketNum && !codecNums.has(bracketNum) ? bracketNum : null)
      || Number((releaseCandidate.match(/\s-\s+(\d{1,3})\b/) || [])[1] || 0) || null;

  if (isMovie && (/\bS\d{1,2}[\s._-]*E\d{1,3}\b/i.test(releaseCandidate) || /\bSeason\s*\d+\b/i.test(releaseCandidate) || isCompletePack)) {
    return { score: 0, accepted: false, reason: 'TV markers on movie' };
  }

  let episodeBonus = 0;
  if (!isMovie) {
    if (isRangeMatched) episodeBonus = 0.25;
    else if (isSeasonPack) episodeBonus = 0.2;
    else {
      if (streamSeason != null && hints.season && streamSeason !== Number(hints.season)) {
        const animeAbs = type === 'anime' && streamEpisode != null && hints.absoluteEpisode && streamEpisode === Number(hints.absoluteEpisode);
        if (!animeAbs) return { score: 0, accepted: false, reason: `Season mismatch S${streamSeason}` };
      }
      if (streamEpisode != null && hints.episode) {
        const ep = Number(hints.episode), abs = Number(hints.absoluteEpisode || 0);
        if (streamEpisode !== ep && (!abs || streamEpisode !== abs)) return { score: 0, accepted: false, reason: `Episode mismatch E${streamEpisode}` };
        episodeBonus = 0.25;
      } else if (streamSeason != null && streamSeason === Number(hints.season) && !hints.episode) episodeBonus = 0.15;
    }
  }

  let rawReleaseTitle = releaseCandidate;
  const epCut = rawReleaseTitle.match(/\bS\d{1,2}[\s._-]*E\d{1,3}\b|\b(?:ep|episode|e)[\s._-]*\d{1,3}\b|\s-\s+\d{1,3}\b|\[\d{1,3}\]/i);
  if (epCut && epCut.index > 1) rawReleaseTitle = rawReleaseTitle.slice(0, epCut.index);
  else {
    const years = [...rawReleaseTitle.matchAll(/(?<!\d)(?:19|20)\d{2}(?!p|\d)/g)].map(m => m[0]).filter(y => !titleYearsOrNumbers.has(Number(y)));
    if (years.length) {
      const idx = rawReleaseTitle.indexOf(years[0]);
      if (idx > 2) rawReleaseTitle = rawReleaseTitle.slice(0, idx);
    }
  }
  rawReleaseTitle = rawReleaseTitle.replace(/[._]/g, ' ').trim();
  const normCandidateTitle = normalizeTitle(rawReleaseTitle) || normalizeTitle(releaseCandidate);
  const allHintTitles = rawTitles.map(normalizeTitle).filter(Boolean);
  const maxTitleSim = allHintTitles.length ? Math.max(...allHintTitles.map(t => jaroWinkler(t, normCandidateTitle))) : 0;

  const candidateYears = [...releaseCandidate.matchAll(/(?<!\d)((?:19|20)\d{2})(?!p|\d)/g)].map(m => Number(m[1]));
  const streamYear = candidateYears.find(y => !titleYearsOrNumbers.has(y)) ?? (titleYearsOrNumbers.size === 0 || candidateYears.length > 1 ? candidateYears[0] : undefined);
  const targetYears = [hints.premiereYear, hints.year, hints.seasonYears?.[hints.season]].filter(Boolean).map(Number);
  let yearBonus = 0;
  if (streamYear && targetYears.length) {
    const diff = Math.min(...targetYears.map(y => Math.abs(streamYear - y)));
    // A different year plus extra words around the requested title is a different
    // show (e.g. "Ek Farzi Love Story" vs "Farzi"), even when Jaro-Winkler is
    // high because the requested title is a substring.
    const hintWords = new Set(allHintTitles.flatMap(t => t.split(' ')));
    const extraWords = normCandidateTitle.split(' ').filter(w => w && !hintWords.has(w));
    const strictMismatch = diff > 1 && (maxTitleSim < 0.75 || extraWords.length > 0);
    if ((isMovie && diff > 2) || strictMismatch) return { score: 0, accepted: false, reason: `Year mismatch ${streamYear}` };
    yearBonus = diff === 0 ? 0.2 : diff === 1 ? 0.1 : -0.15;
  }
  const sequelMismatch = hasNumeralOrSubtitleMismatch(rawTitles, rawReleaseTitle);
  if (sequelMismatch && ((streamYear && targetYears.length && !targetYears.includes(streamYear)) || maxTitleSim < 0.45)) {
    return { score: 0, accepted: false, reason: 'Sequel mismatch' };
  }
  const sequelPenalty = sequelMismatch ? -0.3 : 0;
  const finalScore = clamped(maxTitleSim * 0.7 + yearBonus + episodeBonus + sequelPenalty);
  const accepted = isRangeMatched || isSeasonPack ? maxTitleSim >= 0.5 : (maxTitleSim >= 0.35 && finalScore >= 0.35);
  const score = isRangeMatched || isSeasonPack ? (accepted ? Math.max(0.8, finalScore) : finalScore) : finalScore;
  return { score, accepted, reason: accepted ? `Verified ${score.toFixed(2)}` : `Title similarity ${maxTitleSim.toFixed(2)}` };
}
