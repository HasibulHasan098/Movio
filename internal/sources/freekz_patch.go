package sources

import "strings"

// MovieBox lists every dub as its own entry ("Naruto [Hindi] S1-S2", "Naruto [English]", "… [Spanish]"). The Freekz
// provider keeps only one original and one Hindi-looking entry and labels everything else English, so most dubs never
// showed up. This script is appended to that provider: it picks the best entry of every language, and labels the
// streams with the language written in the entry's own title.
const freekzPatch = `
;(function () {
  var LANGS = { hindi:['hi','HIN'], english:['en','ENG'], tamil:['ta','TAM'], telugu:['te','TEL'], spanish:['es','SPA'], french:['fr','FRA'],
    german:['de','GER'], russian:['ru','RUS'], portuguese:['pt','POR'], italian:['it','ITA'], arabic:['ar','ARA'], japanese:['ja','JPN'],
    korean:['ko','KOR'], turkish:['tr','TUR'], indonesian:['id','IND'], thai:['th','THA'], bengali:['bn','BEN'], urdu:['ur','URD'],
    malayalam:['ml','MAL'], kannada:['kn','KAN'], chinese:['zh','CHI'], mandarin:['zh','CHI'], cantonese:['zh','CHI'], vietnamese:['vi','VIE'],
    polish:['pl','POL'], dutch:['nl','DUT'], filipino:['tl','FIL'], tagalog:['tl','FIL'], persian:['fa','PER'], ukrainian:['uk','UKR'] };
  function langOf(item) {
    var t = String(item.title || ''), m = t.match(/\[([A-Za-z ]+)\]/);
    var n = m ? m[1].trim().toLowerCase() : '';
    if (!n && item.corner) n = String(item.corner).trim().toLowerCase();
    if (LANGS[n]) return n;
    if (/\b(dub|dubbed|dual|multi)\b/i.test(t + ' ' + (item.corner || ''))) return 'dub';
    return '';
  }
  function baseTitle(t) { return cleanTitle(String(t || '').replace(/\[[^\]]*\]/g, ' ').replace(/\bS\d+\s*-\s*S\d+\b/gi, ' ')); }
  var origSelect = selectNativeCandidates;
  selectNativeCandidates = function (items, targetTitle, targetYear, isTv, season) {
    try {
      var cleanTarget = cleanTitle(targetTitle), groups = {};
      for (var i = 0; i < (items || []).length; i++) {
        var it = items[i];
        if (!it || !it.subjectId) continue;
        var type = Number(it.subjectType), score = 0, title = String(it.title || '');
        if (isTv) { if (type === 2) score += 400; else continue; } else { if (type === 1) score += 400; else continue; }
        var b = baseTitle(title);
        if (b === cleanTarget) score += 500; else if (b.indexOf(cleanTarget) === 0) score += 120; else continue;
        if (isTv && season) {
          var r = title.match(/\bS(\d+)\s*-\s*S(\d+)\b/i);
          if (r) { if (season >= +r[1] && season <= +r[2]) score += 300; else score -= 400; }
          else if (new RegExp('\b(s0*' + season + '|season\s*0*' + season + ')\b', 'i').test(title)) score += 300;
          else if (/\bs\d+\b/i.test(title)) score -= 400;
        }
        if (!isTv && targetYear && it.releaseDate && String(it.releaseDate).indexOf(String(targetYear)) === 0) score += 200;
        if (it.hasResource) score += 100;
        if (score <= 0) continue;
        var g = langOf(it) || 'original';
        if (!groups[g] || groups[g].score < score) groups[g] = { item: it, score: score };
      }
      var out = [], keys = Object.keys(groups);
      keys.sort(function (a, b) { return groups[b].score - groups[a].score; });
      for (var k = 0; k < keys.length && out.length < 7; k++) out.push(groups[keys[k]].item);
      if (out.length) return out;
    } catch (e) {}
    return origSelect(items, targetTitle, targetYear, isTv, season);
  };
  var origFetch = fetchNativeStreams;
  fetchNativeStreams = async function (candidate) {
    var res = await origFetch.apply(this, arguments);
    try {
      var key = candidate ? langOf(candidate) : '';
      var L = LANGS[key];
      if (L && res && res.streams) {
        var name = key.charAt(0).toUpperCase() + key.slice(1);
        res.streams.forEach(function (s) {
          s.name = String(s.name).replace(/\[(ENG|HIN|MULTI)\]/, '[' + L[1] + ']');
          s.title = String(s.title).replace(/\[(ENG|HIN|MULTI)\]/, '[' + L[1] + ']');
          s.description = String(s.description || '').replace(/(English|Hindi|Multi)$/, name);
          s.language = L[0];
          s.audio = { isMulti: false, primary: name, tag: L[1], badge: '[' + L[1] + ']' };
        });
      }
    } catch (e) {}
    return res;
  };
})();
`

// patchProvider appends fixes to known provider scripts.
func patchProvider(code string) string {
	if strings.Contains(code, "function selectNativeCandidates") && strings.Contains(code, "function fetchNativeStreams") {
		return code + "\n" + freekzPatch
	}
	return code
}
