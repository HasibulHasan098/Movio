package app.movio.android
import app.movio.android.sources.ResponseFixDataSource
import app.movio.core.mobilecore.Mobilecore
import org.json.JSONObject

import android.app.Application
import android.os.SystemClock
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.media3.common.MediaItem
import androidx.media3.common.MimeTypes
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import app.movio.android.data.Meta
import app.movio.android.data.Net
import app.movio.android.data.Prefs
import app.movio.android.data.Progress
import app.movio.android.data.Store
import app.movio.android.data.Sync
import app.movio.android.data.Downloads
import app.movio.android.sources.SubTrack
import app.movio.android.sources.Hints
import app.movio.android.sources.JsEngine
import app.movio.android.sources.GoRank
import app.movio.android.sources.Scraper
import app.movio.android.sources.Src
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.Request
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.withTimeoutOrNull

/**
 * One playback session. This is the desktop's player_core.go / player_load.go written in Kotlin: the same search order,
 * the same "fastest source" start, the same language rules, the same fail-over. All state is touched on the main thread.
 */
class PlayModel(
    private val app: Application,
    private val scope: CoroutineScope,
    val meta: Meta,
    val season: Int,
    val episode: Int,
    private val store: Store,
    private val offline: Downloads.Item?,
    private val onNext: (Int, Int) -> Unit,
) {
    companion object {
        /** The provider and audio language of the episode that just played: the next episode starts on the same one. */
        var nextWant = ""
        var nextLang = ""

        // Next-episode prefetch: the sources of the next two episodes, searched on the provider that is playing and tested.
        private class EpEntry(val only: String, val list: List<Src>, val at: Long)
        private val epCache = ConcurrentHashMap<String, EpEntry>()
        private val epRunning = ConcurrentHashMap.newKeySet<String>()
        private const val EP_TTL = 40 * 60_000L
        private fun epKey(id: String, s: Int, e: Int) = "$id:$s:$e"
        private val bwTiers = listOf(2160 to 25.0, 1440 to 12.0, 1080 to 6.0, 720 to 3.0, 480 to 1.2)
    }

    var status by mutableStateOf("Searching sources...")
    val ranked = mutableStateListOf<Src>()          // pl.streams
    var current by mutableStateOf<Src?>(null)
    var searching by mutableStateOf(true)
    var playing by mutableStateOf(false)
    var rev by mutableStateOf(0)                    // bumped whenever the ranking changes
    var wantPanel by mutableStateOf(false)          // pl.panel = "sources": the player opens the Sources list
    val player: ExoPlayer

    // ---- coreState ----
    private val all = ArrayList<Src>()
    private val failed = HashSet<String>()
    private var explicit = false
    private var counted = false
    private var algoStarted = false
    private var playbackAt = 0L
    private var frameAt = 0L
    private var retries = 0
    private var switching = false
    private var pref = GoRank.heightForPref(Prefs.quality(app))
    private var bwChecked = false
    private var prefStage = 0
    private val hints: Hints
    private var resumeMs = 0L
    private var curID = ""
    private var gen = 0

    // ---- PlayerState ----
    private var narrow = false
    private var moreRan = false
    private var wantSrc = ""
    private var wantLang = ""
    private var langPicked = false
    private val openedAt = SystemClock.elapsedRealtime()
    private var closed = false
    private var progressJob: Job? = null
    private var searchJob: Job? = null
    private var watchJob: Job? = null

    init {
        hints = buildHints(season, episode)
        // openPlayer: the episode before decides; a fresh title starts on the source picked by hand last time,
        // unless another provider has played more often
        wantSrc = nextWant; wantLang = nextLang
        nextWant = ""; nextLang = ""
        if (wantSrc.isEmpty()) {
            wantSrc = Prefs.lastSource(app); wantLang = Prefs.lastLang(app)
            var best = ""; var n = 0
            for ((s, c) in Prefs.hits(app)) if (c > n || (c == n && s == Prefs.lastSource(app))) { best = s; n = c }
            if (best.isNotEmpty() && best != wantSrc) { wantSrc = best; wantLang = "" }
        }
        val http = OkHttpDataSource.Factory(Net.client).setUserAgent(JsEngine.UA)
        player = ExoPlayer.Builder(app)
            .setMediaSourceFactory(DefaultMediaSourceFactory(http))
            .setLoadControl(DefaultLoadControl.Builder().setBufferDurationsMs(15_000, 60_000, 1_500, 3_000).build())
            .build()
        player.playWhenReady = true
        player.addListener(object : Player.Listener {
            override fun onPlayerError(error: PlaybackException) {
                var c: Throwable? = error; val chain = StringBuilder()
                while (c != null && chain.length < 600) { chain.append(c.javaClass.simpleName).append(": ").append(c.message).append(" <- "); c = c.cause }
                android.util.Log.w("PlayModel", "PLAYERR ${error.errorCodeName} src=${current?.source} chain=$chain")
                current?.let { fail(it, gen, error.message ?: "Source failed to open") } }
            override fun onIsPlayingChanged(isPlaying: Boolean) {
                playing = isPlaying
                if (isPlaying && !announced && player.duration > 0) { announced = true; Sync.scrobble("start", meta.mini(), syncSeason(), syncEpisode(), player.currentPosition * 100.0 / player.duration) }
            }
            override fun onPlaybackStateChanged(state: Int) {
                if (state == Player.STATE_ENDED) {
                    saveProgress(done = true)
                    Sync.markWatched(meta.mini(), syncSeason(), syncEpisode())
                    finishedSent = true
                    next()?.let { nextWant = current?.source.orEmpty(); nextLang = current?.lang.orEmpty(); onNext(it.season, it.episode) }
                }
            }
        })
        val last = store.latest(meta.id)
        if (last != null && last.season == season && last.episode == episode && last.fraction in 0.02f..0.93f) resumeMs = last.positionMs
    }

    private fun buildHints(s: Int, e: Int): Hints {
        val years = GoRank.yearOf(meta.year)
        val names = HashMap<Int, String>()
        var epTitle = ""
        for (v in meta.videos) {
            if (v.season == s && v.title.isNotBlank()) names[v.episode] = v.title
            if (v.season == s && v.episode == e) epTitle = v.title
        }
        return Hints(listOf(meta.name), if (meta.type == "movie") "movie" else "series", year = years, season = s, episode = e, seasonTitle = epTitle, seasonNames = names)
    }

    private fun nextAfter(s: Int, e: Int): app.movio.android.data.Video? {
        if (meta.type == "movie") return null
        return meta.videos.filter { it.season > 0 }.sortedWith(compareBy({ it.season }, { it.episode }))
            .firstOrNull { it.season > s || (it.season == s && it.episode > e) }
    }

    private fun next() = nextAfter(season, episode)

    // ---- used by the player's panels (the desktop's episodes list and next button)
    fun hasNext(): Boolean = next() != null
    fun gotoEpisode(s: Int, e: Int) {
        saveProgress()
        nextWant = current?.source.orEmpty(); nextLang = current?.lang.orEmpty()
        onNext(s, e)
    }
    fun playNext() { next()?.let { gotoEpisode(it.season, it.episode) } }

    // ---------------------------------------------------------------- subtitles (OpenSubtitles Stremio addon)

    @Volatile private var extSubs: List<Pair<String, String>> = emptyList()

    private fun loadExtSubs() = scope.launch(kotlinx.coroutines.Dispatchers.IO) {
        runCatching {
            val id = if (meta.type == "movie") meta.id else "${meta.id}:$season:$episode"
            val body = Net.get("https://opensubtitles-v3.strem.io/subtitles/${if (meta.type == "movie") "movie" else "series"}/$id.json", 10 * 60_000L) ?: return@runCatching
            val a = org.json.JSONObject(body).optJSONArray("subtitles") ?: return@runCatching
            val l = (0 until minOf(a.length(), 80)).map { a.getJSONObject(it) }.map { it.optString("lang") to it.optString("url") }.filter { it.second.startsWith("http") }
            extSubs = l.groupBy { it.first }.flatMap { it.value.take(2) }.sortedBy { if (it.first == "eng") 0 else 1 }.take(14)
        }
    }

    // ---------------------------------------------------------------- startPlayback / search

    fun start() {
        if (searchJob != null) return
        if (offline != null) { startOffline(offline); return }
        loadExtSubs()
        searchJob = scope.launch {
            try { startPlayback() } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Throwable) { android.util.Log.w("PlayModel", "search failed", e) }
        }
        progressJob = scope.launch { while (true) { delay(5000); saveProgress(); prefetchTick() } }
    }

    /** A film saved on the phone: no search, the file is opened directly (with its saved subtitle). */
    private fun startOffline(d: Downloads.Item) {
        searching = false; status = ""
        val x = Src().apply {
            id = "offline:${d.id}"; name = "Downloaded"; title = d.label; source = "Downloaded"; quality = d.label
            url = android.net.Uri.fromFile(java.io.File(d.file)).toString()
            probed = true; ok = true; matchAccepted = true
            Downloads.subOf(d)?.let { f -> subs = listOf(SubTrack(android.net.Uri.fromFile(java.io.File(f)).toString(), d.subLang)) }
        }
        progressJob = scope.launch { while (true) { delay(5000); saveProgress() } }
        playbackAt = SystemClock.elapsedRealtime()
        loadSrc(x, resumeMs)
    }

    private suspend fun startPlayback() {
        status = "Searching sources..."
        searching = true
        if (useEpCache()) return // the next-episode prefetch already found and tested this episode's sources
        if (wantSrc.isNotEmpty()) { // the source that worked last time answers alone first: no need to search every server
            searchSources(wantSrc)
            if (ranked.any { it.source == wantSrc && !it.isTorrent }) { // a torrent cannot start a film quickly: without a direct stream the remembered provider is no shortcut
                narrow = true; searching = false
                // the remembered source answered alone so the film can start at once; every other provider is searched in the background, without waiting for the Sources panel
                scope.launch { delay(2500); searchMore() }
                return
            }
        }
        // the remembered provider gave nothing direct (a torrent-only one like Torrentio cannot start a film quickly): do not hold the pick back waiting for it
        wantSrc = ""; wantLang = ""
        moreRan = true
        searchSources("")
        finishSearch()
    }

    /** searchMore runs the full search once (sources panel opened, or the remembered source did not work out). */
    fun searchMore() {
        if (!narrow || moreRan || closed) return
        moreRan = true; searching = true
        scope.launch {
            searchSources("")
            val idle = frameAt == 0L
            if (idle) { wantSrc = ""; wantLang = ""; playbackAt = 0L; switching = false } // nothing is playing: pick again among everything
            finishSearch()
            if (idle) tryFastStart()
        }
    }

    private fun finishSearch() {
        searching = false
        if (ranked.isEmpty()) status = "No playable sources found. Add a source in Settings."
    }

    /** Asks the providers (only = the one shown under that name, "" = all of them) and waits for them, at most 45 s. */
    private suspend fun searchSources(only: String) {
        val movie = meta.type == "movie"
        runSearch(only, if (movie) "movie" else "series", if (movie) null else season.toString(), if (movie) null else episode.toString()) { batch -> scope.launch { feed(batch) } }
    }

    /**
     * Runs the providers and waits for them at most 45 s. The deadline only stops the waiting: the search itself is never cancelled,
     * because tearing down a QuickJS engine while its script is still running crashes the app (a native segfault); late answers still
     * arrive and are simply added to the list.
     */
    private suspend fun runSearch(only: String, type: String, s: String?, e: String?, sink: (List<Src>) -> Unit) {
        val job = scope.launch {
            try {
                val vid = if (s == null) meta.id else "${meta.id}:$s:$e"
                coroutineScope {
                    // Stremio addons (Torrentio and the like) run beside the provider repositories; a single provider asked for by name skips them
                    if (only.isEmpty()) for ((n, u) in Prefs.addons(app)) launch { runCatching { Scraper.fetchStremio(n, u, type, vid, sink) } }
                    Scraper.search(app, Prefs.repos(app), type, meta.id, s, e, only, sink)
                }
            }
            catch (t: kotlinx.coroutines.CancellationException) { throw t }
            catch (t: Throwable) { android.util.Log.w("PlayModel", "search failed", t) }
        }
        withTimeoutOrNull(45_000) { job.join() }
    }

    // ---------------------------------------------------------------- feed: add a batch, re-rank, probe, start

    private fun rerank() { val r = GoRank.rank(all, pref, hints, failed); ranked.clear(); ranked.addAll(r); rev++ }

    private var soonJob: Job? = null
    /** Re-ranks off the main thread, at most a few times a second: health results arrive in bursts and each pass is costly. */
    private fun rerankSoon() {
        if (soonJob?.isActive == true) return
        soonJob = scope.launch {
            delay(300)
            if (closed) return@launch
            val snapshot = all.toList(); val f = failed.toSet()
            val r = withContext(Dispatchers.Default) { GoRank.rank(snapshot, pref, hints, f) }
            ranked.clear(); ranked.addAll(r); rev++
        }
    }

    private fun feed(list: List<Src>) {
        if (closed) return
        val seen = all.map { it.key.ifEmpty { it.url } }.toHashSet()
        val fresh = ArrayList<Src>()
        for (x in list) { val k = x.key.ifEmpty { x.url }; if (k.isEmpty() || !seen.add(k)) continue; all.add(x); fresh.add(x) }
        if (fresh.isEmpty() && ranked.isNotEmpty()) return
        rerank()
        val started = algoStarted
        algoStarted = true
        val top = ranked.toList()
        if (!started) {
            status = "Checking the fastest sources..."
            scope.launch { probeTop(top, 8, 6); probeRest(top) }
            scope.launch { delay(1200); tryFastStart() }
            scope.launch { applyNetworkQuality() }
            return
        }
        if (fresh.isNotEmpty()) {
            val targets = top.filter { t -> fresh.any { it === t } }
            scope.launch { probeTop(targets, 8, 6); probeRest(targets) }
            if (playbackAt == 0L && !explicit) scope.launch { delay(400); tryFastStart() }
        }
    }

    private suspend fun probeTop(list0: List<Src>, limit: Int, conc: Int) {
        val list = if (list0.size > limit) list0.subList(0, limit) else list0
        val sem = Semaphore(conc)
        coroutineScope {
            list.map { x ->
                async {
                    sem.acquire()
                    try { if (!x.probed) Scraper.probe(x) } finally { sem.release() }
                    if (closed) return@async
                    rerankSoon()
                    val pool = autoPool()
                    GoRank.refresh(listOf(x), pref, failed) // its health has just been measured
                    val start = playbackAt == 0L && !explicit && x.ok &&
                        (if (ranked.firstOrNull() === x) x.primeFirst else x.primeRest) && pool.any { it === x } &&
                        (langOK(pool, x) || (wantLang.isNotEmpty() && x.source == wantSrc && x.lang.equals(wantLang, true))) &&
                        (wantSrc.isEmpty() || x.source == wantSrc || !searching || SystemClock.elapsedRealtime() - openedAt > 9000)
                    if (start) beginPlayback(x)
                }
            }.awaitAll()
        }
    }

    /** Checks the remaining sources a few at a time, so every row gets a real status. */
    private suspend fun probeRest(list: List<Src>) {
        val rest = list.filterIndexed { i, x -> i >= 8 && !x.probed }.take(48)
        probeTop(rest, rest.size, 3)
    }

    // ---------------------------------------------------------------- pools and picks

    /** Direct sources first; torrents only with a real swarm (and the phone cannot play them yet). */
    private fun autoPool(wait: Boolean = true): List<Src> {
        val alive = ranked.filter { !failed.contains(it.id) && !(it.probed && !it.ok) && it.health != "UNWATCHABLE" && it.matchAccepted }
        // a source whose title only half matches (0.73) can be a different show: when well-matched ones exist, only those are picked automatically
        val sure = alive.filter { it.matchScore >= 0.8 } // below that it is usually another show (0.73 played BoJack Horseman for Signal): better to ask the person than to play the wrong one
        val direct = sure.filter { !it.isTorrent }
        if (direct.isNotEmpty()) return direct
        return sure.filter { !it.isTorrent || it.seeders >= 10 } // torrents only without a direct source, and only with a real swarm
    }

    /** English / original / untagged audio always may be the automatic pick; another dub only when there is no such source. */
    private fun langOK(pool: List<Src>, x: Src): Boolean {
        if (x.langTier == 0) return true
        return pool.none { it.langTier == 0 }
    }

    private fun englishFirst(pool: List<Src>): List<Src> = pool.filter { it.langTier == 0 }.ifEmpty { pool }

    private fun tryFastStart() {
        if (closed || playbackAt != 0L || explicit || ranked.isEmpty()) return
        val alive = autoPool()
        val confirmed = alive.filter { it.probed && it.ok }
        // like the PC: start on a source that has answered a real test; only after 5 s settle for an untested one
        if (confirmed.isEmpty() && searching && SystemClock.elapsedRealtime() - openedAt < 5000) { scope.launch { delay(300); tryFastStart() }; return }
        var pool = if (confirmed.isNotEmpty()) confirmed else alive
        if (wantSrc.isNotEmpty()) {
            val same = pool.filter { it.source == wantSrc }
            if (same.isNotEmpty()) {
                pool = same
                if (wantLang.isNotEmpty()) {
                    val lg = same.filter { it.lang.equals(wantLang, true) }
                    if (lg.isNotEmpty()) { pool = lg; langPicked = true }
                }
            } else if (searching && SystemClock.elapsedRealtime() - openedAt < 9000) {
                // the provider of the previous episode has not answered yet: give it a moment instead of jumping elsewhere
                scope.launch { delay(500); tryFastStart() }
                return
            }
        }
        if (!langPicked) pool = englishFirst(pool)
        var best: Src? = null
        GoRank.refresh(pool, pref, failed)
        for (x in pool) if (best == null || x.score >= best.score) best = x
        if (best == null && searching && SystemClock.elapsedRealtime() - openedAt < 6000) { scope.launch { delay(500); tryFastStart() }; return }
        if (best == null) best = ranked.firstOrNull { !failed.contains(it.id) && !(it.probed && !it.ok) && it.matchAccepted && it.matchScore >= 0.8 && (!it.isTorrent || it.seeders >= 10) }
        if (best != null) beginPlayback(best)
    }

    private fun beginPlayback(x: Src) {
        if (playbackAt != 0L || closed) return
        playbackAt = SystemClock.elapsedRealtime()
        fun d(s: Src) = "${s.source} ${s.quality} lang=${s.lang} ${s.health} ${s.ms}ms match=${"%.2f".format(s.matchScore)} score=${"%.0f".format(s.score)} remux=${s.name.contains("remux", true)}"
        android.util.Log.i("PlayModel", "PICK pref=$pref of ${ranked.size}: ${d(x)}")
        ranked.take(8).forEachIndexed { i, s -> android.util.Log.i("PlayModel", "  #$i ${d(s)}") }
        loadSrc(x, resumeMs)
    }

    private fun failoverCandidate(): Src? {
        var pool = autoPool(wait = false) // after a failure nothing may wait: take the best that is left
        val confirmed = pool.filter { it.probed && it.ok }
        if (confirmed.isNotEmpty()) pool = confirmed
        var best: Src? = null
        GoRank.refresh(pool, pref, failed)
        for (x in pool) if (best == null || x.score > best.score) best = x
        if (best == null) return ranked.firstOrNull { !failed.contains(it.id) && !(it.probed && !it.ok) && it.matchAccepted && it.matchScore >= 0.8 && (!it.isTorrent || it.seeders >= 10) }
        return best
    }

    // ---------------------------------------------------------------- loadSrc / watchPlayback / fail

    /** Resolves and plays one source, then watches it; on failure it fails over. */
    private fun loadSrc(x: Src, atMs: Long) {
        if (closed) return
        gen++
        val g = gen
        curID = x.id
        current = x
        status = "Opening ${x.name} - ${x.label()}"
        if (x.isTorrent) { // the Go engine adds the magnet and serves the file over loopback HTTP; the player then plays that address
            status = "Connecting to peers..."
            val season0 = if (meta.type == "movie") 0 else season
            watchJob?.cancel()
            watchJob = scope.launch {
                val stats = launch {
                    while (true) {
                        delay(1000)
                        val s = withContext(Dispatchers.IO) { runCatching { Mobilecore.torrentStats() }.getOrDefault("") }
                        if (s.isNotEmpty() && !closed && gen == g && status.isNotEmpty()) status = s
                    }
                }
                val res = withContext(Dispatchers.IO) {
                    runCatching { JSONObject(Mobilecore.torrentStart(x.infoHash, (x.fileIdx ?: -1).toLong(), season0.toLong(), episode.toLong())) }
                }
                stats.cancel()
                if (closed || gen != g) return@launch
                val o = res.getOrNull()
                val url = o?.optString("url").orEmpty()
                if (url.isEmpty()) { fail(x, g, o?.optString("err")?.ifEmpty { null } ?: "The torrent could not be opened"); return@launch }
                openUrl(x, url, atMs, g)
            }
            return
        }
        openUrl(x, x.url, atMs, g)
    }

    private fun openUrl(x: Src, url: String, atMs: Long, g: Int) {
        val http = OkHttpDataSource.Factory(Net.client).setUserAgent(JsEngine.UA).setDefaultRequestProperties(x.headers)
        val own = x.subs.map { it.lang to it.url }
        val wantOn = Prefs.subsOn(app)
        val subs = (own + extSubs).distinctBy { it.second }.mapIndexed { i, s ->
            MediaItem.SubtitleConfiguration.Builder(android.net.Uri.parse(s.second))
                .setMimeType(if (s.second.lowercase().contains(".vtt")) MimeTypes.TEXT_VTT else MimeTypes.APPLICATION_SUBRIP)
                .setLanguage(s.first).setLabel(s.first.uppercase()).setSelectionFlags(if ((wantOn || (offline != null && own.isNotEmpty())) && i == 0) androidx.media3.common.C.SELECTION_FLAG_DEFAULT else 0).setId("ext$i").build()
        }
        val item = MediaItem.Builder().setUri(url).setSubtitleConfigurations(subs).apply { if (x.hls) setMimeType(MimeTypes.APPLICATION_M3U8) }.build()
        // the response fixer corrects wrong Content-Types (html/image/octet-stream on a real video) that make ExoPlayer give up with "Source error"
        val extractors = androidx.media3.extractor.DefaultExtractorsFactory().setConstantBitrateSeekingEnabled(true)
        val factory = DefaultMediaSourceFactory(androidx.media3.datasource.DefaultDataSource.Factory(app, ResponseFixDataSource.Factory(http)), extractors)
        player.setMediaSource(factory.createMediaSource(item), atMs)
        player.prepare()
        player.playWhenReady = true
        resumeMs = 0
        watchJob?.cancel()
        watchJob = scope.launch {
            // watch startup
            val start = SystemClock.elapsedRealtime()
            while (true) {
                delay(500)
                if (closed || gen != g) return@launch
                if (player.playbackState == Player.STATE_READY || (player.duration > 0 && player.playbackState != Player.STATE_IDLE && player.currentPosition >= 0 && player.playbackState != Player.STATE_BUFFERING)) {
                    status = ""
                    frameAt = SystemClock.elapsedRealtime()
                    nextWant = x.source; nextLang = x.lang
                    if (x.source.isNotEmpty() && !counted) { counted = true; Prefs.addHit(app, x.source, 1) } // one vote per title, however often the source switches
                    switching = false
                    watchPlayback(x, g)
                    return@launch
                }
                if (player.playbackState == Player.STATE_IDLE && SystemClock.elapsedRealtime() - start > 1500) { fail(x, g, "Source failed to open"); return@launch }
                if (SystemClock.elapsedRealtime() - start > (if (x.isTorrent) 90_000 else 12_000)) { fail(x, g, "No data received from source"); return@launch }
            }
        }
    }

    /** Detects mid-stream stalls and playback errors. */
    private suspend fun watchPlayback(x: Src, g: Int) {
        var lastPos = -1L
        var stuck = SystemClock.elapsedRealtime()
        while (true) {
            delay(1000)
            if (closed || gen != g) return
            if (player.playbackState == Player.STATE_IDLE) { fail(x, g, "Playback stopped"); return }
            val pos = player.currentPosition
            if (!player.playWhenReady || player.playbackState == Player.STATE_ENDED || pos != lastPos) { lastPos = pos; stuck = SystemClock.elapsedRealtime(); continue }
            if (SystemClock.elapsedRealtime() - stuck > (if (x.isTorrent) 45_000 else 20_000) && player.playWhenReady) { fail(x, g, "Playback stalled"); return }
        }
    }

    private fun fail(x: Src, g: Int, reason: String) {
        if (closed || gen != g || switching) return
        android.util.Log.w("PlayModel", "fail ${x.source}: $reason")
        failed.add(x.id)
        x.health = "UNWATCHABLE"
        // an instant "Source error" means the player cannot open this provider's links at all: its other links would only fail the same way
        if (reason.startsWith("Source error")) for (s in all.toList()) if (s.source == x.source && !s.isTorrent) failed.add(s.id)
        rerank()
        val nxt = failoverCandidate()
        if (nxt != null && retries < 12) {
            switching = true
            retries++
            status = "Switching - ${nxt.name} - $reason"
            val at = player.currentPosition
            scope.launch { delay(600); loadSrc(nxt, at) }
            return
        }
        wantPanel = true
        scope.launch { searchMore() }
        status = "$reason - pick another source"
    }

    /** switchStream: the person picked a source by hand. */
    fun play(x: Src) {
        explicit = true
        failed.remove(x.id)
        switching = false
        if (playbackAt == 0L) playbackAt = SystemClock.elapsedRealtime()
        Prefs.setLast(app, x.source, x.lang)
        Prefs.addHit(app, x.source, 2) // a hand pick counts more than an automatic one
        loadSrc(x, player.currentPosition)
    }

    // ---------------------------------------------------------------- applyNetworkQuality

    /** Measures real throughput on the first sources and adjusts the target quality (the desktop does it on its proxied links). */
    private suspend fun applyNetworkQuality() {
        delay(1500)
        if (bwChecked || closed || explicit) return
        bwChecked = true
        val cands = ranked.filter { !it.isTorrent }.take(3)
        if (cands.isEmpty()) return
        val vals = coroutineScope {
            cands.map { x -> async(Dispatchers.IO) { measureMbps(x) } }.awaitAll()
        }.filter { it > 0 }.sorted()
        if (vals.isEmpty()) return
        val mbps = vals[vals.size / 2]
        var wanted = 480
        for ((h, need) in bwTiers) if (mbps >= need) { wanted = h; break }
        val capQ = when (Prefs.quality(app)) { "2K" -> 1440; "1080p" -> 1080; "720p" -> 720; "480p" -> 480; else -> 2160 }
        if (wanted > capQ) wanted = capQ
        if (wanted == pref || explicit || closed) return
        pref = wanted
        rerank()
        if (playbackAt == 0L) android.widget.Toast.makeText(app, "Quality - ${wanted}p - ${"%.1f".format(mbps)} Mbps", android.widget.Toast.LENGTH_SHORT).show()
    }

    private fun measureMbps(x: Src): Double = try {
        val t0 = System.nanoTime()
        val rb = Request.Builder().url(x.url).header("Range", "bytes=0-1048575")
        if (x.headers.keys.none { it.equals("user-agent", true) }) rb.header("User-Agent", JsEngine.UA)
        x.headers.forEach { (k, v) -> runCatching { rb.header(k, v) } }
        Net.client.newBuilder().callTimeout(4500, java.util.concurrent.TimeUnit.MILLISECONDS).build().newCall(rb.build()).execute().use { r ->
            if (r.code != 200 && r.code != 206) 0.0 else {
                val src = r.body?.source()
                var n = 0L
                val buf = okio.Buffer()
                while (n < 524288 && src != null) { val k = src.read(buf, 65536); if (k < 0) break; n += k; buf.clear() }
                val secs = maxOf((System.nanoTime() - t0) / 1e9, 0.25)
                if (n > 16384) n * 8 / secs / 1e6 else 0.0
            }
        }
    } catch (_: Throwable) { 0.0 }

    // ---------------------------------------------------------------- next-episode prefetch

    /** Called while the video plays: starts the prefetch 30 s into every episode, and again near the end when the links are getting old. */
    private fun prefetchTick() {
        if (closed || meta.type == "movie" || season <= 0) return
        val dur = player.duration / 1000.0
        val pos = player.currentPosition / 1000.0
        if (dur < 300 || pos < 30) return
        val late = pos / dur >= 0.75
        if (prefStage == 0 || (prefStage == 1 && late)) {
            prefStage++
            if (late) prefStage = 2
            val only = current?.source.orEmpty()
            if (only.isEmpty() || frameAt == 0L) { prefStage = 0; return } // not known yet which provider is playing
            scope.launch { prefetchNext(only) }
        }
    }

    private suspend fun prefetchNext(only: String) {
        var s = season; var e = episode
        for (n in 0 until 2) {
            val nx = nextAfter(s, e) ?: return
            s = nx.season; e = nx.episode
            val key = epKey(meta.id, s, e)
            val old = epCache[key]
            val fresh = old != null && old.only == only && System.currentTimeMillis() - old.at < EP_TTL - 15 * 60_000L && old.list.isNotEmpty()
            if (!epRunning.add(key)) continue
            try { if (!fresh) prefetchOne(s, e, only) } finally { epRunning.remove(key) }
        }
    }

    private suspend fun prefetchOne(s: Int, e: Int, only: String) {
        val found = java.util.Collections.synchronizedList(ArrayList<Src>())
        runSearch(only, "series", s.toString(), e.toString()) { found.addAll(it) }
        if (found.isEmpty()) return
        val top = GoRank.rank(found.toList(), pref, buildHints(s, e), emptySet()).take(4)
        val sem = Semaphore(3)
        coroutineScope { top.map { x -> async { sem.acquire(); try { if (!x.probed) Scraper.probe(x) } finally { sem.release() } } }.awaitAll() } // a tested source starts at once
        epCache[epKey(meta.id, s, e)] = EpEntry(only, found.toList(), System.currentTimeMillis())
    }

    /** Feeds a freshly opened episode with the sources the prefetch found; true when the remembered provider is among them. */
    private fun useEpCache(): Boolean {
        if (wantSrc.isEmpty()) return false
        val en = epCache[epKey(meta.id, season, episode)] ?: return false
        if (en.only != wantSrc || System.currentTimeMillis() - en.at > EP_TTL || en.list.isEmpty()) return false
        feed(en.list)
        val have = ranked.any { it.source == wantSrc }
        if (have) { narrow = true; searching = false }
        return have
    }

    // ---------------------------------------------------------------- progress

    fun saveProgress(done: Boolean = false) {
        val d = player.duration
        if (d <= 0 || current == null) return
        val p = if (done) d else player.currentPosition
        store.setProgress(Progress(meta.mini(), if (meta.type == "movie") 0 else season, if (meta.type == "movie") 0 else episode, p, d))
    }

    private var announced = false
    private var finishedSent = false
    private fun syncSeason() = if (meta.type == "movie") 0 else season
    private fun syncEpisode() = if (meta.type == "movie") 0 else episode

    fun close() {
        if (closed) return
        saveProgress()
        val dur = runCatching { player.duration }.getOrDefault(0L)
        if (announced && !finishedSent && dur > 0) {
            val pct = player.currentPosition * 100.0 / dur
            Sync.scrobble("stop", meta.mini(), syncSeason(), syncEpisode(), pct)
            if (pct >= 90) Sync.markWatched(meta.mini(), syncSeason(), syncEpisode())
        }
        closed = true
        progressJob?.cancel(); searchJob?.cancel(); watchJob?.cancel()
        player.release()
        if (current?.isTorrent == true || ranked.any { it.isTorrent }) Thread { runCatching { Mobilecore.torrentStop() } }.start() // drop the swarm and delete the downloaded data
    }
}
