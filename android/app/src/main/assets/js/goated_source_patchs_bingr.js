;(function () {
  var SEAL_KEY = 'vY7#qL2!mZ9@wK4$';
  var ORIGINS = ['https://bingr.ac', 'https://vidly.pro'];

  function b64UrlBytes(s) {
    var b64 = String(s).replace(/-/g, '+').replace(/_/g, '/');
    while (b64.length % 4) b64 += '=';
    var bin = atob(b64);
    var out = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i) & 255;
    return out;
  }

  function unseal(payload) {
    if (!payload || payload.indexOf('v1.') !== 0) throw new Error('bad sealed payload');
    var raw = b64UrlBytes(payload.slice(3));
    var nonce = raw.subarray(0, 12);
    var data = new Uint8Array(raw.subarray(12));
    var st = [];
    for (var n = 0; n < 4; n++) {
      var r = (0x811c9dc5 ^ Math.imul(0x9e3779b9, n)) >>> 0;
      for (var i = 0; i < SEAL_KEY.length; i++) r = Math.imul(r ^ SEAL_KEY.charCodeAt(i), 0x1000193) >>> 0;
      for (var j = 0; j < nonce.length; j++) r = Math.imul(r ^ nonce[j], 0x1000193) >>> 0;
      st.push(r);
    }
    var a = st[0], b = st[1], c = st[2], d = st[3], keystream = 0;
    for (var k = 0; k < data.length; k++) {
      if ((k & 3) === 0) {
        c >>>= 0; d >>>= 0;
        var t = ((a >>>= 0) + (b >>>= 0)) | 0;
        a = b ^ (b >>> 9);
        b = (c + (c << 3)) | 0;
        c = ((c << 21) | (c >>> 11)) + (t = (t + (d = (d + 1) | 0)) | 0) | 0;
        keystream = t >>> 0;
      }
      data[k] ^= (keystream >>> ((k & 3) * 8)) & 255;
    }
    return JSON.parse(new TextDecoder('utf-8').decode(data));
  }

  function extractWatchTokens(html) {
    var m = html.match(/\\"sealed\\":\\"(v1\.[^\\"]+)\\",\\"token\\":\\"([^\\"]+)\\"/) ||
            html.match(/"sealed":"(v1\.[^"]+)","token":"([^"]+)"/);
    if (!m) return null;
    return { sealed: m[1], token: m[2] };
  }

  function buildWatchUrl(origin, tmdbId, mediaType, season, episode, extraArgs) {
    var s = season || 1, e = episode || 1;
    if (origin.indexOf('bingr.ac') >= 0) {
      return mediaType === 'movie'
        ? origin + '/watch/movie/' + encodeURIComponent(tmdbId)
        : origin + '/watch/tv/' + encodeURIComponent(tmdbId) + '/' + s + '/' + e;
    }
    if (mediaType === 'anime' && extraArgs && extraArgs.anilistId) {
      return origin + '/anime/' + encodeURIComponent(extraArgs.anilistId) + '/' + e;
    }
    return mediaType === 'movie'
      ? origin + '/movie/' + encodeURIComponent(tmdbId)
      : origin + '/tv/' + encodeURIComponent(tmdbId) + '/' + s + '/' + e;
  }

  function buildSourcesUrl(origin, kind, token, providerId, tmdbId, season, episode, extraArgs) {
    var qs = 'kind=' + encodeURIComponent(kind) +
      '&t=' + encodeURIComponent(token) +
      '&provider=' + encodeURIComponent(providerId);
    if (kind === 'anime' && extraArgs && extraArgs.anilistId) {
      qs += '&anilist=' + encodeURIComponent(extraArgs.anilistId);
    } else {
      qs += '&tmdb=' + encodeURIComponent(tmdbId);
    }
    if (kind !== 'movie') {
      qs += '&s=' + encodeURIComponent(String(season || 1)) + '&e=' + encodeURIComponent(String(episode || 1));
    }
    return origin + '/api/sources?' + qs;
  }

  function parseProviderData(data, origin, mediaType, season, episode, meta, seenUrls, outStreams, subMap) {
    if (!data || !Array.isArray(data.streams)) return;
    var ua = (typeof DEFAULT_HEADERS !== 'undefined' && DEFAULT_HEADERS['User-Agent'])
      ? DEFAULT_HEADERS['User-Agent']
      : 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36';
    var streamHeaders = { 'User-Agent': ua, 'Referer': origin + '/', 'Origin': origin };
    var srvLabel = (data.provider && (data.provider.label || data.provider.id)) || 'Edge';
    var srvTag = (data.provider && data.provider.tag) ? String(data.provider.tag) : '';
    var isMovie = mediaType === 'movie';
    var epTag = !isMovie ? ('S' + String(season || 1).padStart(2, '0') + 'E' + String(episode || 1).padStart(2, '0')) : '';
    var titlePrefix = !isMovie ? (meta.title + ' ' + epTag) : (meta.title + (meta.year ? ' (' + meta.year + ')' : ''));

    for (var i = 0; i < data.streams.length; i++) {
      var st = data.streams[i];
      if (!st || !st.url || seenUrls[st.url]) continue;
      seenUrls[st.url] = true;

      if (Array.isArray(st.subtitles)) {
        for (var j = 0; j < st.subtitles.length; j++) {
          var sub = st.subtitles[j];
          if (sub && sub.url) {
            var sName = sub.label || sub.lang || sub.name || 'English';
            var sk = sName + '|' + sub.url;
            if (!subMap[sk]) subMap[sk] = { url: sub.url, language: sName, lang: sName, name: sName, headers: streamHeaders };
          }
        }
      }

      var rawLang = st.language || (srvTag === 'MULTI' ? 'multi' : meta.originalLanguage);
      var langInfo = getLanguageInfo(rawLang);
      var qRaw = st.quality || (srvTag === '4K' ? '4K' : '1080p');
      var qualityLabel = normalizeQualityLabel(qRaw);
      var isHls = st.type === 'hls' || st.url.indexOf('.m3u8') >= 0;
      var isAdaptive = isHls && (qualityLabel === 'Auto' || st.url.toLowerCase().indexOf('master') >= 0);
      var streamTypeLabel = isAdaptive ? 'Adaptive HLS' : (isHls ? 'HLS' : 'Direct MP4');
      var tech = extractMediaTags([st.quality, st.label, st.url, srvTag].filter(Boolean).join(' '));
      var techSuffix = tech.tags.length > 0 ? (' [' + tech.tags.join(' · ') + ']') : '';

      outStreams.push({
        name: 'Bingr | ' + srvLabel + ' • ' + langInfo.name + ' [' + langInfo.tag + '] (' + qualityLabel + ')' + techSuffix,
        title: titlePrefix + ' [' + langInfo.tag + '] - Bingr ' + srvLabel + ' [' + qualityLabel + ']' + techSuffix,
        rawTitle: titlePrefix + ' ' + qualityLabel + ' [' + langInfo.tag + ']',
        description: [streamTypeLabel, qualityLabel, langInfo.name].concat(tech.tags).join(' • '),
        url: st.url,
        quality: qualityLabel,
        isAdaptive: isAdaptive,
        streamType: streamTypeLabel,
        size: isMovie ? '2.0 GB' : '750 MB',
        type: isHls ? 'm3u8' : 'mp4',
        format: isHls ? 'hls' : 'mp4',
        container: isHls ? 'hls' : 'mp4',
        provider: 'bingr',
        server: 'Bingr',
        subServer: srvLabel,
        language: langInfo.code,
        audio: { isMulti: langInfo.code === 'multi', primary: langInfo.name, tag: langInfo.tag, badge: '[' + langInfo.tag + ']' },
        hdrType: tech.hdrType,
        codec: tech.codec,
        audioFormat: tech.audioFormat,
        sourceType: tech.sourceType,
        tags: tech.tags,
        headers: streamHeaders
      });
    }
  }

  var patchedGetStreams = async function (tmdbId, mediaType, season, episode, extraArgs) {
    var callArgs = (typeof globalThis !== 'undefined' && globalThis.__CALL_ARGS__) || {};
    extraArgs = Object.assign({}, callArgs, extraArgs || {});
    if (!tmdbId) return [];

    var kind = mediaType === 'movie' ? 'movie' : (mediaType === 'anime' && extraArgs.anilistId ? 'anime' : 'tv');
    var meta = await resolveMetadata(tmdbId, mediaType, extraArgs);
    var ua = (typeof DEFAULT_HEADERS !== 'undefined' && DEFAULT_HEADERS['User-Agent'])
      ? DEFAULT_HEADERS['User-Agent']
      : 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36';

    for (var oi = 0; oi < ORIGINS.length; oi++) {
      var origin = ORIGINS[oi];
      try {
        var watchUrl = buildWatchUrl(origin, tmdbId, mediaType, season, episode, extraArgs);
        var pageRes = await fetchWithTimeout(watchUrl, {
          headers: { 'User-Agent': ua, 'Accept': 'text/html,application/xhtml+xml' }
        }, 8000);
        if (!pageRes || !pageRes.ok) continue;
        var html = await pageRes.text();
        var tokens = extractWatchTokens(html);
        if (!tokens) continue;

        var initial = unseal(tokens.sealed);
        var seenUrls = {};
        var allStreams = [];
        var subMap = {};
        parseProviderData(initial, origin, mediaType, season, episode, meta, seenUrls, allStreams, subMap);

        var initialId = initial && initial.provider && initial.provider.id;
        var servers = Array.isArray(initial && initial.servers) ? initial.servers : [];
        var reqHeaders = { 'User-Agent': ua, 'Referer': watchUrl };
        var fetches = [];
        for (var si = 0; si < servers.length; si++) {
          var srv = servers[si];
          if (!srv || !srv.id || srv.id === initialId) continue;
          (function (srvId) {
            var srcUrl = buildSourcesUrl(origin, kind, tokens.token, srvId, tmdbId, season, episode, extraArgs);
            fetches.push(
              fetchWithTimeout(srcUrl, { headers: reqHeaders }, 7000)
                .then(function (r) { return r && r.ok ? r.text() : null; })
                .then(function (txt) {
                  if (!txt || txt.indexOf('v1.') !== 0) return null;
                  return unseal(txt.trim());
                })
                .catch(function () { return null; })
            );
          })(srv.id);
        }

        var extra = await Promise.all(fetches);
        for (var ei = 0; ei < extra.length; ei++) {
          if (extra[ei]) parseProviderData(extra[ei], origin, mediaType, season, episode, meta, seenUrls, allStreams, subMap);
        }

        var subsList = [];
        for (var sk in subMap) subsList.push(subMap[sk]);
        if (subsList.length > 0) {
          for (var k = 0; k < allStreams.length; k++) allStreams[k].subtitles = subsList;
        }
        if (allStreams.length > 0) return allStreams;
      } catch (err) {}
    }
    return [];
  };

  getStreams = patchedGetStreams;
  if (typeof globalThis !== 'undefined') globalThis.getStreams = patchedGetStreams;
  if (typeof module !== 'undefined' && module.exports) module.exports.getStreams = patchedGetStreams;
})();
