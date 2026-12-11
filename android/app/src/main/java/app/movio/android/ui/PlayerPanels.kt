package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.media3.common.C as MC
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.common.TrackSelectionOverride
import app.movio.android.PlayModel
import app.movio.android.sources.Src
import coil.compose.AsyncImage

private val PA: Float @Composable get() = if (glassOn()) 1f else .5f // the panels let the picture show through, like the Sources list

val SPEEDS = listOf(0.5f, 0.75f, 1f, 1.25f, 1.5f, 2f)

private val LANG_NAMES = mapOf(
    "hin" to "Hindi", "eng" to "English", "en" to "English", "spa" to "Spanish", "es" to "Spanish", "fra" to "French", "fr" to "French",
    "deu" to "German", "de" to "German", "ger" to "German", "ita" to "Italian", "it" to "Italian", "por" to "Portuguese", "pt" to "Portuguese",
    "rus" to "Russian", "ru" to "Russian", "jpn" to "Japanese", "ja" to "Japanese", "kor" to "Korean", "ko" to "Korean", "tam" to "Tamil",
    "tel" to "Telugu", "hi" to "Hindi", "ta" to "Tamil", "te" to "Telugu", "ml" to "Malayalam", "kn" to "Kannada", "bn" to "Bengali", "ur" to "Urdu", "pa" to "Punjabi", "ar" to "Arabic", "th" to "Thai", "id" to "Indonesian", "pl" to "Polish", "uk" to "Ukrainian", "zh" to "Chinese", "und" to "", "mal" to "Malayalam", "kan" to "Kannada", "ben" to "Bengali", "ara" to "Arabic", "tur" to "Turkish", "tha" to "Thai",
    "chi" to "Chinese", "zho" to "Chinese", "ind" to "Indonesian", "pol" to "Polish", "ukr" to "Ukrainian", "urd" to "Urdu", "pun" to "Punjabi",
)

fun langName(code: String): String = LANG_NAMES[code.trim().lowercase()] ?: code

/** How far a stream's quality is from the current one (a lower quality is preferred over a higher one): the desktop's qDist. */
private fun qDist(m: Src, cur: Src): Int { val d = m.qpx - cur.qpx; return if (d > 0) d * 2 + 1 else -d }

private fun qName(x: Src) = qLabel(x.qpx).ifEmpty { "Auto" }

/** The panel chrome: a dimmed backdrop and a 50 % opaque column on the right, a title with the accent bar, then rows. */
@Composable
fun SidePanel(title: String, onClose: () -> Unit, content: LazyListScope.() -> Unit) {
    val panelFocus = remember { FocusRequester() }
    LaunchedEffect(title) { kotlinx.coroutines.delay(50); runCatching { panelFocus.requestFocus() } }
    Box(Modifier.fillMaxSize()) {
        Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = .35f)).pointerInput(Unit) { detectTapGestures { onClose() } })
        Column(Modifier.align(Alignment.CenterEnd).fillMaxHeight().width(400.dp).then(if (glassOn()) Modifier.glass(28.dp, full = true) else Modifier.background(C.surface.copy(alpha = PA))).padding(top = 14.dp).focusGroup()) {
            Row(Modifier.padding(start = 20.dp, bottom = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.width(4.dp).height(18.dp).clip(SquircleShape(2.dp)).background(C.accent))
                Text(title, color = C.ink, fontSize = 20.sp, fontWeight = FontWeight.Black, modifier = Modifier.padding(start = 10.dp))
            }
            LazyColumn(Modifier.weight(1f).focusRequester(panelFocus), content = content)
        }
    }
}

@Composable
fun PanelItem(label: String, sub: String = "", on: Boolean = false, thumb: String? = null, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp).focusRing(16.dp).clip(SquircleShape(16.dp))
            .background(if (on) C.surface2.copy(alpha = .8f) else C.surface2.copy(alpha = PA)).clickable { onClick() }.padding(horizontal = 14.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (thumb != null) AsyncImage(thumb, null, Modifier.padding(end = 12.dp).size(width = 112.dp, height = 63.dp).clip(SquircleShape(9.dp)), contentScale = ContentScale.Crop)
        Column(Modifier.weight(1f)) {
            Text(label, color = C.ink, fontSize = 15.sp, fontWeight = if (on) FontWeight.Bold else FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (sub.isNotEmpty()) Text(sub, color = C.dim, fontSize = 12.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        if (on) Ico("tick-circle", 20.dp, Color(0xFF4CAF50), Modifier.padding(start = 8.dp))
    }
}

@Composable
fun SpeedPanel(speedIdx: Int, onPick: (Int) -> Unit, onClose: () -> Unit) = SidePanel("Playback speed", onClose) {
    items(SPEEDS.size) { i -> PanelItem("${SPEEDS[i]}x".replace(".0x", "x"), on = i == speedIdx) { onPick(i); onClose() } }
}

/** Video quality: one row per quality among the ranked sources, preferring the playing provider's own stream of that quality. */
@Composable
fun QualityPanel(pm: PlayModel, onClose: () -> Unit) {
    val streams = pm.ranked.filter { !it.isTorrent && it.health != "UNWATCHABLE" }
    val cur = pm.current
    val first = LinkedHashMap<String, Src>()
    for (s in streams) first.putIfAbsent(qName(s), s)
    if (cur != null) for (s in streams) if (s.source == cur.source && first[qName(s)]?.source != cur.source) first[qName(s)] = s
    val rows = first.entries.sortedByDescending { it.value.qpx }
    val curQ = cur?.let { qName(it) }.orEmpty()
    SidePanel("Video quality", onClose) {
        items(rows.size) { i ->
            val (q, s) = rows[i]
            PanelItem(q, "Switch to the best $q source", q.equals(curQ, true)) { pm.play(s); onClose() }
        }
        if (rows.isEmpty()) item { PanelItem("No sources yet") {} }
    }
}

/** Audio: the file's own tracks, then the same provider's other dubs (switching reloads the film at the same spot). */
@Composable
fun AudioPanel(pm: PlayModel, tracks: Tracks, onClose: () -> Unit) {
    val player = pm.player
    val groups = tracks.groups.filter { it.type == MC.TRACK_TYPE_AUDIO && it.length > 0 }
    val cur = pm.current
    val dubs = ArrayList<Src>()
    if (cur != null && !cur.isTorrent && cur.source.isNotEmpty()) {
        val best = HashMap<String, Src>()
        for (m in pm.ranked) {
            val l = m.lang.lowercase()
            if (m === cur || m.source != cur.source || m.lang.isEmpty() || l == "multi" || l == cur.lang.lowercase() || m.health == "UNWATCHABLE" || m.isTorrent) continue
            val b = best[l]
            if (b == null || qDist(m, cur) < qDist(b, cur)) best[l] = m
        }
        for (m in pm.ranked) if (best[m.lang.lowercase()] === m) dubs.add(m)
    }
    SidePanel("Audio tracks", onClose) {
        items(groups.size) { i ->
            val g = groups[i]; val f = g.getTrackFormat(0)
            var label = listOfNotNull(f.language?.takeIf { it != "und" }?.let { langName(it) }, f.label?.substringBefore(" / ")?.takeIf { it.isNotBlank() }, if (f.channelCount > 0) "${f.channelCount}ch" else null).distinct().joinToString(" · ")
            if (label.isEmpty()) label = "Track ${i + 1}"
            PanelItem(label, on = g.isTrackSelected(0)) {
                player.trackSelectionParameters = player.trackSelectionParameters.buildUpon().setOverrideForType(TrackSelectionOverride(g.mediaTrackGroup, 0)).build()
                onClose()
            }
        }
        items(dubs.size) { i -> PanelItem(langName(dubs[i].lang), "Switch to this audio (the film reloads at the same spot)") { pm.play(dubs[i]); onClose() } }
        if (groups.isEmpty() && dubs.isEmpty()) item { PanelItem("No audio tracks yet") {} }
    }
}

@Composable
fun SubsPanel(pm: PlayModel, tracks: Tracks, subScale: Float, onScale: (Float) -> Unit, onClose: () -> Unit) {
    val player = pm.player
    val groups = tracks.groups.filter { it.type == MC.TRACK_TYPE_TEXT && it.length > 0 }
    val off = player.trackSelectionParameters.disabledTrackTypes.contains(MC.TRACK_TYPE_TEXT) || groups.none { it.isSelected }
    SidePanel("Subtitles", onClose) {
        item {
            Row(Modifier.padding(start = 20.dp, end = 12.dp, bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Text("Size", color = C.dim, fontSize = 14.sp, modifier = Modifier.padding(end = 10.dp))
                for ((t, d) in listOf("A-" to -0.15f, "A+" to 0.15f)) Box(
                    Modifier.padding(end = 6.dp).height(30.dp).focusRing(15.dp).clip(SquircleShape(15.dp)).background(C.surface2.copy(alpha = PA)).clickable { onScale((subScale + d).coerceIn(0.6f, 2.2f)) }.padding(horizontal = 14.dp),
                    contentAlignment = Alignment.Center,
                ) { Text(t, color = C.ink, fontSize = 13.sp, fontWeight = FontWeight.SemiBold) }
            }
        }
        item {
            PanelItem("Off", on = off) {
                player.trackSelectionParameters = player.trackSelectionParameters.buildUpon().setTrackTypeDisabled(MC.TRACK_TYPE_TEXT, true).build()
                onClose()
            }
        }
        items(groups.size) { i ->
            val g = groups[i]; val f = g.getTrackFormat(0)
            val code = f.language?.takeIf { it != "und" }
            val label = (listOfNotNull(code?.let { langName(it).let { n -> if (n == code) code.uppercase() else n } }, f.label).distinct().joinToString(" - ")).ifEmpty { "Subtitle ${i + 1}" }
            PanelItem(label, on = !off && g.isSelected) {
                player.trackSelectionParameters = player.trackSelectionParameters.buildUpon().setTrackTypeDisabled(MC.TRACK_TYPE_TEXT, false)
                    .setOverrideForType(TrackSelectionOverride(g.mediaTrackGroup, 0)).build()
                onClose()
            }
        }
        if (groups.isEmpty()) item { PanelItem("No subtitles for this source") {} }
    }
}

/** Episodes: a season switcher and every episode with its real frame, number and title. */
@Composable
fun EpisodesPanel(pm: PlayModel, onClose: () -> Unit) {
    var view by remember { mutableIntStateOf(pm.season) }
    val seasons = pm.meta.videos.filter { it.season > 0 }.map { it.season }.distinct().sorted()
    val eps = pm.meta.videos.filter { it.season == view }.sortedBy { it.episode }
    SidePanel("Episodes", onClose) {
        if (seasons.size > 1) item {
            LazyRow(Modifier.padding(bottom = 8.dp), contentPadding = PaddingValues(vertical = if (isTv()) 6.dp else 0.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                items(seasons) { sn ->
                    val on = sn == view
                    Box(
                        Modifier.padding(start = if (sn == seasons.first()) 12.dp else 0.dp).height(30.dp).focusRing(15.dp).clip(SquircleShape(15.dp))
                            .background(if (on) C.ink else C.surface2.copy(alpha = PA)).clickable { view = sn }.padding(horizontal = 14.dp),
                        contentAlignment = Alignment.Center,
                    ) { Text("Season $sn", color = if (on) C.bg else C.ink, fontSize = 13.sp, fontWeight = FontWeight.SemiBold) }
                }
            }
        }
        items(eps.size) { i ->
            val v = eps[i]
            val on = v.season == pm.season && v.episode == pm.episode
            PanelItem("${v.episode}. ${v.title.ifBlank { "Episode ${v.episode}" }}", if (on) "NOW PLAYING" else "", on, v.thumb.ifBlank { null }) { onClose(); pm.gotoEpisode(v.season, v.episode) }
        }
    }
}

@Composable
fun SleepPanel(onPick: (Int) -> Unit, onClose: () -> Unit) {
    val opts = listOf("Off" to 0, "15 minutes" to 15, "30 minutes" to 30, "45 minutes" to 45, "60 minutes" to 60, "90 minutes" to 90, "End of episode" to -1)
    SidePanel("Sleep timer", onClose) { items(opts.size) { i -> PanelItem(opts[i].first) { onPick(opts[i].second); onClose() } } }
}

/** Info: what is really playing, read from the player. */
@Composable
fun InfoPanel(pm: PlayModel, onClose: () -> Unit) {
    val p = pm.player
    val vf = p.videoFormat; val af = p.audioFormat
    val rows = listOfNotNull(
        "Title" to pm.meta.name,
        vf?.takeIf { it.width > 0 }?.let { "Resolution" to "${it.width}x${it.height}" },
        vf?.let { (it.codecs ?: it.sampleMimeType)?.let { c -> "Video codec" to c } },
        af?.let { (it.codecs ?: it.sampleMimeType)?.let { c -> "Audio codec" to c } },
        vf?.takeIf { it.frameRate > 0 }?.let { "Frame rate" to "%.2f".format(it.frameRate) },
        pm.current?.let { "Source" to it.source },
        pm.current?.let { "Release" to it.desc },
    ).filter { it.second.isNotBlank() }
    SidePanel("Info", onClose) { items(rows.size) { i -> PanelItem(rows[i].first, rows[i].second) {} } }
}

@Composable
fun SettingsPanel(resize: Int, onResize: (Int) -> Unit, aspect: Int, onAspect: (Int) -> Unit, loop: Boolean, onLoop: () -> Unit, onSleep: () -> Unit, onShot: () -> Unit, onClose: () -> Unit) {
    SidePanel("Player settings", onClose) {
        item { PanelItem("Aspect: Auto", on = aspect == 0) { onAspect(0); onClose() } }
        item { PanelItem("Aspect: 16:9", on = aspect == 1) { onAspect(1); onClose() } }
        item { PanelItem("Aspect: 4:3", on = aspect == 2) { onAspect(2); onClose() } }
        item { PanelItem("Fit (no crop)", on = resize == 0) { onResize(0); onClose() } }
        item { PanelItem("Fill screen (crop)", on = resize == 1) { onResize(1); onClose() } }
        item { PanelItem("Stretch", on = resize == 2) { onResize(2); onClose() } }
        item { PanelItem("Loop this video", on = loop) { onLoop(); onClose() } }
        item { PanelItem("Sleep timer", "Pause automatically after a while") { onSleep() } }
        item { PanelItem("Screenshot", "Saved to Pictures/Movio") { onShot(); onClose() } }
    }
}
