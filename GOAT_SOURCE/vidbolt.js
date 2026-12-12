/**
 * VidBolt — standalone provider.
 *
 * VidBolt (https://vidbolt.xyz) is a video embed API: the player page fetches /api/resolve with a per-page
 * `x-vb-token` taken from the embed HTML. Calling /api/resolve without that token answers 403, which is why the
 * old "vidbolt" calls inside other providers looked dead. This provider loads the embed page for the requested
 * title, reuses its token, then asks every VidBolt server (Orion, Callisto, Luna, Quantum, Vega, Dracula, Stray)
 * for its direct HLS/MP4 links.
 *
 * Everything is read from the embed page, so nothing here needs updating when VidBolt rotates a server.
 */

"use strict";

/* ========================= CONFIG ========================= */
var VIDBOLT_BASE = "https://vidbolt.xyz";
var USER_AGENT = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36";
var FALLBACK_SERVERS = ["orion", "callisto", "luna", "quantum", "vega", "dracula", "stray"];
/* ========================================================= */

var LANGUAGES = {
    en: { name: "English", tag: "ENG" },
    eng: { name: "English", tag: "ENG" },
    hi: { name: "Hindi", tag: "HIN" },
    hin: { name: "Hindi", tag: "HIN" },
    ta: { name: "Tamil", tag: "TAM" },
    tam: { name: "Tamil", tag: "TAM" },
    te: { name: "Telugu", tag: "TEL" },
    tel: { name: "Telugu", tag: "TEL" },
    ml: { name: "Malayalam", tag: "MAL" },
    mal: { name: "Malayalam", tag: "MAL" },
    kn: { name: "Kannada", tag: "KAN" },
    kan: { name: "Kannada", tag: "KAN" },
    bn: { name: "Bengali", tag: "BEN" },
    ben: { name: "Bengali", tag: "BEN" },
    ja: { name: "Japanese", tag: "JPN" },
    jpn: { name: "Japanese", tag: "JPN" },
    ko: { name: "Korean", tag: "KOR" },
    kor: { name: "Korean", tag: "KOR" },
    es: { name: "Spanish", tag: "SPA" },
    spa: { name: "Spanish", tag: "SPA" },
    fr: { name: "French", tag: "FRA" },
    fra: { name: "French", tag: "FRA" },
    de: { name: "German", tag: "GER" },
    ger: { name: "German", tag: "GER" },
    ar: { name: "Arabic", tag: "ARA" },
    ara: { name: "Arabic", tag: "ARA" },
    pt: { name: "Portuguese", tag: "POR" },
    por: { name: "Portuguese", tag: "POR" },
    ru: { name: "Russian", tag: "RUS" },
    rus: { name: "Russian", tag: "RUS" }
};

function langInfo(code) {
    if (!code) return null;
    var key = String(code).toLowerCase().trim();
    return LANGUAGES[key] || { name: String(code), tag: String(code).toUpperCase().slice(0, 3) };
}

function qualityOf(src) {
    var q = src && (src.quality || src.resolution || src.label);
    if (!q) return "Auto";
    q = String(q).trim();
    if (/^\d+$/.test(q)) return q + "p";
    return q;
}

function embedURL(tmdbId, mediaType, season, episode) {
    if (mediaType === "movie") return VIDBOLT_BASE + "/embed/movie/" + encodeURIComponent(tmdbId);
    return VIDBOLT_BASE + "/embed/tv/" + encodeURIComponent(tmdbId) + "/" + (season || 1) + "/" + (episode || 1);
}

function resolveQuery(tmdbId, mediaType, season, episode, server) {
    var q = "id=" + encodeURIComponent(tmdbId);
    if (mediaType === "movie") q = "type=movie&" + q;
    else q = "type=tv&" + q + "&season=" + (season || 1) + "&episode=" + (episode || 1);
    // hevc=1 asks for the modern encode set; the player does the same when the device supports it.
    q += "&hevc=1";
    if (server) q += "&only=" + encodeURIComponent(server);
    return q;
}

function parseServers(html) {
    try {
        var m = html.match(/window\.__VB__=(\{[\s\S]*?\});window\.__vbTok=/);
        if (m) {
            var cfg = JSON.parse(m[1]);
            if (cfg && Array.isArray(cfg.servers)) {
                var ids = [];
                for (var i = 0; i < cfg.servers.length; i++) {
                    if (cfg.servers[i] && cfg.servers[i].id) ids.push(String(cfg.servers[i].id));
                }
                if (ids.length) return ids;
            }
        }
    } catch (e) {}
    return FALLBACK_SERVERS;
}

function parseToken(html) {
    var m = String(html || "").match(/window\.__vbTok="([^"]+)"/);
    return m ? m[1] : "";
}

async function loadEmbed(tmdbId, mediaType, season, episode) {
    var page = embedURL(tmdbId, mediaType, season, episode);
    var res = await fetch(page, {
        headers: {
            "User-Agent": USER_AGENT,
            "Accept": "text/html,application/xhtml+xml"
        }
    });
    if (!res || !res.ok) throw new Error("embed page HTTP " + (res && res.status));
    return { page: page, html: await res.text() };
}

async function resolveServer(tmdbId, mediaType, season, episode, server, page, token) {
    var out = { streams: [], subs: [] };
    try {
        var api = VIDBOLT_BASE + "/api/resolve?" + resolveQuery(tmdbId, mediaType, season, episode, server);
        var res = await fetch(api, {
            headers: {
                "User-Agent": USER_AGENT,
                "Referer": page,
                "Accept": "*/*",
                "x-vb-token": token
            }
        });
        if (!res || !res.ok) return out;
        var data = await res.json();
        var stream = data && data.stream;
        if (!stream || !Array.isArray(stream.sources)) return out;

        var serverName = stream.server
            ? String(stream.server).charAt(0).toUpperCase() + String(stream.server).slice(1)
            : server.charAt(0).toUpperCase() + server.slice(1);

        if (Array.isArray(stream.subtitles)) {
            for (var i = 0; i < stream.subtitles.length; i++) {
                var sub = stream.subtitles[i];
                if (!sub || !sub.url) continue;
                var label = sub.label || sub.language || sub.lang || "English";
                out.subs.push({
                    url: sub.url,
                    language: label,
                    lang: label,
                    name: label
                });
            }
        }

        var headers = { "User-Agent": USER_AGENT, "Referer": page };
        for (var j = 0; j < stream.sources.length; j++) {
            var src = stream.sources[j];
            if (!src || !src.url) continue;
            var quality = qualityOf(src);
            var isHls = src.kind === "hls" || String(src.url).indexOf(".m3u8") >= 0;
            var li = langInfo(src.language);
            var tag = li ? " [" + li.tag + "]" : "";
            var langName = li ? li.name : "Multi";
            var label = serverName + " • " + langName + " (" + quality + ")";
            out.streams.push({
                name: "VidBolt › " + label,
                title: "VidBolt " + label,
                description: (isHls ? "Adaptive HLS" : "Direct") + " • " + quality + " • " + langName,
                url: src.url,
                quality: quality,
                type: isHls ? "m3u8" : "mp4",
                format: isHls ? "hls" : "mp4",
                provider: "vidbolt",
                server: "VidBolt",
                subServer: serverName,
                language: src.language || "en",
                headers: headers
            });
        }
    } catch (e) {
        console.log("[VidBolt] " + server + ": " + (e && e.message ? e.message : e));
    }
    return out;
}

async function getStreams(tmdbId, mediaType, seasonNum, episodeNum) {
    if (!tmdbId) return [];
    var typ = mediaType === "movie" ? "movie" : "tv";
    console.log("[VidBolt] tmdb=" + tmdbId + " type=" + typ + (typ === "tv" ? " s" + (seasonNum || 1) + "e" + (episodeNum || 1) : ""));

    var embed;
    try {
        embed = await loadEmbed(tmdbId, typ, seasonNum, episodeNum);
    } catch (e) {
        console.log("[VidBolt] " + (e && e.message ? e.message : e));
        return [];
    }
    var token = parseToken(embed.html);
    if (!token) {
        console.log("[VidBolt] no token in embed page");
        return [];
    }
    var servers = parseServers(embed.html);

    var results = await Promise.allSettled(servers.map(function (srv) {
        return resolveServer(tmdbId, typ, seasonNum, episodeNum, srv, embed.page, token);
    }));

    var streams = [];
    var subs = [];
    var seenUrls = new Set();
    var seenSubs = new Set();
    for (var i = 0; i < results.length; i++) {
        if (results[i].status !== "fulfilled") continue;
        var r = results[i].value;
        for (var s = 0; s < r.subs.length; s++) {
            if (!seenSubs.has(r.subs[s].url)) {
                seenSubs.add(r.subs[s].url);
                subs.push(r.subs[s]);
            }
        }
        for (var k = 0; k < r.streams.length; k++) {
            if (seenUrls.has(r.streams[k].url)) continue;
            seenUrls.add(r.streams[k].url);
            r.streams[k].subtitles = subs;
            streams.push(r.streams[k]);
        }
    }
    console.log("[VidBolt] " + streams.length + " streams from " + servers.length + " servers");
    return streams;
}

module.exports = { getStreams: getStreams };
