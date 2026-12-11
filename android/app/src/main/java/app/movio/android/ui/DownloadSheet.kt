package app.movio.android.ui

import android.Manifest
import android.app.Application
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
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
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.ContextCompat
import app.movio.android.AppModel
import app.movio.android.data.Downloads
import app.movio.android.data.Meta
import app.movio.android.data.Net
import app.movio.android.data.Prefs
import app.movio.android.sources.GoRank
import app.movio.android.sources.Hints
import app.movio.android.sources.Scraper
import app.movio.android.sources.Src
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

/**
 * Looks for sources of one title without starting the player, so a film can be saved. Searches the same providers with the
 * same ranking as playback. It keeps running when the picker is closed (a search is never cancelled) and is reused when the
 * picker is opened again for the same title.
 */
class DlFinder(private val app: Application, val meta: Meta, val season: Int, val episode: Int) {
    val list = mutableStateListOf<Src>()
    var searching by mutableStateOf(true); private set
    val subs = mutableStateListOf<Pair<String, String>>()
    private val all = ArrayList<Src>()
    private val pref = GoRank.heightForPref(Prefs.quality(app))
    private val hints: Hints

    init {
        val names = HashMap<Int, String>(); var epTitle = ""
        for (v in meta.videos) { if (v.season == season && v.title.isNotBlank()) names[v.episode] = v.title; if (v.season == season && v.episode == episode) epTitle = v.title }
        hints = Hints(listOf(meta.name), if (meta.type == "movie") "movie" else "series", year = GoRank.yearOf(meta.year), season = season, episode = episode, seasonTitle = epTitle, seasonNames = names)
        val movie = meta.type == "movie"
        Downloads.scope.launch {
            val job = launch(Dispatchers.Default) {
                runCatching { Scraper.search(app, Prefs.repos(app), if (movie) "movie" else "series", meta.id, if (movie) null else season.toString(), if (movie) null else episode.toString(), "") { batch -> Downloads.scope.launch(Dispatchers.Main) { add(batch) } } }
            }
            kotlinx.coroutines.withTimeoutOrNull(60_000) { job.join() }
            launch(Dispatchers.Main) { searching = false }
        }
        Downloads.scope.launch {
            runCatching {
                val id = if (movie) meta.id else "${meta.id}:$season:$episode"
                val body = Net.get("https://opensubtitles-v3.strem.io/subtitles/${if (movie) "movie" else "series"}/$id.json", 10 * 60_000L) ?: return@runCatching
                val a = JSONObject(body).optJSONArray("subtitles") ?: return@runCatching
                val l = (0 until minOf(a.length(), 120)).map { a.getJSONObject(it) }.map { it.optString("lang") to it.optString("url") }.filter { it.second.startsWith("http") }
                val picked = l.groupBy { it.first }.flatMap { it.value.take(1) }.sortedBy { if (it.first == "eng") 0 else 1 }
                launch(Dispatchers.Main) { subs.addAll(picked) }
            }
        }
    }

    private var rankJob: kotlinx.coroutines.Job? = null
    private fun add(batch: List<Src>) {
        val seen = all.map { it.key.ifEmpty { it.url } }.toHashSet()
        var fresh = false
        for (x in batch) { val k = x.key.ifEmpty { x.url }; if (k.isEmpty() || !seen.add(k)) continue; all.add(x); fresh = true }
        if (!fresh || rankJob?.isActive == true) return
        rankJob = Downloads.scope.launch {
            delay(400)
            val snap = all.toList()
            val r = GoRank.rank(snap, pref, hints, emptySet()).filter { !it.isTorrent && !it.hls && it.url.startsWith("http") && it.matchAccepted }
            launch(Dispatchers.Main) { list.clear(); list.addAll(r) }
        }
    }

    companion object {
        private var cached: DlFinder? = null
        fun of(app: Application, meta: Meta, season: Int, episode: Int): DlFinder {
            cached?.let { if (it.meta.id == meta.id && it.season == season && it.episode == episode) return it }
            return DlFinder(app, meta, season, episode).also { cached = it }
        }
    }
}

private fun sizeText(gb: Double) = if (gb <= 0) "" else if (gb >= 1) "%.1f GB".format(gb) else "${(gb * 1024).toInt()} MB"

private fun langText(c: String): String = when (c.lowercase()) {
    "" -> "Unknown language"; "multi" -> "Multi audio"
    else -> if (c.length in 2..3 && c.all { it.isLetter() }) java.util.Locale(c.lowercase()).displayLanguage.takeIf { it.isNotBlank() && !it.equals(c, true) }?.replaceFirstChar { it.uppercase() } ?: c.uppercase() else c.replaceFirstChar { it.uppercase() }
}

@Composable
private fun Row3(title: String, sub: String, trailing: String = "", big: Boolean = false, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().focusRing(16.dp).clip(SquircleShape(16.dp)).clickable(onClick = onClick).padding(horizontal = 20.dp, vertical = 14.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(title, color = C.ink, fontSize = if (big) 20.sp else 16.sp, fontWeight = if (big) FontWeight.Bold else FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (sub.isNotBlank()) Text(sub, color = C.dim, fontSize = 12.sp, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 2.dp))
        }
        if (trailing.isNotBlank()) Text(trailing, color = C.ink, fontSize = if (big) 16.sp else 13.sp, fontWeight = if (big) FontWeight.SemiBold else FontWeight.Normal, modifier = Modifier.padding(start = 10.dp))
        Ico("arrow-right", 18.dp, C.dim, Modifier.padding(start = 10.dp))
    }
}

/** The three choices before a film is saved: the source, then the language, then the subtitle (which is optional). */
@Composable
fun DownloadSheet(m: AppModel, meta: Meta, season: Int, episode: Int, allEps: List<Int>? = null, onClose: () -> Unit) {
    val ctx = LocalContext.current
    val finder = remember(meta.id, season, episode) { DlFinder.of(ctx.applicationContext as Application, meta, season, episode) }
    var step by remember { mutableIntStateOf(0) }
    var provider by remember { mutableStateOf("") }
    var chosen by remember { mutableStateOf<Src?>(null) }
    var pendingSub by remember { mutableStateOf<Pair<String, String>?>(null) }
    var waiting by remember { mutableStateOf(false) }

    fun go(sub: Pair<String, String>?) {
        val x = chosen ?: return
        Downloads.start(ctx, meta, season, episode, x, sub)
        val rest = allEps?.filter { it != episode }.orEmpty()
        if (rest.isNotEmpty()) downloadRest(ctx.applicationContext as Application, m, meta, season, rest, x, sub)
        m.message = if (allEps != null) "Saving season $season (${allEps.size} episodes)… see My List" else "Saving ${meta.name}… see My List"
        onClose()
    }
    val perm = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { go(pendingSub) }
    fun finish(sub: Pair<String, String>?) {
        pendingSub = sub
        if (Build.VERSION.SDK_INT >= 33 && ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED && !waiting) { waiting = true; perm.launch(Manifest.permission.POST_NOTIFICATIONS) }
        else go(sub)
    }

    val sheetFocus = remember { FocusRequester() }
    LaunchedEffect(step) { kotlinx.coroutines.delay(50); runCatching { sheetFocus.requestFocus() } }
    BackHandler(enabled = step > 0) { step-- }
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = .55f)).pointerInput(Unit) { detectTapGestures { onClose() } }, contentAlignment = Alignment.BottomCenter) {
            Column(Modifier.fillMaxWidth().heightIn(max = 640.dp).glass(28.dp, C.bg, strength = 3.2f).pointerInput(Unit) { detectTapGestures { } }.navigationBarsPadding().padding(top = 8.dp).focusGroup()) {
                Row(Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, top = 8.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.size(44.dp).focusRequester(sheetFocus).glassIcon(22.dp).clickable { if (step > 0) step-- else onClose() }, contentAlignment = Alignment.Center) { Ico(if (step > 0) "arrow-left" else "close-circle", 24.dp, C.ink) }
                    Column(Modifier.weight(1f).padding(start = 6.dp)) {
                        Text(when (step) { 0 -> "Choose a source"; 1 -> "Choose a language"; else -> "Subtitles" }, color = C.ink, fontSize = 20.sp, fontWeight = FontWeight.Bold)
                        Text(meta.name + if (meta.type == "movie") "" else if (allEps != null) " · Season $season · ${allEps.size} episodes" else " · S$season E$episode", color = C.dim, fontSize = 12.sp, maxLines = 1)
                    }
                    Text("${step + 1} / 3", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(end = 10.dp))
                }
                if (finder.searching) Row(Modifier.padding(horizontal = 20.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(Modifier.size(14.dp), color = C.dim, strokeWidth = 2.dp)
                    Text("Finding sources… more arrive as they answer", color = C.dim, fontSize = 12.sp, modifier = Modifier.padding(start = 8.dp))
                }
                when (step) {
                    0 -> {
                        val groups = finder.list.filter { it.source.isNotBlank() }.groupBy { it.source }
                        if (groups.isEmpty()) Text(if (finder.searching) "Looking…" else "No downloadable sources found for this title.", color = C.dim, fontSize = 14.sp, modifier = Modifier.padding(20.dp))
                        LazyColumn(Modifier.weight(1f, fill = false)) {
                            items(groups.entries.toList(), key = { it.key }) { (name, l) ->
                                val best = l.maxOf { it.qpx }
                                Row3(name, "${l.size} stream${if (l.size == 1) "" else "s"}" + (qLabel(best).takeIf { it.isNotEmpty() }?.let { " · up to $it" } ?: "")) { provider = name; step = 1 }
                            }
                        }
                    }
                    1 -> {
                        val vs = finder.list.filter { it.source == provider }.sortedWith(compareBy<Src>({ langText(it.lang) }).thenByDescending { it.qpx })
                        LazyColumn(Modifier.weight(1f, fill = false)) {
                            var last = ""
                            for (x in vs) {
                                val lg = langText(x.lang)
                                last = lg
                                item(key = x.id.ifEmpty { x.url }) {
                                    Row3(listOfNotNull(qLabel(x.qpx).ifEmpty { null }, sizeText(x.gb).ifEmpty { null }).joinToString(" · ").ifEmpty { "Stream" }, x.label()) { chosen = x; step = 2 }
                                }
                            }
                        }
                    }
                    else -> {
                        val own = chosen?.subs?.map { it.lang to it.url } ?: emptyList()
                        val subs = (own + finder.subs).distinctBy { it.second }
                        LazyColumn(Modifier.weight(1f, fill = false)) {
                            item { Row3("No subtitles", if (allEps != null) "Download the episodes only" else "Download the film only") { finish(null) } }
                            items(subs, key = { it.second }) { s -> Row3(langText(s.first), if (own.any { it.second == s.second }) "Built into the source" else "OpenSubtitles") { finish(s) } }
                        }
                    }
                }
            }
        }
    }
}

/**
 * The rest of a season, after the first episode was picked: each remaining episode is searched in the background and gets the closest match
 * to what was chosen (the same provider and language, the nearest quality, the same subtitle language). Episodes with no match are skipped and counted.
 */
fun downloadRest(app: Application, m: AppModel, meta: Meta, season: Int, eps: List<Int>, pick: Src, sub: Pair<String, String>?) {
    Downloads.scope.launch {
        val gate = kotlinx.coroutines.sync.Semaphore(3)
        var missed = 0
        eps.map { ep ->
            launch {
                gate.acquire()
                try {
                    if (Downloads.find(meta.id, season, ep) != null) return@launch
                    val f = DlFinder(app, meta, season, ep)
                    var waited = 0
                    while (f.searching && waited < 70_000) { delay(500); waited += 500 }
                    delay(700)
                    val list = f.list.toList()
                    val same = list.filter { it.source == pick.source && it.lang.equals(pick.lang, true) }.ifEmpty { list.filter { it.lang.equals(pick.lang, true) } }
                    val x = same.minByOrNull { kotlin.math.abs(it.qpx - pick.qpx) }
                    if (x == null) { missed++; return@launch }
                    val s = sub?.let { want ->
                        (x.subs.map { it.lang to it.url } + f.subs.toList()).firstOrNull { it.first.equals(want.first, true) }
                    }
                    withContext(Dispatchers.Main) { Downloads.start(app, meta, season, ep, x, s) }
                } finally { gate.release() }
            }
        }.forEach { it.join() }
        if (missed > 0) m.message = "$missed episode${if (missed == 1) "" else "s"} had no matching source"
    }
}
