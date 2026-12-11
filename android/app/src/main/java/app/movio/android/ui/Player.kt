package app.movio.android.ui

import android.content.pm.ActivityInfo
import android.view.ViewGroup
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.type
import androidx.compose.foundation.focusable
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.ui.AspectRatioFrameLayout
import androidx.media3.ui.PlayerView
import com.kyant.backdrop.backdrops.layerBackdrop
import androidx.media3.ui.SubtitleView
import app.movio.android.AppModel
import app.movio.android.PlayModel

private fun clock(ms: Long): String {
    if (ms <= 0) return "0:00"
    val s = ms / 1000; val h = s / 3600; val m = s % 3600 / 60; val sec = s % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
}

/** Full-screen player: the picture, the desktop's control bar (seek, ±10 s, mute, speed, quality, audio, subtitles, sources, episodes, next, settings) and its side panels. */
@Composable
fun PlayerScreen(m: AppModel, pm: PlayModel) {
    val ctx = LocalContext.current
    val activity = ctx as? android.app.Activity
    val player = pm.player
    var showSources by remember { mutableStateOf(false) }
    var panel by remember { mutableStateOf("") }
    var controls by remember { mutableStateOf(true) }
    var touch by remember { mutableIntStateOf(0) }
    var pos by remember { mutableLongStateOf(0L) }
    var dur by remember { mutableLongStateOf(0L) }
    var playingNow by remember { mutableStateOf(true) }
    var muted by remember { mutableStateOf(false) }
    var drag by remember { mutableFloatStateOf(-1f) }
    var speedIdx by remember { mutableIntStateOf(2) }
    var subScale by remember { mutableFloatStateOf(1f) }
    var resize by remember { mutableIntStateOf(0) }
    var aspect by remember { mutableIntStateOf(0) }
    var loop by remember { mutableStateOf(false) }
    var sleepAt by remember { mutableLongStateOf(0L) }
    var sleepEoe by remember { mutableStateOf(false) }
    var tracks by remember { mutableStateOf(player.currentTracks) }
    var pv by remember { mutableStateOf<PlayerView?>(null) }
    // skip times for this episode, looked up once in the background; used buttons are not offered again
    var segs by remember { mutableStateOf<List<app.movio.android.data.Skip.Seg>>(emptyList()) }
    var segsFor by remember { mutableStateOf("") }
    val skipUsed = remember { mutableStateOf(setOf<String>()) }

    DisposableEffect(Unit) {
        val w = activity?.window
        val old = activity?.requestedOrientation ?: ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        activity?.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        if (w != null) {
            WindowCompat.getInsetsController(w, w.decorView).apply {
                systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
                hide(WindowInsetsCompat.Type.systemBars())
            }
            w.addFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        }
        val l = object : Player.Listener { override fun onTracksChanged(t: Tracks) { tracks = t } }
        player.addListener(l)
        onDispose {
            player.removeListener(l)
            activity?.requestedOrientation = old
            if (w != null) {
                WindowCompat.getInsetsController(w, w.decorView).show(WindowInsetsCompat.Type.systemBars())
                w.clearFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            }
        }
    }
    LaunchedEffect(pm.wantPanel) { if (pm.wantPanel) { showSources = true; pm.wantPanel = false } }
    // position, duration and the sleep timer
    LaunchedEffect(Unit) {
        while (true) {
            pos = player.currentPosition; dur = player.duration.coerceAtLeast(0); playingNow = player.playWhenReady; muted = player.volume == 0f
            if (sleepAt > 0 && System.currentTimeMillis() >= sleepAt) { player.pause(); sleepAt = 0 }
            if (sleepEoe && dur > 0 && pos >= dur - 1500) { player.pause(); sleepEoe = false }
            kotlinx.coroutines.delay(400)
        }
    }
    // the bar hides itself while the film plays
    LaunchedEffect(controls, touch, panel, showSources, playingNow) {
        if (controls && playingNow && panel.isEmpty() && !showSources && drag < 0) { kotlinx.coroutines.delay(4000); controls = false }
    }
    // in the small picture-in-picture window only the film shows
    if (Pip.on) { LaunchedEffect(Unit) { controls = false; panel = ""; showSources = false } }
    val segKey = "${pm.meta.id}:${pm.season}:${pm.episode}"
    LaunchedEffect(segKey, dur > 0) {
        if (dur > 0 && segsFor != segKey) {
            segsFor = segKey; skipUsed.value = emptySet(); segs = emptyList()
            val id = pm.meta.id; val s = if (pm.meta.type == "movie") 0 else pm.season; val e = pm.episode; val d = dur / 1000.0
            segs = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { app.movio.android.data.Skip.fetch(id, s, e, d) }.getOrDefault(emptyList()) }
        }
    }
    val offer = if (panel.isNotEmpty() || showSources) null else app.movio.android.data.Skip.now(segs, pos / 1000.0, dur / 1000.0, pm.meta.type != "movie" && pm.hasNext(), skipUsed.value)
    LaunchedEffect(subScale, pv) { pv?.subtitleView?.setFractionalTextSize(SubtitleView.DEFAULT_TEXT_SIZE_FRACTION * subScale) }
    LaunchedEffect(resize, aspect, pv) {
        pv?.resizeMode = if (aspect != 0) AspectRatioFrameLayout.RESIZE_MODE_FILL else when (resize) { 1 -> AspectRatioFrameLayout.RESIZE_MODE_ZOOM; 2 -> AspectRatioFrameLayout.RESIZE_MODE_FILL; else -> AspectRatioFrameLayout.RESIZE_MODE_FIT }
    }
    BackHandler { if (panel.isNotEmpty()) panel = "" else if (showSources) showSources = false else m.back() }

    fun toggle(p: String) { panel = if (panel == p) "" else p; touch++ }
    val anyPanel = panel.isNotEmpty() || showSources

    // the film is recorded as a layer (a texture view, so it can be captured); every control is its sibling and bends it with a real lens
    val filmLayer = com.kyant.backdrop.backdrops.rememberLayerBackdrop()
    androidx.compose.runtime.CompositionLocalProvider(LocalFlatBackdrop provides (if (Glass.player) filmLayer else null), LocalInPlayer provides true) {
    val rootFocus = remember { androidx.compose.ui.focus.FocusRequester() }
    val playFocus = remember { androidx.compose.ui.focus.FocusRequester() }
    var focusControls by remember { mutableStateOf(false) }
    var rootOnly by remember { mutableStateOf(true) }
    LaunchedEffect(Unit) { kotlinx.coroutines.delay(200); runCatching { rootFocus.requestFocus() } }
    LaunchedEffect(controls, panel, showSources) { if (!controls && panel.isEmpty() && !showSources) runCatching { rootFocus.requestFocus() } }
    LaunchedEffect(controls, focusControls, anyPanel) {
        if (controls && focusControls && !anyPanel) {
            focusControls = false
            runCatching { playFocus.requestFocus() }
        }
    }
    Box(
        Modifier.fillMaxSize().background(Color.Black).focusRequester(rootFocus)
            .focusProperties { canFocus = !anyPanel }
            .onFocusChanged { rootOnly = it.isFocused }.focusable()
            // a remote: left and right jump 10 s, centre plays or pauses, up and down bring the bar and walk onto it
            .onPreviewKeyEvent { e ->
                if (e.type != androidx.compose.ui.input.key.KeyEventType.KeyDown || panel.isNotEmpty() || showSources) return@onPreviewKeyEvent false
                val k = e.key
                when {
                    k == androidx.compose.ui.input.key.Key.MediaPlayPause || k == androidx.compose.ui.input.key.Key.MediaPlay || k == androidx.compose.ui.input.key.Key.MediaPause -> { if (playingNow) player.pause() else player.play(); controls = true; touch++; true }
                    k == androidx.compose.ui.input.key.Key.MediaFastForward -> { player.seekTo(player.currentPosition + 30_000); controls = true; touch++; true }
                    k == androidx.compose.ui.input.key.Key.MediaRewind -> { player.seekTo((player.currentPosition - 30_000).coerceAtLeast(0)); controls = true; touch++; true }
                    !rootOnly -> false
                    k == androidx.compose.ui.input.key.Key.DirectionRight -> { player.seekTo(player.currentPosition + 10_000); controls = true; touch++; true }
                    k == androidx.compose.ui.input.key.Key.DirectionLeft -> { player.seekTo((player.currentPosition - 10_000).coerceAtLeast(0)); controls = true; touch++; true }
                    k == androidx.compose.ui.input.key.Key.DirectionCenter || k == androidx.compose.ui.input.key.Key.Enter || k == androidx.compose.ui.input.key.Key.NumPadEnter -> { if (playingNow) player.pause() else player.play(); controls = true; touch++; true }
                    k == androidx.compose.ui.input.key.Key.DirectionDown || k == androidx.compose.ui.input.key.Key.DirectionUp -> { controls = true; touch++; focusControls = true; true }
                    else -> false
                }
            },
    ) {
        Box(Modifier.fillMaxSize().then(if (Glass.player) Modifier.layerBackdrop(filmLayer) else Modifier), contentAlignment = Alignment.Center) {
        AndroidView(
            factory = { c ->
                (if (Glass.player) android.view.LayoutInflater.from(c).inflate(app.movio.android.R.layout.player_texture, null) as PlayerView else PlayerView(c)).apply {
                    layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                    this.player = pm.player
                    useController = false
                    pv = this
                }
            },
            modifier = if (aspect == 0) Modifier.fillMaxSize() else Modifier.androidx_aspect(if (aspect == 1) 16f / 9f else 4f / 3f),
        )
        }
        // a tap on the picture shows or hides the bar; a double tap on a side jumps 10 s
        Box(
            Modifier.fillMaxSize().pointerInput(Unit) {
                detectTapGestures(
                    onTap = { controls = !controls; touch++ },
                    onDoubleTap = { o -> player.seekTo((player.currentPosition + if (o.x > size.width / 2) 10_000 else -10_000).coerceAtLeast(0)); controls = true; touch++ },
                )
            },
        )
        if (pm.current == null) {
            Column(Modifier.align(Alignment.Center), horizontalAlignment = Alignment.CenterHorizontally) {
                Text(pm.meta.name, color = C.ink, fontSize = 20.sp, fontWeight = FontWeight.Bold)
                Text(pm.status, color = C.dim, fontSize = 14.sp, modifier = Modifier.padding(top = 6.dp))
            }
        }
        if ((controls || pm.current == null) && !anyPanel && !Pip.on) {
            Box(Modifier.align(Alignment.TopCenter).fillMaxWidth().height(90.dp).background(Brush.verticalGradient(listOf(Color.Black.copy(alpha = .6f), Color.Transparent))))
            Row(Modifier.align(Alignment.TopCenter).fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(44.dp).glass(22.dp, Color.Black.copy(alpha = .45f)).clickable { m.back() }, contentAlignment = Alignment.Center) { Ico("arrow-left", 26.dp, Color.White) }
                Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                    Text(pm.meta.name, color = Color.White, fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (pm.meta.type != "movie") Text("Season ${pm.season} · Episode ${pm.episode}", color = Color(0xFFE5E5E5), fontSize = 12.sp)
                }
                Row(
                    Modifier.height(44.dp).glass(22.dp, Color.Black.copy(alpha = .45f)).clickable { showSources = true; touch++ }.padding(horizontal = 16.dp),
                    verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Ico("video-play", 22.dp, Color.White)
                    Text("Sources" + if (pm.ranked.isNotEmpty()) " (${pm.ranked.size})" else "", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                }
            }
        }
        // the centre: back 10 s, play / pause, forward 10 s (a spinner while the film is still loading)
        if (controls && !anyPanel && !Pip.on && pm.current != null) {
            Row(Modifier.align(Alignment.Center), horizontalArrangement = Arrangement.spacedBy(36.dp), verticalAlignment = Alignment.CenterVertically) {
                @Composable fun Big(id: String, s: Int, mod: Modifier = Modifier, click: () -> Unit) = Box(
                    mod.size((s + 28).dp).glassOr(((s + 28) / 2).dp, Color.Black.copy(alpha = .45f)).clickable { click(); touch++ },
                    contentAlignment = Alignment.Center,
                ) { Ico(id, s.dp, Color.White, modifier = Modifier.size((s + 28).dp), mode = com.icontree.animate.IconMode.OnClick, onClick = { click(); touch++ }) }
                Big("backward-10-seconds", 34) { player.seekTo((player.currentPosition - 10_000).coerceAtLeast(0)) }
                Big(if (playingNow) "pause" else "play", 44, Modifier.focusRequester(playFocus)) { if (playingNow) player.pause() else player.play() }
                Big("forward-10-seconds", 34) { player.seekTo(player.currentPosition + 10_000) }
            }
        }
        if (pm.current != null && playingNow && player.playbackState == Player.STATE_BUFFERING && !anyPanel) androidx.compose.material3.CircularProgressIndicator(Modifier.align(Alignment.Center).size(48.dp), color = Color.White, strokeWidth = 3.dp)
        if (controls && !anyPanel && !Pip.on && pm.current != null) {
            Box(Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(150.dp).background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = .7f)))))
            Column(Modifier.align(Alignment.BottomCenter).fillMaxWidth().padding(horizontal = 20.dp, vertical = 10.dp)) {
                // seek bar
                val frac = if (drag >= 0) drag else if (dur > 0) (pos.toFloat() / dur).coerceIn(0f, 1f) else 0f
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(clock(if (drag >= 0) (drag * dur).toLong() else pos), color = Color.White, fontSize = 12.sp, modifier = Modifier.width(52.dp))
                    var w by remember { mutableIntStateOf(1) }
                    Box(
                        Modifier.weight(1f).height(28.dp).focusRing(10.dp).focusable()
                            .onKeyEvent { e ->
                                if (e.type != androidx.compose.ui.input.key.KeyEventType.KeyDown) return@onKeyEvent false
                                when (e.key) {
                                    androidx.compose.ui.input.key.Key.DirectionRight -> { player.seekTo(player.currentPosition + 10_000); touch++; true }
                                    androidx.compose.ui.input.key.Key.DirectionLeft -> { player.seekTo((player.currentPosition - 10_000).coerceAtLeast(0)); touch++; true }
                                    else -> false
                                }
                            }
                            .pointerInput(dur) {
                            detectHorizontalDragGestures(
                                onDragStart = { o -> drag = (o.x / size.width).coerceIn(0f, 1f) },
                                onDragEnd = { if (dur > 0) player.seekTo((drag * dur).toLong()); drag = -1f; touch++ },
                                onDragCancel = { drag = -1f },
                                onHorizontalDrag = { c, _ -> drag = (c.position.x / size.width).coerceIn(0f, 1f) },
                            )
                        }.pointerInput(dur) { detectTapGestures(onTap = { o -> if (dur > 0) { player.seekTo((o.x / size.width * dur).toLong()); touch++ } }) },
                        contentAlignment = Alignment.CenterStart,
                    ) {
                        Box(Modifier.fillMaxWidth().height(4.dp).clip(SquircleShape(2.dp)).background(Color.White.copy(alpha = .28f)))
                        Box(Modifier.fillMaxWidth(frac).height(4.dp).clip(SquircleShape(2.dp)).background(C.accent))
                    }
                    Text(clock(dur), color = Color.White, fontSize = 12.sp, modifier = Modifier.padding(start = 10.dp))
                }
                Row(Modifier.padding(top = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    @Composable fun Btn(id: String, size: Int = 28, on: Boolean = false, click: () -> Unit) = Box(
                        Modifier.size(46.dp).glassOr(23.dp, if (on) Color.White.copy(alpha = .18f) else Color.Transparent).clickable { click(); touch++ },
                        contentAlignment = Alignment.Center,
                    ) { Ico(id, size.dp, Color.White, modifier = Modifier.size(46.dp), mode = com.icontree.animate.IconMode.OnClick, onClick = { click(); touch++ }) }
                    @Composable fun Chip(text: String, on: Boolean = false, click: () -> Unit) = Box(
                        Modifier.height(36.dp).glassOr(18.dp, if (on) Color.White.copy(alpha = .22f) else Color.White.copy(alpha = .1f)).clickable { click(); touch++ }.padding(horizontal = 14.dp),
                        contentAlignment = Alignment.Center,
                    ) { Text(text, color = Color.White, fontSize = 13.sp, fontWeight = FontWeight.SemiBold) }

                    Btn(if (muted) "volume-mute" else "volume-high") { player.volume = if (muted) 1f else 0f }
                    Box(Modifier.weight(1f))
                    Row(horizontalArrangement = Arrangement.spacedBy(2.dp), verticalAlignment = Alignment.CenterVertically) {
                        Chip(SPEEDS[speedIdx].toString().removeSuffix(".0") + "x", panel == "speed") { toggle("speed") }
                        Chip(pm.current?.let { qLabel(it.qpx) }.orEmpty().ifEmpty { "Auto" }, panel == "quality") { toggle("quality") }
                        Btn("music", on = panel == "audio") { toggle("audio") }
                        Btn("subtitle", on = panel == "subs") { toggle("subs") }
                        if (pm.meta.type != "movie") {
                            Btn("row-vertical", on = panel == "episodes") { toggle("episodes") }
                            if (pm.hasNext()) Btn("next") { pm.playNext() }
                        }
                        if (!isTv()) Btn("maximize-3") { (activity as? app.movio.android.MainActivity)?.enterPip() }
                        Btn("setting", on = panel == "settings") { toggle("settings") }
                    }
                }
            }
        }
        if (offer != null) Row(
            Modifier.align(Alignment.BottomEnd).padding(end = 44.dp, bottom = if (controls) 110.dp else 40.dp).height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(Color(0xFFE5E5E5))
                .clickable {
                    if (offer.id == "skip") { skipUsed.value = skipUsed.value + offer.key; player.seekTo((offer.to * 1000).toLong()) } else pm.playNext()
                    touch++
                }.padding(start = 20.dp, end = 24.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Ico(if (offer.id == "skip") "forward" else "next", 22.dp, Color.Black)
            Text(offer.label.uppercase(), color = Color.Black, fontSize = 15.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 10.dp))
        }
        when (panel) {
            "speed" -> SpeedPanel(speedIdx, { speedIdx = it; player.setPlaybackSpeed(SPEEDS[it]) }) { panel = "" }
            "quality" -> QualityPanel(pm) { panel = "" }
            "audio" -> AudioPanel(pm, tracks) { panel = "" }
            "subs" -> SubsPanel(pm, tracks, subScale, { subScale = it }) { panel = "" }
            "episodes" -> EpisodesPanel(pm) { panel = "" }
            "sleep" -> SleepPanel({ min ->
                sleepAt = 0; sleepEoe = false
                if (min > 0) { sleepAt = System.currentTimeMillis() + min * 60_000L; android.widget.Toast.makeText(ctx, "Sleep timer set: $min minutes", android.widget.Toast.LENGTH_SHORT).show() }
                else if (min < 0) { sleepEoe = true; android.widget.Toast.makeText(ctx, "Will pause at the end of the episode", android.widget.Toast.LENGTH_SHORT).show() }
                else android.widget.Toast.makeText(ctx, "Sleep timer off", android.widget.Toast.LENGTH_SHORT).show()
            }) { panel = "" }
            "info" -> InfoPanel(pm) { panel = "" }
            "settings" -> SettingsPanel(resize, { resize = it }, aspect, { aspect = it }, loop, { loop = !loop; player.repeatMode = if (loop) Player.REPEAT_MODE_ONE else Player.REPEAT_MODE_OFF }, { panel = "sleep" }, { shot(ctx, pv) { ok -> android.widget.Toast.makeText(ctx, if (ok) "Screenshot saved" else "Couldn\u2019t take a screenshot", android.widget.Toast.LENGTH_SHORT).show() } }) { panel = "" }
        }
        if (showSources) SourcesPanel(pm, onClose = { showSources = false })
    }
    }
}

/** True while the app is shown in the small picture-in-picture window. */
object Pip { var on by androidx.compose.runtime.mutableStateOf(false) }

/** Saves the picture on screen to Pictures/Movio. */
private fun shot(ctx: android.content.Context, pv: PlayerView?, done: (Boolean) -> Unit) {
    val v = pv?.videoSurfaceView ?: return done(false)
    fun save(b: android.graphics.Bitmap) {
        val ok = runCatching {
            val cv = android.content.ContentValues().apply {
                put(android.provider.MediaStore.Images.Media.DISPLAY_NAME, "Movio-" + System.currentTimeMillis() + ".jpg")
                put(android.provider.MediaStore.Images.Media.MIME_TYPE, "image/jpeg")
                if (android.os.Build.VERSION.SDK_INT >= 29) put(android.provider.MediaStore.Images.Media.RELATIVE_PATH, "Pictures/Movio")
            }
            val uri = ctx.contentResolver.insert(android.provider.MediaStore.Images.Media.EXTERNAL_CONTENT_URI, cv)!!
            ctx.contentResolver.openOutputStream(uri)!!.use { b.compress(android.graphics.Bitmap.CompressFormat.JPEG, 95, it) }
        }.isSuccess
        done(ok)
    }
    if (v is android.view.TextureView) { v.bitmap?.let { save(it) } ?: done(false) }
    else if (v is android.view.SurfaceView && v.width > 0 && v.height > 0 && android.os.Build.VERSION.SDK_INT >= 26) {
        val b = android.graphics.Bitmap.createBitmap(v.width, v.height, android.graphics.Bitmap.Config.ARGB_8888)
        android.view.PixelCopy.request(v, b, { r -> if (r == android.view.PixelCopy.SUCCESS) save(b) else done(false) }, android.os.Handler(android.os.Looper.getMainLooper()))
    } else done(false)
}


private fun Modifier.androidx_aspect(r: Float) = this.then(Modifier.aspectRatio(r))
