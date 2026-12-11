package app.movio.android.data

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.flyfishxu.kadb.Kadb
import com.flyfishxu.kadb.cert.KadbCert
import com.flyfishxu.kadb.cert.OkioFilePrivateKeyStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okio.FileSystem
import okio.Path.Companion.toPath
import java.io.File

/**
 * Put Movio on a TV from this phone, over the home Wi-Fi.
 *
 * Android TV can be told to accept installs from the network (Developer options > Wireless debugging, or Network debugging on older TVs).
 * This talks the same protocol as the `adb` tool: it finds the TV on the network, pairs with the code the TV shows, then sends this phone's own
 * copy of Movio to the TV and installs it. Nothing leaves your Wi-Fi and no computer is needed.
 */
object TvInstall {
    private const val CONNECT = "_adb-tls-connect._tcp."
    private const val PAIRING = "_adb-tls-pairing._tcp."
    private const val PLAIN = "_adb._tcp."

    data class Found(val name: String, val host: String, val port: Int, val pairing: Boolean)

    /** TVs that are ready to take an install, and TVs that are showing a pairing code. */
    val found = mutableStateListOf<Found>()
    var scanning by mutableStateOf(false); private set
    var status by mutableStateOf(""); private set
    var busy by mutableStateOf(false); private set
    var done by mutableStateOf(false); private set

    private var nsd: NsdManager? = null
    private val listeners = ArrayList<NsdManager.DiscoveryListener>()
    private val queue = ArrayDeque<NsdServiceInfo>()
    private var resolving = false

    // ------------------------------------------------------------------ finding TVs

    fun startScan(c: Context) {
        stopScan()
        found.clear(); scanning = true
        val m = c.applicationContext.getSystemService(Context.NSD_SERVICE) as? NsdManager ?: run { scanning = false; return }
        nsd = m
        for (type in listOf(CONNECT, PAIRING, PLAIN)) {
            val l = object : NsdManager.DiscoveryListener {
                override fun onDiscoveryStarted(t: String) {}
                override fun onDiscoveryStopped(t: String) {}
                override fun onStartDiscoveryFailed(t: String, e: Int) { scanning = false }
                override fun onStopDiscoveryFailed(t: String, e: Int) {}
                override fun onServiceLost(s: NsdServiceInfo) { synchronized(found) { found.removeAll { it.name == s.serviceName } } }
                override fun onServiceFound(s: NsdServiceInfo) { enqueue(s) }
            }
            listeners.add(l)
            runCatching { m.discoverServices(type, NsdManager.PROTOCOL_DNS_SD, l) }
        }
    }

    fun stopScan() {
        val m = nsd
        for (l in listeners) runCatching { m?.stopServiceDiscovery(l) }
        listeners.clear(); queue.clear(); resolving = false; scanning = false
    }

    // Android resolves one service at a time
    private fun enqueue(s: NsdServiceInfo) { synchronized(queue) { queue.addLast(s) }; next() }

    @Suppress("DEPRECATION")
    private fun next() {
        val m = nsd ?: return
        val s = synchronized(queue) { if (resolving) return; queue.removeFirstOrNull()?.also { resolving = true } } ?: return
        runCatching {
            m.resolveService(s, object : NsdManager.ResolveListener {
                override fun onResolveFailed(i: NsdServiceInfo, e: Int) { resolving = false; next() }
                override fun onServiceResolved(i: NsdServiceInfo) {
                    val host = i.host?.hostAddress
                    if (host != null && !host.contains(':')) { // IPv4 only: that is what a home TV answers on
                        val pairing = i.serviceType.trimEnd('.').contains("pairing")
                        val f = Found(i.serviceName.ifBlank { host }, host, i.port, pairing)
                        synchronized(found) { if (found.none { it.host == f.host && it.port == f.port }) found.add(f) }
                    }
                    resolving = false; next()
                }
            })
        }.onFailure { resolving = false }
    }

    // ------------------------------------------------------------------ pairing and installing

    private fun prepare(c: Context) {
        // the key that proves "this phone" to the TV is kept, so a TV that said "always allow" does not ask again
        KadbCert.configure(store = OkioFilePrivateKeyStore(File(c.filesDir, "adb_key.pem").absolutePath.toPath(), FileSystem.SYSTEM))
    }

    private fun friendly(e: Throwable): String {
        val m = e.message.orEmpty()
        return when {
            e is java.net.ConnectException || m.contains("refused", true) -> "The TV refused the connection. Turn on Wireless debugging (or Network debugging) in its Developer options."
            m.contains("NO_MATCHING_ABIS") || m.contains("Failed to extract native libraries", true) -> "Your TV's processor can't run this copy of Movio (no matching code inside it)."
            e is java.net.SocketTimeoutException || m.contains("timed out", true) || m.contains("timeout", true) -> "The TV did not answer. Check it is on and on the same Wi-Fi, and press Allow if it asks."
            e is java.net.UnknownHostException -> "That address is not valid."
            m.contains("auth", true) -> "The TV did not accept this phone. Pair again with a new code, or press Allow on the TV."
            Build.VERSION.SDK_INT < 28 && m.contains("tls", true) -> "Pairing needs Android 9 or newer on this phone."
            m.isNotBlank() -> m.take(200)
            else -> "Something went wrong"
        }
    }

    /** Pairs with a TV that is showing "Pair device with pairing code". */
    suspend fun pair(c: Context, host: String, port: Int, code: String): Result<Unit> = withContext(Dispatchers.IO) {
        busy = true; done = false; status = "Pairing…"
        try {
            prepare(c)
            Kadb.pair(host, port, code.trim())
            status = "Paired. Now pick the TV again under Ready to install."
            Result.success(Unit)
        } catch (e: Throwable) { status = friendly(e); Result.failure(e) } finally { busy = false }
    }

    /** Sends this phone's copy of Movio to the TV and installs it. */
    suspend fun install(c: Context, host: String, port: Int): Result<Unit> = withContext(Dispatchers.IO) {
        busy = true; done = false
        try {
            prepare(c)
            val info = c.applicationInfo
            if (!info.splitSourceDirs.isNullOrEmpty()) throw IllegalStateException("This copy of Movio is split into parts and cannot be sent. Install the full APK from the Movio releases page.")
            val apk = File(info.sourceDir)
            status = "Connecting to the TV… Press Allow on the TV if it asks."
            Kadb.create(host, port).use { adb ->
                // fail fast with a clear message instead of sending a copy the TV cannot install at all (its processor has no matching native code inside)
                val tvAbis = runCatching { adb.shell("getprop ro.product.cpu.abilist").output.trim().split(',').filter { it.isNotBlank() } }.getOrDefault(emptyList())
                if (tvAbis.isNotEmpty()) {
                    val apkAbis = java.util.zip.ZipFile(apk).use { z -> z.entries().toList().mapNotNull { e -> Regex("""lib/([^/]+)/""").find(e.name)?.groupValues?.get(1) }.toSet() }
                    if (apkAbis.isNotEmpty() && tvAbis.none { it in apkAbis })
                        throw IllegalStateException("This copy of Movio is built for ${apkAbis.joinToString()} processors, but your TV is ${tvAbis.joinToString()}.")
                }
                status = "Sending Movio (${apk.length() shr 20} MB) and installing…"
                adb.install(apk)
                status = "Installed. Opening Movio on the TV…"
                runCatching { adb.shell("monkey -p ${c.packageName} -c android.intent.category.LEANBACK_LAUNCHER 1") }
            }
            status = "Movio is on your TV."; done = true
            Result.success(Unit)
        } catch (e: Throwable) { status = friendly(e); Result.failure(e) } finally { busy = false }
    }

    /** Parses "192.168.1.20" or "192.168.1.20:5555". */
    fun parse(text: String): Pair<String, Int>? {
        val t = text.trim().removePrefix("http://").substringBefore('/')
        if (t.isBlank()) return null
        val host = t.substringBefore(':'); val port = t.substringAfter(':', "").toIntOrNull() ?: 5555
        return if (host.isNotBlank() && port in 1..65535) host to port else null
    }
}
