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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.PlayModel
import app.movio.android.sources.Src

private val cats = listOf("All", "P2P", "4K", "1080p", "720p")
private val sorts = listOf("Best match", "Size", "Seeders", "Latency")
private val A: Float @Composable get() = if (glassOn()) 1f else .5f // the panel lets the picture show through (glass on: real glass panel, solid rows)

private fun inCat(s: Src, c: String) = when (c) {
    "P2P" -> s.isTorrent
    "4K" -> s.qpx >= 2160
    "1080p" -> s.qpx == 1080
    "720p" -> s.qpx == 720
    else -> true
}

private class PanelRow(val x: Src, val versions: List<Src>, val title: String?, val chips: List<Pair<Src, String>>)
private class PanelView(val rows: List<PanelRow>, val dead: List<Src>, val counts: List<Int>, val total: Int, val first: Src?)

private fun chipText(v: Src): String {
    val gb = v.gb
    return listOfNotNull(qLabel(v.qpx).ifEmpty { null }, v.lang.ifEmpty { null }, if (gb > 0) (if (gb >= 1) "%.1f GB".format(gb) else "${(gb * 1024).toInt()} MB") else null).joinToString(" - ").ifEmpty { "Stream" }
}

internal fun qLabel(h: Int) = when { h >= 2160 -> "4K"; h >= 1440 -> "1440p"; h >= 1080 -> "1080p"; h >= 720 -> "720p"; h >= 480 -> "480p"; else -> "" }

private fun health(s: Src): Pair<String, Color> = when (s.health) {
    "EXCELLENT" -> "Excellent" to Color(0xFF4CAF50)
    "AVERAGE" -> "Average" to Color(0xFFFFC107)
    "POOR" -> "Poor" to Color(0xFFFF9800)
    "UNWATCHABLE" -> "Unavailable" to Color(0xFFF44336)
    else -> "Checking…" to C.dim
}

/** The desktop's Sources panel: category chips with counts, a sort chip, rows with health, and the unavailable ones folded away. */
@Composable
fun SourcesPanel(pm: PlayModel, onClose: () -> Unit, modifier: Modifier = Modifier) {
    androidx.compose.runtime.LaunchedEffect(Unit) { pm.searchMore() }
    var cat by remember { mutableStateOf("All") }
    var sort by remember { mutableIntStateOf(0) }
    var showDead by remember { mutableStateOf(false) }
    val curId = pm.current?.id
    // everything below is computed once per change of the list, never per frame
    val v = remember(pm.rev, cat, sort, curId) {
        val all = pm.ranked.toList()
        val dead = all.filter { it.health == "UNWATCHABLE" }
        val deadSet = dead.toHashSet()
        fun shape(l: List<Src>): List<Src> {
            val o = l.filter { inCat(it, cat) }
            return when (sort) {
                1 -> o.sortedByDescending { it.gb }
                2 -> o.sortedByDescending { it.seeders }
                3 -> o.sortedBy { if (it.probed) it.ms else Int.MAX_VALUE }
                else -> o
            }
        }
        val shaped = shape(all.filter { it !in deadSet })
        // a provider's streams (qualities, dubs) are one row; its versions are chips on it
        val groups = shaped.filter { !it.isTorrent && it.source.isNotBlank() }.groupBy { it.source }.filter { it.value.size > 1 }
        val leader = groups.mapValues { (_, g) -> g.firstOrNull { it.id == curId } ?: g.firstOrNull { it.langTier == 0 } ?: g.first() }
        val rows = shaped.filter { groups[it.source] == null || leader[it.source] === it }.map { x ->
            val g = groups[x.source]
            val multi = g != null && (g.map { it.lang.lowercase() }.filter { it.isNotEmpty() }.toSet().size > 1 || g.any { it.lang.equals("multi", true) })
            PanelRow(x, g ?: emptyList(), if (multi) x.plainSrc + " [Multi]" else null, g?.map { it to chipText(it) } ?: emptyList())
        }
        PanelView(rows, shape(dead), cats.map { c -> all.count { inCat(it, c) } }, all.size, all.firstOrNull())
    }
    val list = v.rows
    val deadList = v.dead
    val dead = v.dead
    val all = v
    val panelFocus = remember { FocusRequester() }
    LaunchedEffect(Unit) { kotlinx.coroutines.delay(50); runCatching { panelFocus.requestFocus() } }
    Box(modifier.fillMaxSize()) {
        Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = .35f)).pointerInput(Unit) { detectTapGestures { onClose() } })
        Column(Modifier.align(Alignment.CenterEnd).fillMaxHeight().width(400.dp).then(if (glassOn()) Modifier.glass(28.dp, full = true) else Modifier.background(C.surface.copy(alpha = A))).padding(top = 14.dp).focusGroup()) {
            Text("Sources", color = C.ink, fontSize = 20.sp, fontWeight = FontWeight.Black, modifier = Modifier.padding(start = 20.dp, bottom = 10.dp))
            LazyRow(Modifier.padding(bottom = 8.dp), contentPadding = PaddingValues(vertical = if (isTv()) 6.dp else 0.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                items(cats) { c ->
                    val on = c == cat
                    val n = v.counts[cats.indexOf(c)]
                    Row(
                        Modifier.padding(start = if (c == cats.first()) 12.dp else 0.dp).height(30.dp).focusRing(15.dp).clip(SquircleShape(15.dp))
                            .background(if (on) C.ink else C.surface2.copy(alpha = A)).clickable { cat = c }.padding(horizontal = 12.dp),
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(c, color = if (on) C.bg else C.ink, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                        Text("$n", color = if (on) C.bg.copy(alpha = .6f) else C.dim, fontSize = 12.sp)
                    }
                }
            }
            Row(Modifier.fillMaxWidth().padding(start = 20.dp, end = 12.dp, bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Text("${list.size} source${if (list.size == 1) "" else "s"}", color = C.dim, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                Row(
                    Modifier.height(28.dp).focusRing(14.dp).clip(SquircleShape(14.dp)).background(C.surface2.copy(alpha = A)).clickable { sort = (sort + 1) % sorts.size }.padding(horizontal = 12.dp),
                    verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Ico("sort", 16.dp, C.ink)
                    Text("Sort: ${sorts[sort]}", color = C.ink, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                }
            }
            LazyColumn(Modifier.weight(1f).focusRequester(panelFocus)) {
                items(list, key = { it.x.id }) { r ->
                    SourceRow(pm, r.x, r.x.id == curId, r.x === v.first, onClose, title = r.title, chips = r.chips, curId = curId)
                }
                if (dead.isNotEmpty()) item {
                    Column(
                        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp).focusRing(16.dp).clip(SquircleShape(16.dp)).background(C.surface2.copy(alpha = A))
                            .clickable { showDead = !showDead }.padding(horizontal = 14.dp, vertical = 10.dp),
                    ) {
                        Text("${if (showDead) "Hide" else "Show"} ${deadList.size} unavailable source${if (deadList.size == 1) "" else "s"}", color = C.ink, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                        Text("Sources that failed or can't be reached", color = C.dim, fontSize = 12.sp)
                    }
                }
                if (showDead) items(deadList, key = { "d" + it.id }) { x -> SourceRow(pm, x, false, false, onClose) }
                if (pm.searching) item {
                    Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
                        CircularProgressIndicator(Modifier.size(18.dp), color = C.accent, strokeWidth = 2.dp)
                        Text("Finding more sources · ${v.total} found", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(start = 10.dp))
                    }
                }
            }
        }
    }
}

@Composable
private fun SourceRow(pm: PlayModel, x: Src, active: Boolean, recommended: Boolean, onClose: () -> Unit, title: String? = null, chips: List<Pair<Src, String>> = emptyList(), curId: String? = null) {
    val (hl, hc) = health(x)
    val q = qLabel(x.qpx)
    Column(
        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp).focusRing(18.dp).clip(SquircleShape(18.dp))
            .background(if (active) C.surface2.copy(alpha = .8f) else C.surface2.copy(alpha = A))
            .clickable { pm.play(x); onClose() }.padding(horizontal = 14.dp, vertical = 12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (q.isNotEmpty()) Text(q, color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.Bold,
                modifier = Modifier.padding(end = 8.dp).clip(SquircleShape(10.dp)).background(C.accent).padding(horizontal = 9.dp, vertical = 2.dp))
            Text(title ?: x.display, color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (active || recommended) Text(if (active) "NOW PLAYING" else "RECOMMENDED", color = if (active) C.ink else Color(0xFF4CAF50), fontSize = 11.sp, fontWeight = FontWeight.Bold,
                modifier = Modifier.padding(start = 6.dp).clip(SquircleShape(9.dp)).background(C.surface2).padding(horizontal = 9.dp, vertical = 2.dp))
            if (active) Ico("tick-circle", 20.dp, Color(0xFF4CAF50), Modifier.padding(start = 6.dp))
        }
        val d = x.desc
        if (d.isNotBlank()) Text(d, color = C.dim, fontSize = 12.sp, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 4.dp))
        Row(Modifier.padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(9.dp).clip(SquircleShape(4.dp)).background(hc))
            Text(hl + if (x.ms > 0 && x.probed) " · ${x.ms}ms" else "", color = hc, fontSize = 12.sp, modifier = Modifier.padding(start = 6.dp, end = 10.dp))
            Text(if (x.isTorrent) "P2P · ${x.seeders} seeders" else if (x.hls) "HLS" else "Direct", color = C.dim, fontSize = 12.sp)
        }
        if (chips.size > 1) androidx.compose.foundation.lazy.LazyRow(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            items(chips, key = { "v" + it.first.id }) { (v, txt) ->
                val on = v.id == curId
                Text(txt, color = if (on) C.bg else C.ink, fontSize = 12.sp, fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.focusRing(14.dp).clip(SquircleShape(14.dp)).background(if (on) C.ink else C.surface).clickable { pm.play(v); onClose() }.padding(horizontal = 12.dp, vertical = 6.dp))
            }
        }
        val bs = x.badgeList
        if (bs.isNotEmpty()) Row(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(5.dp)) {
            bs.forEach { b -> Text(b, color = C.dim, fontSize = 11.sp, modifier = Modifier.clip(SquircleShape(9.dp)).background(C.surface2).padding(horizontal = 9.dp, vertical = 2.dp)) }
        }
    }
}
