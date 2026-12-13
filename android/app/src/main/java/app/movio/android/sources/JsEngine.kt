package app.movio.android.sources

import android.content.Context
import android.util.Log
import app.movio.android.data.Net
import com.dokar.quickjs.QuickJs
import com.dokar.quickjs.binding.asyncFunction
import com.dokar.quickjs.binding.function
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import okhttp3.Call
import okhttp3.Callback
import okhttp3.Headers.Companion.toHeaders
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * The provider runner: one QuickJS context. Providers are small JS files (Nuvio format) that call fetch; the network
 * happens in OkHttp and the answers are handed back to the scripts as promises.
 */
class JsEngine(private val app: Context) {
    private var qjs: QuickJs? = null
    private val loaded = HashSet<String>()
    private val wakes = java.util.concurrent.ConcurrentHashMap<Int, kotlinx.coroutines.CompletableDeferred<Unit>>()
    @Volatile private var sink: (String, Boolean, String) -> Unit = { _, _, _ -> }

    private val fetchClient get() = sharedClient
    private val noRedirectClient get() = sharedNoRedirect

    private fun asset(name: String) = app.assets.open("js/$name").bufferedReader().use { it.readText() }

    /** Creates the context and runs the helper scripts (polyfills, cheerio, crypto-js, fetch/Headers/Response). */
    suspend fun start() {
        if (qjs != null) return
        // quickjs-kt keeps one process-wide JavaVM and an open-instance counter, and neither update is atomic. Two
        // engines created (or closed) at the same moment drop that VM while other engines are still open; every call
        // after that logs "Cannot get jni env because the vm is not cached" and silently fails, so those providers
        // answer nothing. Create and close one at a time; evaluation stays outside the lock.
        val q = synchronized(nativeLock) { QuickJs.create(jsDispatcher) }
        q.asyncFunction("__hostFetch") { a ->
            try { fetchShared(a[0] as String, a[1] as String, a[2] as String, a[3] as String, a[4] as String) }
            catch (e: kotlinx.coroutines.CancellationException) { throw e }
            catch (e: Throwable) { JSONObject().put("error", e.message ?: e.javaClass.simpleName).toString() }
        }
        // a timer can be woken early (clearTimeout): a wait left running would keep the whole engine busy until it ran out
        q.asyncFunction("__sleep") { a ->
            val id = (a.getOrNull(1) as? Number)?.toInt() ?: -1
            val d = kotlinx.coroutines.CompletableDeferred<Unit>()
            if (id >= 0) wakes[id] = d
            kotlinx.coroutines.withTimeoutOrNull((a[0] as Number).toLong()) { d.await() }
            if (id >= 0) wakes.remove(id)
            null
        }
        q.function("__wake") { a -> (a[0] as? Number)?.toInt()?.let { wakes[it]?.complete(Unit) }; null }
        q.function("__emit") { a -> sink(a[0] as String, a[1] as Boolean, a[2] as String); null }
        q.evaluate<Any?>(asset("polyfill.js"), "polyfill.js")
        q.evaluate<Any?>(asset("shims.bundle.js"), "shims.js")
        q.evaluate<Any?>(asset("prelude.js"), "prelude.js")
        q.evaluate<Any?>(asset("runall.js"), "runall.js")
        qjs = q
    }

    /** Loads one provider script (a CommonJS module exporting getStreams) once. */
    suspend fun load(key: String, code: String) {
        val q = qjs ?: throw IllegalStateException("engine not started")
        if (!loaded.add(key)) return
        try {
            q.evaluate<Any?>("__load(${JSONObject.quote(key)}, ${JSONObject.quote(code)}); 0", "load.js")
        } catch (e: Throwable) { loaded.remove(key); throw e }
    }

    class Job(val key: String, val id: String, val type: String, val season: String?, val episode: String?, val timeoutMs: Long)

    /** Runs the providers together; [onResult] gets each one's answer (ok, JSON list or error text) as soon as it is in. */
    suspend fun runAll(jobs: List<Job>, onResult: (key: String, ok: Boolean, payload: String) -> Unit) {
        val q = qjs ?: throw IllegalStateException("engine not started")
        if (jobs.isEmpty()) return
        sink = onResult
        val arr = JSONArray()
        for (j in jobs) arr.put(JSONObject().put("key", j.key).put("id", j.id).put("type", j.type).put("s", j.season ?: JSONObject.NULL).put("e", j.episode ?: JSONObject.NULL).put("timeout", j.timeoutMs))
        // a provider that leaves a promise rejected and unhandled makes the engine throw; the others are still running, so wait on them again
        var code = "__runAll($arr)"
        for (attempt in 0 until 40) {
            try { q.evaluate<Any?>(code, "run.js"); return }
            catch (e: com.dokar.quickjs.QuickJsException) { android.util.Log.d("MovioJs", "provider aborted: ${e.message}"); return }
        }
    }

    suspend fun eval(code: String): String = qjs!!.evaluate<Any?>(code, "eval.js").toString()

    object Pool {
        private val ready = java.util.concurrent.ConcurrentLinkedQueue<JsEngine>()
        private val filling = java.util.concurrent.atomic.AtomicInteger(0)

        /** Engines already past their ~120 ms start-up (the 500 KB helper bundle is parsed once per engine): a search takes them instead of building 10 at a time. */
        suspend fun take(app: Context): JsEngine {
            val e = ready.poll()
            Log.d("Scraper", "pool take: ${if (e != null) "warm" else "cold"} (ready=${ready.size})")
            return e ?: JsEngine(app)
        }

        /** Fills the pool up to [n] on background threads. Each engine is used once, so this is called again after a search. */
        fun prewarm(app: Context, n: Int) {
            val need = n - ready.size - filling.get()
            if (need <= 0) return
            filling.addAndGet(need)
            repeat(need) {
                kotlinx.coroutines.CoroutineScope(Dispatchers.Default).launch {
                    try { val e = JsEngine(app); e.start(); ready.add(e) } catch (_: Throwable) {} finally { filling.decrementAndGet() }
                }
            }
        }
    }

    fun close() {
        synchronized(nativeLock) { try { qjs?.close() } catch (_: Throwable) {} }
        qjs = null; loaded.clear()
    }

    /** Dozens of providers ask the same metadata services for the same title at the same moment: one request, shared for 5 minutes. */
    private suspend fun fetchShared(url: String, method: String, headers: String, body: String, redirect: String): String {
        if (!shareable(url, method, headers)) return doFetch(url, method, headers, body, redirect)
        while (true) {
            cache[url]?.let { if (System.currentTimeMillis() < it.first) return it.second }
            val mine = kotlinx.coroutines.CompletableDeferred<Unit>()
            val other = flight.putIfAbsent(url, mine)
            if (other != null) { other.await(); continue } // the same request is already on its way
            try {
                val r = doFetch(url, method, headers, body, redirect)
                if (runCatching { JSONObject(r).optInt("status") }.getOrDefault(0) == 200) {
                    if (cache.size > 300) cache.clear()
                    cache[url] = System.currentTimeMillis() + 5 * 60_000L to r
                }
                return r
            } finally { flight.remove(url); mine.complete(Unit) }
        }
    }

    private fun shareable(url: String, method: String, headers: String): Boolean {
        if (!method.equals("GET", true)) return false
        val host = runCatching { java.net.URI(url).host }.getOrNull()?.lowercase() ?: return false
        if (sharedHosts.none { it == host }) return false
        val keys = runCatching { JSONObject(headers).keys().asSequence().map { it.lowercase() }.toList() }.getOrDefault(emptyList())
        return keys.none { it == "cookie" || it == "authorization" }
    }

    private suspend fun doFetch(url: String, method: String, headers: String, body: String, redirect: String): String =
        suspendCancellableCoroutine { cont ->
            try {
                val hm = HashMap<String, String>()
                val h = JSONObject(headers)
                for (k in h.keys()) hm[k] = h.optString(k)
                if (hm.keys.none { it.equals("user-agent", true) }) hm["User-Agent"] = FETCH_UA
                // Drop the provider's own Accept-Encoding ("gzip, deflate, br, zstd"): OkHttp only transparently
                // decompresses when it chose gzip itself, so forwarding it handed scripts raw compressed bytes and
                // their JSON parsing failed. Without it OkHttp asks for gzip and decodes the answer for us.
                val encKeys = hm.keys.filter { it.equals("accept-encoding", true) }
                for (k in encKeys) hm.remove(k)
                // Vidbolt's embed API (Bingr, 7Movies) rejects requests without browser fetch metadata: Origin + Sec-Fetch-*.
                // The site's player sends them; without them /api/resolve answers 403 and both providers came back empty.
                val host = runCatching { java.net.URI(url).host }.getOrNull()?.lowercase() ?: ""
                if (host == "vidbolt.xyz" || host == "vidbolt.pro") {
                    fun put(k: String, v: String) { if (hm.keys.none { it.equals(k, true) }) hm[k] = v }
                    put("Origin", "https://$host")
                    put("Sec-Fetch-Dest", "empty")
                    put("Sec-Fetch-Mode", "cors")
                    put("Sec-Fetch-Site", "same-origin")
                }
                val rb = if (body.isNotEmpty() && method != "GET" && method != "HEAD") {
                    val ct = hm.entries.firstOrNull { it.key.equals("content-type", true) }?.value
                    body.toRequestBody(ct?.toMediaTypeOrNull())
                } else if (method == "POST" || method == "PUT" || method == "PATCH") "".toRequestBody(null) else null
                val req = Request.Builder().url(url).method(method, rb).headers(hm.toHeaders()).build()
                val c = if (redirect == "manual" || redirect == "error") noRedirectClient else fetchClient
                val t0 = System.currentTimeMillis()
                val call = c.newCall(req)
                cont.invokeOnCancellation { call.cancel() }
                call.enqueue(object : Callback {
                    override fun onFailure(call: Call, e: IOException) { android.util.Log.d("MovioJs", "fetch failed after ${(System.currentTimeMillis() - t0) / 1000.0}s: $method ${url.take(110)}: ${e.message}"); if (cont.isActive) cont.resumeWithException(RuntimeException(e.message ?: "network error")) }
                    override fun onResponse(call: Call, response: Response) {
                        response.use { r ->
                            try {
                                val bytes = r.body?.bytes()?.let { if (it.size > (8 shl 20)) it.copyOf(8 shl 20) else it } ?: ByteArray(0)
                                val o = JSONObject()
                                o.put("status", r.code); o.put("statusText", "${r.code} ${r.message}"); o.put("url", r.request.url.toString())
                                val hh = JSONObject()
                                for (n in r.headers.names()) hh.put(n.lowercase(), r.headers.values(n).joinToString(", "))
                                o.put("headers", hh)
                                o.put("text", String(bytes, Charsets.UTF_8))
                                val ct = (r.header("Content-Type") ?: "").lowercase()
                                if (bytes.size < (4 shl 20) && !ct.contains("json") && !ct.contains("html") && !ct.contains("text"))
                                    o.put("b64", android.util.Base64.encodeToString(bytes, android.util.Base64.NO_WRAP))
                                val took = System.currentTimeMillis() - t0
                                if (took > 6000) android.util.Log.d("MovioJs", "slow fetch ${took / 1000.0}s: $method ${url.take(110)} -> ${r.code}")
                                if (cont.isActive) cont.resume(o.toString())
                            } catch (e: Throwable) { if (cont.isActive) cont.resumeWithException(RuntimeException(e.message ?: "read error")) }
                        }
                    }
                })
            } catch (e: Throwable) { if (cont.isActive) cont.resumeWithException(RuntimeException(e.message ?: "bad request")) }
        }

    companion object {
        /** Serialises QuickJs.create and QuickJs.close across every engine in the app (see start()). */
        private val nativeLock = Any()

        /**
         * A fixed pool of 10 low priority threads. The scripts and their JSON parsing never compete with the UI
         * thread, and the pool size is the limit on how many run at once.
         */
        private val jsThreads = java.util.concurrent.Executors.newFixedThreadPool(10) { r ->
            Thread({ android.os.Process.setThreadPriority(android.os.Process.THREAD_PRIORITY_BACKGROUND); r.run() }, "movio-js").apply { isDaemon = true }
        }
        private val jsDispatcher = jsThreads.asCoroutineDispatcher()

        /** What the providers see: the desktop's own browser identity. */
        const val FETCH_UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36"
        private val sharedHosts = listOf("api.themoviedb.org", "v3-cinemeta.strem.io", "api.jikan.moe", "kitsu.io", "api.tvmaze.com", "api.ani.zip", "anime-skip.com")
        private val cache = java.util.concurrent.ConcurrentHashMap<String, Pair<Long, String>>()
        private val flight = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.CompletableDeferred<Unit>>()

        // one client for every provider: OkHttp's default of 5 simultaneous requests per host would queue 40 providers behind each other
        private val sharedClient: OkHttpClient by lazy {
            val d = okhttp3.Dispatcher().apply { maxRequests = 256; maxRequestsPerHost = 32 }
            Net.client.newBuilder().dispatcher(d).connectionPool(okhttp3.ConnectionPool(32, 60, TimeUnit.SECONDS))
                .followRedirects(true).followSslRedirects(true)
                .connectTimeout(15, TimeUnit.SECONDS).readTimeout(25, TimeUnit.SECONDS).callTimeout(25, TimeUnit.SECONDS).build()
        }
        private val sharedNoRedirect: OkHttpClient by lazy { sharedClient.newBuilder().followRedirects(false).followSslRedirects(false).build() }

        const val UA = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Mobile Safari/537.36"
    }
}
