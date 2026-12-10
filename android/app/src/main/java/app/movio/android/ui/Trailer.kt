package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.ui.PlayerView
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject

/** Finds a playable YouTube stream for a trailer, the way the desktop does: the app clients of YouTube answer with a muxed (picture and sound) stream. */
object Youtube {
    private val http = OkHttpClient()
    class Stream(val url: String, val ua: String)

    private fun ask(id: String, name: String, version: String, ua: String, extra: JSONObject): Stream? = runCatching {
        val client = JSONObject().put("clientName", name).put("clientVersion", version).put("hl", "en").put("gl", "US")
        for (k in extra.keys()) client.put(k, extra.get(k))
        val body = JSONObject().put("context", JSONObject().put("client", client)).put("videoId", id).put("contentCheckOk", true).put("racyCheckOk", true).toString()
        val txt = http.newCall(Request.Builder().url("https://www.youtube.com/youtubei/v1/player?prettyPrint=false").header("User-Agent", ua).header("X-Youtube-Client-Name", if (name == "IOS") "5" else "3").header("X-Youtube-Client-Version", version)
            .post(body.toRequestBody("application/json".toMediaType())).build()).execute().use { it.body?.string().orEmpty() }
        val fs = JSONObject(txt).optJSONObject("streamingData")?.optJSONArray("formats") ?: return@runCatching null
        var best: JSONObject? = null
        for (i in 0 until fs.length()) { val o = fs.getJSONObject(i); if (o.optString("url").isNotBlank() && (best == null || o.optInt("bitrate") > best.optInt("bitrate"))) best = o }
        best?.let { Stream(it.getString("url"), ua) }
    }.getOrNull()

    suspend fun resolve(id: String): Stream? = withContext(Dispatchers.IO) {
        ask(id, "ANDROID", "20.10.38", "com.google.android.youtube/20.10.38 (Linux; U; Android 11) gzip", JSONObject().put("androidSdkVersion", 30))
            ?: ask(id, "IOS", "20.10.4", "com.google.ios.youtube/20.10.4 (iPhone16,2; U; CPU iOS 18_3_2 like Mac OS X;)", JSONObject().put("deviceModel", "iPhone16,2"))
    }
}

/** The title\u2019s trailer in a pop-up, played inside Movio. If YouTube refuses the stream it offers the YouTube app instead. */
@Composable
fun TrailerDialog(ytId: String, title: String, onOpenExternal: () -> Unit, onClose: () -> Unit) {
    val ctx = LocalContext.current
    var status by remember { mutableStateOf("Loading trailer\u2026") }
    var stream by remember { mutableStateOf<Youtube.Stream?>(null) }
    LaunchedEffect(ytId) { val s = Youtube.resolve(ytId); if (s == null) status = "Couldn\u2019t load this trailer. Tap here to open it in YouTube." else stream = s }
    val player = remember(stream) {
        stream?.let { s ->
            val src = DefaultHttpDataSource.Factory().setUserAgent(s.ua).setAllowCrossProtocolRedirects(true).setDefaultRequestProperties(mapOf("Origin" to "https://www.youtube.com"))
            ExoPlayer.Builder(ctx).setMediaSourceFactory(DefaultMediaSourceFactory(src)).build().also { p ->
                p.addListener(object : Player.Listener { override fun onPlayerError(error: PlaybackException) { status = "YouTube refused this stream. Tap here to open it in YouTube."; stream = null } })
                p.setMediaItem(MediaItem.fromUri(s.url)); p.prepare(); p.playWhenReady = true
            }
        }
    }
    DisposableEffect(player) { onDispose { player?.release() } }
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = .92f)).clickable(onClick = onClose), contentAlignment = Alignment.Center) {
            Box(Modifier.fillMaxWidth().aspectRatio(16f / 9f).background(Color.Black).clickable(enabled = false) {}, contentAlignment = Alignment.Center) {
                if (player != null) AndroidView({ c -> PlayerView(c).apply { this.player = player; useController = true; setShowNextButton(false); setShowPreviousButton(false) } }, Modifier.fillMaxSize())
                else Text(status, color = C.dim, fontSize = 14.sp, modifier = Modifier.padding(24.dp).clickable(enabled = stream == null && !status.startsWith("Loading")) { onOpenExternal(); onClose() })
            }
            Box(Modifier.align(Alignment.TopEnd).statusBarsPadding().padding(12.dp).size(44.dp).glassIcon(22.dp).clickable(onClick = onClose), contentAlignment = Alignment.Center) { Ico("close-circle", 24.dp, C.ink) }
        }
    }
}
