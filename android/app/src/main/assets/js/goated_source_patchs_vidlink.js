// VidLink's signed CDN links (bcdn.hakunaymatata.com) answer 206 to a plain request, but a Referer
// gets 429 and a browser User-Agent gets 428. The local proxy sends the app's browser User-Agent when a stream has
// none, so the headers are replaced: no Referer/Origin, and a plain curl User-Agent that the CDN accepts.
;(function () {
  function clean(list) {
    if (!Array.isArray(list)) return list;
    for (var i = 0; i < list.length; i++) {
      var s = list[i];
      if (!s || !s.url) continue;
      var h = s.headers && typeof s.headers === 'object' ? s.headers : {};
      for (var k in h) {
        var lk = String(k).toLowerCase();
        if (lk === 'referer' || lk === 'origin' || lk === 'user-agent') delete h[k];
      }
      h['User-Agent'] = 'curl/8.12.1';
      s.headers = h;
    }
    return list;
  }
  function wrap(o) {
    return function () { return Promise.resolve(o.apply(this, arguments)).then(clean); };
  }
  if (typeof module !== 'undefined' && module.exports && module.exports.getStreams) module.exports.getStreams = wrap(module.exports.getStreams);
  if (typeof globalThis !== 'undefined' && globalThis.getStreams) globalThis.getStreams = wrap(globalThis.getStreams);
})();
