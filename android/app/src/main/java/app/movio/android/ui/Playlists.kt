package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.movio.android.AppModel
import app.movio.android.Route
import app.movio.android.data.Catalog
import app.movio.android.data.Meta
import kotlinx.coroutines.launch

/** Cards call this on a long press; Root shows the quick menu for the title. */
val LocalQuick = staticCompositionLocalOf<(Meta) -> Unit> { {} }

@Composable
private fun SheetRow(icon: String, label: String, sub: String = "", on: Boolean = false, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().height(52.dp).focusRing(16.dp).clip(SquircleShape(16.dp)).background(if (on) C.surface2 else Color.Transparent).clickable(onClick = onClick).padding(horizontal = 14.dp), verticalAlignment = Alignment.CenterVertically) {
        Ico(icon, 24.dp, if (on) C.accent else C.ink)
        Column(Modifier.weight(1f).padding(start = 14.dp)) {
            Text(label, color = C.ink, fontSize = 16.sp, fontWeight = if (on) FontWeight.Bold else FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (sub.isNotEmpty()) Text(sub, color = C.dim, fontSize = 12.sp, maxLines = 1)
        }
    }
}

@Composable
private fun Sheet(onClose: () -> Unit, content: @Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit) {
    val sheetFocus = remember { FocusRequester() }
    LaunchedEffect(Unit) { kotlinx.coroutines.delay(50); runCatching { sheetFocus.requestFocus() } }
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = .55f)).pointerInput(Unit) { detectTapGestures { onClose() } }, contentAlignment = Alignment.BottomCenter) {
            Column(Modifier.fillMaxWidth().heightIn(max = 560.dp).glass(28.dp, C.bg, strength = 3.2f, full = true).pointerInput(Unit) { detectTapGestures { } }.navigationBarsPadding().padding(12.dp).focusRequester(sheetFocus).focusGroup(), content = content)
        }
    }
}

/** Add a title to your playlists, or start a new one (the desktop "Add to playlist"). */
@Composable
fun PlaylistSheet(m: AppModel, x: Meta, onClose: () -> Unit) {
    @Suppress("UNUSED_VARIABLE") val v = m.listVersion
    var name by remember { mutableStateOf("") }
    fun create() {
        val n = name.trim()
        if (n.isNotEmpty()) { m.store.newPlaylist(n, x.mini()); m.refreshLists(); m.message = "Added to \u201C$n\u201D"; name = "" }
    }
    Sheet(onClose) {
        Text("Add to playlist", color = C.ink, fontSize = 20.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(start = 6.dp, bottom = 8.dp))
        LazyColumn(Modifier.weight(1f, fill = false)) {
            items(m.store.playlistNames(), key = { it }) { n ->
                val on = m.store.inPlaylist(n, x.id)
                SheetRow(if (on) "tick-circle" else "music-playlist", n, "${m.store.playlist(n).size} titles", on) { m.store.togglePlaylist(n, x.mini()); m.refreshLists() }
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f).height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(C.surface2).padding(horizontal = 16.dp), contentAlignment = Alignment.CenterStart) {
                if (name.isEmpty()) Text("New playlist name", color = C.dim, fontSize = 15.sp)
                BasicTextField(name, { name = it }, Modifier.fillMaxWidth(), singleLine = true, textStyle = TextStyle(color = C.ink, fontSize = 15.sp), cursorBrush = SolidColor(C.accent), keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done), keyboardActions = KeyboardActions(onDone = { create() }))
            }
            Box(Modifier.padding(start = 8.dp).height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(C.ink).clickable { create() }.padding(horizontal = 20.dp), contentAlignment = Alignment.Center) { Text("Create", color = C.onInk, fontSize = 15.sp, fontWeight = FontWeight.SemiBold) }
        }
        Box(Modifier.padding(top = 10.dp).fillMaxWidth().height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(C.surface2).clickable(onClick = onClose), contentAlignment = Alignment.Center) { Text("Done", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold) }
    }
}

/** The quick menu for a title (the desktop right-click menu): play or resume, details, My List and playlists. */
@Composable
fun QuickMenu(m: AppModel, x: Meta, onClose: () -> Unit) {
    @Suppress("UNUSED_VARIABLE") val v = m.listVersion
    val scope = rememberCoroutineScope()
    var playlist by remember { mutableStateOf(false) }
    if (playlist) { PlaylistSheet(m, x) { playlist = false; onClose() }; return }
    val last = m.store.latest(x.id)
    val inList = m.store.inList(x.id)
    Sheet(onClose) {
        Text(x.name, color = C.ink, fontSize = 20.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(start = 6.dp, bottom = 8.dp))
        SheetRow("play", if (last != null && last.fraction > 0.02f && last.fraction < 0.93f || last != null && last.season > 0) "Resume" else "Play") {
            onClose()
            scope.launch {
                val full = Catalog.meta(x.type, x.id)?.let { d -> d.copy(poster = d.poster.ifBlank { x.poster }) } ?: x
                if (full.type == "movie") m.play(full) else { val s = last?.season?.takeIf { it > 0 } ?: full.videos.firstOrNull { it.season > 0 }?.season ?: 1; m.play(full, s, last?.episode?.takeIf { last.season > 0 } ?: 1) }
            }
        }
        SheetRow("information", "Details") { onClose(); m.go(Route.Title(x)) }
        SheetRow(if (inList) "tick-circle" else "add", if (inList) "Remove from My List" else "Add to My List") { m.toggleList(x.mini()); m.message = if (inList) "Removed from My List" else "Added to My List"; onClose() }
        SheetRow("music-playlist", "Add to playlist") { playlist = true }
    }
}
