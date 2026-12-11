package app.movio.android.ui

import androidx.compose.animation.togetherWith
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.runtime.LaunchedEffect
import app.movio.android.AppModel
import app.movio.android.GENRES
import app.movio.android.Route
import app.movio.android.Shelf
import app.movio.android.data.Meta
import coil.compose.AsyncImage
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.asPaddingValues
import app.movio.android.data.Downloads

@Composable
fun Heading(text: String, onSearch: (() -> Unit)? = null) {
    Row(Modifier.fillMaxWidth().statusBarsPadding().padding(start = SIDE, end = SIDE, top = 14.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(text, color = C.ink, fontSize = 28.sp, fontWeight = FontWeight.Black, modifier = Modifier.weight(1f))
        if (onSearch != null) Box(Modifier.size(44.dp).glassIcon(22.dp).clickable(onClick = onSearch), contentAlignment = Alignment.Center) { Ico("search-normal", 26.dp, C.ink) }
    }
}

@Composable
fun BrowseScreen(title: String, shelves: List<Shelf>, m: AppModel, bottomPad: androidx.compose.ui.unit.Dp) {
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = bottomPad)) {
        item { Heading(title) }
        items(shelves, key = { it.title }, contentType = { "row" }) { s -> PosterRow(s.title, s.items) { m.go(Route.Title(it)) } }
    }
}

@Composable
fun GridScreen(title: String, items: List<Meta>, empty: String, m: AppModel, bottomPad: androidx.compose.ui.unit.Dp) {
    LazyVerticalGrid(
        gridCells(), Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = SIDE, end = SIDE, bottom = bottomPad),
        horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }) { Heading(title, { m.go(Route.Search) }) }
        if (items.isEmpty()) item(span = { GridItemSpan(maxLineSpan) }) { Text(empty, color = C.dim, fontSize = 15.sp, modifier = Modifier.padding(top = 12.dp)) }
        items(items, key = { it.id }) { x -> Poster(x) { m.go(Route.Title(x)) } }
    }
}

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun MyListScreen(m: AppModel, bottomPad: androidx.compose.ui.unit.Dp) {
    val l = remember(m.listVersion) { m.store.watchlist().map { it.toMeta() } }
    val hist = remember(m.listVersion) { m.store.watched() }
    var delPlaylist by remember { androidx.compose.runtime.mutableStateOf<String?>(null) }
    delPlaylist?.let { n ->
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { delPlaylist = null }, containerColor = C.surface,
            title = { Text("Delete playlist \u201C$n\u201D?", color = C.ink) },
            confirmButton = { androidx.compose.material3.TextButton({ m.store.deletePlaylist(n); m.refreshLists(); delPlaylist = null }) { Text("Delete", color = C.accent) } },
            dismissButton = { androidx.compose.material3.TextButton({ delPlaylist = null }) { Text("Cancel", color = C.dim) } },
        )
    }
    LazyVerticalGrid(
        gridCells(), Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = SIDE, end = SIDE, bottom = bottomPad),
        horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }) { Heading("My List", { m.go(Route.Search) }) }
        if (hist.isNotEmpty()) item(span = { GridItemSpan(maxLineSpan) }) {
            Column(Modifier.padding(bottom = 4.dp)) {
                RowTitle("Watch History", Modifier.padding(bottom = if (isTv()) 2.dp else 10.dp))
                LazyRow(contentPadding = PaddingValues(vertical = if (isTv()) 8.dp else 0.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    items(hist, key = { it.key }) { p ->
                        val x = p.mini.toMeta()
                        WideCard(x, 260.dp, tag = if (p.season > 0) "Series | S${p.season} E${p.episode}" else null, progress = if (p.fraction > 0.01f) p.fraction else -1f, onLong = { m.removeHistory(p.mini.id); m.message = "Removed from history" }) { m.go(Route.Title(p.mini.toMeta())) }
                    }
                }
                Text("Hold a card to remove it.", color = C.dim, fontSize = 12.sp, modifier = Modifier.padding(top = 6.dp))
            }
        }
        val dls = Downloads.layout.let { Downloads.all() }
        if (dls.isNotEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }) { RowTitle("Downloads", Modifier.padding(top = 6.dp)) }
            // films are single rows; a series becomes one folder (named after it) holding its seasons and the episodes saved so far
            val films = dls.filter { it.season == 0 }
            val folders = dls.filter { it.season > 0 }.groupBy { it.mini.id }.values.toList()
            items(folders, key = { "folder" + it.first().mini.id }, span = { GridItemSpan(maxLineSpan) }) { l -> SeriesFolder(m, l) }
            items(films, key = { "dl" + it.id }, span = { GridItemSpan(maxLineSpan) }) { x -> DownloadRow(m, x) }
        }
        // playlists you made yourself, one row each
        val pls = m.store.playlistNames().also { @Suppress("UNUSED_VARIABLE") val v = m.listVersion }
        for (n in pls) {
            val ms = m.store.playlist(n).map { it.toMeta() }
            item(key = "pl$n", span = { GridItemSpan(maxLineSpan) }) {
                Column(Modifier.padding(top = 6.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(Modifier.weight(1f)) { RowTitle(n) }
                        Box(Modifier.size(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).clickable { delPlaylist = n }, contentAlignment = Alignment.Center) { Ico("trash-bin", 22.dp, C.dim) }
                    }
                    if (ms.isEmpty()) Text("Empty. Add titles from their page or hold a card.", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(top = 6.dp))
                    LazyRow(Modifier.padding(top = if (isTv()) 2.dp else 10.dp), contentPadding = PaddingValues(vertical = if (isTv()) 8.dp else 0.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        items(ms, key = { it.id }) { x -> Poster(x, Modifier.width((UiPrefs.poster * tvScale()).dp)) { m.go(Route.Title(x)) } }
                    }
                }
            }
        }
        item(span = { GridItemSpan(maxLineSpan) }) { RowTitle("Saved Titles", Modifier.padding(top = 10.dp)) }
        if (l.isEmpty()) item(span = { GridItemSpan(maxLineSpan) }) { Text("Titles you add with My List show up here.", color = C.dim, fontSize = 15.sp) }
        items(l, key = { it.id }) { x -> Poster(x, Modifier.animateItem(fadeInSpec = Motion.fadeFast, fadeOutSpec = Motion.fadeFast, placementSpec = Motion.springLayoutOffset)) { m.go(Route.Title(x)) } }
    }
}
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun SearchScreen(m: AppModel, bottomPad: androidx.compose.ui.unit.Dp) {
    val focus = remember { FocusRequester() }
    val focusManager = LocalFocusManager.current
    val keyboard = LocalSoftwareKeyboardController.current
    // On a phone the field stays unfocused when Search opens, so no keyboard covers the results until it is tapped.
    // Only a remote-driven TV needs the field focused up front so the on-screen keyboard can be walked with the d-pad.
    if (isTv()) LaunchedEffect(Unit) { kotlinx.coroutines.delay(150); runCatching { focus.requestFocus() } }
    // the results scroll up under the bar and melt into a fade from the top, like the Home page
    val barH = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 70.dp
    // filtered once per result/type change instead of on every recomposition while typing
    val shown = remember(m.results, m.searchType) { m.searchShown() }
    val listState = androidx.compose.foundation.lazy.rememberLazyListState()
    // a new query glides back to the top so the freshest results are never buried under a scroll position
    LaunchedEffect(m.query) {
        if (m.query.isNotBlank() && listState.firstVisibleItemIndex > 0)
            listState.animateScrollToItem(0)
    }
    Box(Modifier.fillMaxSize()) {
        val status = when {
            m.searching && shown.isEmpty() -> "Searching online\u2026"
            !m.searching && m.query.isNotBlank() && shown.isEmpty() -> "No results for \u201C${m.query.trim()}\u201D"
            m.query.isBlank() && !m.searching -> "hint"
            else -> ""
        }
        LazyColumn(
            Modifier.fillMaxSize(), state = listState,
            contentPadding = PaddingValues(start = SIDE, end = SIDE, top = barH, bottom = bottomPad),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(vertical = if (isTv()) 8.dp else 2.dp)) {
                    items(listOf("All", "Movies", "Series", "Anime")) { t ->
                        val on = m.searchType == t
                        val bg by androidx.compose.animation.animateColorAsState(if (on) C.ink else C.surface, Motion.springColorSnappy, label = "chipBg")
                        val interaction = rememberInteraction()
                        Box(Modifier.height(32.dp).focusRing(16.dp).pressScale(interaction, 0.96f).clip(SquircleShape(16.dp)).background(bg).clickable(interactionSource = interaction, indication = null) { m.searchType = t }.padding(horizontal = 16.dp), contentAlignment = Alignment.Center) {
                            Text(t, color = if (on) C.onInk else C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }
            if (status.isNotEmpty()) item {
                androidx.compose.animation.AnimatedContent(status, label = "searchStatus",
                    transitionSpec = { androidx.compose.animation.fadeIn(Motion.fadeFast) togetherWith androidx.compose.animation.fadeOut(Motion.fadeFast) }) { s ->
                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(vertical = 6.dp)) {
                        if (s == "Searching online\u2026") {
                            androidx.compose.material3.CircularProgressIndicator(color = C.accent, modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.width(10.dp))
                            Text(s, color = C.dim)
                        } else if (s == "hint") {
                            Ico("search-normal", 18.dp, C.dim)
                            Spacer(Modifier.width(10.dp))
                            Text("Type to search movies, series and anime", color = C.dim)
                        } else Text(s, color = C.dim, modifier = Modifier.padding(vertical = 6.dp))
                    }
                }
            }
            itemsIndexed(shown, key = { _, x -> x.id }) { i, x ->
                SearchRow(x, i) { m.go(Route.Title(x)) }
            }
        }
        Box(Modifier.fillMaxWidth().height(barH + 40.dp).background(Brush.verticalGradient(0f to C.bg, 0.5f to C.bg.copy(alpha = 0.9f), 1f to C.bg.copy(alpha = 0f))))
        // the bar floats over the page (drawn outside it with glass on), so its lens bends the posters passing under it
        GlassOverlay("search") {
        Row(Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(horizontal = SIDE, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(44.dp).glassIcon(22.dp).clickable { m.back() }, contentAlignment = Alignment.Center) { Ico("arrow-left", 26.dp, C.ink) }
            Box(Modifier.weight(1f).height(46.dp).glass(23.dp).padding(horizontal = 16.dp), contentAlignment = Alignment.CenterStart) {
                if (m.query.isEmpty()) Text("Search movies and series", color = C.dim, fontSize = 16.sp)
                BasicTextField(
                    m.query, { m.onQuery(it) }, Modifier.fillMaxWidth().padding(end = 30.dp).focusRequester(focus), singleLine = true,
                    textStyle = TextStyle(color = C.ink, fontSize = 16.sp), cursorBrush = SolidColor(C.accent),
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    keyboardActions = KeyboardActions(onSearch = { keyboard?.hide(); focusManager.moveFocus(FocusDirection.Down) }),
                )
                // live state at the trailing edge: a spinner while online results stream in, then a clear button
                androidx.compose.animation.AnimatedContent(if (m.searching) 1 else if (m.query.isNotEmpty()) 2 else 0, label = "searchTrailing",
                    transitionSpec = { androidx.compose.animation.fadeIn(Motion.fadeFast) togetherWith androidx.compose.animation.fadeOut(Motion.fadeFast) },
                    modifier = Modifier.align(Alignment.CenterEnd)) { t ->
                    when (t) {
                        1 -> androidx.compose.material3.CircularProgressIndicator(color = C.accent, modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                        2 -> Box(Modifier.size(30.dp).focusRing(15.dp).clip(SquircleShape(15.dp)).clickable { m.onQuery("") }, contentAlignment = Alignment.Center) { Ico("close-circle", 20.dp, C.dim) }
                    }
                }
            }
        }
        }
    }
}

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun BrowseGridScreen(title: String, key: String, m: AppModel, bottomPad: androidx.compose.ui.unit.Dp) {
    val st = m.browse.getValue(key)
    LaunchedEffect(key) { if (st.items.isEmpty()) m.browseLoad(key) }
    val grid = androidx.compose.foundation.lazy.grid.rememberLazyGridState()
    val nearEnd by androidx.compose.runtime.remember {
        androidx.compose.runtime.derivedStateOf {
            val last = grid.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
            last >= grid.layoutInfo.totalItemsCount - 9
        }
    }
    LaunchedEffect(nearEnd, st.items.size) { if (nearEnd && st.items.isNotEmpty()) m.browseLoad(key) }
    LazyVerticalGrid(
        gridCells(), Modifier.fillMaxSize(), state = grid,
        contentPadding = PaddingValues(start = SIDE, end = SIDE, bottom = bottomPad),
        horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }) {
            Column {
                Heading(title, { m.go(Route.Search) })
                if (key != "anime") LazyRow(contentPadding = PaddingValues(vertical = if (isTv()) 8.dp else 0.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(top = 6.dp, bottom = 6.dp)) {
                    items(GENRES) { g ->
                        val on = g == st.genre
                        val bg by androidx.compose.animation.animateColorAsState(if (on) Color(0xFFE5E5E5) else C.surface2, Motion.springColorSnappy, label = "genreBg")
                        val interaction = rememberInteraction()
                        Text(
                            g, color = if (on) C.onInk else C.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium,
                            modifier = Modifier.focusRing(18.dp).pressScale(interaction, 0.96f).clip(SquircleShape(18.dp)).background(bg).clickable(interactionSource = interaction, indication = null) { m.setGenre(key, g) }.padding(horizontal = 14.dp, vertical = 9.dp),
                        )
                    }
                }
            }
        }
        item(span = { GridItemSpan(maxLineSpan) }) { Row {
            var yr by androidx.compose.runtime.remember(key) { androidx.compose.runtime.mutableStateOf(st.year) }
            val focusManager = LocalFocusManager.current
            val keyboard = LocalSoftwareKeyboardController.current
            androidx.compose.foundation.text.BasicTextField(
                value = yr, onValueChange = { v -> val d = v.filter { it.isDigit() }.take(4); yr = d; if (d.length == 4 || (d.isEmpty() && st.year.isNotEmpty())) m.setYear(key, d) },
                singleLine = true, textStyle = androidx.compose.ui.text.TextStyle(color = C.ink, fontSize = 15.sp),
                cursorBrush = androidx.compose.ui.graphics.SolidColor(C.accent),
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Number, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { keyboard?.hide(); focusManager.moveFocus(FocusDirection.Down) }),
                modifier = Modifier.padding(bottom = 6.dp).width(120.dp),
                decorationBox = { inner ->
                    Box(Modifier.height(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).border(1.dp, C.surface2, SquircleShape(20.dp)).padding(horizontal = 16.dp), contentAlignment = Alignment.CenterStart) {
                        if (yr.isEmpty()) Text("Year", color = C.dim, fontSize = 15.sp)
                        inner()
                    }
                },
            )
        } }
        if (st.items.isEmpty() && !st.loading) item(span = { GridItemSpan(maxLineSpan) }) { Text("Nothing found. Try different filters.", color = C.dim, modifier = Modifier.padding(top = 12.dp)) }
        items(st.items, key = { it.id }) { x -> Poster(x, Modifier.animateItem(fadeInSpec = Motion.fadeFast, fadeOutSpec = Motion.fadeFast, placementSpec = Motion.springLayoutOffset)) { m.go(Route.Title(x)) } }
        if (st.loading) item(span = { GridItemSpan(maxLineSpan) }) { Text("Loading\u2026", color = C.dim, modifier = Modifier.padding(vertical = 16.dp)) }
    }
}

@Composable
private fun DownloadRow(m: AppModel, x: Downloads.Item, inFolder: Boolean = false) {
    Downloads.version // every change of any download redraws the row: the bar and numbers move live
    var askDelete by remember { androidx.compose.runtime.mutableStateOf(false) }
    if (askDelete) ConfirmRemove(if (x.done) "Delete this download?" else "Cancel and delete this download?", "\u201C${x.mini.name}\u201D will be removed from your phone\u2019s storage. You can download it again later.", { askDelete = false }) { Downloads.remove(x.id); m.message = "Removed"; askDelete = false }
    val ctx = androidx.compose.ui.platform.LocalContext.current
    val title = if (inFolder) "${x.episode}. ${x.epTitle.ifBlank { "Episode ${x.episode}" }}" else x.mini.name + if (x.season > 0) " \u00B7 S${x.season} E${x.episode}" else ""
    val sub = when (x.state) {
        "done" -> listOf(x.label, "%.1f GB".format(x.total / 1073741824.0), if (x.subFile.isNotEmpty()) "Subtitles: ${x.subLang.uppercase()}" else "").filter { it.isNotEmpty() }.joinToString(" \u00B7 ")
        "failed" -> "Failed: ${x.error}"
        "paused" -> "Paused \u00B7 ${(x.fraction * 100).toInt()}%"
        "queued" -> "Waiting\u2026"
        else -> "Saving \u00B7 ${(x.fraction * 100).toInt()}%" + if (x.total > 0) " of %.1f GB".format(x.total / 1073741824.0) else ""
    }
    Row(Modifier.fillMaxWidth().focusRing(16.dp).clip(SquircleShape(16.dp)).background(C.surface).clickable { if (x.done) m.playSaved(x) else m.go(Route.Title(x.mini.toMeta())) }.padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
        if (inFolder) Box(Modifier.size(width = 112.dp, height = 64.dp).clip(SquircleShape(10.dp)).background(C.surface2)) { AsyncImage(Downloads.thumbOf(x), null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize()) }
        else Box(Modifier.size(width = 52.dp, height = 76.dp).clip(SquircleShape(10.dp)).background(C.surface2)) { AsyncImage(Downloads.posterOf(x), null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize()) }
        Column(Modifier.weight(1f).padding(start = if (inFolder) 8.dp else 12.dp)) {
            Text(title, color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
            Text(sub, color = if (x.state == "failed") C.accent else C.dim, fontSize = 12.sp, maxLines = 2, modifier = Modifier.padding(top = 3.dp))
            if (inFolder && x.overview.isNotBlank() && x.done) Text(x.overview, color = C.dim, fontSize = 11.sp, lineHeight = 15.sp, maxLines = 2, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, modifier = Modifier.padding(top = 2.dp))
            if (!x.done && x.state != "failed") Box(Modifier.padding(top = 8.dp).fillMaxWidth().height(3.dp).background(Color.White.copy(alpha = .18f))) { Box(Modifier.fillMaxWidth(x.fraction).height(3.dp).background(C.accent)) }
        }
        if (x.state == "downloading" || x.state == "queued") Box(Modifier.size(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).clickable { Downloads.pause(x) }, contentAlignment = Alignment.Center) { Ico("pause", 22.dp, C.ink) }
        else if (!x.done) Box(Modifier.size(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).clickable { Downloads.resume(ctx, x) }, contentAlignment = Alignment.Center) { Ico("arrow-down", 22.dp, C.ink) }
        Box(Modifier.size(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).clickable { askDelete = true }, contentAlignment = Alignment.Center) { Ico("trash-bin", 22.dp, C.dim) }
    }
}

/** A warning before something is erased from the phone: it says what goes, and Delete is red. */
@Composable
fun ConfirmRemove(title: String, text: String, onCancel: () -> Unit, onConfirm: () -> Unit) {
    androidx.compose.material3.AlertDialog(
        onDismissRequest = onCancel, containerColor = C.surface,
        title = { Text(title, color = C.ink) },
        text = { Text(text, color = C.dim) },
        confirmButton = { androidx.compose.material3.TextButton(onConfirm) { Text("Delete", color = C.accent, fontWeight = FontWeight.Bold) } },
        dismissButton = { androidx.compose.material3.TextButton(onCancel) { Text("Cancel", color = C.ink) } },
    )
}

/** One folder per series: the poster and name and how many episodes are saved. Tap it to open its own page with the seasons. */
@Composable
private fun SeriesFolder(m: AppModel, l: List<Downloads.Item>) {
    Downloads.version
    val first = l.first()
    val seasons = l.map { it.season }.distinct()
    val done = l.count { it.done }
    val busy = l.count { !it.done && it.state != "failed" && it.state != "paused" }
    val frac = if (l.isEmpty()) 0f else l.sumOf { (if (it.done) 1f else it.fraction).toDouble() }.toFloat() / l.size
    Row(Modifier.fillMaxWidth().focusRing(16.dp).clip(SquircleShape(16.dp)).background(C.surface).clickable { m.go(Route.SavedSeries(first.mini.id)) }.padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(width = 52.dp, height = 76.dp).clip(SquircleShape(10.dp)).background(C.surface2)) { AsyncImage(Downloads.posterOf(first), null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize()) }
        Column(Modifier.weight(1f).padding(start = 12.dp)) {
            Text(first.mini.name, color = C.ink, fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
            Text("${seasons.size} season${if (seasons.size == 1) "" else "s"} \u00B7 $done of ${l.size} episode${if (l.size == 1) "" else "s"} saved" + if (busy > 0) " \u00B7 $busy saving" else "", color = C.dim, fontSize = 12.sp, modifier = Modifier.padding(top = 3.dp))
            if (done < l.size) Box(Modifier.padding(top = 8.dp).fillMaxWidth().height(3.dp).background(Color.White.copy(alpha = .18f))) { Box(Modifier.fillMaxWidth(frac).height(3.dp).background(C.accent)) }
        }
        Ico("arrow-right", 20.dp, C.dim, Modifier.padding(horizontal = 8.dp))
    }
}

/** A downloaded series on its own page: a season selector and the episodes saved in that season. */
@Composable
fun SavedSeriesScreen(m: AppModel, id: String) {
    Downloads.layout
    val all = Downloads.all().filter { it.mini.id == id && it.season > 0 }
    if (all.isEmpty()) { LaunchedEffect(Unit) { m.back() }; return }
    val first = all.first()
    var askDeleteAll by remember { androidx.compose.runtime.mutableStateOf(false) }
    if (askDeleteAll) ConfirmRemove("Delete all downloads of this series?", "All ${all.size} saved episode${if (all.size == 1) "" else "s"} of \u201C${first.mini.name}\u201D will be removed from your phone\u2019s storage.", { askDeleteAll = false }) { Downloads.removeSeries(id); m.message = "Removed ${first.mini.name}"; askDeleteAll = false; m.back() }
    val seasons = all.map { it.season }.distinct().sorted()
    var season by androidx.compose.runtime.saveable.rememberSaveable(id) { androidx.compose.runtime.mutableIntStateOf(seasons.first()) }
    if (season !in seasons) season = seasons.first()
    val eps = all.filter { it.season == season }.sortedBy { it.episode }
    val done = all.count { it.done }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item {
            Row(Modifier.fillMaxWidth().statusBarsPadding().padding(start = 10.dp, end = SIDE, top = 8.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).clickable { m.back() }, contentAlignment = Alignment.Center) { Ico("arrow-left", 26.dp, C.ink) }
                Column(Modifier.weight(1f).padding(start = 6.dp)) {
                    Text(first.mini.name, color = C.ink, fontSize = 22.sp, fontWeight = FontWeight.Black, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                    Text("$done of ${all.size} episode${if (all.size == 1) "" else "s"} saved", color = C.dim, fontSize = 12.sp)
                }
                Box(Modifier.size(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).clickable { askDeleteAll = true }, contentAlignment = Alignment.Center) { Ico("trash-bin", 24.dp, C.dim) }
            }
        }
        item {
            LazyRow(contentPadding = PaddingValues(horizontal = SIDE), horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(vertical = 10.dp)) {
                items(seasons, key = { it }) { s ->
                    Text(
                        "Season $s", color = if (s == season) C.onInk else C.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium,
                        modifier = Modifier.focusRing(18.dp).clip(SquircleShape(18.dp)).background(if (s == season) C.ink else C.surface).clickable { season = s }.padding(horizontal = 16.dp, vertical = 8.dp),
                    )
                }
            }
        }
        item { Text("Season $season \u00B7 ${eps.size} episode${if (eps.size == 1) "" else "s"}", color = C.dim, fontSize = 13.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(horizontal = SIDE).padding(bottom = 8.dp)) }
        items(eps, key = { "ep" + it.id }) { x -> Box(Modifier.padding(horizontal = SIDE).padding(bottom = 8.dp)) { DownloadRow(m, x, inFolder = true) } }
        item { Row(Modifier.padding(horizontal = SIDE, vertical = 8.dp).height(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).background(C.surface).clickable { m.go(Route.Title(first.mini.toMeta())) }.padding(horizontal = 16.dp), verticalAlignment = Alignment.CenterVertically) { Text("Open the series page to save more", color = C.ink, fontSize = 14.sp, fontWeight = FontWeight.SemiBold) } }
    }
}

/** One search result with its details, like the desktop: poster, title, year, type, rating, runtime, genres, description and cast. */
@Composable
fun SearchRow(x: Meta, index: Int = 0, onClick: () -> Unit) {
    val interaction = rememberInteraction()
    Row(Modifier.fillMaxWidth().focusRing(20.dp).pressScale(interaction, 0.97f).clip(SquircleShape(20.dp)).background(C.surface).clickable(interactionSource = interaction, indication = null) { onClick() }.padding(12.dp)) {
        Box(Modifier.size(width = 84.dp, height = 126.dp).clip(SquircleShape(14.dp)).background(C.surface2), contentAlignment = Alignment.Center) {
            Text(x.name.take(1).uppercase(), color = C.dim, fontSize = 30.sp, fontWeight = FontWeight.Bold)
            AsyncImage(x.poster, x.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        }
        Column(Modifier.weight(1f).padding(start = 14.dp, top = 2.dp)) {
            Text(x.name, color = C.ink, fontSize = 17.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
            val meta = listOfNotNull(x.year.takeIf { it.isNotBlank() }, if (x.type == "series") "Series" else "Movie", x.rating.takeIf { it.isNotBlank() }?.let { "IMDb $it" }, x.runtime.takeIf { it.isNotBlank() })
            Text(meta.joinToString("  \u00B7  "), color = C.dim, fontSize = 13.sp, maxLines = 1, modifier = Modifier.padding(top = 3.dp))
            if (x.genres.isNotEmpty()) Text(x.genres.take(4).joinToString(" \u00B7 "), color = C.accent, fontSize = 13.sp, maxLines = 1, modifier = Modifier.padding(top = 6.dp))
            if (x.description.isNotBlank()) Text(x.description, color = C.ink, fontSize = 14.sp, maxLines = 3, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, modifier = Modifier.padding(top = 6.dp))
            else if (!x.detailed) Text("Loading details\u2026", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(top = 6.dp))
            if (x.cast.isNotEmpty()) Text("With " + x.cast.take(4).joinToString(", "), color = C.dim, fontSize = 13.sp, maxLines = 1, modifier = Modifier.padding(top = 6.dp))
        }
    }
}

