package app.movio.android.sources

import android.content.Context
import android.util.Log
import app.movio.android.data.Catalog
import app.movio.android.data.Net
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withContext
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap

/** Finds streams: loads the provider repositories (Nuvio format), runs every provider and normalises what they return. */
object Scraper {
    /** The app's own curated manifest. Every entry in it is tested against a movie and a TV episode, so it is the only
     *  repository switched on by default; anything else can be added in Settings. */
    const val MOVIO_REPO = "https://raw.githubusercontent.com/HasibulHasan098/Movio/refs/heads/main/manifest.json"

    // Only the verified manifest ships enabled. The other built-in repositories stay in the known list (switched off)
    // so anyone who wants extra providers can turn them back on in Settings without pasting a URL.
    val defaultRepos = listOf(
        MOVIO_REPO,
        "https://raw.githubusercontent.com/yoruix/nuvio-providers/refs/heads/main/manifest.json",
        "https://raw.githubusercontent.com/D3adlyRocket/All-in-One-Nuvio/refs/heads/main/manifest.json",
        "https://raw.githubusercontent.com/TheARCreactorGUY/Plugins/main/manifest.json",
        "https://raw.githubusercontent.com/michat88/nuvio-providers/refs/heads/main/manifest.json",
        "https://raw.githubusercontent.com/Abinanthankv/NuvioRepo/refs/heads/master/manifest.json",
        "https://raw.githubusercontent.com/KennethJYS/Nuvio-Providers-Latino/refs/heads/main/manifest.json",
        "https://raw.githubusercontent.com/saimuelbr/saimuel-nuvio-repo/refs/heads/main/manifest.json",
    )

    /**
     * On by default: the verified manifest plus the two big community packs (Yoruix and All in One Nuvio). Every
     * other built-in repository starts switched off (Settings >
     * Sources), so a search loads only providers that are known to return streams.
     */
    val defaultOn = defaultRepos.take(3)
    val defaultOff: Set<String> get() = defaultRepos.filter { it !in defaultOn }.toSet()

    private class Scr(val id: String, val name: String, val filename: String, val types: List<String>)
    private class Manifest(val name: String, val scrapers: List<Scr>)

    // Only the old ad-serving "moviebox" provider (aoneroom.com) is blocked; the real MovieBox providers
    // from other repos (id="moviebox" but pointing at cloud-mb.xyz, not aoneroom) are allowed through.
    private val blocked = listOf("aoneroom")
    private fun isBlocked(vararg v: String) = v.any { s -> val n = s.lowercase().replace(Regex("[^a-z0-9]+"), ""); n.isNotEmpty() && blocked.any { n.contains(it) } }
    private fun providerLabel(id: String, name: String) = if (id.equals("freekz", true)) "MovieBox" else name

    /** Resolves a manifest entry's file against its repo. An absolute URL is used as-is, so a manifest can point at a
     *  script hosted elsewhere instead of always being joined onto the repo base. */
    private fun providerUrl(base: String, filename: String): String {
        val f = filename.trim()
        return if (f.startsWith("https://") || f.startsWith("http://")) f else base + "/" + f.trimStart('/')
    }

    /** One provider id per search, shared across repos: the first copy runs, and a later copy takes over only when the
     *  first comes back empty (see [claim]). */
    private class Claim(val done: kotlinx.coroutines.CompletableDeferred<Boolean> = kotlinx.coroutines.CompletableDeferred())

    /** Returns a claim when this coroutine should run the provider for [key], or null when another copy already found
     *  streams (or the wait ran out). A copy that finishes empty releases the id so the next repo's copy can try. */
    private suspend fun claim(claims: ConcurrentHashMap<String, Claim>, key: String, timeoutMs: Long): Claim? {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (true) {
            val existing = claims[key]
            if (existing == null) {
                val c = Claim()
                if (claims.putIfAbsent(key, c) == null) return c
                continue
            }
            val remain = deadline - System.currentTimeMillis()
            if (remain <= 0) return null
            val ok = kotlinx.coroutines.withTimeoutOrNull(remain) { existing.done.await() } ?: return null
            if (ok) return null
            claims.remove(key, existing)
        }
    }

    private suspend fun manifest(url: String): Manifest? = withContext(Dispatchers.IO) {
        if (!url.startsWith("https://")) return@withContext null
        val body = Net.get(url, 30 * 60_000L) ?: return@withContext null
        runCatching {
            val o = JSONObject(body)
            val arr = o.optJSONArray("scrapers") ?: return@runCatching null
            val list = ArrayList<Scr>()
            for (i in 0 until arr.length()) {
                val s = arr.getJSONObject(i)
                if (s.has("enabled") && !s.optBoolean("enabled", true)) continue
                val ts = s.optJSONArray("supportedTypes")
                list.add(Scr(s.optString("id"), s.optString("name"), s.optString("filename"), List(ts?.length() ?: 0) { ts!!.optString(it) }))
            }
            if (list.isEmpty()) null else Manifest(o.optString("name").ifBlank { "Nuvio" }, list)
        }.getOrNull()
    }

    private fun scriptFile(ctx: Context, url: String): File {
        val h = MessageDigest.getInstance("SHA-1").digest(url.toByteArray()).joinToString("") { "%02x".format(it) }.take(16)
        return File(File(ctx.cacheDir, "providers").also { it.mkdirs() }, "$h.js")
    }

    private val scriptGate = Semaphore(12)

    /** The provider script: from disk while fresh, else downloaded; an older copy when the network fails. */
    private suspend fun script(ctx: Context, url: String): String? = withContext(Dispatchers.IO) {
        val f = scriptFile(ctx, url)
        if (f.exists() && System.currentTimeMillis() - f.lastModified() < 12 * 3600_000L && f.length() > 0) return@withContext f.readText()
        scriptGate.withPermit {
            for (attempt in 0..2) {
                try {
                    Net.client.newBuilder().callTimeout(40, java.util.concurrent.TimeUnit.SECONDS).readTimeout(30, java.util.concurrent.TimeUnit.SECONDS).connectTimeout(20, java.util.concurrent.TimeUnit.SECONDS).build().newCall(Request.Builder().url(url).header("User-Agent", JsEngine.UA).build()).execute().use { r ->
                        if (r.isSuccessful) { val b = r.body?.string().orEmpty(); if (b.isNotEmpty()) { f.writeText(b); return@withContext b } }
                    }
                } catch (_: Throwable) {}
                kotlinx.coroutines.delay(400)
            }
        }
        if (f.exists() && f.length() > 0) f.readText() else null
    }

    /** At start-up (the desktop's RefreshManifests): fetches the provider lists and every provider script into the disk cache, so a search never waits for them. */
    fun warmUp(ctx: Context, repos: List<String>) {
        CoroutineScope(Dispatchers.IO).launch {
            kotlinx.coroutines.delay(1_200) // Home is drawing by now: warm the providers while the person is browsing
            runCatching {
                val mfs = repos.map { r -> async { r to manifest(r) } }.awaitAll()
                val urls = ArrayList<String>()
                val seen = HashSet<String>()
                for ((repo, mf) in mfs) {
                    if (mf == null) continue
                    val base = repo.replace(Regex("/manifest\\.json.*$"), "").trimEnd('/')
                    for (sc in mf.scrapers) {
                        urls.add(providerUrl(base, sc.filename))
                        val key = sc.id.lowercase()
                        if (!isBlocked(sc.id, sc.name) && seen.add(key)) {
                            cachedProviders.add(sc.id to providerLabel(sc.id, sc.name.ifEmpty { sc.id }))
                        }
                    }
                }
                urls.map { u -> async { script(ctx, u) } }.awaitAll()
                Log.i("Scraper", "warm-up: ${urls.size} provider scripts ready")
                JsEngine.Pool.prewarm(ctx, 10)
            }
        }
    }
    // The patch assets are read from the APK once, not again for every provider on every search.
    private val patchAssets = ConcurrentHashMap<String, String>()
    private fun patchAsset(ctx: Context, name: String): String = patchAssets.getOrPut(name) {
        ctx.assets.open("js/$name").bufferedReader().use { it.readText() }
    }

    private fun patch(ctx: Context, code: String): String {
        var out = code
        if (out.contains("function selectNativeCandidates") && out.contains("function fetchNativeStreams")) {
            out = out + "\n" + patchAsset(ctx, "goated_source_patchs_freekz.js")
        }
        if (out.contains("VIDBOLT_BASE") && out.contains("queryVidbolt")) {
            out = out + "\n" + patchAsset(ctx, "goated_source_patchs_bingr.js")
        }
        if (out.contains("VIDLINK_API") && out.contains("processVidlinkResponse")) {
            out = out + "\n" + patchAsset(ctx, "goated_source_patchs_vidlink.js")
        }
        if (out.contains("STREAMFLIX_API_BASE") && out.contains("processTVStreams")) {
            out = out + "\n" + patchAsset(ctx, "goated_source_patchs_streamflix.js")
        }
        return out
    }

    // provider health: one that keeps failing is given less time
    private val fails = ConcurrentHashMap<String, Pair<Int, Long>>()
    private fun record(id: String, ok: Boolean) {
        if (ok) { fails.remove(id); return }
        val (n, at) = fails[id] ?: (0 to 0L)
        fails[id] = (if (System.currentTimeMillis() - at > 600_000) 1 else n + 1) to System.currentTimeMillis()
    }
    private fun degraded(id: String): Boolean = fails[id]?.let { it.first >= 2 && System.currentTimeMillis() - it.second < 600_000 } ?: false

    private fun isAd(u: String) = u.lowercase().contains("aoneroom.com/other/")

    /** Provider id -> display name, filled by warmUp. Settings reads this for the Manage Providers UI. */
    val cachedProviders = java.util.concurrent.CopyOnWriteArrayList<Pair<String, String>>() // id to label
    /** Providers belonging to each repo URL (manifest). Lets Settings show the providers inside a plugin. */
    val cachedRepoProviders = ConcurrentHashMap<String, List<Pair<String, String>>>()

    /** Providers for one repo manifest (cached, or fetched on demand). */
    suspend fun providersForRepo(repo: String): List<Pair<String, String>> {
        cachedRepoProviders[repo]?.let { return it }
        val mf = manifest(repo) ?: return emptyList()
        val list = mf.scrapers.filter { !isBlocked(it.id, it.name) }.map { it.id to providerLabel(it.id, it.name.ifEmpty { it.id }) }
        cachedRepoProviders[repo] = list
        val seen = cachedProviders.map { it.first.lowercase() }.toHashSet()
        for ((id, label) in list) if (seen.add(id.lowercase())) cachedProviders.add(id to label)
        return list
    }

    /**
     * Runs every enabled provider of every repo for one title and calls [onBatch] with each provider's streams as they arrive.
     * [only] limits it to one provider (its shown name).
     */
    suspend fun search(ctx: Context, repos: List<String>, type: String, imdb: String, season: String?, episode: String?, only: String = "", onBatch: (List<Src>) -> Unit) {
        val pt = if (type == "series") "tv" else "movie"
        Rank.order = app.movio.android.data.Prefs.providerOrder(ctx) // the list follows the user's Priority order
        JsEngine.Pool.prewarm(ctx, 10) // starts them now, while the manifests and the TMDB id are still being looked up
        val tmdb = Catalog.tmdbId(type, imdb) ?: return
        run {
            val mfs = coroutineScope { repos.map { r -> async { r to manifest(r) } }.awaitAll() }
            class Entry(val sc: Scr, val repoName: String, val url: String)
            val entries = ArrayList<Entry>()
            for ((repo, mf) in mfs) {
                if (mf == null) continue
                val base = repo.replace(Regex("/manifest\\.json.*$"), "").trimEnd('/')
                for (sc in mf.scrapers) {
                    val okType = sc.types.any { it == pt || it == "anime" }
                    if (okType && !isBlocked(sc.id, sc.name) && (only.isEmpty() || providerLabel(sc.id, sc.name.ifEmpty { sc.id }) == only))
                        entries.add(Entry(sc, mf.name, providerUrl(base, sc.filename)))
                }
            }
            Log.i("Scraper", "search $pt $imdb s=$season e=$episode only='$only': ${entries.size} ${entries.map { it.sc.id }}")
            if (entries.isEmpty()) return
            // Providers that produced direct streams before go first (learned from past runs, kept on the phone): the engine
            // slots are limited, so a provider that always comes back empty must not make the ones that work wait for it.
            // Three buckets, not a single float: proven producers, then never-tried providers, then proven-empty ones. (A single
            // "unknown = 1" score used to sort every untried provider above a proven slow one, which is why the providers that
            // actually returned links — torrentio, 4khdhub, fmovies — were the last to run on the phone.)
            val stats = ctx.getSharedPreferences("scraper_yield3", Context.MODE_PRIVATE)
            fun known(id: String) = stats.contains(id)
            fun worth(id: String): Float = if (known(id)) stats.getFloat(id, 0f) else 0f
            fun bucket(id: String) = when {
                !known(id) -> 1
                worth(id) > 0f -> 0
                else -> 2
            }
            val userOff = app.movio.android.data.Prefs.offProviders(ctx)
            val userOrder = app.movio.android.data.Prefs.providerOrder(ctx).map { it.lowercase() }
            // remove providers the user disabled
            entries.removeAll { e ->
                val key = e.sc.id.lowercase()
                val lbl = providerLabel(e.sc.id, e.sc.name).lowercase()
                userOff.any { it.lowercase() == key || it.lowercase() == lbl }
            }
            fun builtinPriority(id: String, name: String): Int {
                val s = (id + " " + name).lowercase()
                return when {
                    s.contains("moviebox") || s.contains("freekz") -> 0
                    s.contains("bingr") -> 1
                    s.contains("7movies") -> 2
                    s.contains("vidbolt") -> 3
                    s.contains("ctg") -> 4
                    s.contains("castle") -> 5
                    s.contains("fmovies") -> 6
                    s.contains("desiflix") -> 7
                    s.contains("movix") || s.contains("vf") -> 8
                    s.contains("movy") -> 9
                    s.contains("movieblast") -> 11 // CDN offline; auto-recovers
                    else -> 10
                }
            }
            fun priority(id: String, name: String): Int {
                val key = id.lowercase()
                val lbl = providerLabel(id, name).lowercase()
                val ui = userOrder.indexOfFirst { it == key || it == lbl }
                return if (ui >= 0) ui else userOrder.size + builtinPriority(id, name)
            }
            entries.sortWith(compareBy<Entry> { priority(it.sc.id, it.sc.name) }.thenBy { bucket(it.sc.id) }.thenByDescending { worth(it.sc.id) })
            // each provider gets an engine of its own: a script that leaves a promise rejected (which the desktop engine shrugs off)
            // aborts only its own engine, never the others
            // Ten at a time in low priority worker threads. Twelve engines at once once starved the phone; ten keeps
            // the UI smooth and still finishes the whole list quickly.
            val gate = kotlinx.coroutines.sync.Semaphore(10)
            // One scope for the whole search: a provider id that several repos list runs once. If that copy returns
            // nothing, the next repo's copy takes over instead of the id being skipped as a duplicate.
            val claims = ConcurrentHashMap<String, Claim>()
            coroutineScope {
                entries.map { e ->
                    async(Dispatchers.Default) {
                        val key = e.sc.id.lowercase() + "|" + pt
                        val claim = claim(claims, key, 30_000L)
                        if (claim == null) { Log.i("Scraper", "${e.sc.id}: skipped (duplicate claim)"); return@async }
                        var found = false
                        try {
                            // Tiers: proven providers start at once, untried ones a moment later, known-empty
                            // ones last. The stagger stops 107 engines from starting in the same instant.
                            when (bucket(e.sc.id)) { 0 -> {}; 1 -> kotlinx.coroutines.delay(150); else -> kotlinx.coroutines.delay(400) }
                            val code = script(ctx, e.url)
                            if (code == null) { Log.i("Scraper", "${e.sc.id}: script download failed"); record(e.sc.id, false); return@async }
                            gate.acquire()
                            val t0 = System.currentTimeMillis()
                            val engine = JsEngine.Pool.take(ctx)
                            try {
                                engine.start()
                                Log.i("Scraper", "${e.sc.id}: engine ${System.currentTimeMillis() - t0}ms")
                                engine.load(e.url, patch(ctx, code))
                                Log.i("Scraper", "${e.sc.id}: loaded ${System.currentTimeMillis() - t0}ms")
                                engine.runAll(listOf(JsEngine.Job(e.url, tmdb, pt, season, episode, if (degraded(e.sc.id)) 12_000 else 20_000))) { _, ok, payload ->
                                    if (!ok) { Log.i("Scraper", "${e.sc.id}: FAILED ${System.currentTimeMillis() - t0}ms $payload"); record(e.sc.id, false); return@runAll } // a timeout says nothing about how useful a provider is: it keeps its place
                                    val list = ArrayList<Src>()
                                    try {
                                        val arr = JSONArray(payload)
                                        for (i in 0 until arr.length()) {
                                            val o = arr.optJSONObject(i) ?: continue
                                            val uu = str(o.opt("url"))
                                            if (uu.isEmpty() || isAd(uu) || isBlocked(str(o.opt("name")), str(o.opt("provider")), str(o.opt("source")), str(o.opt("title")))) continue
                                            val x = normalize(o, e.sc, e.repoName, season, episode)
                                            list.add(x) // torrents play too: TorrentEngine starts them
                                        }
                                    } catch (_: Throwable) {}
                                    Log.i("Scraper", "${e.sc.id}: ${list.size} streams ${System.currentTimeMillis() - t0}ms")
                                    record(e.sc.id, true)
                                    // What counts is how many usable streams came back and how fast: direct links first, and torrents
                                    // only with a swarm the phone can actually start (it plays them through the embedded engine).
                                    // A provider that takes seconds holds a slot others wait for, so time is subtracted.
                                    val direct = list.count { !it.torrent && it.infoHash.isEmpty() }
                                    val seeded = list.count { it.torrent && it.infoHash.isNotEmpty() && it.seeders >= 10 }
                                    val worth = minOf(direct, 30) * 0.5f + minOf(seeded, 15) * 0.2f - (System.currentTimeMillis() - t0) / 15000f
                                    stats.edit().putFloat(e.sc.id, worth + stats.getFloat(e.sc.id, 0f) * 0.5f).apply()
                                    if (list.isNotEmpty()) { found = true; onBatch(list) }
                                }
                            } catch (t: kotlinx.coroutines.CancellationException) {
                                Log.i("Scraper", "${e.sc.id}: cancelled ${System.currentTimeMillis() - t0}ms")
                                throw t
                            } catch (t: Throwable) {
                                Log.i("Scraper", "${e.sc.id}: ERROR ${t.message}", t); record(e.sc.id, false)
                            } finally {
                                engine.close(); gate.release()
                            }
                        } finally {
                            claim.done.complete(found)
                            if (!found) claims.remove(key, claim)
                        }
                    }
                }.awaitAll()
                Log.i("Scraper", "search done")
                JsEngine.Pool.prewarm(ctx, 10) // ready for the next search (next episode, another title)
            }
        }
    }
    private val seedRe = Regex("\uD83D\uDC64\\s*(\\d+)")
    private val qRe = Regex("(2160p?|4k|1440p?|1080p?|720p?|480p?)", RegexOption.IGNORE_CASE)

    /** The name a Stremio addon gives itself in its manifest (the host when it cannot be read). */
    suspend fun addonName(url: String): String = withContext(Dispatchers.IO) {
        val u = url.trim().let { if (it.endsWith("manifest.json")) it else it.trimEnd('/') + "/manifest.json" }
        runCatching { JSONObject(Net.get(u, 60_000L) ?: "").optString("name") }.getOrDefault("").ifEmpty { url.removePrefix("https://").removePrefix("http://").substringBefore('/') }
    }

    /** Asks one Stremio addon for the streams of a title ([vid] is "tt123" or "tt123:season:episode") and hands them over (the desktop FetchStremio). */
    suspend fun fetchStremio(name: String, url: String, type: String, vid: String, sink: (List<Src>) -> Unit) = withContext(Dispatchers.IO) {
        val base = url.trim().trimEnd('/').removeSuffix("/manifest.json").trimEnd('/')
        val body = Net.get("$base/stream/$type/$vid.json", 5 * 60_000L) ?: return@withContext
        val arr = runCatching { JSONObject(body).optJSONArray("streams") }.getOrNull() ?: return@withContext
        val out = ArrayList<Src>()
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            val u = str(o.opt("url")); val hash = str(o.opt("infoHash"))
            if (u.isEmpty() && hash.isEmpty()) continue
            val x = Src()
            x.name = str(o.opt("name")).ifEmpty { name }; x.title = str(o.opt("title")).ifEmpty { str(o.opt("name")) }; x.key = u; x.source = name; x.url = u
            if (hash.isNotEmpty()) {
                x.torrent = true; x.infoHash = hash.lowercase(); x.key = "magnet:?xt=urn:btih:${x.infoHash}"; x.magnet = x.key; x.url = ""
                if (o.has("fileIdx") && !o.isNull("fileIdx")) x.fileIdx = o.optInt("fileIdx").takeIf { it >= 0 }
            }
            qRe.find(x.name + " " + x.title)?.let { x.quality = it.value.uppercase() }
            seedRe.find(x.title)?.let { x.seeders = it.groupValues[1].toIntOrNull() ?: 0 }
            x.hls = hlsRe.containsMatchIn(u)
            if (u.isNotEmpty() && (isAd(u) || isBlocked(x.name, x.source, x.title))) continue
            out.add(x)
        }
        if (out.isNotEmpty()) sink(out)
    }

    private fun str(v: Any?): String = when (v) { null, JSONObject.NULL -> ""; is Double -> if (v % 1.0 == 0.0) v.toLong().toString() else v.toString(); else -> v.toString() }
    private fun first(vararg v: Any?): Any? = v.firstOrNull { str(it).isNotEmpty() }
    private val hashRe = Regex("^([a-z0-9]{32}|[a-f0-9]{40}|[a-f0-9]{64})$", RegexOption.IGNORE_CASE)
    private val resRe = Regex("\\b(4k|2160p?|1440p?|2k|1080p?|720p?|480p?|360p?)\\b", RegexOption.IGNORE_CASE)
    private val hlsRe = Regex("\\.m3u8?(\\?|$)", RegexOption.IGNORE_CASE)

    private fun headersOf(o: JSONObject?): Map<String, String> {
        val out = LinkedHashMap<String, String>()
        o?.keys()?.forEach { k ->
            val lk = k.lowercase()
            if (lk == "host" || lk == "content-length" || lk == "range" || lk == "accept-encoding") return@forEach
            out[k] = o.optString(k)
        }
        if (out.keys.none { it.equals("user-agent", true) }) out["User-Agent"] = JsEngine.UA
        return out
    }

    private fun normalize(raw: JSONObject, sc: Scr, repo: String, s: String?, e: String?): Src {
        val rawUrl = str(raw.opt("url"))
        val hdr = raw.optJSONObject("headers")
        val headers = headersOf(hdr)
        val hash = str(first(raw.opt("infoHash"), raw.opt("hash")))
        val scName = sc.name.ifEmpty { sc.id }
        val x = Src()
        x.name = str(first(raw.opt("name"), raw.opt("provider"))).ifEmpty { scName }
        x.source = providerLabel(sc.id, scName)
        x.repo = repo; x.key = rawUrl; x.headers = headers
        val detail = listOf("title", "quality", "size").map { str(raw.opt(it)) }.filter { it.isNotEmpty() }
        x.title = detail.joinToString(" • ").ifEmpty { "$scName stream" }
        x.filename = str(raw.opt("filename")); x.description = str(raw.opt("description"))
        if (rawUrl.lowercase().startsWith("magnet:") || hashRe.matches(hash)) {
            x.torrent = true
            if (rawUrl.lowercase().startsWith("magnet:")) {
                x.magnet = rawUrl
                Regex("btih:([a-z0-9]+)", RegexOption.IGNORE_CASE).find(rawUrl)?.let { x.infoHash = it.groupValues[1].lowercase() }
            } else { x.infoHash = hash.lowercase(); x.magnet = "magnet:?xt=urn:btih:${x.infoHash}" }
            first(raw.opt("fileIdx"), raw.opt("index"))?.let { v -> str(v).toDoubleOrNull()?.toInt()?.takeIf { it >= 0 }?.let { x.fileIdx = it } }
        } else x.url = rawUrl
        val resText = str(raw.opt("title")) + " " + str(raw.opt("quality")) + " " + str(raw.opt("resolution"))
        x.quality = str(first(raw.opt("resolutionLabel"), raw.opt("resolution"), raw.opt("quality"))).ifEmpty { resRe.find(resText)?.groupValues?.get(1)?.uppercase().orEmpty() }
        str(first(raw.opt("seeders"), raw.opt("seeds"))).toDoubleOrNull()?.let { x.seeders = it.toInt() }
        val typ = str(first(raw.opt("type"), raw.opt("format"))).lowercase()
        x.hls = hlsRe.containsMatchIn(rawUrl) || typ.contains("hls") || typ.contains("mpegurl")
        val subs = raw.optJSONArray("subtitles")
        if (subs != null) {
            val l = ArrayList<SubTrack>()
            for (i in 0 until subs.length()) {
                val sm = subs.optJSONObject(i) ?: continue
                val u = str(sm.opt("url")); if (u.isEmpty()) continue
                l.add(SubTrack(u, str(first(sm.opt("language"), sm.opt("lang"), sm.opt("name"))).ifEmpty { "Unknown" }))
            }
            x.subs = l
        }
        return x
    }

    private val notMedia = Regex("html|json|text/|xml|javascript")
    private val m3uCt = Regex("mpegurl|m3u8", RegexOption.IGNORE_CASE)
    private val m3uUrl = Regex("\\.m3u8(\\?|$)", RegexOption.IGNORE_CASE)

    /** Range-probes one source (the desktop's proxy.ProbeURL): the answer time rates it, a page or an error kills it. Torrents use their seeders. */
    suspend fun probe(x: Src) = withContext(Dispatchers.IO) {
        if (x.isTorrent) { x.ok = true; x.probed = true; if (x.seeders >= 10) { x.health = "AVERAGE"; x.ms = 250 } else { x.health = "POOR"; x.ms = 500 }; return@withContext }
        val t0 = System.currentTimeMillis()
        fun dead(why: String) { x.ms = (System.currentTimeMillis() - t0).toInt(); x.ok = false; x.health = "UNWATCHABLE"; x.probed = true; Log.i("Scraper", "probe dead (${x.source}): $why") }
        fun get(u: String, secs: Long): okhttp3.Response {
            val rb = Request.Builder().url(u)
            if (x.headers.keys.none { it.equals("user-agent", true) }) rb.header("User-Agent", JsEngine.UA)
            x.headers.forEach { (k, v) -> runCatching { rb.header(k, v) } }
            rb.header("Range", "bytes=0-255")
            return Net.client.newBuilder().callTimeout(secs, java.util.concurrent.TimeUnit.SECONDS).build().newCall(rb.build()).execute()
        }
        var secs = 6L
        var resp = try { get(x.url, secs) } catch (_: Throwable) { // a slow answer is not a dead link: try once more with more time before giving up
            secs = 12
            try { get(x.url, secs) } catch (e: Throwable) { return@withContext dead(e.message ?: "no answer") }
        }
        try {
            var ct = (resp.header("Content-Type") ?: "").lowercase()
            var status = resp.code
            if (ct.contains("html")) { // link generators end on a page whose final URL has the media in ?link=
                val d = resp.request.url.queryParameter("link")
                if (d != null && d.lowercase().startsWith("http")) {
                    resp.close()
                    resp = try { get(d, secs) } catch (e: Throwable) { return@withContext dead(e.message ?: "redirect failed") }
                    ct = (resp.header("Content-Type") ?: "").lowercase()
                    status = resp.code
                }
            }
            resp.close()
            x.ms = (System.currentTimeMillis() - t0).toInt()
            val isPl = m3uCt.containsMatchIn(ct) || m3uUrl.containsMatchIn(x.url)
            val isMedia = !notMedia.containsMatchIn(ct)  // anything that is not a web page, JSON or text can be a video
            x.ok = (status == 200 || status == 206) && (isPl || isMedia)
            x.health = when { !x.ok -> "UNWATCHABLE"; x.ms <= 150 -> "EXCELLENT"; x.ms <= 350 -> "AVERAGE"; else -> "POOR" }
            x.probed = true
            if (!x.ok) Log.i("Scraper", "probe dead (${x.source}): HTTP $status $ct")
        } finally { runCatching { resp.close() } }
    }}
