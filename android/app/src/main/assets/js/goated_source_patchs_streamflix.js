// When its websocket fails, StreamFlix invents a link ("... (Fallback)") from the config base. That file is not in
// the catalogue, so it never plays. Drop those made-up rows.
;(function () {
  function clean(list) {
    if (!Array.isArray(list)) return list;
    var out = [];
    for (var i = 0; i < list.length; i++) {
      var s = list[i];
      if (!s) continue;
      if (/\(fallback\)/i.test(String(s.title || ''))) continue;
      out.push(s);
    }
    return out;
  }
  function wrap(o) {
    return function () { return Promise.resolve(o.apply(this, arguments)).then(clean); };
  }
  if (typeof module !== 'undefined' && module.exports && module.exports.getStreams) module.exports.getStreams = wrap(module.exports.getStreams);
  if (typeof globalThis !== 'undefined' && globalThis.getStreams) globalThis.getStreams = wrap(globalThis.getStreams);
})();
