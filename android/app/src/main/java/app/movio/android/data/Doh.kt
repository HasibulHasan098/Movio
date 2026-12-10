package app.movio.android.data

import okhttp3.Dns
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.net.InetAddress
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/**
 * DNS over HTTPS, as on the desktop: many sources sit behind hosts that some internet providers block or poison at the DNS level.
 * Names are asked of Cloudflare and Google at the same time (first answer wins), cached for 15 minutes, and the system
 * resolver is used only when neither answers.
 */
object Doh : Dns {
    private class Entry(val ips: List<String>, val exp: Long)
    private val cache = ConcurrentHashMap<String, Entry>()
    private val pool = Executors.newCachedThreadPool()
    private val client = OkHttpClient.Builder().connectTimeout(3, TimeUnit.SECONDS).readTimeout(3, TimeUnit.SECONDS).callTimeout(3, TimeUnit.SECONDS).build()
    private val endpoints = listOf(
        "https://1.1.1.1/dns-query?name=%s&type=A" to "application/dns-json",
        "https://8.8.8.8/resolve?name=%s&type=A" to "application/json",
        "https://1.0.0.1/dns-query?name=%s&type=A" to "application/dns-json",
    )

    private fun query(url: String, accept: String, host: String): List<String> = try {
        val req = Request.Builder().url(url.replace("%s", host)).header("Accept", accept).build()
        client.newCall(req).execute().use { r ->
            if (!r.isSuccessful) return emptyList()
            val j = JSONObject(r.body?.string().orEmpty())
            if (j.optInt("Status", 1) != 0) return emptyList()
            val a = j.optJSONArray("Answer") ?: return emptyList()
            (0 until a.length()).map { a.getJSONObject(it) }.filter { it.optInt("type") == 1 }.map { it.optString("data") }.filter { it.matches(Regex("\\d+\\.\\d+\\.\\d+\\.\\d+")) }
        }
    } catch (_: Exception) { emptyList() }

    private fun race(host: String): List<String> {
        val q = LinkedBlockingQueue<List<String>>()
        endpoints.forEach { (u, a) -> pool.execute { q.put(query(u, a, host)) } }
        repeat(endpoints.size) {
            val ips = q.poll(4, TimeUnit.SECONDS) ?: return emptyList()
            if (ips.isNotEmpty()) return ips
        }
        return emptyList()
    }

    /** The system resolver first (fast, and what the network expects); DoH only when it fails or answers with a sinkhole address. */
    override fun lookup(hostname: String): List<InetAddress> {
        if (hostname == "localhost" || hostname.matches(Regex("[\\d.]+")) || hostname.contains(':')) return Dns.SYSTEM.lookup(hostname)
        val now = System.currentTimeMillis()
        cache[hostname]?.takeIf { it.exp > now }?.let { e -> return e.ips.map { InetAddress.getByAddress(hostname, InetAddress.getByName(it).address) } }
        val sys = try { Dns.SYSTEM.lookup(hostname).filter { !it.isLoopbackAddress && !it.isAnyLocalAddress } } catch (_: Exception) { emptyList() }
        if (sys.isNotEmpty()) {
            cache[hostname] = Entry(sys.map { it.hostAddress.orEmpty() }, now + 3 * 60_000)
            return sys.sortedBy { if (it.address.size == 4) 0 else 1 } // IPv4 first
        }
        val ips = race(hostname)
        if (ips.isNotEmpty()) {
            cache[hostname] = Entry(ips, now + 15 * 60_000)
            return ips.map { InetAddress.getByAddress(hostname, InetAddress.getByName(it).address) }
        }
        throw java.net.UnknownHostException("Unable to resolve host \"$hostname\"")
    }
}