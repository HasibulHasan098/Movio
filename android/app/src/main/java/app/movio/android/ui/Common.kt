package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.data.Meta
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.fillMaxSize
import app.movio.android.data.logoUrl
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import coil.compose.AsyncImage

val SIDE = 17.dp

/** Poster width for the shelves (Settings > Playback > Poster size). */
object UiPrefs {
    var poster by androidx.compose.runtime.mutableIntStateOf(128)
    fun widthFor(size: String) = when (size) { "Compact" -> 112; "Flagship" -> 148; else -> 128 }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Poster(m: Meta, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val quick = LocalQuick.current
    val interaction = rememberInteraction()
    val pressed by interaction.collectIsPressedAsState()
    val tv = isTv()
    val scale by animateFloatAsState(if (pressed && !tv) 0.96f else 1f, Motion.springBouncy, label = "posterPress")
    Column(modifier.focusRing(14.dp).then(if (tv) Modifier else Modifier.graphicsLayer { scaleX = scale; scaleY = scale }).combinedClickable(interactionSource = interaction, indication = null, onLongClick = { quick(m) }, onClick = onClick)) {
        AsyncImage(
            model = m.poster, contentDescription = m.name, contentScale = ContentScale.Crop,
            modifier = Modifier.fillMaxWidthAspect().clip(SquircleShape(12.dp)).background(C.surface),
        )
        Spacer(Modifier.height(6.dp))
        Text(m.name, color = C.ink, fontSize = 13.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        val sub = listOf(m.year.take(4), if (m.rating.isNotBlank()) "\u2605 ${m.rating}" else "").filter { it.isNotBlank() }.joinToString("  ")
        if (sub.isNotBlank()) Text(sub, color = C.dim, fontSize = 12.sp, maxLines = 1)
    }
}

private fun Modifier.fillMaxWidthAspect() = this.then(Modifier.aspectRatio(2f / 3f))

@Composable
fun PosterRow(title: String, items: List<Meta>, onOpen: (Meta) -> Unit) {
    if (items.isEmpty()) return
    val vPad = if (isTv()) 8.dp else 0.dp
    Column {
        RowTitle(title, Modifier.padding(start = SIDE, end = SIDE, top = 22.dp, bottom = if (isTv()) 2.dp else 10.dp))
        LazyRow(contentPadding = PaddingValues(horizontal = SIDE, vertical = vPad), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            items(items, key = { it.id }) { m -> Poster(m, Modifier.width((UiPrefs.poster * tvScale()).dp)) { onOpen(m) } }
        }
    }
}
/** Section heading as on the desktop: a thin bar, then the name in capitals with the first word brighter. */
@Composable
fun RowTitle(title: String, modifier: Modifier = Modifier) {
    val t = title.uppercase()
    val i = t.indexOf(' ')
    val first = if (i > 0) t.substring(0, i) else t
    val rest = if (i > 0) t.substring(i) else ""
    androidx.compose.foundation.layout.Row(modifier, verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
        Box(Modifier.width(3.dp).height(20.dp).background(androidx.compose.ui.graphics.Color(0xFF8A8A8A)))
        Text(first, color = C.ink, fontSize = 17.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 10.dp))
        Text(rest, color = androidx.compose.ui.graphics.Color(0xFFB4B4B4), fontSize = 17.sp)
    }
}

/** The title's logo picture; its name in text only when there is no logo. */
@Composable
fun TitleLogo(m: app.movio.android.data.Meta, width: androidx.compose.ui.unit.Dp, height: androidx.compose.ui.unit.Dp, textSize: androidx.compose.ui.unit.TextUnit = 22.sp, modifier: Modifier = Modifier, align: androidx.compose.ui.Alignment = androidx.compose.ui.Alignment.BottomStart, lookup: Boolean = true) {
    // lookup = false (the small cards in a shelf): no network round trips per card while scrolling, the known logo address or the name is enough
    val fetched by androidx.compose.runtime.produceState(initialValue = "", m.id, lookup) { if (lookup) value = app.movio.android.data.Catalog.logo(m.type, m.id) }
    val url = fetched.ifBlank { m.logoUrl() }
    val fallback: @Composable () -> Unit = {
        Text(m.name, color = C.ink, fontSize = textSize, fontWeight = FontWeight.Black, textAlign = if (align == androidx.compose.ui.Alignment.BottomCenter) androidx.compose.ui.text.style.TextAlign.Center else null ?: androidx.compose.ui.text.style.TextAlign.Start, maxLines = 2, overflow = TextOverflow.Ellipsis)
    }
    if (url.isBlank()) { fallback(); return }
    coil.compose.SubcomposeAsyncImage(
        model = url, contentDescription = m.name, contentScale = ContentScale.Fit,
        alignment = align,
        modifier = modifier.androidx_size(width, height),
        error = { fallback() },
    )
}

private fun Modifier.androidx_size(w: androidx.compose.ui.unit.Dp, h: androidx.compose.ui.unit.Dp) = this.then(Modifier.width(w).height(h))

/** 16:9 card: the backdrop with the title's logo at the lower left, its kind at the upper left. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun WideCard(m: app.movio.android.data.Meta, width: androidx.compose.ui.unit.Dp, tag: String? = null, progress: Float = -1f, onLong: (() -> Unit)? = null, onClick: () -> Unit) {
    val quick = LocalQuick.current
    val interaction = rememberInteraction()
    val pressed by interaction.collectIsPressedAsState()
    val tv = isTv()
    val scale by animateFloatAsState(if (pressed && !tv) 0.96f else 1f, Motion.springBouncy, label = "widePress")
    Column(Modifier.width(width).focusRing(16.dp).then(if (tv) Modifier else Modifier.graphicsLayer { scaleX = scale; scaleY = scale }).combinedClickable(interactionSource = interaction, indication = null, onLongClick = onLong ?: { quick(m) }, onClick = onClick)) {
        Box(Modifier.fillMaxWidth().aspectRatio(16f / 9f).clip(SquircleShape(16.dp)).background(C.surface)) {
            // a wide frame wants a wide picture: the backdrop, else the title's backdrop on IMDb's art host, else the poster cropped from its top
            val wide = m.background.replace("/t/p/w1280/", "/t/p/w780/").ifBlank { if (m.id.startsWith("tt")) "https://images.metahub.space/background/medium/${m.id}/img" else "" }
            if (wide.isBlank()) AsyncImage(m.poster, m.name, contentScale = ContentScale.Crop, alignment = androidx.compose.ui.Alignment.TopCenter, modifier = Modifier.fillMaxSize())
            else coil.compose.SubcomposeAsyncImage(wide, m.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize(),
                error = { AsyncImage(m.poster, m.name, contentScale = ContentScale.Crop, alignment = androidx.compose.ui.Alignment.TopCenter, modifier = Modifier.fillMaxSize()) })
            Box(Modifier.fillMaxSize().background(androidx.compose.ui.graphics.Brush.verticalGradient(0.45f to androidx.compose.ui.graphics.Color.Transparent, 1f to androidx.compose.ui.graphics.Color.Black.copy(alpha = .85f))))
            Text(tag ?: if (m.isSeries) "Series" else "Movie", color = C.ink.copy(alpha = .75f), fontSize = 11.sp, fontWeight = FontWeight.Bold, modifier = Modifier.align(androidx.compose.ui.Alignment.TopStart).padding(start = 14.dp, top = 12.dp))
            TitleLogo(m, width * 0.5f, 44.dp, 15.sp, Modifier.align(androidx.compose.ui.Alignment.BottomStart).padding(start = 14.dp, bottom = 14.dp), lookup = false)
        }
        if (progress >= 0f) {
            Box(Modifier.padding(top = 8.dp).fillMaxWidth().height(5.dp).clip(SquircleShape(2.5.dp)).background(C.surface2)) {
                Box(Modifier.fillMaxWidth(progress.coerceIn(0f, 1f)).height(5.dp).background(C.accent))
            }
        }
    }
}

@Composable
fun WideRow(title: String, items: List<app.movio.android.data.Meta>, onOpen: (app.movio.android.data.Meta) -> Unit) {
    if (items.isEmpty()) return
    val vPad = if (isTv()) 8.dp else 0.dp
    Column {
        RowTitle(title, Modifier.padding(start = SIDE, end = SIDE, top = 22.dp, bottom = if (isTv()) 2.dp else 10.dp))
        LazyRow(contentPadding = PaddingValues(horizontal = SIDE, vertical = vPad), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            items(items, key = { it.id }) { m -> WideCard(m, (260 * tvScale()).dp) { onOpen(m) } }
        }
    }
}

/** The numbered row: a big outlined rank numeral behind the lower left of each poster, as on the desktop. */
@Composable
fun TopRow(items: List<app.movio.android.data.Meta>, onOpen: (app.movio.android.data.Meta) -> Unit) {
    if (items.isEmpty()) return
    val ts = tvScale()
    val vPad = if (isTv()) 8.dp else 0.dp
    Column {
        Row(Modifier.padding(start = SIDE, top = 24.dp, bottom = if (isTv()) 2.dp else 10.dp), verticalAlignment = androidx.compose.ui.Alignment.Bottom) {
            AsyncImage("file:///android_asset/top10/title.png", null, contentScale = ContentScale.Fit, modifier = Modifier.height(34.dp).width(120.dp), alignment = androidx.compose.ui.Alignment.CenterStart)
            Column(Modifier.padding(start = 12.dp, bottom = 2.dp)) {
                Text("CONTENT", color = C.dim, fontSize = 11.sp, fontWeight = FontWeight.Bold)
                Text("TODAY", color = C.dim, fontSize = 11.sp, fontWeight = FontWeight.Bold)
            }
        }
        LazyRow(contentPadding = PaddingValues(horizontal = SIDE, vertical = vPad), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            items(items.take(10).size, key = { items[it].id }) { i ->
                val m = items[i]
                Box(Modifier.height((262 * ts).dp)) {
                    AsyncImage(
                        "file:///android_asset/top10/${i + 1}.png", null, contentScale = ContentScale.Fit,
                        alignment = androidx.compose.ui.Alignment.BottomStart,
                        modifier = Modifier.align(androidx.compose.ui.Alignment.BottomStart).padding(bottom = (62 * ts).dp).height((130 * ts).dp).width((if (i == 9) 120 * ts else 70 * ts).dp),
                    )
                    Poster(m, Modifier.padding(start = (if (i == 9) 74 * ts else 44 * ts).dp).width((128 * ts).dp)) { onOpen(m) }
                }
            }
        }
    }
}