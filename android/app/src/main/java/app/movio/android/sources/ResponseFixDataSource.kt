package app.movio.android.sources

import android.net.Uri
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.TransferListener
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.util.TreeMap

/**
 * Sits between ExoPlayer and the network. Many CDNs and file hosts label a video as text/html, image/jpeg or application/octet-stream
 * (or disguise segments as .jpg/.js), which makes ExoPlayer pick the wrong parser or give up with "Source error". This fixes the
 * response's Content-Type (or drops it, so the player sniffs the real bytes) and repairs DASH manifests that have a bare '&'.
 * Corrects a wrong Content-Type (html, image or octet-stream on real video) so that ExoPlayer does not give up.
 */
@OptIn(UnstableApi::class)
class ResponseFixDataSource(private val upstream: DataSource) : DataSource {
    private var spec: DataSpec? = null
    private var intercepted: InputStream? = null
    private var cachedUri: Uri? = null
    private var cachedHeaders: Map<String, List<String>> = emptyMap()

    override fun addTransferListener(transferListener: TransferListener) = upstream.addTransferListener(transferListener)

    private fun isMpd(uri: Uri): Boolean {
        val s = uri.toString().lowercase(); val p = uri.path?.lowercase().orEmpty()
        return (s.contains(".mpd") || s.contains("format=mpd") || p.endsWith(".mpd")) && !p.endsWith(".m4s")
    }

    override fun open(dataSpec: DataSpec): Long {
        spec = dataSpec; intercepted = null; cachedUri = null; cachedHeaders = emptyMap()
        if (!isMpd(dataSpec.uri)) return upstream.open(dataSpec)
        upstream.open(dataSpec)
        cachedUri = upstream.uri ?: dataSpec.uri
        cachedHeaders = upstream.responseHeaders
        val bytes = try {
            val out = ByteArrayOutputStream(); val tmp = ByteArray(8192); var n: Int
            while (upstream.read(tmp, 0, tmp.size).also { n = it } != -1) out.write(tmp, 0, n)
            out.toByteArray()
        } finally { upstream.close() }
        val text = String(bytes, Charsets.UTF_8)
        val fixed = if (text.contains("<MPD", ignoreCase = true)) {
            // a bare '&' in a signed URL is malformed XML; hev1 -> hvc1 so the phone's hardware decoder binds the stream
            text.replace(Regex("&(?!(?:amp|lt|gt|quot|apos|#\\d+|#x[0-9a-fA-F]+);)"), "&amp;").replace("codecs=\"hev1.", "codecs=\"hvc1.").toByteArray(Charsets.UTF_8)
        } else bytes
        intercepted = ByteArrayInputStream(fixed)
        return fixed.size.toLong()
    }

    override fun read(buffer: ByteArray, offset: Int, length: Int): Int {
        val s = intercepted ?: return upstream.read(buffer, offset, length)
        val n = s.read(buffer, offset, length)
        return if (n == 0) -1 else n
    }

    override fun getUri(): Uri? = upstream.uri ?: cachedUri ?: spec?.uri

    override fun getResponseHeaders(): Map<String, List<String>> {
        val headers = TreeMap<String, List<String>>(String.CASE_INSENSITIVE_ORDER)
        headers.putAll(upstream.responseHeaders.ifEmpty { cachedHeaders })
        val uri = spec?.uri ?: upstream.uri
        val s = uri?.toString()?.lowercase().orEmpty(); val p = uri?.path?.lowercase().orEmpty()
        if (p.endsWith(".vtt") || p.endsWith(".srt") || p.endsWith(".ass") || p.endsWith(".ssa") || s.contains("/subtitles")) return headers

        val ct = headers["Content-Type"]?.firstOrNull()?.lowercase().orEmpty()
        val generic = ct.isBlank() || ct.startsWith("image/") || ct.startsWith("text/") || ct.startsWith("application/octet-stream") ||
            ct.startsWith("binary/octet-stream") || ct.startsWith("application/javascript")
        val disguised = listOf(".jpg", ".jpeg", ".png", ".webp", ".ico", ".html", ".js", ".css", ".txt").any { p.endsWith(it) || s.contains("$it?") }
        if (!generic && !disguised) return headers

        if ((s.contains(".m3u8") || s.contains(".m3u") || s.contains("format=m3u8")) && !p.endsWith(".ts") && !p.endsWith(".m4s")) {
            headers["Content-Type"] = listOf("application/vnd.apple.mpegurl"); return headers
        }
        if (isMpd(uri ?: Uri.EMPTY)) { headers["Content-Type"] = listOf("application/dash+xml"); return headers }
        if (p.endsWith(".ts") || s.contains(".ts?") || p == "/a" || ((p.contains("segment") || p.contains("seg-") || p.contains("seg_")) && !p.endsWith(".m4s") && !p.endsWith(".mp4") && !disguised)) {
            headers["Content-Type"] = listOf("video/mp2t"); return headers
        }
        if (p.endsWith(".m4s") || p.endsWith(".mp4") || s.contains(".mp4?") || s.contains(".m4s?") || p == "/b" || s.contains("init-stream") || s.contains("chunk-stream")) {
            if (ct.startsWith("audio/")) headers["Content-Type"] = listOf("audio/mp4")
            else if (ct.startsWith("video/") || p.endsWith(".mp4") || s.contains(".mp4?")) headers["Content-Type"] = listOf("video/mp4")
            else headers.remove("Content-Type") // ambiguous segment: let the player sniff the moov/moof boxes
            return headers
        }
        // a wrong label (html/image/plain/octet-stream) on a real video: drop it so the extractor sniffs the actual bytes (EBML for mkv, ftyp for mp4, 0x47 for ts)
        headers.remove("Content-Type")
        return headers
    }

    override fun close() {
        try { intercepted?.close() } catch (_: Throwable) {}
        intercepted = null; spec = null; cachedUri = null; cachedHeaders = emptyMap()
        upstream.close()
    }

    class Factory(private val upstream: DataSource.Factory) : DataSource.Factory {
        override fun createDataSource(): DataSource = ResponseFixDataSource(upstream.createDataSource())
    }
}
