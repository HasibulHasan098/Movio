package app.movio.android.data

import android.content.Context
import android.content.Intent
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import app.movio.android.DownloadService
import app.movio.android.sources.JsEngine
import app.movio.android.sources.Src
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withContext
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

/**
 * Films and episodes saved on the phone. The files live in the app's own folder (with a .nomedia marker), so they never
 * show up in the gallery or any other app; the list is shown on My List and plays without a network.
 */
object Downloads {
    class Item(
        val id: String, val mini: Mini, val season: Int, val episode: Int, val label: String,
        val url: String, val headers: Map<String, String>, val file: String,
        val subUrl: String, val subLang: String, var subFile: String = "",
        var bytes: Long = 0, var total: Long = 0, var state: String = "queued", var error: String = "",
        val epTitle: String = "", val overview: String = "", val thumbUrl: String = "", var thumbFile: String = "", var posterFile: String = "",
    ) {
        val done get() = state == "done"
        val fraction get() = if (total > 0) (bytes.toFloat() / total).coerceIn(0f, 1f) else 0f
        fun toJson() = JSONObject().put("id", id).put("m", mini.toJson()).put("s", season).put("e", episode).put("label", label)
            .put("url", url).put("h", JSONObject(headers as Map<*, *>)).put("file", file).put("subUrl", subUrl).put("subLang", subLang)
            .put("subFile", subFile).put("bytes", bytes).put("total", total).put("state", state).put("error", error)
            .put("epTitle", epTitle).put("overview", overview).put("thumbUrl", thumbUrl).put("thumbFile", thumbFile).put("posterFile", posterFile)
    }

    private lateinit var sp: android.content.SharedPreferences
    private lateinit var base: File
    private val items = java.util.concurrent.CopyOnWriteArrayList<Item>() // written by download threads, read by the screens
    private val jobs = ConcurrentHashMap<String, Job>()
    private val gate = Semaphore(2)
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** Bumps while anything changes, so the lists redraw. */
    var version by mutableIntStateOf(0); private set
    /** Bumps only when the set of downloads or one of their states changes (not on every chunk), so lists and buttons do not redraw while bytes arrive. */
    var layout by mutableIntStateOf(0); private set
    private var lastBump = 0L
    private fun bump(force: Boolean = false) {
        val now = System.currentTimeMillis()
        if (force) layout++
        if (force || now - lastBump > 500) { lastBump = now; version++ }
    }

    fun init(ctx: Context) {
        sp = ctx.getSharedPreferences("downloads", Context.MODE_PRIVATE)
        base = (ctx.getExternalFilesDir("downloads") ?: File(ctx.filesDir, "downloads")).also { it.mkdirs() }
        runCatching { File(base, ".nomedia").createNewFile() }
        val a = runCatching { JSONArray(sp.getString("items", "[]")) }.getOrDefault(JSONArray())
        for (i in 0 until a.length()) runCatching {
            val o = a.getJSONObject(i); val h = o.optJSONObject("h")
            val it = Item(
                o.getString("id"), Mini.from(o.getJSONObject("m")), o.optInt("s"), o.optInt("e"), o.optString("label"), o.optString("url"),
                h?.keys()?.asSequence()?.associateWith { k -> h.optString(k) } ?: emptyMap(), o.getString("file"), o.optString("subUrl"), o.optString("subLang"),
                o.optString("subFile"), o.optLong("bytes"), o.optLong("total"), o.optString("state"), o.optString("error"),
                o.optString("epTitle"), o.optString("overview"), o.optString("thumbUrl"), o.optString("thumbFile"), o.optString("posterFile"),
            )
            if (it.state == "downloading" || it.state == "queued") it.state = "paused" // the app was closed part-way: it can be resumed
            items.add(it)
        }
    }

    private fun save() { sp.edit().putString("items", JSONArray(items.map { it.toJson() }).toString()).apply() }

    fun all(): List<Item> = items.toList()
    fun active(): List<Item> = items.filter { it.state == "downloading" || it.state == "queued" }
    fun find(id: String, season: Int, episode: Int): Item? = items.firstOrNull { it.mini.id == id && it.season == season && it.episode == episode }
    fun fileOf(it: Item) = File(it.file)
    fun subOf(it: Item) = it.subFile.takeIf { f -> f.isNotEmpty() && File(f).exists() }

    /** Starts saving one source (and, when chosen, one subtitle). */
    fun start(ctx: Context, meta: Meta, season: Int, episode: Int, x: Src, sub: Pair<String, String>?) {
        find(meta.id, season, episode)?.let { remove(it.id) }
        val id = UUID.randomUUID().toString().take(12)
        val ext = x.url.substringBefore('?').substringAfterLast('.', "").lowercase().takeIf { it in listOf("mp4", "mkv", "webm", "m4v", "mov", "avi") } ?: "mp4"
        val label = listOfNotNull(x.quality.ifEmpty { null }, x.lang.ifEmpty { null }?.uppercase()).joinToString(" · ")
        val vid = meta.videos.firstOrNull { v -> v.season == season && v.episode == episode }
        val it = Item(id, meta.mini(), season, episode, label, x.url, x.headers, File(base, "$id.$ext").path, sub?.second.orEmpty(), sub?.first.orEmpty(),
            epTitle = vid?.title.orEmpty(), overview = vid?.overview.orEmpty(), thumbUrl = vid?.thumb.orEmpty())
        items.add(0, it); save(); bump(true)
        run(ctx, it)
    }

    fun resume(ctx: Context, it: Item) { if (it.state == "failed" || it.state == "paused") run(ctx, it) }

    private fun run(ctx: Context, it: Item) {
        it.state = "queued"; it.error = ""; bump(true)
        jobs[it.id] = scope.launch { gate.withPermit { download(it) } }
        runCatching { androidx.core.content.ContextCompat.startForegroundService(ctx, Intent(ctx, DownloadService::class.java)) }
    }

    private suspend fun download(it: Item) = withContext(Dispatchers.IO) {
        try {
            it.state = "downloading"; bump(true)
            fetchImages(it)
            val f = File(it.file)
            var offset = if (f.exists()) f.length() else 0L
            val rb = Request.Builder().url(it.url)
            if (it.headers.keys.none { k -> k.equals("user-agent", true) }) rb.header("User-Agent", JsEngine.UA)
            it.headers.forEach { (k, v) -> runCatching { rb.header(k, v) } }
            if (offset > 0) rb.header("Range", "bytes=$offset-")
            val client = Net.client.newBuilder().readTimeout(40, TimeUnit.SECONDS).callTimeout(0, TimeUnit.SECONDS).build()
            client.newCall(rb.build()).execute().use { r ->
                if (r.code == 416) { it.total = offset; it.bytes = offset; return@use }   // already complete
                if (!r.isSuccessful) throw IllegalStateException("The server answered HTTP ${r.code}")
                val ct = (r.header("Content-Type") ?: "").lowercase()
                if (ct.contains("text/html") || ct.contains("json")) throw IllegalStateException("The link is a web page, not a video")
                val append = r.code == 206 && offset > 0
                if (!append) offset = 0
                val len = r.body?.contentLength() ?: -1L
                it.total = if (len > 0) len + offset else 0L
                it.bytes = offset
                val buf = ByteArray(128 * 1024)
                FileOutputStream(f, append).use { out ->
                    val src = r.body!!.byteStream()
                    while (true) {
                        ensureActive()
                        val n = src.read(buf); if (n < 0) break
                        out.write(buf, 0, n); it.bytes += n; bump()
                    }
                }
            }
            if (f.length() < 1_000_000) throw IllegalStateException("The file is too small to be a film")
            if (it.subUrl.isNotEmpty() && it.subFile.isEmpty()) runCatching {
                val ext = if (it.subUrl.lowercase().contains(".vtt")) "vtt" else "srt"
                val sf = File(f.parentFile, "${it.id}.${it.subLang.ifEmpty { "sub" }}.$ext")
                Net.client.newCall(Request.Builder().url(it.subUrl).header("User-Agent", JsEngine.UA).build()).execute().use { r -> if (r.isSuccessful) sf.writeBytes(r.body!!.bytes()) }
                if (sf.exists() && sf.length() > 0) it.subFile = sf.path
            }
            it.total = f.length(); it.bytes = it.total; it.state = "done"
        } catch (e: kotlinx.coroutines.CancellationException) {
            it.state = "paused"; throw e
        } catch (e: Exception) {
            it.state = "failed"; it.error = e.message ?: "Download failed"
        } finally { save(); bump(true) }
    }

    /** The pictures are saved with the film (the episode still, and one poster per title), so the folder looks right with no network. */
    private fun fetchImages(it: Item) = runCatching {
        fun grab(url: String, to: File): Boolean {
            if (url.isBlank() || !url.startsWith("http")) return false
            Net.client.newCall(Request.Builder().url(url).header("User-Agent", JsEngine.UA).build()).execute().use { r ->
                if (!r.isSuccessful) return false
                val b = r.body!!.bytes(); if (b.size < 500) return false
                to.writeBytes(b); return true
            }
        }
        if (it.thumbFile.isEmpty() || !File(it.thumbFile).exists()) {
            val t = File(base, "${it.id}.thumb.jpg"); if (grab(it.thumbUrl, t)) it.thumbFile = t.path
        }
        val pf = File(base, "poster-${it.mini.id}.jpg")
        if (!pf.exists()) grab(it.mini.poster, pf)
        if (pf.exists()) it.posterFile = pf.path
        save(); bump(true)
    }

    /** What to show for a title's poster: the saved file when there is one, else the web address. */
    fun posterOf(it: Item): Any = it.posterFile.takeIf { p -> p.isNotEmpty() && File(p).exists() } ?: it.mini.poster
    fun thumbOf(it: Item): Any = it.thumbFile.takeIf { p -> p.isNotEmpty() && File(p).exists() } ?: it.thumbUrl.ifEmpty { it.mini.poster }

    fun pause(it: Item) { jobs.remove(it.id)?.cancel() }

    fun remove(id: String) {
        val it = items.firstOrNull { x -> x.id == id } ?: return
        jobs.remove(id)?.cancel()
        items.remove(it)
        runCatching { File(it.file).delete(); if (it.subFile.isNotEmpty()) File(it.subFile).delete(); if (it.thumbFile.isNotEmpty()) File(it.thumbFile).delete() }
        if (items.none { x -> x.mini.id == it.mini.id }) runCatching { File(base, "poster-${it.mini.id}.jpg").delete() }
        save(); bump(true)
    }

    /** Removes every saved or saving episode of one series. */
    fun removeSeries(seriesId: String) { for (it in items.filter { x -> x.mini.id == seriesId }) remove(it.id) }

    fun clear() { for (it in items.toList()) remove(it.id) }

    fun usedBytes(): Long = items.sumOf { it.bytes }
}
