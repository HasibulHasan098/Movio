package app.movio.android

import android.content.Context
import com.nuvio.engine.NuvioEngine
import com.nuvio.engine.NuvioEngineConfig
import com.nuvio.engine.NuvioTorrentFile
import com.nuvio.engine.NuvioTorrentProfile
import com.nuvio.engine.NuvioUploadMode
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File

/**
 * Torrent playback on the phone: the open source Nuvio Engine (libtorrent) downloads the chosen file and serves it on
 * a local http address (127.0.0.1). ExoPlayer plays that address like any other link.
 * One torrent runs at a time; a new source stops the old one.
 */
object TorrentEngine {
    private val lock = Mutex()
    private var engine: NuvioEngine? = null
    private var torrentId: String? = null
    private var streamId: String? = null

    private val trackers = listOf(
        "udp://tracker.opentrackr.org:1337/announce",
        "udp://open.stealth.si:80/announce",
        "udp://tracker.torrent.eu.org:451/announce",
        "udp://exodus.desync.com:6969/announce",
        "udp://open.demonii.com:1337/announce",
        "udp://tracker.openbittorrent.com:6969/announce",
        "udp://tracker.dler.org:6969/announce",
    )

    /** Starts a torrent and returns the local address to play. Throws when the swarm gives no data. */
    suspend fun start(ctx: Context, magnet: String, fileIdx: Int?, name: String): String = lock.withLock {
        withContext(Dispatchers.IO) {
            stopNow()
            val e = open(ctx)
            val tid = e.addMagnet(withTrackers(magnet))
            torrentId = tid
            var idx = fileIdx?.takeIf { it >= 0 }
            if (idx == null) {
                // wait for the file list (metadata) and take the biggest video in it
                val files = withTimeoutOrNull<List<NuvioTorrentFile>>(20_000) {
                    while (true) {
                        val f = runCatching { e.files(tid) }.getOrDefault(emptyList())
                        if (f.isNotEmpty()) return@withTimeoutOrNull f
                        delay(300)
                    }
                    @Suppress("UNREACHABLE_CODE") emptyList()
                }
                if (!files.isNullOrEmpty()) idx = pickFile(files)
            }
            val s = e.prepareStream(tid, idx, name)
            streamId = s.id
            s.url
        }
    }

    suspend fun stop() = lock.withLock { withContext(Dispatchers.IO) { stopNow() } }

    private suspend fun stopNow() {
        val e = engine ?: return
        streamId?.let { id -> runCatching { e.stopStream(id) } }
        streamId = null
        torrentId?.let { id -> runCatching { e.removeTorrent(id) } }
        torrentId = null
    }

    private suspend fun open(ctx: Context): NuvioEngine {
        engine?.let { return it }
        val state = File(ctx.noBackupFilesDir, "torrent-state").apply { mkdirs() }
        val cache = File(ctx.cacheDir, "torrent").apply { mkdirs() }
        val e = NuvioEngine.create(
            NuvioEngineConfig(
                dataDirectory = state,
                cacheDirectory = cache,
                diskCacheCapacityBytes = 3L * 1024 * 1024 * 1024,
                torrentProfile = NuvioTorrentProfile.Balanced,
                uploadMode = NuvioUploadMode.Disabled,
                streamInactivityTimeoutMilliseconds = 0,
            )
        )
        engine = e
        return e
    }

    private fun withTrackers(magnet: String): String {
        if (!magnet.startsWith("magnet:")) return magnet
        val missing = trackers.filter { !magnet.contains("tr=$it") && !magnet.contains("tr=${android.net.Uri.encode(it)}") }
        if (missing.isEmpty()) return magnet
        return magnet + missing.joinToString("") { "&tr=${android.net.Uri.encode(it)}" }
    }

    private fun pickFile(files: List<NuvioTorrentFile>): Int {
        val video = files.filter { f ->
            val p = f.path.lowercase()
            p.endsWith(".mp4") || p.endsWith(".mkv") || p.endsWith(".webm") || p.endsWith(".avi") || p.endsWith(".m4v") || p.endsWith(".ts")
        }
        return (video.ifEmpty { files }).maxByOrNull { it.size }?.index ?: 0
    }
}
