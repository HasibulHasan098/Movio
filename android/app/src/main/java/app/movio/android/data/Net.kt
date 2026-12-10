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
            .cache(Cache(File(ctx.cacheDir, "http"), 100L shl 20))
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(15, TimeUnit.SECONDS)
            .build()
    }

    private fun name(u: String) =
        MessageDigest.getInstance("SHA-1").digest(u.toByteArray()).joinToString("") { "%02x".format(it) }

    /** GET text, served from memory or disk while younger than [ttlMs]; stale disk copy is the fallback offline. */
    fun get(url: String, ttlMs: Long): String? {
        val now = System.currentTimeMillis()
        mem[url]?.let { if (now - it.first < ttlMs) return it.second }
        val f = File(dir, name(url))
        if (f.exists() && now - f.lastModified() < ttlMs) {
            val s = f.readText()
            mem[url] = f.lastModified() to s
            return s
        }
        val body = try {
            client.newCall(Request.Builder().url(url).header("User-Agent", "Movio").build()).execute().use {
                if (it.isSuccessful) it.body?.string() else null
            }
        } catch (_: Exception) {
            null
        }
        if (body != null) {
            f.writeText(body)
            mem[url] = now to body
            return body
        }
        return if (f.exists()) f.readText() else null
    }
}