package app.movio.android.ui

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.ui.focus.focusRequester
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.AppModel
import app.movio.android.Route
import app.movio.android.data.Catalog
import app.movio.android.data.Meta
import app.movio.android.data.Downloads
import app.movio.android.data.Video
import coil.compose.AsyncImage
import com.kyant.backdrop.backdrops.layerBackdrop

private val GOLD = Color(0xFFF5C518)

/**
 * The wide picture for a title page. Cinemeta's "medium" backdrop is a small, soft webp (about 21 KB) that looks
 * blurry when stretched across a phone, so prefer the full 16:9 "large" one; a portrait poster is the last resort.
 */
private fun wideArt(m: Meta): String {
    val bg = m.background.replace("/background/medium/", "/background/large/").replace("/background/small/", "/background/large/")
    if (bg.isNotBlank()) return bg
    if (m.id.startsWith("tt")) return "https://images.metahub.space/background/large/${m.id}/img"
    return m.poster
}

/** The next episode to watch: where it was left (unless nearly finished), else the one after it, else the first. */
private fun nextEpisode(m: AppModel, d: Meta): Pair<Int, Int>? {
    val eps = d.videos.filter { it.season > 0 }.sortedWith(compareBy({ it.season }, { it.episode }))
    val last = m.store.latest(d.id)
    if (last != null && last.season > 0) {
        if (last.durationMs > 0 && last.fraction < 0.9f) return last.season to last.episode
        val i = eps.indexOfFirst { it.season == last.season && it.episode == last.episode }
        if (i >= 0 && i + 1 < eps.size) return eps[i + 1].season to eps[i + 1].episode
    }
    return eps.firstOrNull()?.let { it.season to it.episode }
}

@Composable
private fun Caption(t: String) = Text(t.uppercase(), color = C.dim, fontSize = 12.sp, fontWeight = FontWeight.Bold, letterSpacing = 0.6.sp)

@Composable
private fun Tile(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    Column(modifier.clip(SquircleShape(24.dp)).background(C.surface).padding(horizontal = 20.dp, vertical = 18.dp)) { content() }
}

@Composable
private fun Action(icon: String, label: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.clickable { onClick() }, horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.size(48.dp).glass(24.dp, Color.White.copy(alpha = .14f), strength = 0.4f), contentAlignment = Alignment.Center) { Ico(icon, 24.dp, C.ink, modifier = Modifier.size(48.dp), mode = com.icontree.animate.IconMode.OnClick, onClick = onClick) }
        Text(label, color = C.dim, fontSize = 11.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(top = 6.dp))
    }
}

/** A round photo of a cast member with the name under it, like the desktop's cast row. */
@Composable
private fun Person(name: String, role: String) {
    val photo by produceState("", name) { value = Catalog.personPhoto(name) }
    Column(Modifier.width(96.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.size(88.dp).clip(CircleShape).background(C.surface2), contentAlignment = Alignment.Center) {
            if (photo.isNotBlank()) AsyncImage(photo, name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            else Text(name.take(1).uppercase(), color = C.dim, fontSize = 30.sp, fontWeight = FontWeight.Bold)
        }
        Text(name.uppercase(), color = C.ink, fontSize = 10.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 8.dp))
        if (role.isNotBlank()) Text(role.uppercase(), color = C.dim, fontSize = 10.sp, textAlign = TextAlign.Center, maxLines = 1)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun About(d: Meta) {
    val facts = buildList {
        d.year.take(9).takeIf { it.isNotBlank() }?.let { add("Released" to it) }
        d.runtime.takeIf { it.isNotBlank() }?.let { add("Runtime" to it) }
        d.director.take(2).takeIf { it.isNotEmpty() }?.let { add("Directed by" to it.joinToString(", ")) }
        if (d.isSeries) d.videos.map { it.season }.filter { it > 0 }.distinct().size.takeIf { it > 0 }?.let { add("Seasons" to it.toString()) }
    }
    if (d.description.isBlank() && d.rating.isBlank() && d.genres.isEmpty() && facts.isEmpty()) return
    Column(Modifier.then(if (isTv()) Modifier.widthIn(max = 980.dp).padding(horizontal = 40.dp) else Modifier.padding(horizontal = SIDE)).padding(top = 22.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Tile(Modifier.fillMaxWidth()) {
            Caption("Story")
            Text(d.description.ifBlank { "No description yet." }, color = Color(0xFFE4E0D8), fontSize = 15.sp, lineHeight = 22.sp, modifier = Modifier.padding(top = 10.dp))
        }
        val cells = buildList<@Composable () -> Unit> {
            if (d.rating.isNotBlank()) add {
                Caption("Rating")
                Row(Modifier.padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Ico("star", 26.dp, GOLD, duo = true)
                    Text(d.rating, color = C.ink, fontSize = 30.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 8.dp))
                }
                Text("out of 10 · IMDb", color = C.dim, fontSize = 12.sp)
            }
            for ((k, v) in facts) add {
                Caption(k)
                Text(v, color = C.ink, fontSize = 17.sp, fontWeight = FontWeight.Bold, lineHeight = 22.sp, maxLines = 3, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 10.dp))
            }
        }
        for (i in cells.indices step 2) {
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Tile(Modifier.weight(1f).height(108.dp)) { cells[i]() }
                if (i + 1 < cells.size) Tile(Modifier.weight(1f).height(108.dp)) { cells[i + 1]() } else Box(Modifier.weight(1f))
            }
        }
        if (d.genres.isNotEmpty()) Tile(Modifier.fillMaxWidth()) {
            Caption("Genres")
            FlowRow(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                for (g in d.genres.take(6)) Text(g, color = C.ink, fontSize = 13.sp, modifier = Modifier.clip(SquircleShape(15.dp)).background(C.surface2).padding(horizontal = 14.dp, vertical = 6.dp))
            }
        }
    }
}

@Composable
private fun Cast(d: Meta) {
    val people = d.director.take(2).map { it to "Director" } + d.cast.take(14).map { it to "" }
    if (people.isEmpty()) return
    Column {
        RowTitle("Main Characters", Modifier.padding(start = SIDE, end = SIDE, top = 26.dp, bottom = 12.dp))
        LazyRow(contentPadding = PaddingValues(horizontal = SIDE), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            items(people, key = { it.first + it.second }) { (n, r) -> Person(n, r) }
        }
    }
}

@Composable
private fun EpisodeRow(m: AppModel, d: Meta, v: Video, onDownload: () -> Unit) {
    val dl = Downloads.layout.let { Downloads.find(d.id, v.season, v.episode) }
    val pr = m.store.progressOf("${d.id}:${v.season}:${v.episode}")
    Row(Modifier.fillMaxWidth().padding(horizontal = SIDE).padding(bottom = 8.dp).focusRing(16.dp).clip(SquircleShape(16.dp)).background(C.surface).clickable { m.play(d, v.season, v.episode) }.padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(width = 128.dp, height = 72.dp).clip(SquircleShape(10.dp)).background(C.surface2), contentAlignment = Alignment.Center) {
            if (v.thumb.isNotBlank()) AsyncImage(v.thumb, null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            else Text(v.episode.toString(), color = C.dim, fontSize = 18.sp, fontWeight = FontWeight.Bold)
            if (pr != null && pr.durationMs > 0) Box(Modifier.align(Alignment.BottomStart).fillMaxWidth().height(3.dp).background(Color.White.copy(alpha = .28f))) {
                Box(Modifier.fillMaxWidth(pr.fraction).height(3.dp).background(C.accent))
            }
        }
        Column(Modifier.weight(1f).padding(start = 12.dp, end = 4.dp)) {
            val title = v.title.ifBlank { "Episode ${v.episode}" }
            Text("${v.episode}. $title", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.Bold, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (v.overview.isNotBlank()) Text(v.overview, color = C.dim, fontSize = 12.sp, lineHeight = 16.sp, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 4.dp))
        }
        Box(Modifier.size(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).clickable { if (dl != null && dl.done) m.playSaved(dl) else if (dl == null) onDownload() else m.message = "Already saving" }, contentAlignment = Alignment.Center) {
            Ico(if (dl != null && dl.done) "tick-circle" else "arrow-down", 22.dp, if (dl != null) C.accent else C.dim)
        }
    }
}

/** The television title page: backdrop across the screen, the title, facts and story on the left, big buttons in a row the remote can walk. */
@Composable
private fun TvHero(m: AppModel, d: Meta, art: String, resume: Boolean, saved: Boolean, onPlaylist: () -> Unit, onDownload: () -> Unit) {
    val h = LocalConfiguration.current.screenHeightDp.dp * 0.7f
    val fr = remember { androidx.compose.ui.focus.FocusRequester() }
    androidx.compose.runtime.LaunchedEffect(d.id) { runCatching { fr.requestFocus() } }
    val bg = art.ifBlank { wideArt(d) }
    // the box is at least 80% of the screen but grows with its content, so Play is never pushed off a short screen
    Box(Modifier.fillMaxWidth().heightIn(min = h)) {
        AsyncImage(bg, d.name, contentScale = ContentScale.Crop, alignment = Alignment.TopEnd, modifier = Modifier.matchParentSize())
        Box(Modifier.matchParentSize().background(Brush.horizontalGradient(0f to C.bg, 0.5f to C.bg.copy(alpha = .82f), 0.85f to Color.Transparent)))
        Box(Modifier.matchParentSize().background(Brush.verticalGradient(0.6f to Color.Transparent, 1f to C.bg)))
        Row(
            Modifier.align(Alignment.TopStart).padding(start = 28.dp, top = 14.dp).height(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).background(Color.Black.copy(alpha = .55f)).clickable { m.back() }.padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Ico("arrow-left", 20.dp, Color.White)
            Text("Back", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(start = 7.dp))
        }
        Column(Modifier.align(Alignment.BottomStart).fillMaxWidth(0.58f).padding(start = 32.dp, top = 64.dp, bottom = 20.dp)) {
            TitleLogo(d, 260.dp, 72.dp, 30.sp)
            val parts = buildList {
                if (d.rating.isNotBlank()) add("IMDb ${d.rating}")
                if (d.year.isNotBlank()) add(d.year.take(9))
                if (d.runtime.isNotBlank()) add(d.runtime)
                addAll(d.genres.take(3))
            }
            Text(parts.joinToString("  ·  "), color = Color(0xFFE5E5E5), fontSize = 13.sp, modifier = Modifier.padding(top = 10.dp))
            if (d.description.isNotBlank()) Text(d.description, color = Color(0xFFE4E0D8), fontSize = 14.sp, lineHeight = 20.sp, maxLines = 3, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 8.dp))
            Row(Modifier.padding(top = 16.dp).focusGroup(), horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                Row(
                    Modifier.height(44.dp).focusRequester(fr).focusRing(22.dp).clip(SquircleShape(22.dp)).background(Color.White).clickable {
                        if (!d.isSeries) m.play(d) else nextEpisode(m, d)?.let { (s, e) -> m.play(d, s, e) } ?: run { m.message = "No episodes found" }
                    }.padding(horizontal = 22.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Ico("play", 20.dp, Color.Black)
                    Text(if (resume) "Resume" else "Play", color = Color.Black, fontSize = 15.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 8.dp))
                }
                @Composable fun Pill(icon: String, label: String, onClick: () -> Unit) = Row(
                    Modifier.height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(C.surface2).clickable(onClick = onClick).padding(horizontal = 16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Ico(icon, 20.dp, C.ink)
                    Text(label, color = C.ink, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(start = 7.dp))
                }
                Pill(if (saved) "tick-circle" else "add", if (saved) "In list" else "My list") { m.toggleList(d.mini()) }
                Pill("music-playlist", "Playlist", onPlaylist)
                if (!d.isSeries) {
                    val dl = Downloads.layout.let { Downloads.find(d.id, 0, 0) }
                    Pill(if (dl != null && dl.done) "tick-circle" else "arrow-down", if (dl == null) "Download" else if (dl.done) "Saved" else "Saving") {
                        if (dl != null && dl.done) m.playSaved(dl) else if (dl == null) onDownload() else m.message = "Already saving"
                    }
                }
            }
        }
    }
}

@Composable
fun TitleScreen(m: AppModel, base: Meta) {    val d = m.detail?.takeIf { it.id == base.id } ?: base
    val ctx = LocalContext.current
    val seasons = remember(d) { d.videos.map { it.season }.filter { it >= 0 }.distinct().sortedBy { if (it == 0) 999 else it } }
    var season by remember(d.id, seasons.size) { mutableIntStateOf(m.store.latest(d.id)?.season?.takeIf { it in seasons && it > 0 } ?: seasons.firstOrNull { it > 0 } ?: seasons.firstOrNull() ?: 1) }
    val h = LocalConfiguration.current.screenHeightDp.dp * (if (d.isSeries) 0.56f else 0.64f)
    val similar by produceState(emptyList<Meta>(), d.id) { value = Catalog.similar(d.type, d.id) }
    // TMDB's gallery has sharper, textless banners than the catalog's own art; fall back to the catalog meanwhile
    val fetchedArt by produceState(initialValue = "", d.id) { value = Catalog.art(d.type, d.id).backdrop }
    val art = fetchedArt.ifBlank { wideArt(d) }
    val last = m.store.latest(d.id)
    val resume = last != null && last.positionMs > 10_000 && last.durationMs > 0
    val saved = m.listVersion.let { m.store.inList(d.id) }
    fun open(url: String) = runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
    var dlFor by remember(d.id) { mutableStateOf<Pair<Int, Int>?>(null) }
    var playlistFor by remember(d.id) { mutableStateOf(false) }
    var trailerOpen by remember(d.id) { mutableStateOf(false) }
    var dlAll by remember(d.id) { mutableStateOf<Pair<Int, List<Int>>?>(null) }
    val eps = remember(d, season) { d.videos.filter { it.season == season }.sortedBy { it.episode } }

    Box(Modifier.fillMaxSize()) {
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
            item(key = "hero") {
                if (isTv()) { TvHero(m, d, art, resume, saved, { playlistFor = true }) { dlFor = 0 to 0 }; return@item }
                // the poster is recorded as its own layer; the buttons over it are its siblings, so their lens really bends the poster
                val heroLayer = com.kyant.backdrop.backdrops.rememberLayerBackdrop()
                Box(Modifier.fillMaxWidth().height(h)) {
                    Box(Modifier.matchParentSize().then(if (Glass.on) Modifier.layerBackdrop(heroLayer) else Modifier)) {
                    AsyncImage(art, d.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                    Box(Modifier.fillMaxWidth().height(100.dp).background(Brush.verticalGradient(listOf(C.bg.copy(alpha = .6f), Color.Transparent))))
                    Box(Modifier.fillMaxSize().background(Brush.verticalGradient(0.38f to Color.Transparent, 1f to C.bg)))
                    }
                    androidx.compose.runtime.CompositionLocalProvider(LocalFlatBackdrop provides (if (Glass.on) heroLayer else LocalFlatBackdrop.current)) {
                    Column(Modifier.align(Alignment.BottomCenter).padding(horizontal = 20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                        if (d.poster.isBlank()) TitleLogo(d, 280.dp, 90.dp, 28.sp, align = Alignment.BottomCenter)
                        val parts = buildList {
                            if (d.rating.isNotBlank()) add("IMDb ${d.rating}")
                            if (d.year.isNotBlank()) add(d.year.take(9))
                            if (d.runtime.isNotBlank()) add(d.runtime)
                            addAll(d.genres.take(2))
                        }
                        Text(parts.joinToString("  ·  "), color = Color(0xFFE5E5E5), fontSize = 13.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 6.dp, bottom = 14.dp))
                        Row(
                            Modifier.fillMaxWidth().height(52.dp).glassBtn(26.dp, Color.White, bright = true).clickable {
                                if (!d.isSeries) m.play(d) else nextEpisode(m, d)?.let { (s, e) -> m.play(d, s, e) } ?: run { m.message = "No episodes found" }
                            },
                            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.Center,
                        ) {
                            Ico("play", 24.dp, Glass.onWhite)
                            Text(if (resume) "RESUME" else "PLAY", color = Glass.onWhite, fontSize = 16.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 8.dp))
                        }
                        Row(Modifier.fillMaxWidth().padding(top = 16.dp), horizontalArrangement = Arrangement.SpaceEvenly) {
                            Action(if (saved) "tick-circle" else "add", if (saved) "In List" else "My List", { m.toggleList(d.mini()) }, Modifier.weight(1f))
                            if (!d.isSeries) {
                val dl = Downloads.layout.let { Downloads.find(d.id, 0, 0) }
                Action(if (dl != null && dl.done) "tick-circle" else "arrow-down", if (dl == null) "Download" else if (dl.done) "Saved" else "Saving", { if (dl != null && dl.done) m.playSaved(dl) else if (dl == null) dlFor = 0 to 0 else m.message = "Already saving" }, Modifier.weight(1f))
            }
            Action("music-playlist", "Playlist", { playlistFor = true }, Modifier.weight(1f))
            if (d.trailer.isNotBlank()) Action("youtube", "Trailer", { trailerOpen = true }, Modifier.weight(1f))
                            if (d.id.startsWith("tt")) Action("link-2", "IMDb", { open("https://www.imdb.com/title/${d.id}/") }, Modifier.weight(1f))
                        }
                    }
                    }
                }
            }
            if (d.isSeries && seasons.isNotEmpty()) {
                item(key = "eps-head") {
                    Row(Modifier.fillMaxWidth().padding(start = SIDE, end = SIDE, top = 22.dp, bottom = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text("Episodes", color = C.ink, fontSize = 21.sp, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                        val todo = Downloads.layout.let { eps.filter { v -> Downloads.find(d.id, v.season, v.episode) == null } }
                        if (eps.isNotEmpty()) Row(
                            Modifier.height(36.dp).focusRing(18.dp).clip(SquircleShape(18.dp)).background(C.surface).clickable { if (todo.isEmpty()) m.message = "Every episode of this season is already saved" else dlAll = season to todo.map { it.episode } }.padding(horizontal = 14.dp),
                            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Ico(if (todo.isEmpty()) "tick-circle" else "arrow-down", 18.dp, if (todo.isEmpty()) C.accent else C.ink)
                            Text(if (todo.isEmpty()) "All saved" else "Download all", color = C.ink, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
                item(key = "seasons") {
                    LazyRow(contentPadding = PaddingValues(horizontal = SIDE, vertical = if (isTv()) 8.dp else 0.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(bottom = if (isTv()) 4.dp else 12.dp)) {
                        items(seasons, key = { it }) { s ->
                            Text(
                                if (s == 0) "Specials" else "Season $s", color = if (s == season) C.onInk else C.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium,
                                modifier = Modifier.focusRing(18.dp).clip(SquircleShape(18.dp)).background(if (s == season) C.ink else C.surface).clickable { season = s }.padding(horizontal = 16.dp, vertical = 8.dp),
                            )
                        }
                    }
                }
                items(eps, key = { it.id }) { v -> EpisodeRow(m, d, v) { dlFor = v.season to v.episode } }
            }
            item(key = "about") { About(d) }
            item(key = "cast") { Cast(d) }
            if (similar.isNotEmpty()) item(key = "more") { PosterRow("More like this", similar) { m.go(Route.Title(it)) } }
        }
        if (playlistFor) PlaylistSheet(m, d) { playlistFor = false }
        if (trailerOpen) TrailerDialog(d.trailer, d.name, { open("https://www.youtube.com/watch?v=${d.trailer}") }) { trailerOpen = false }
        dlFor?.let { (s, e) -> DownloadSheet(m, d, s, e) { dlFor = null } }
        dlAll?.let { (s, list) -> DownloadSheet(m, d, s, list.first(), allEps = list) { dlAll = null } }
        if (!isTv()) GlassOverlay("back") { Box(Modifier.align(Alignment.TopStart).statusBarsPadding().padding(start = 10.dp, top = 6.dp).size(44.dp).glass(22.dp, Color.Black.copy(alpha = .45f), strength = 0.5f).clickable { m.back() }, contentAlignment = Alignment.Center) { Ico("arrow-left", 26.dp, C.ink) } }
    }
}
