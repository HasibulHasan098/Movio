// a rejected promise nobody has handled yet aborts the whole run in quickjs-kt: give every promise a no-op handler before it can be rejected
(function () {
  var Orig = Promise, T = Promise.prototype.then, N = function () {};
  Promise.reject = function (e) {
    var rej, p = new Orig(function (_, r) { rej = r; });
    T.call(p, undefined, N);
    rej(e);
    return p;
  };
})();
// quickjs-kt aborts the whole run on any rejected promise nobody handles; every derived promise gets a no-op handler so only real handlers matter
(function () {
  var T = Promise.prototype.then, N = function () {};
  Promise.prototype.then = function (a, b) { var p = T.call(this, a, b); T.call(p, undefined, N); return p; };
})();
// What QuickJS lacks and the provider scripts (and the cheerio / crypto-js bundle) expect from Node: Buffer, URL,
// URLSearchParams, timers, crypto.getRandomValues, console. `__host` is the Kotlin side (fetch / timer / result / take).
(function (g) {
  g.global = g; g.self = g; g.window = g;
  g.console = { log() {}, info() {}, debug() {}, warn() {}, error() {}, trace() {} };
  g.process = { env: {}, argv: [], version: 'v18.0.0', versions: {}, platform: 'linux', nextTick: function (f) { var a = [].slice.call(arguments, 1); Promise.resolve().then(function () { f.apply(null, a); }); }, cwd: function () { return '/'; }, hrtime: function () { return [0, 0]; } };

  // ---- timers (the wait itself happens in Kotlin) ----
  var timers = {}, tid = 0;
  function arm(id, ms) { __sleep(ms, id).then(function () { var t = timers[id]; if (!t) return; if (t.rep) arm(id, t.rep); else delete timers[id]; try { t.fn.apply(null, t.a); } catch (e) {} }); }
  g.setTimeout = function (fn, ms) { var a = [].slice.call(arguments, 2); var id = ++tid; timers[id] = { fn: fn, a: a, rep: 0 }; arm(id, Math.max(0, ms | 0)); return id; };
  g.setInterval = function (fn, ms) { var a = [].slice.call(arguments, 2); var id = ++tid; ms = Math.max(1, ms | 0); timers[id] = { fn: fn, a: a, rep: ms }; arm(id, ms); return id; };
  g.setImmediate = function (fn) { var a = [].slice.call(arguments, 1); return g.setTimeout.apply(null, [fn, 0].concat(a)); };
  g.clearTimeout = g.clearInterval = g.clearImmediate = function (id) { if (timers[id]) { delete timers[id]; try { __wake(id); } catch (e) {} } };
  g.queueMicrotask = function (f) { Promise.resolve().then(f); };
  g.performance = { now: function () { return Date.now(); } };
  g.structuredClone = function (o) { return JSON.parse(JSON.stringify(o)); };

  // ---- fetch bridge ----
  g.__httpFetch = function (url, method, headers, body, redirect) {
    return __hostFetch(String(url), String(method), JSON.stringify(headers || {}), String(body || ''), String(redirect || 'follow')).then(function (s) { var r = JSON.parse(s); if (r && r.error) throw new TypeError('Network request failed: ' + r.error); return r; });
  };
  // ---- crypto ----
  g.crypto = { getRandomValues: function (a) { for (var i = 0; i < a.length; i++) a[i] = Math.floor(Math.random() * 256); return a; }, randomUUID: function () { return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function (c) { var r = Math.random() * 16 | 0; return (c === 'x' ? r : (r & 3 | 8)).toString(16); }); } };

  // ---- utf-8 / base64 helpers ----
  function utf8Encode(s) {
    var out = [];
    for (var i = 0; i < s.length; i++) {
      var c = s.charCodeAt(i);
      if (c >= 0xd800 && c < 0xdc00 && i + 1 < s.length) { var d = s.charCodeAt(i + 1); if (d >= 0xdc00 && d < 0xe000) { c = 0x10000 + ((c - 0xd800) << 10) + (d - 0xdc00); i++; } }
      if (c < 0x80) out.push(c);
      else if (c < 0x800) out.push(0xc0 | c >> 6, 0x80 | c & 63);
      else if (c < 0x10000) out.push(0xe0 | c >> 12, 0x80 | c >> 6 & 63, 0x80 | c & 63);
      else out.push(0xf0 | c >> 18, 0x80 | c >> 12 & 63, 0x80 | c >> 6 & 63, 0x80 | c & 63);
    }
    return out;
  }
  function utf8Decode(b, s, e) {
    var out = '', i = s;
    while (i < e) {
      var c = b[i++];
      if (c < 0x80) out += String.fromCharCode(c);
      else if (c >= 0xc0 && c < 0xe0) out += String.fromCharCode((c & 31) << 6 | b[i++] & 63);
      else if (c >= 0xe0 && c < 0xf0) { var c2 = b[i++], c3 = b[i++]; out += String.fromCharCode((c & 15) << 12 | (c2 & 63) << 6 | c3 & 63); }
      else if (c >= 0xf0) { var a2 = b[i++], a3 = b[i++], a4 = b[i++]; var cp = ((c & 7) << 18 | (a2 & 63) << 12 | (a3 & 63) << 6 | a4 & 63) - 0x10000; out += String.fromCharCode(0xd800 + (cp >> 10), 0xdc00 + (cp & 1023)); }
      else out += '�';
    }
    return out;
  }
  var B64 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
  function b64Encode(b, s, e, url) {
    var out = '', i;
    for (i = s; i + 2 < e; i += 3) { var n = b[i] << 16 | b[i + 1] << 8 | b[i + 2]; out += B64[n >> 18 & 63] + B64[n >> 12 & 63] + B64[n >> 6 & 63] + B64[n & 63]; }
    if (e - i === 1) { var n1 = b[i] << 16; out += B64[n1 >> 18 & 63] + B64[n1 >> 12 & 63] + '=='; }
    else if (e - i === 2) { var n2 = b[i] << 16 | b[i + 1] << 8; out += B64[n2 >> 18 & 63] + B64[n2 >> 12 & 63] + B64[n2 >> 6 & 63] + '='; }
    if (url) out = out.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    return out;
  }
  function b64Decode(str) {
    str = String(str).replace(/-/g, '+').replace(/_/g, '/').replace(/[^A-Za-z0-9+/]/g, '');
    var out = [], bits = 0, acc = 0;
    for (var i = 0; i < str.length; i++) { acc = acc << 6 | B64.indexOf(str[i]); bits += 6; if (bits >= 8) { bits -= 8; out.push(acc >> bits & 255); } }
    return out;
  }

  // ---- Buffer ----
  class Buffer extends Uint8Array {
    static from(v, enc, len) {
      var arr;
      if (typeof v === 'string') {
        enc = (enc || 'utf8').toLowerCase();
        if (enc === 'base64' || enc === 'base64url') arr = b64Decode(v);
        else if (enc === 'hex') { arr = []; for (var i = 0; i + 1 < v.length; i += 2) arr.push(parseInt(v.substr(i, 2), 16) & 255); }
        else if (enc === 'binary' || enc === 'latin1' || enc === 'ascii') { arr = []; for (var j = 0; j < v.length; j++) arr.push(v.charCodeAt(j) & 255); }
        else if (enc === 'utf16le' || enc === 'ucs2' || enc === 'utf-16le') { arr = []; for (var k = 0; k < v.length; k++) { var c = v.charCodeAt(k); arr.push(c & 255, c >> 8); } }
        else arr = utf8Encode(v);
      } else if (v instanceof ArrayBuffer) { arr = new Uint8Array(v, enc || 0, len === undefined ? undefined : len); }
      else if (v && v.buffer instanceof ArrayBuffer && v.byteLength !== undefined && !Array.isArray(v)) { arr = new Uint8Array(v.buffer, v.byteOffset, v.byteLength); }
      else if (v && v.type === 'Buffer' && Array.isArray(v.data)) arr = v.data;
      else arr = Array.prototype.slice.call(v || []);
      var b = new Buffer(arr.length); b.set(arr); return b;
    }
    static alloc(n, fill) { var b = new Buffer(n); if (fill !== undefined) b.fill(typeof fill === 'string' ? fill.charCodeAt(0) : fill); return b; }
    static allocUnsafe(n) { return new Buffer(n); }
    static isBuffer(b) { return b instanceof Buffer; }
    static isEncoding(e) { return ['utf8', 'utf-8', 'hex', 'base64', 'base64url', 'binary', 'latin1', 'ascii', 'utf16le', 'ucs2'].indexOf(String(e).toLowerCase()) >= 0; }
    static byteLength(s, enc) { return typeof s === 'string' ? Buffer.from(s, enc).length : s.byteLength; }
    static concat(list, total) {
      if (total === undefined) { total = 0; for (var i = 0; i < list.length; i++) total += list[i].length; }
      var out = new Buffer(total), pos = 0;
      for (var j = 0; j < list.length && pos < total; j++) { out.set(list[j].subarray(0, Math.min(list[j].length, total - pos)), pos); pos += list[j].length; }
      return out;
    }
    static compare(a, b) { return a.compare(b); }
    toString(enc, s, e) {
      s = s === undefined ? 0 : Math.max(0, s); e = e === undefined ? this.length : Math.min(this.length, e); enc = (enc || 'utf8').toLowerCase();
      if (enc === 'hex') { var h = ''; for (var i = s; i < e; i++) h += (this[i] < 16 ? '0' : '') + this[i].toString(16); return h; }
      if (enc === 'base64') return b64Encode(this, s, e, false);
      if (enc === 'base64url') return b64Encode(this, s, e, true);
      if (enc === 'binary' || enc === 'latin1' || enc === 'ascii') { var o = ''; for (var j = s; j < e; j++) o += String.fromCharCode(this[j]); return o; }
      if (enc === 'utf16le' || enc === 'ucs2') { var p = ''; for (var k = s; k + 1 < e; k += 2) p += String.fromCharCode(this[k] | this[k + 1] << 8); return p; }
      return utf8Decode(this, s, e);
    }
    toJSON() { return { type: 'Buffer', data: Array.prototype.slice.call(this) }; }
    equals(o) { if (this.length !== o.length) return false; for (var i = 0; i < this.length; i++) if (this[i] !== o[i]) return false; return true; }
    compare(o) { var n = Math.min(this.length, o.length); for (var i = 0; i < n; i++) { if (this[i] !== o[i]) return this[i] < o[i] ? -1 : 1; } return this.length === o.length ? 0 : this.length < o.length ? -1 : 1; }
    slice(s, e) { return this.subarray(s, e); }
    subarray(s, e) { var u = Uint8Array.prototype.subarray.call(this, s, e); Object.setPrototypeOf(u, Buffer.prototype); return u; }
    write(str, off, len, enc) { if (typeof off === 'string') { enc = off; off = 0; len = undefined; } off = off || 0; var b = Buffer.from(str, enc); var n = Math.min(b.length, len === undefined ? this.length - off : len, this.length - off); for (var i = 0; i < n; i++) this[off + i] = b[i]; return n; }
    copy(t, ts, ss, se) { ts = ts || 0; ss = ss || 0; se = se === undefined ? this.length : se; var n = 0; for (var i = ss; i < se && ts + n < t.length; i++, n++) t[ts + n] = this[i]; return n; }
    indexOf(v, from) { if (typeof v === 'number') return Uint8Array.prototype.indexOf.call(this, v, from); var n = typeof v === 'string' ? Buffer.from(v) : v; for (var i = from || 0; i + n.length <= this.length; i++) { var ok = true; for (var j = 0; j < n.length; j++) if (this[i + j] !== n[j]) { ok = false; break; } if (ok) return i; } return -1; }
    includes(v, from) { return this.indexOf(v, from) >= 0; }
    readUInt8(o) { return this[o || 0]; }
    readUInt16BE(o) { o = o || 0; return this[o] << 8 | this[o + 1]; }
    readUInt16LE(o) { o = o || 0; return this[o + 1] << 8 | this[o]; }
    readUInt32BE(o) { o = o || 0; return (this[o] * 16777216) + (this[o + 1] << 16 | this[o + 2] << 8 | this[o + 3]); }
    readUInt32LE(o) { o = o || 0; return (this[o + 3] * 16777216) + (this[o + 2] << 16 | this[o + 1] << 8 | this[o]); }
    readInt32BE(o) { return this.readUInt32BE(o) | 0; }
    readInt32LE(o) { return this.readUInt32LE(o) | 0; }
    writeUInt8(v, o) { this[o || 0] = v; return (o || 0) + 1; }
    writeUInt16BE(v, o) { o = o || 0; this[o] = v >> 8; this[o + 1] = v; return o + 2; }
    writeUInt32BE(v, o) { o = o || 0; this[o] = v >>> 24; this[o + 1] = v >>> 16; this[o + 2] = v >>> 8; this[o + 3] = v; return o + 4; }
    writeUInt32LE(v, o) { o = o || 0; this[o + 3] = v >>> 24; this[o + 2] = v >>> 16; this[o + 1] = v >>> 8; this[o] = v; return o + 4; }
  }
  g.Buffer = Buffer;
  g.atob = function (s) { return Buffer.from(String(s), 'base64').toString('binary'); };
  g.btoa = function (s) { return Buffer.from(String(s), 'binary').toString('base64'); };
  g.TextEncoder = class { encode(s) { return new Uint8Array(utf8Encode(String(s))); } };
  g.TextDecoder = class { constructor(l) { this.l = (l || 'utf-8').toLowerCase(); } decode(b) { if (!b) return ''; var u = b.buffer ? new Uint8Array(b.buffer, b.byteOffset, b.byteLength) : new Uint8Array(b); return this.l.indexOf('8') > 0 ? utf8Decode(u, 0, u.length) : Buffer.from(u).toString('latin1'); } };

  // ---- URLSearchParams / URL ----
  function enc(s) { return encodeURIComponent(s).replace(/%20/g, '+').replace(/[!'()~]/g, function (c) { return '%' + c.charCodeAt(0).toString(16).toUpperCase(); }); }
  function dec(s) { try { return decodeURIComponent(String(s).replace(/\+/g, ' ')); } catch (e) { return String(s); } }
  class URLSearchParams {
    constructor(init) {
      this._l = [];
      if (!init) return;
      if (typeof init === 'string') { if (init[0] === '?') init = init.slice(1); init.split('&').forEach(function (p) { if (!p) return; var i = p.indexOf('='); this._l.push(i < 0 ? [dec(p), ''] : [dec(p.slice(0, i)), dec(p.slice(i + 1))]); }, this); }
      else if (init instanceof URLSearchParams) this._l = init._l.map(function (p) { return p.slice(); });
      else if (Array.isArray(init)) init.forEach(function (p) { this._l.push([String(p[0]), String(p[1])]); }, this);
      else if (typeof init[Symbol.iterator] === 'function') { for (var p of init) this._l.push([String(p[0]), String(p[1])]); }
      else Object.keys(init).forEach(function (k) { this._l.push([k, String(init[k])]); }, this);
    }
    append(k, v) { this._l.push([String(k), String(v)]); this._u(); }
    delete(k) { this._l = this._l.filter(function (p) { return p[0] !== k; }); this._u(); }
    get(k) { for (var i = 0; i < this._l.length; i++) if (this._l[i][0] === k) return this._l[i][1]; return null; }
    getAll(k) { return this._l.filter(function (p) { return p[0] === k; }).map(function (p) { return p[1]; }); }
    has(k) { return this._l.some(function (p) { return p[0] === k; }); }
    set(k, v) { var f = false; this._l = this._l.filter(function (p) { if (p[0] !== k) return true; if (f) return false; p[1] = String(v); f = true; return true; }); if (!f) this._l.push([String(k), String(v)]); this._u(); }
    sort() { this._l.sort(function (a, b) { return a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0; }); this._u(); }
    forEach(f, t) { this._l.forEach(function (p) { f.call(t, p[1], p[0], this); }, this); }
    keys() { return this._l.map(function (p) { return p[0]; })[Symbol.iterator](); }
    values() { return this._l.map(function (p) { return p[1]; })[Symbol.iterator](); }
    entries() { return this._l.map(function (p) { return [p[0], p[1]]; })[Symbol.iterator](); }
    [Symbol.iterator]() { return this.entries(); }
    get size() { return this._l.length; }
    toString() { return this._l.map(function (p) { return enc(p[0]) + '=' + enc(p[1]); }).join('&'); }
    _u() { if (this._url) { var s = this.toString(); this._url._search = s ? '?' + s : ''; } }
  }
  g.URLSearchParams = URLSearchParams;
  var DEF = { 'http:': '80', 'https:': '443', 'ftp:': '21', 'ws:': '80', 'wss:': '443' };
  function norm(path) {
    var seg = path.split('/'), out = [];
    for (var i = 0; i < seg.length; i++) { var s = seg[i]; if (s === '..') { if (out.length > 1) out.pop(); } else if (s !== '.') out.push(s); }
    var r = out.join('/'); return r || '/';
  }
  class URL {
    constructor(u, base) {
      u = String(u).trim();
      var m = /^([a-zA-Z][a-zA-Z0-9+.-]*:)(\/\/([^\/?#]*))?([^?#]*)(\?[^#]*)?(#.*)?$/.exec(u);
      if (!m) {
        if (base === undefined) throw new TypeError('Invalid URL: ' + u);
        var b = new URL(base);
        if (u.slice(0, 2) === '//') return new URL(b.protocol + u);
        var path, rest = u, q = '', h = '';
        var hi = rest.indexOf('#'); if (hi >= 0) { h = rest.slice(hi); rest = rest.slice(0, hi); }
        var qi = rest.indexOf('?'); if (qi >= 0) { q = rest.slice(qi); rest = rest.slice(0, qi); }
        if (rest === '') { path = b.pathname; if (qi < 0) q = b.search; }
        else if (rest[0] === '/') path = rest;
        else path = b.pathname.replace(/[^\/]*$/, '') + rest;
        return new URL(b.protocol + '//' + (b.username ? b.username + (b.password ? ':' + b.password : '') + '@' : '') + b.host + norm(path) + q + h);
      }
      this._protocol = m[1].toLowerCase();
      var auth = m[3] || '', at = auth.lastIndexOf('@'), cred = at >= 0 ? auth.slice(0, at) : '', hostport = at >= 0 ? auth.slice(at + 1) : auth;
      var ci = cred.indexOf(':'); this._username = ci >= 0 ? cred.slice(0, ci) : cred; this._password = ci >= 0 ? cred.slice(ci + 1) : '';
      var pm = /^(.*?)(?::(\d*))?$/.exec(hostport); this._hostname = (pm[1] || '').toLowerCase(); this._port = pm[2] && DEF[this._protocol] !== pm[2] ? pm[2] : '';
      this._pathname = m[3] !== undefined ? norm(m[4] || '/') : (m[4] || '');
      this._search = m[5] && m[5] !== '?' ? m[5] : ''; this._hash = m[6] && m[6] !== '#' ? m[6] : '';
      this._sp = new URLSearchParams(this._search); this._sp._url = this;
    }
    get protocol() { return this._protocol; } set protocol(v) { this._protocol = v; }
    get username() { return this._username; } get password() { return this._password; }
    get hostname() { return this._hostname; } set hostname(v) { this._hostname = v; }
    get port() { return this._port; } set port(v) { this._port = String(v); }
    get host() { return this._hostname + (this._port ? ':' + this._port : ''); }
    get origin() { return this._protocol + '//' + this.host; }
    get pathname() { return this._pathname; } set pathname(v) { this._pathname = v; }
    get search() { return this._search; } set search(v) { this._search = v && v[0] !== '?' ? '?' + v : v; this._sp._l = new URLSearchParams(this._search)._l; }
    get hash() { return this._hash; } set hash(v) { this._hash = v && v[0] !== '#' ? '#' + v : v; }
    get searchParams() { return this._sp; }
    get href() { return this._protocol + (this._hostname || this._protocol === 'file:' ? '//' : '') + (this._username ? this._username + (this._password ? ':' + this._password : '') + '@' : '') + this.host + this._pathname + this._search + this._hash; }
    toString() { return this.href; } toJSON() { return this.href; }
    static canParse(u, b) { try { new URL(u, b); return true; } catch (e) { return false; } }
  }
  g.URL = URL;
  g.AbortSignal = { timeout: function () { return { aborted: false, addEventListener() {}, removeEventListener() {} }; } };
})(globalThis);
