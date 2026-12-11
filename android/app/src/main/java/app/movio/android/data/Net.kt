package app.movio.android.data

import android.content.Context
import okhttp3.Cache
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

/** One HTTP client for the whole app (Coil shares it), plus a JSON cache that survives restarts. */
object Net {
    lateinit var client: OkHttpClient
        private set
    private lateinit var dir: File
    private val mem = ConcurrentHashMap<String, Pair<Long, String>>()

    fun init(ctx: Context) {
        dir = File(ctx.cacheDir, "json").also { it.mkdirs() }
        client = OkHttpClient.Builder()
            .dns(Doh)
            // OkHttp lets only 5 requests per host run at once: Home asks one API for ~150 lookups and Coil loads dozens of posters from one image host
            .dispatcher(okhttp3.Dispatcher().apply { maxRequests = 96; maxRequestsPerHost = 20 })
            .cache(Cache(File(ctx.cacheDir, "http"), 100L shl 20))
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(15, TimeUnit.SECONDS)
            .build()
    }

    private fun name(u: String) =
        MessageDigest.getInstance("SHA-1").digest(u.toByteArray()).joinToString("") { "%02x".format(it) }

    private val refreshing = ConcurrentHashMap.newKeySet<String>()
    private val bg = java.util.concurrent.Executors.newFixedThreadPool(2)

    /**
     * GET text, served from memory or disk while younger than [ttlMs]. With [stale] a copy up to [staleMs] old is returned at once
     * and refreshed in the background, so a screen opens from what the phone already has instead of waiting for the network.
     */
    fun get(url: String, ttlMs: Long, stale: Boolean = false, staleMs: Long = 3 * 24 * 3600_000L): String? {
        val now = System.currentTimeMillis()
        mem[url]?.let { if (now - it.first < ttlMs) return it.second }
        val f = File(dir, name(url))
        if (f.exists() && now - f.lastModified() < ttlMs) {
            val s = f.readText()
            mem[url] = f.lastModified() to s
            return s
        }
        if (stale && f.exists() && now - f.lastModified() < staleMs) {
            val s = f.readText()
            mem[url] = (now - ttlMs + 20_000) to s // served as fresh for 20 s while the refresh runs
            if (refreshing.add(url)) bg.execute { try { fetch(url, f)?.let { mem[url] = System.currentTimeMillis() to it } } finally { refreshing.remove(url) } }
            return s
        }
        val body = fetch(url, f)
        if (body != null) { mem[url] = now to body; return body }
        return if (f.exists()) f.readText() else null
    }

    private fun fetch(url: String, f: File): String? {
        val body = try {
            client.newCall(Request.Builder().url(url).header("User-Agent", "Movio").build()).execute().use {
                if (it.isSuccessful) it.body?.string() else null
            }
        } catch (_: Exception) {
            null
        }
        if (body != null) runCatching { f.writeText(body) }
        return body
    }
}