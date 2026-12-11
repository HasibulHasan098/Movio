package app.movio.android.ui

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.AppModel
import app.movio.android.data.Meta
import app.movio.android.data.Progress
import coil.compose.AsyncImage
import app.movio.android.data.Personal
import app.movio.android.data.Profiles
import app.movio.android.data.Sync
import kotlinx.coroutines.delay
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged

/** Header drawn over the hero: logo on the left, search and settings on the right. */
@Composable
fun TopBar(onSearch: () -> Unit, bgAlpha: () -> Float = { 0f }, modifier: Modifier = Modifier, onSettings: () -> Unit = {}) {
    Box(modifier.fillMaxWidth()) {
    // glass on: a real glass sheet fades in as the page scrolls under the bar and bends the posters passing beneath it
    // a blend from the top: the page melts into the bar as it scrolls under it (glass or not)
    Box(Modifier.matchParentSize().drawBehind { drawRect(Brush.verticalGradient(listOf(C.bg.copy(alpha = 0.92f * bgAlpha()), C.bg.copy(alpha = 0.6f * bgAlpha()), Color.Transparent))) })
    Row(
        Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = SIDE, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        androidx.compose.foundation.Image(androidx.compose.ui.res.painterResource(app.movio.android.R.drawable.logo), "Movio", Modifier.size(40.dp))
        Text("MOVIO", color = C.accent, fontSize = 24.sp, fontWeight = FontWeight.Black, modifier = Modifier.padding(start = 8.dp))
        Spacer(Modifier.weight(1f))
        TapIco("search-normal", 26.dp, C.ink, Modifier.size(44.dp).glassIcon(22.dp), onClick = onSearch)
        Spacer(Modifier.width(12.dp))
        TapIco("setting-2", 26.dp, C.ink, Modifier.size(44.dp).glassIcon(22.dp), onClick = onSettings)
    }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Hero(m: AppModel, heroes: List<Meta>, onOpen: (Meta) -> Unit) {
    // the desktop phone billboard: the poster edge to edge, melting into the page; no logo, no blurb
    val h = (LocalConfiguration.current.screenHeightDp.dp * 0.74f).coerceAtLeast(460.dp)
    val pager = rememberPagerState { heroes.size }
    LaunchedEffect(heroes.size) {
        while (heroes.size > 1) {
            delay(8000)
            pager.animateScrollToPage((pager.currentPage + 1) % heroes.size)
        }
    }
    Box(Modifier.fillMaxWidth().height(h)) {
        HorizontalPager(pager, Modifier.fillMaxSize()) { i ->
            val x = heroes[i]
            Box(Modifier.fillMaxSize().clickable { onOpen(x) }) {
                val hd = x.poster.replace(Regex("/t/p/w\\d+/"), "/t/p/w780/")
                AsyncImage(hd.ifBlank { x.background }, x.name, contentScale = ContentScale.Crop, alignment = Alignment.TopCenter, modifier = Modifier.fillMaxSize())
                Box(Modifier.fillMaxWidth().height(110.dp).background(Brush.verticalGradient(listOf(C.bg, Color.Transparent))))
                Box(Modifier.fillMaxWidth().height(h * 0.5f).align(Alignment.BottomCenter).background(Brush.verticalGradient(0f to Color.Transparent, 0.35f to C.bg.copy(alpha = .94f), 0.55f to C.bg)))
                Column(Modifier.align(Alignment.BottomCenter).fillMaxWidth().padding(start = SIDE, end = SIDE, bottom = 18.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    TitleLogo(x, 240.dp, 80.dp, 30.sp, align = Alignment.BottomCenter)
                    val parts = listOfNotNull(x.rating.takeIf { it.isNotBlank() }?.let { "IMDb $it" }, x.year.take(4).takeIf { it.isNotBlank() }) + x.genres.take(3)
                    Text(parts.joinToString("  ·  "), color = Color(0xFFE5E5E5), fontSize = 14.sp, textAlign = androidx.compose.ui.text.style.TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 10.dp, bottom = 8.dp))
                    if (x.description.isNotBlank()) Text(x.description, color = C.ink, fontSize = 14.sp, lineHeight = 19.sp, textAlign = androidx.compose.ui.text.style.TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(bottom = 14.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Row(
                            Modifier.weight(1f).height(52.dp).focusRing(26.dp).clip(SquircleShape(26.dp)).background(Color.White).clickable { if (x.isSeries) onOpen(x) else m.play(x) },
                            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.Center,
                        ) {
                            Ico("play", 26.dp, Color.Black)
                            Text("Play", color = Color.Black, fontSize = 17.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 8.dp))
                        }
                        Box(Modifier.padding(start = 12.dp).size(52.dp).focusRing(26.dp).clip(SquircleShape(26.dp)).background(Color(0xD23C3C3C)).clickable { onOpen(x) }, contentAlignment = Alignment.Center) {
                            Ico("info-circle", 26.dp, C.ink)
                        }
                    }
                    Spacer(Modifier.height(36.dp))
                }
            }
        }
        Row(Modifier.align(Alignment.BottomCenter).padding(bottom = 16.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            repeat(heroes.size) { i ->
                Box(Modifier.height(6.dp).width(if (i == pager.currentPage) 18.dp else 6.dp).clip(CircleShape).background(if (i == pager.currentPage) C.ink else C.ink.copy(alpha = .35f)))
            }
        }
    }
}
@Composable
fun Pill(text: String, icon: String, primary: Boolean, onClick: () -> Unit) {
    Row(
        Modifier.height(44.dp).glassBtn(22.dp, if (primary) C.ink else C.surface2, bright = primary)
            .clickable(onClick = onClick).padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Ico(icon, 22.dp, if (primary) Glass.onInk else C.ink)
        Text(text, color = if (primary) Glass.onInk else C.ink, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
    }
}

@Composable
fun ContinueRow(items: List<Progress>, onOpen: (Meta) -> Unit) {
    if (items.isEmpty()) return
    val vPad = if (isTv()) 8.dp else 0.dp
    Column {
        RowTitle("Continue Watching", Modifier.padding(start = SIDE, top = 22.dp, bottom = if (isTv()) 2.dp else 10.dp))
        LazyRow(contentPadding = PaddingValues(horizontal = SIDE, vertical = vPad), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            items(items, key = { it.key }) { p ->
                val x = p.mini.toMeta()
                WideCard(x, 260.dp, tag = if (p.season > 0) "Series | S${p.season} E${p.episode}" else null, progress = p.fraction) { onOpen(p.mini.toMeta()) }
            }
        }
    }
}
@Composable
fun HomeScreen(m: AppModel, bottomPad: androidx.compose.ui.unit.Dp) {
    val open = { x: Meta -> m.go(app.movio.android.Route.Title(x)) }
    val ls = androidx.compose.foundation.lazy.rememberLazyListState()
    val solid by androidx.compose.runtime.remember { androidx.compose.runtime.derivedStateOf { if (ls.firstVisibleItemIndex > 0) 1f else (ls.firstVisibleItemScrollOffset / 240f).coerceIn(0f, 1f) } }
    LaunchedEffect(Sync.version, m.listVersion) { Personal.refresh() }
    Box(Modifier.fillMaxSize()) {
        LazyColumn(Modifier.fillMaxSize(), state = ls, contentPadding = PaddingValues(bottom = bottomPad)) {
            item(key = "hero", contentType = "hero") { if (m.heroes.isNotEmpty()) { if (isTv()) HeroTv(m, m.heroes, open) else Hero(m, m.heroes, open) } else Spacer(Modifier.height(300.dp)) }
            item(key = "continue", contentType = "continue") {
                val cw = remember(m.listVersion) { m.store.continueWatching() }
                ContinueRow(cw, open)
            }
            itemsIndexed(m.forYou, key = { _, s -> "fy" + s.title }, contentType = { _, _ -> "row" }) { i, s ->
                if (i == 0) {
                    val me = Profiles.taste().name
                    WideRow(if (me.isNotBlank()) "Picked for you, $me" else s.title, s.items.take(14), open)
                } else PosterRow(s.title, s.items.take(14), open)
            }
            item(key = "soon", contentType = "continue") {
                val soon = Personal.soon.take(14)
                if (soon.isNotEmpty()) Column {
                    RowTitle("Coming Up", Modifier.padding(start = SIDE, top = 22.dp, bottom = if (isTv()) 2.dp else 10.dp))
                    LazyRow(contentPadding = PaddingValues(horizontal = SIDE, vertical = if (isTv()) 8.dp else 0.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        items(soon, key = { it.mini.id + it.season + "." + it.episode }) { s -> WideCard(s.mini.toMeta(), 260.dp, tag = s.label()) { open(s.mini.toMeta()) } }
                    }
                }
            }
            item(key = "mylist", contentType = "row") {
                val ml = remember(m.listVersion) { m.store.watchlist().map { it.toMeta() } }
                PosterRow("My Watchlist", ml, open)
            }
            item(key = "recs", contentType = "row") { PosterRow("Recommended for You", Personal.recs.map { it.toMeta() }, open) }
            itemsIndexed(m.homeShelves, key = { _, s -> s.title }, contentType = { _, _ -> "row" }) { i, s ->
                // rows glide into place when one arrives late (like "Because You Watched") instead of jumping the page
                Box(Modifier.animateItem(fadeInSpec = Motion.fadeFast, fadeOutSpec = Motion.fadeFast, placementSpec = Motion.springLayoutOffset)) {
                    val shown = remember(s) { s.items.take(14) }
                    when {
                        s.title == "Top 10 Today" -> TopRow(s.items, open)
                        i % 3 == 0 -> WideRow(s.title, shown, open)
                        else -> PosterRow(s.title, shown, open)
                    }
                }
            }
        }
        if (isTv()) Row(Modifier.align(Alignment.TopEnd).statusBarsPadding().padding(top = 16.dp, end = 32.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            for ((label, icon, to) in listOf(Triple("Search", "search-normal", app.movio.android.Route.Search), Triple("Settings", "setting-2", app.movio.android.Route.Settings)))
                Row(Modifier.height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(Color.Black.copy(alpha = .5f)).clickable { m.go(to) }.padding(horizontal = 18.dp), verticalAlignment = Alignment.CenterVertically) {
                    Ico(icon, 22.dp, C.ink)
                    Text(label, color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(start = 8.dp))
                }
        }
        if (!isTv()) GlassOverlay("top") { TopBar(onSearch = { m.go(app.movio.android.Route.Search) }, bgAlpha = { solid }, onSettings = { m.go(app.movio.android.Route.Settings) }, modifier = Modifier.align(Alignment.TopCenter)) }
    }
}

/**
 * The desktop billboard, for the big screen (ported from the Go home.go heroAt): the backdrop edge to edge, the page colour fading in from the
 * left (solid at the edge, 35 % at the middle, clear at the right) and up from the bottom; the logo (or the name), rating, year and three genres,
 * the blurb and the Play / More Info buttons at the lower left; and a strip of small posters at the lower right to pick another title.
 */
@Composable
fun HeroTv(m: AppModel, heroes: List<Meta>, onOpen: (Meta) -> Unit) {
    // a phone on its side is only ~360 dp tall: everything shrinks and the billboard takes nearly the whole height so the buttons are never cut off
    val sh = LocalConfiguration.current.screenHeightDp
    val compact = sh < 520
    val h = if (compact) (sh * 0.94f).dp else (sh * 0.70f).dp.coerceAtLeast(300.dp)
    var idx by remember { androidx.compose.runtime.mutableIntStateOf(0) }
    val i = idx % heroes.size
    var pickerFocused by remember { androidx.compose.runtime.mutableStateOf(false) }
    val playFocus = remember { FocusRequester() }
    LaunchedEffect(Unit) { runCatching { playFocus.requestFocus() } }
    LaunchedEffect(heroes.size, idx, pickerFocused) { if (heroes.size > 1 && !pickerFocused) { delay(8000); idx = (idx + 1) % heroes.size } }
    val x = heroes[i]
    androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxWidth().height(h)) {
        val roomForPicker = maxWidth > 820.dp
        androidx.compose.animation.Crossfade(x.id, Modifier.fillMaxSize(), animationSpec = androidx.compose.animation.core.tween(250), label = "hero") { id ->
            val y = heroes.firstOrNull { it.id == id } ?: x
            val wide = y.background.ifBlank { if (y.id.startsWith("tt")) "https://images.metahub.space/background/large/${y.id}/img" else "" }
            if (wide.isBlank()) AsyncImage(y.poster, y.name, contentScale = ContentScale.Crop, alignment = Alignment.TopCenter, modifier = Modifier.fillMaxSize())
            else coil.compose.SubcomposeAsyncImage(wide, y.name, contentScale = ContentScale.Crop, alignment = Alignment.TopCenter, modifier = Modifier.fillMaxSize(),
                error = { AsyncImage(y.poster, y.name, contentScale = ContentScale.Crop, alignment = Alignment.TopCenter, modifier = Modifier.fillMaxSize()) })
        }
        // the blend: left edge solid, 35 % at the middle, clear at the right; and a long soft melt into the page at the bottom
        Box(Modifier.fillMaxSize().background(Brush.horizontalGradient(0f to C.bg, 0.5f to C.bg.copy(alpha = 90f / 255f), 1f to Color.Transparent)))
        Box(Modifier.fillMaxSize().background(Brush.verticalGradient(0f to Color.Transparent, 0.12f to Color.Transparent, 1f to C.bg)))
        Column(Modifier.align(Alignment.BottomStart).padding(start = 32.dp, end = 32.dp, bottom = if (compact) 22.dp else 40.dp).width(minOf(560.dp, maxWidth - 64.dp))) {
            TitleLogo(x, if (compact) 260.dp else 440.dp, if (compact) 64.dp else 130.dp, if (compact) 34.sp else 52.sp, Modifier.padding(bottom = if (compact) 8.dp else 12.dp))
            Row(Modifier.padding(bottom = if (compact) 8.dp else 12.dp), verticalAlignment = Alignment.CenterVertically) {
                if (x.rating.isNotBlank()) {
                    Ico("star", 18.dp, Color(0xFFF5B40A), duo = true)
                    Text(x.rating, color = C.ink, fontSize = 16.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 6.dp, end = 14.dp))
                }
                Text(x.year.take(4), color = Color(0xFFE5E5E5), fontSize = 15.sp, modifier = Modifier.padding(end = 12.dp))
                for (g in x.genres.take(3)) Text(g, color = C.ink, fontSize = if (compact) 11.sp else 13.sp, maxLines = 1, modifier = Modifier.padding(end = 8.dp).clip(SquircleShape(12.dp)).background(Color.Black.copy(alpha = 120f / 255f)).padding(horizontal = 10.dp, vertical = if (compact) 2.dp else 4.dp))
            }
            if (x.description.isNotBlank()) Text(x.description, color = C.ink, fontSize = if (compact) 13.sp else 17.sp, lineHeight = if (compact) 17.sp else 23.sp, maxLines = if (compact) 2 else 3, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(bottom = if (compact) 10.dp else 18.dp))
            Row(Modifier.focusGroup()) {
                Row(
                    Modifier.height(if (compact) 38.dp else 46.dp).focusRequester(playFocus).focusRing(23.dp).clip(SquircleShape(23.dp)).background(Color.White).clickable { if (x.isSeries) onOpen(x) else m.play(x) }.padding(start = 20.dp, end = 24.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Ico("play", 26.dp, Color.Black)
                    Text("Play", color = Color.Black, fontSize = 18.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 10.dp))
                }
                Spacer(Modifier.width(12.dp))
                Row(
                    Modifier.height(if (compact) 38.dp else 46.dp).focusRing(23.dp).clip(SquircleShape(23.dp)).background(Color.Black.copy(alpha = 120f / 255f)).clickable { onOpen(x) }.padding(start = 24.dp, end = 28.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Ico("info-circle", 26.dp, C.ink)
                    Text("More Info", color = C.ink, fontSize = 18.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 10.dp))
                }
            }
        }
        // the poster picker at the lower right: the one on show is bigger, the others dimmed
        if (roomForPicker) Row(Modifier.align(Alignment.BottomEnd).padding(end = 32.dp, bottom = if (compact) 26.dp else 44.dp).onFocusChanged { pickerFocused = it.hasFocus }.focusGroup(), verticalAlignment = Alignment.Bottom) {
            heroes.forEachIndexed { n, p ->
                val on = n == i
                Box(
                    Modifier.padding(start = 6.dp).size(width = if (on) 42.dp else 34.dp, height = if (on) 63.dp else 51.dp).focusRing(4.dp).clip(SquircleShape(4.dp)).clickable { idx = n },
                ) {
                    AsyncImage(p.poster, p.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                    if (!on) Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = 130f / 255f)))
                }
            }
        }
    }
}
