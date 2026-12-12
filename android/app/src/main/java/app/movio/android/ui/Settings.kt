package app.movio.android.ui

import android.content.Context
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.AppModel
import app.movio.android.data.Prefs
import app.movio.android.data.Sync
import app.movio.android.sources.Scraper
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private val QUALITIES = listOf("Auto", "4K", "2K", "1080p", "720p", "480p")
private val LINE = Color(0xFF262626)

/** The pages of Settings: a hub of grouped rows, each opening one focused page (the layout of Euthopiar's settings). */
private enum class Page(val title: String, val sub: String, val icon: String, val group: String, val words: String) {
    Playback("Playback", "Quality, poster size and subtitles", "play-circle", "General", "quality resolution 4k 1080p 720p subtitles captions language audio best source poster size compact flagship"),
    Appearance("Appearance", "Liquid glass look", "magic-star", "General", "appearance look style theme liquid glass blur frosted transparent ui design"),
    Sources("Sources", "Provider repositories", "box", "General", "providers repositories manifest scrapers plugins add link reset priority order"),
    Sync("Sync", "Trakt and Simkl", "refresh-2", "General", "sync trakt simkl account sign in connect watched history list scrobble"),
    TvInstall("Install on TV", "Put Movio on your TV over Wi-Fi", "monitor", "General", "tv television install sideload apk adb wifi wi-fi wireless debugging pair code android tv send app phone"),
    Profiles("Profiles", "Who is watching and what they like", "profile-2user", "Library", "profiles profile user who watching taste update recommendations picked for you welcome name add switch delete"),
    Data("Backup & data", "Save, restore or clear your lists", "folder-cloud", "Library", "backup restore export import clear delete history watchlist my list progress resume"),
    Storage("Storage & cache", "Clear downloaded images and streams", "folder-2", "Advanced", "cache storage clear images scripts disk space downloads torrent p2p"),
    About("About Movio", "Version and credits", "info-circle", "About", "version about credits build native android update"),
    Privacy("Privacy Policy", "What is stored and what is not", "lock", "About", "privacy policy data tracking ads analytics"),
    Terms("Terms of Service", "How Movio may be used", "document-text", "About", "terms service legal"),
    Dmca("DMCA & Copyright", "Copyright notice", "shield-tick", "About", "dmca copyright notice takedown"),
}

private val LEGAL: Map<Page, Pair<String, List<Pair<String, String>>>> = mapOf(
    Page.Privacy to ("Movio is a local-first media discovery app. Your library data stays on this device." to listOf(
        "What is stored" to "Your watchlist, playback progress and settings are saved on this phone. Movio does not upload that data to a server.",
        "Network requests" to "When you open a title or start playback, Movio requests catalog metadata and stream information from the sources configured in Settings. Those providers may see your IP address and ordinary request metadata, and their own privacy policies apply.",
        "No ads or analytics" to "Movio does not include ad SDKs, trackers, or analytics. Metadata providers such as Stremio Cinemeta may log requests made on their behalf.",
        "Your controls" to "You can remove sources in Settings and clear all local data at any time.")),
    Page.Terms to ("By using Movio you agree to use it only as a media discovery and playback interface." to listOf(
        "No hosted media" to "Movio does not host, upload, or store movies, series, anime, or torrent files. Playback links are supplied by third-party sources you add.",
        "Availability" to "Sources can appear, change, expire, or disappear without notice. Movio cannot guarantee that a listed stream will work, that metadata is accurate, or that any provider will remain available.",
        "Your responsibility" to "You are responsible for complying with copyright law, local regulations, and the terms of any third-party source you use. Do not use Movio to access content you do not have the right to view.",
        "Third-party services" to "External providers and metadata services are independent of Movio. Their terms, privacy policies, and availability govern their services.")),
    Page.Dmca to ("Movio respects intellectual property rights and does not host or store media files." to listOf(
        "Open internet sources" to "Catalog metadata and stream links come from publicly available sources and from providers configured by the user. Movio only displays and organizes links; it does not copy or serve the media itself.",
        "Submitting a notice" to "If you believe a listed link points to content that infringes your rights, send a notice through the contact channel published by the operator of this Movio instance, including your contact details and identification of the copyrighted work.",
        "Review and action" to "We may remove or disable access to a link we control after reviewing a valid notice. Content hosted by a third party should also be reported directly to that host or provider.",
        "Not legal advice" to "This page is an informational notice, not legal advice.")),
)

@Composable
fun SettingsScreen(m: AppModel, bottomPad: Dp) {
    val cur = Page.entries.firstOrNull { it.name == m.settingsPage }
    BackHandler(cur != null) { m.settingsPage = "" }
    if (cur == null) Hub(m, bottomPad) { m.settingsPage = it.name }
    else Sub(m, cur, bottomPad, onBack = { m.settingsPage = "" })
}

// ------------------------------------------------------------------ building blocks

@Composable
private fun Tap(modifier: Modifier = Modifier, onClick: () -> Unit, radius: Dp = 14.dp, content: @Composable () -> Unit) {
    val src = remember { MutableInteractionSource() }
    Box(modifier.focusRing(radius).clickable(interactionSource = src, indication = null, onClick = onClick)) { content() }
}

@Composable
private fun Section(title: String) {
    Column(Modifier.fillMaxWidth().padding(horizontal = SIDE).padding(top = 24.dp)) {
        Text(title, color = C.dim, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(bottom = 8.dp))
        HorizontalDivider(thickness = 0.5.dp, color = LINE)
    }
}

@Composable
private fun Hairline() = Box(Modifier.padding(horizontal = SIDE)) { HorizontalDivider(thickness = 0.5.dp, color = LINE) }

/** A hub row: an icon tile, the title and what is inside, and an arrow. */
@Composable
private fun HubRow(icon: String, title: String, sub: String, onClick: () -> Unit) {
    Tap(Modifier.fillMaxWidth(), onClick) {
        Row(Modifier.fillMaxWidth().defaultMinSize(minHeight = 64.dp).padding(horizontal = SIDE, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(40.dp).clip(SquircleShape(12.dp)).background(C.surface), contentAlignment = Alignment.Center) { Ico(icon, 22.dp, C.ink) }
            Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                Text(title, color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(sub, color = C.dim, fontSize = 12.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            Ico("arrow-right", 18.dp, C.dim)
        }
    }
    Hairline()
}

/** A row inside a page: title, optional help text, anything on the right. */
@Composable
private fun SRow(title: String, sub: String? = null, onClick: (() -> Unit)? = null, leading: (@Composable () -> Unit)? = null, trailing: (@Composable () -> Unit)? = null) {
    Column(Modifier.fillMaxWidth()) {
        val body = @Composable {
            Row(Modifier.fillMaxWidth().defaultMinSize(minHeight = 56.dp).padding(horizontal = SIDE, vertical = 14.dp), verticalAlignment = Alignment.CenterVertically) {
                if (leading != null) Box(Modifier.padding(end = 14.dp)) { leading() }
                Column(Modifier.weight(1f).padding(end = 12.dp)) {
                    Text(title, color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    if (!sub.isNullOrBlank()) Text(sub, color = C.dim, fontSize = 12.sp, modifier = Modifier.padding(top = 3.dp), maxLines = 3, overflow = TextOverflow.Ellipsis)
                }
                trailing?.invoke()
            }
        }
        if (onClick != null) Tap(Modifier.fillMaxWidth(), onClick) { body() } else body()
        Hairline()
    }
}

/** The switch: 48 x 28, white when on, the knob slides on the GPU. */
@Composable
private fun Toggle(on: Boolean, onChange: (Boolean) -> Unit) {
    if (Glass.on) { GlassToggle(on, onChange); return }
    val haptic = LocalHapticFeedback.current
    val x by androidx.compose.animation.core.animateFloatAsState(if (on) 1f else 0f, androidx.compose.animation.core.spring(dampingRatio = 0.6f, stiffness = 520f), label = "knob")
    Tap(Modifier.size(width = 54.dp, height = 48.dp), { runCatching { haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove) }; onChange(!on) }) {
        Box(Modifier.size(width = 54.dp, height = 48.dp), contentAlignment = Alignment.Center) { Box(Modifier.size(width = 48.dp, height = 28.dp).clip(SquircleShape(14.dp)).background(if (on) Color.White.copy(alpha = .86f) else C.surface2).padding(4.dp), contentAlignment = Alignment.CenterStart) {
            Box(Modifier.graphicsLayer { translationX = x * 20.dp.toPx() }.size(20.dp).clip(SquircleShape(10.dp)).background(if (on) C.onInk else Color.White.copy(alpha = .5f)))
        } }
    }
}

@Composable
private fun ToggleRow(title: String, sub: String?, on: Boolean, onChange: (Boolean) -> Unit) =
    SRow(title, sub, onClick = { onChange(!on) }) { Toggle(on, onChange) }

@Composable
private fun Pill(text: String, on: Boolean, onClick: () -> Unit) {
    Tap(Modifier, onClick, radius = 18.dp) {
        Box(Modifier.height(36.dp).clip(SquircleShape(18.dp)).background(if (on) C.ink else C.surface).padding(horizontal = 16.dp), contentAlignment = Alignment.Center) {
            Text(text, color = if (on) C.onInk else C.ink, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
        }
    }
}

@Composable
private fun PageHeader(title: String, onBack: () -> Unit, backModifier: Modifier = Modifier) {
    Row(Modifier.fillMaxWidth().statusBarsPadding().padding(start = SIDE - 8.dp, end = SIDE, top = 14.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
        Tap(backModifier.size(44.dp).clip(SquircleShape(22.dp)), onBack, radius = 22.dp) { Box(Modifier.size(44.dp), contentAlignment = Alignment.Center) { Ico("arrow-left", 26.dp, C.ink) } }
        Text(title, color = C.ink, fontSize = 26.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(start = 6.dp))
    }
}

// ------------------------------------------------------------------ the hub

@Composable
private fun Hub(m: AppModel, bottomPad: Dp, open: (Page) -> Unit) {
    var q by rememberSaveable { mutableStateOf("") }
    val hits = remember(q) { val s = q.trim().lowercase(); if (s.isEmpty()) emptyList() else Page.entries.filter { (it != Page.TvInstall || !Glass.tv) && (it.title + " " + it.sub + " " + it.words).lowercase().contains(s) } }
    val ctx = LocalContext.current
    val version = remember { runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull().orEmpty() }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = bottomPad + 24.dp)) {
        item(key = "title") {
            Row(
                Modifier.fillMaxWidth().statusBarsPadding().padding(start = SIDE - 8.dp, end = SIDE).padding(top = 18.dp, bottom = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Tap(Modifier.size(44.dp).clip(SquircleShape(22.dp)), { if (!m.back()) m.go(app.movio.android.Route.Home) }, radius = 22.dp) {
                    Box(Modifier.size(44.dp), contentAlignment = Alignment.Center) { Ico("arrow-left", 26.dp, C.ink) }
                }
                Text("Settings", color = C.ink, fontSize = 36.sp, fontWeight = FontWeight.Medium, letterSpacing = (-0.8).sp,
                    modifier = Modifier.padding(start = 6.dp))
            }
        }
        item(key = "search") {
            Row(Modifier.fillMaxWidth().padding(horizontal = SIDE).padding(bottom = 12.dp).height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).border(1.dp, C.surface2, SquircleShape(22.dp)).padding(horizontal = 14.dp), verticalAlignment = Alignment.CenterVertically) {
                Ico("search-normal", 20.dp, C.dim)
                Box(Modifier.weight(1f).padding(start = 10.dp), contentAlignment = Alignment.CenterStart) {
                    if (q.isEmpty()) Text("Search settings", color = C.dim, fontSize = 15.sp)
                    BasicTextField(q, { q = it }, singleLine = true, textStyle = TextStyle(color = C.ink, fontSize = 15.sp), cursorBrush = SolidColor(C.ink), modifier = Modifier.fillMaxWidth())
                }
                if (q.isNotEmpty()) Tap(Modifier.size(28.dp), { q = "" }) { Box(Modifier.size(28.dp), contentAlignment = Alignment.Center) { Ico("close-circle", 20.dp, C.dim) } }
            }
        }
        if (q.isNotBlank()) {
            if (hits.isEmpty()) item(key = "none") {
                Column(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 48.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text("No matching settings", color = C.ink, fontSize = 16.sp, fontWeight = FontWeight.Medium, textAlign = TextAlign.Center)
                    Text("Try quality, subtitles or cache", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(top = 6.dp), textAlign = TextAlign.Center)
                }
            } else items(hits, key = { "hit" + it.name }) { p -> HubRow(p.icon, p.title, p.sub) { q = ""; open(p) } }
        } else {
            var last = ""
            for (p in Page.entries) {
                if (p == Page.TvInstall && Glass.tv) continue // a TV cannot install onto itself
                if (p.group != last) { last = p.group; val g = p.group; item(key = "g$g") { Section(g) } }
                item(key = p.name) { HubRow(p.icon, p.title, p.sub) { open(p) } }
            }
            item(key = "ver") { Text("Movio v$version", color = C.dim.copy(alpha = .6f), fontSize = 12.sp, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth().padding(top = 28.dp)) }
        }
    }
}

// ------------------------------------------------------------------ the pages

@Composable
private fun Sub(m: AppModel, p: Page, bottomPad: Dp, onBack: () -> Unit) {
    val ctx: Context = LocalContext.current
    val subFocus = remember { FocusRequester() }
    if (isTv()) LaunchedEffect(p) { kotlinx.coroutines.delay(50); runCatching { subFocus.requestFocus() } }
    Column(Modifier.fillMaxSize().focusGroup()) {
        PageHeader(p.title, onBack, Modifier.focusRequester(subFocus))
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(bottom = bottomPad + 24.dp)) {
            when (p) {
                Page.Playback -> {
                    var quality by remember { mutableStateOf(Prefs.quality(ctx)) }
                    var subs by remember { mutableStateOf(Prefs.subsOn(ctx)) }
                    Section("Video")
                    SRow("Preferred quality", "The best source at or below this is tried first.")
                    androidx.compose.foundation.lazy.LazyRow(Modifier.padding(vertical = 8.dp), contentPadding = PaddingValues(horizontal = SIDE, vertical = if (isTv()) 6.dp else 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        items(QUALITIES) { qq -> Pill(qq, quality == qq) { quality = qq; Prefs.setQuality(ctx, qq) } }
                    }
                    Hairline()
                    Section("Posters")
                    var poster by remember { mutableStateOf(Prefs.posterSize(ctx)) }
                    SRow("Poster size", "How big the posters are on Home, Movies and Series.")
                    androidx.compose.foundation.lazy.LazyRow(Modifier.padding(vertical = 8.dp), contentPadding = PaddingValues(horizontal = SIDE, vertical = if (isTv()) 6.dp else 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        items(listOf("Compact", "Balanced", "Flagship")) { s -> Pill(s, poster == s) { poster = s; Prefs.setPosterSize(ctx, s); UiPrefs.poster = UiPrefs.widthFor(s) } }
                    }
                    Hairline()
                    Section("Captions")
                    ToggleRow("Show subtitles by default", "Turn on the first subtitle track when a film starts.", subs) { subs = it; Prefs.setSubsOn(ctx, it) }
                }
                Page.Appearance -> {
                    var glass by remember { mutableStateOf(Glass.on) }
                    Section("Style")
                    ToggleRow("Glass in the app", if (Glass.supported) "Glass bars, buttons and sheets across Home, Movies, Series, My List and the title page." else if (Glass.tv) "Not available on Android TV." else "Needs Android 13 or newer. This phone runs Android ${android.os.Build.VERSION.RELEASE}.", glass && Glass.supported) {
                        if (Glass.supported) { glass = it; Glass.on = it; Prefs.setGlass(ctx, it) } else m.message = "Liquid glass needs Android 13 or newer"
                    }
                    var gp by remember { mutableStateOf(Glass.player) }
                    ToggleRow("Glass in the player", if (Glass.supported) "The controls and panels over the film. Plays the film on a texture view, which uses a little more power." else if (Glass.tv) "Not available on Android TV." else "Needs Android 13 or newer.", gp && Glass.supported) {
                        if (Glass.supported) { gp = it; Glass.player = it; Prefs.setGlassPlayer(ctx, it) } else m.message = "Liquid glass needs Android 13 or newer"
                    }
                    SRow("Needs a good phone", "Glass redraws blurred pictures every frame. Budget phones can stutter; switch it off if scrolling feels slow.")
                }
                Page.Sources -> {
                    val repos = remember { mutableStateListOf<String>().also { it.addAll(Prefs.allRepos(ctx)) } }
                    val off = remember { mutableStateListOf<String>().also { it.addAll(Prefs.offRepos(ctx)) } }
                    val addons = remember { mutableStateListOf<Pair<String, String>>().also { it.addAll(Prefs.addons(ctx)) } }
                    var draft by remember { mutableStateOf("") }
                    var adDraft by remember { mutableStateOf("") }
                    var tab by remember { mutableStateOf(0) }
                    val adScope = androidx.compose.runtime.rememberCoroutineScope()
                    fun saveRepos() { Prefs.setRepos(ctx, repos.toList()); Prefs.setOffRepos(ctx, off.toSet()) }

                    val tabs = listOf("Plugins (${repos.size})", "Addons (${addons.size})", "Priority")
                    androidx.compose.foundation.lazy.LazyRow(
                        contentPadding = PaddingValues(horizontal = SIDE, vertical = 12.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        items(tabs.size) { i ->
                            val sel = tab == i
                            Box(
                                Modifier.clip(SquircleShape(20.dp))
                                    .background(if (sel) C.accent else C.surface)
                                    .clickable { tab = i }
                                    .padding(horizontal = 16.dp, vertical = 8.dp)
                            ) { Text(tabs[i], color = if (sel) C.onInk else C.ink, fontSize = 13.sp, fontWeight = if (sel) FontWeight.SemiBold else FontWeight.Normal) }
                        }
                    }

                    when (tab) {
                        // ---- Plugins tab (tap a plugin to see its providers) ----
                        0 -> {
                            val expanded = remember { mutableStateListOf<String>() }
                            val providerMap = remember { androidx.compose.runtime.mutableStateMapOf<String, List<Pair<String, String>>>() }
                            val loadingRepo = remember { androidx.compose.runtime.mutableStateMapOf<String, Boolean>() }
                            val offProv = remember { mutableStateListOf<String>().also { it.addAll(Prefs.offProviders(ctx)) } }
                            fun saveOff() { Prefs.setOffProviders(ctx, offProv.toSet()) }
                            val scope = androidx.compose.runtime.rememberCoroutineScope()
                            Text("Tap a plugin to see its providers. Use the switch to turn a plugin or a provider on or off.", color = C.dim, fontSize = 13.sp, lineHeight = 18.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 6.dp))
                            for (i in repos.indices) {
                                val url = repos[i]
                                val builtIn = url in Scraper.defaultRepos
                                val name = url.removePrefix("https://raw.githubusercontent.com/").substringBefore("/refs").substringBefore("/main").substringBefore("/manifest")
                                val open = url in expanded
                                val provs = providerMap[url]
                                Row(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 4.dp).clip(SquircleShape(16.dp)).background(C.surface).padding(start = 16.dp, end = 8.dp, top = 12.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                                    Column(Modifier.weight(1f).clickable {
                                        if (open) expanded.remove(url) else { expanded.add(url); if (providerMap[url] == null) scope.launch { loadingRepo[url] = true; providerMap[url] = Scraper.providersForRepo(url); loadingRepo[url] = false } }
                                    }) {
                                        Text(name, color = C.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        Text(if (builtIn) "Built-in" else "Added by you", color = C.dim, fontSize = 12.sp)
                                    }
                                    if (!builtIn) Tap(Modifier.size(36.dp), { repos.removeAt(i); off.remove(url); saveRepos() }) { Box(Modifier.size(36.dp), contentAlignment = Alignment.Center) { Ico("trash-bin", 18.dp, C.dim) } }
                                    Ico(if (open) "arrow-up" else "arrow-down", 18.dp, C.dim)
                                    androidx.compose.material3.Switch(checked = url !in off, onCheckedChange = { on -> if (on) off.remove(url) else if (url !in off) off.add(url); saveRepos() }, modifier = Modifier.padding(start = 4.dp))
                                }
                                if (open) {
                                    if (loadingRepo[url] == true) {
                                        Text("Loading providers…", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(start = SIDE + 16.dp, top = 2.dp, bottom = 8.dp))
                                    } else if (provs.isNullOrEmpty()) {
                                        Text("No providers found.", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(start = SIDE + 16.dp, top = 2.dp, bottom = 8.dp))
                                    } else {
                                        for ((id, label) in provs) {
                                            val isOff = id in offProv
                                            Row(Modifier.fillMaxWidth().padding(start = SIDE + 18.dp, end = SIDE, top = 2.dp, bottom = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                                                Column(Modifier.weight(1f).padding(vertical = 6.dp)) {
                                                    Text(label, color = if (isOff) C.dim else C.ink, fontSize = 14.sp)
                                                    Text(id, color = C.dim, fontSize = 11.sp)
                                                }
                                                androidx.compose.material3.Switch(checked = !isOff, onCheckedChange = { on ->
                                                    if (on) offProv.remove(id) else if (id !in offProv) offProv.add(id)
                                                    saveOff()
                                                })
                                            }
                                        }
                                    }
                                }
                            }
                            Spacer(Modifier.height(8.dp))
                            Row(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Box(Modifier.weight(1f).height(46.dp).focusRing(23.dp).clip(SquircleShape(23.dp)).background(C.surface).padding(horizontal = 16.dp), contentAlignment = Alignment.CenterStart) {
                                    if (draft.isEmpty()) Text("Paste manifest URL here", color = C.dim, fontSize = 14.sp)
                                    BasicTextField(draft, { draft = it }, singleLine = true, textStyle = TextStyle(color = C.ink, fontSize = 14.sp), cursorBrush = SolidColor(C.ink), modifier = Modifier.fillMaxWidth())
                                }
                                Pill("Add", true) { val d = draft.trim(); if (d.startsWith("http") && d !in repos) { repos.add(d); saveRepos(); draft = "" } }
                            }
                            SRow("Reset to defaults", onClick = { repos.clear(); repos.addAll(Scraper.defaultRepos); off.clear(); off.addAll(Scraper.defaultOff); saveRepos() })
                        }
                        // ---- Addons tab ----
                        1 -> {
                            Text("Stremio-compatible addons. Their streams join the provider results.", color = C.dim, fontSize = 13.sp, lineHeight = 18.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 6.dp))
                            for (i in addons.indices) {
                                val (n, u) = addons[i]
                                Row(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 4.dp).clip(SquircleShape(16.dp)).background(C.surface).padding(start = 16.dp, end = 8.dp, top = 12.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                                    Column(Modifier.weight(1f)) {
                                        Text(n, color = C.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        Text(u.removePrefix("https://"), color = C.dim, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    }
                                    Tap(Modifier.size(36.dp), { addons.removeAt(i); Prefs.setAddons(ctx, addons.toList()) }) { Box(Modifier.size(36.dp), contentAlignment = Alignment.Center) { Ico("trash-bin", 18.dp, C.dim) } }
                                }
                            }
                            if (addons.isEmpty()) Text("No addons added yet.", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 8.dp))
                            Spacer(Modifier.height(8.dp))
                            Row(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Box(Modifier.weight(1f).height(46.dp).focusRing(23.dp).clip(SquircleShape(23.dp)).background(C.surface).padding(horizontal = 16.dp), contentAlignment = Alignment.CenterStart) {
                                    if (adDraft.isEmpty()) Text("Addon link", color = C.dim, fontSize = 14.sp)
                                    BasicTextField(adDraft, { adDraft = it }, singleLine = true, textStyle = TextStyle(color = C.ink, fontSize = 14.sp), cursorBrush = SolidColor(C.ink), modifier = Modifier.fillMaxWidth())
                                }
                                Pill("Add", true) {
                                    val d = adDraft.trim().replace("stremio://", "https://")
                                    if (d.startsWith("http") && addons.none { it.second == d }) adScope.launch(Dispatchers.Main) { val n = Scraper.addonName(d); addons.add(n to d); Prefs.setAddons(ctx, addons.toList()); adDraft = "" }
                                }
                            }
                        }
                        // ---- Priority tab (merged; no separate settings page) ----
                        2 -> {
                            val allProviders = remember { mutableStateListOf<Pair<String, String>>() }
                            val loadingAll = remember { mutableStateOf(true) }
                            val order = remember { mutableStateListOf<String>() }
                            LaunchedEffect(Unit) {
                                // every known plugin, on or off: the list shows MovieBox and the rest before any search
                                for (r in Prefs.allRepos(ctx)) runCatching { Scraper.providersForRepo(r) }
                                val list = Scraper.cachedProviders.toList()
                                allProviders.clear(); allProviders.addAll(list)
                                loadingAll.value = false
                            }
                            LaunchedEffect(allProviders.size) {
                                if (allProviders.isEmpty()) return@LaunchedEffect
                                val saved = Prefs.providerOrder(ctx)
                                val ids = allProviders.map { it.first }
                                val next = saved.filter { it in ids } + ids.filter { it !in saved }
                                if (next != order.toList()) { order.clear(); order.addAll(next) }
                            }
                            fun saveOrder() { Prefs.setProviderOrder(ctx, order.toList()) }
                            Text("Use the arrows to set which provider runs first. #1 is tried first.", color = C.dim, fontSize = 13.sp, lineHeight = 18.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 10.dp))
                            if (allProviders.isEmpty()) {
                                Text(if (loadingAll.value) "Loading providers…" else "No providers found. Check your connection.", color = C.dim, fontSize = 14.sp, modifier = Modifier.padding(SIDE))
                            } else {
                                for (pi in order.indices) {
                                    val id = order[pi]
                                    val label = allProviders.firstOrNull { it.first == id }?.second ?: id
                                    Row(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                                        Box(Modifier.size(28.dp).clip(androidx.compose.foundation.shape.RoundedCornerShape(8.dp)).background(C.accent), contentAlignment = Alignment.Center) {
                                            Text("${pi + 1}", color = C.ink, fontSize = 11.sp, fontWeight = androidx.compose.ui.text.font.FontWeight.Bold)
                                        }
                                        Spacer(Modifier.width(10.dp))
                                        Text(label, color = C.ink, fontSize = 15.sp, modifier = Modifier.weight(1f))
                                        if (pi > 0) {
                                            Tap(Modifier.size(40.dp), { order.add(pi - 1, order.removeAt(pi)); saveOrder() }) {
                                                Box(Modifier.size(40.dp), contentAlignment = Alignment.Center) { Ico("arrow-up", 20.dp, C.dim) }
                                            }
                                        } else { Spacer(Modifier.width(40.dp)) }
                                        if (pi < order.size - 1) {
                                            Tap(Modifier.size(40.dp), { order.add(pi + 1, order.removeAt(pi)); saveOrder() }) {
                                                Box(Modifier.size(40.dp), contentAlignment = Alignment.Center) { Ico("arrow-down", 20.dp, C.dim) }
                                            }
                                        } else { Spacer(Modifier.width(40.dp)) }
                                    }
                                    Hairline()
                                }
                            }
                        }
                    }
                }
                Page.Sync -> {
                    @Suppress("UNUSED_VARIABLE") val ver = Sync.version
                    var noMark by remember { mutableStateOf(Sync.noMark) }
                    var noList by remember { mutableStateOf(Sync.noList) }
                    val clip = androidx.compose.ui.platform.LocalClipboardManager.current
                    fun open(url: String) { runCatching { ctx.startActivity(android.content.Intent(android.content.Intent.ACTION_VIEW, android.net.Uri.parse(url)).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)) } }
                    Section("Accounts")
                    Text("Connect once with a code. Movio then keeps your list and watch history in step by itself, including what you watched before.", color = C.dim, fontSize = 13.sp, lineHeight = 18.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 10.dp))
                    for (s in Sync.Svc.entries) {
                        val on = Sync.connected(s); val dev = Sync.pending[s]; val bad = Sync.failure[s]
                        val status = when { on -> Sync.user(s).let { if (it.isBlank()) "Connected" else "Connected \u00B7 $it" }; dev != null -> "Waiting for you to approve\u2026"; bad != null -> bad; else -> "Not connected" }
                        SRow(s.label, status, leading = { BrandLogo(s.label, 40.dp, brandColor(s.label)) }, trailing = {
                            Pill(if (on) "Disconnect" else if (dev != null) "Cancel" else "Connect", !on && dev == null) {
                                when { on -> Sync.disconnect(s); dev != null -> Sync.cancel(s); else -> Sync.connect(s) { open(it) } }
                            }
                        })
                        if (dev != null) Column(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 12.dp).clip(SquircleShape(18.dp)).background(C.surface).padding(18.dp)) {
                            Text("Open " + dev.url.removePrefix("https://") + " and enter", color = C.dim, fontSize = 13.sp)
                            Text(dev.code, color = C.ink, fontSize = 34.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(vertical = 6.dp))
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Pill("Copy", false) { clip.setText(androidx.compose.ui.text.AnnotatedString(dev.code)) }
                                Pill("Open page", true) { open(dev.link()) }
                            }
                        }
                    }
                    app.movio.android.data.Personal.stats?.let { st -> if (Sync.connected(Sync.Svc.Trakt)) {
                        Section("Your Trakt totals")
                        SRow("Watch time: " + app.movio.android.data.Personal.watchTime(st.minutes), "${st.movies} films and ${st.episodes} episodes watched \u00B7 ${st.rated} ratings")
                    } }
                    LaunchedEffect(ver) { app.movio.android.data.Personal.refresh() }
                    Section("Options")
                    ToggleRow("Mark as watched", "Send finished films and episodes, and what is playing now.", !noMark) { noMark = !it; Sync.noMark = !it }
                    val last = Sync.lastSync
                    val ago = if (last == 0L) "never" else (System.currentTimeMillis() - last).let { d -> when { d < 60_000 -> "just now"; d < 3_600_000 -> "${d / 60_000} min ago"; d < 172_800_000 -> "${d / 3_600_000} h ago"; else -> "${d / 86_400_000} days ago" } }
                    ToggleRow("Sync My List", "Same list everywhere. Last sync: $ago.", !noList) { noList = !it; Sync.noList = !it }
                    SRow("Sync now", Sync.lastMessage.ifEmpty { "Checks for changes every few minutes." }, trailing = {
                        Pill(if (Sync.syncing) "Syncing\u2026" else "Sync now", false) { if (Sync.anyConnected()) Sync.syncNow() else Sync.lastMessage = "Connect Trakt or Simkl first" }
                    })
                }
                Page.TvInstall -> TvInstallPage(m, ctx)
                Page.Profiles -> {
                    @Suppress("UNUSED_VARIABLE") val lv = m.listVersion
                    var newName by remember { mutableStateOf("") }
                    var delName by remember { mutableStateOf<String?>(null) }
                    delName?.let { n ->
                        androidx.compose.material3.AlertDialog(
                            onDismissRequest = { delName = null }, containerColor = C.surface,
                            title = { Text("Delete profile \u201C$n\u201D?", color = C.ink) },
                            text = { Text("Its list, progress and playlists are erased. This cannot be undone.", color = C.dim) },
                            confirmButton = { androidx.compose.material3.TextButton({ m.deleteProfile(n); delName = null }) { Text("Delete", color = C.accent) } },
                            dismissButton = { androidx.compose.material3.TextButton({ delName = null }) { Text("Cancel", color = C.dim) } },
                        )
                    }
                    Section("Who is watching")
                    Text("Each profile keeps its own list, progress and recommendations.", color = C.dim, fontSize = 13.sp, lineHeight = 18.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 10.dp))
                    for (n in app.movio.android.data.Profiles.names.toList()) {
                        val on = n == app.movio.android.data.Profiles.active
                        val who = app.movio.android.data.Profiles.taste(n).name.ifBlank { n }
                        SRow(who, if (on) "Watching now" else "Tap to switch", onClick = { if (!on) m.switchProfile(n) },
                            leading = { Ico(if (on) "tick-circle" else "user", 24.dp, if (on) C.accent else C.dim) },
                            trailing = if (app.movio.android.data.Profiles.names.size > 1) ({ Box(Modifier.size(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).clickable { delName = n }, contentAlignment = Alignment.Center) { Ico("trash-bin", 22.dp, C.dim) } }) else null)
                    }
                    Section("Add a profile")
                    Row(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Box(Modifier.weight(1f).height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(C.surface).padding(horizontal = 16.dp), contentAlignment = Alignment.CenterStart) {
                            if (newName.isEmpty()) Text("Name", color = C.dim, fontSize = 15.sp)
                            androidx.compose.foundation.text.BasicTextField(newName, { newName = it.take(24) }, Modifier.fillMaxWidth(), singleLine = true, textStyle = androidx.compose.ui.text.TextStyle(color = C.ink, fontSize = 15.sp), cursorBrush = androidx.compose.ui.graphics.SolidColor(C.accent))
                        }
                        Box(Modifier.padding(start = 8.dp)) { Pill("Add", true) { if (!m.addProfile(newName)) m.message = "Pick a name that is not used yet" else newName = "" } }
                    }
                    Text("A new profile opens a short welcome so it gets its own recommendations.", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(horizontal = SIDE))
                    Section("Taste")
                    SRow("Update my taste", "Change the genres, kinds and countries behind Picked for you.", onClick = { m.welcomeEdit = true; m.welcome = true }) { Ico("magic-star", 22.dp, C.dim) }
                }
                Page.Data -> {
                    val store = m.store
                    var msg by remember { mutableStateOf("") }
                    var ask by remember { mutableStateOf("") }
                    val export = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { uri ->
                        if (uri != null) msg = runCatching { ctx.contentResolver.openOutputStream(uri)!!.use { it.write(store.export().toByteArray()) }; "Backup saved" }.getOrElse { "Could not save the file" }
                    }
                    val import = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
                        if (uri != null) {
                            val t = runCatching { ctx.contentResolver.openInputStream(uri)!!.use { it.readBytes().decodeToString() } }.getOrNull()
                            msg = if (t != null && store.import(t)) { m.refreshLists(); "Backup restored" } else "That file is not a Movio backup"
                        }
                    }
                    Section("Backup")
                    SRow("Export a backup", "Save your list and watch progress as one file.", onClick = { export.launch("movio-backup.json") }) { Ico("document-download", 22.dp, C.dim) }
                    SRow("Restore from a backup", "Replaces your list and progress with those in a backup file.", onClick = { import.launch(arrayOf("application/json", "*/*")) }) { Ico("document-upload", 22.dp, C.dim) }
                    if (msg.isNotEmpty()) SRow(msg)
                    Section("Clear")
                    SRow("Clear watch history", "Removes resume points and Continue Watching.", onClick = { ask = "history" }) { Ico("trash-bin", 22.dp, C.dim) }
                    SRow("Clear My List", "Empties your watchlist.", onClick = { ask = "list" }) { Ico("trash-bin", 22.dp, C.dim) }
                    if (ask.isNotEmpty()) {
                        SRow(if (ask == "history") "Delete all watch history?" else "Delete everything in My List?", "This cannot be undone.")
                        Row(Modifier.padding(horizontal = SIDE, vertical = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Pill("Delete", true) { if (ask == "history") store.clearHistory() else store.clearList(); m.refreshLists(); msg = "Done"; ask = "" }
                            Pill("Cancel", false) { ask = "" }
                        }
                    }
                }
                Page.Privacy, Page.Terms, Page.Dmca -> {
                    val (lede, secs) = LEGAL.getValue(p)
                    Text(lede, color = C.dim, fontSize = 14.sp, lineHeight = 20.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 8.dp))
                    for ((t, b) in secs) {
                        Column(Modifier.padding(horizontal = SIDE).padding(top = 18.dp)) {
                            Text(t, color = C.ink, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                            Text(b, color = C.dim, fontSize = 14.sp, lineHeight = 20.sp, modifier = Modifier.padding(top = 4.dp))
                        }
                    }
                }
                Page.Storage -> {
                    var size by remember { mutableStateOf("…") }
                    var tick by remember { mutableStateOf(0) }
                    LaunchedEffect(tick) { size = withContext(Dispatchers.IO) { fmt(ctx.cacheDir.walkTopDown().filter { it.isFile }.sumOf { it.length() }) } }
                    Section("Cache")
                    SRow("Downloaded data", "Images, lists and source scripts kept for speed: $size")
                    var streamSize by remember { mutableStateOf("…") }
                    LaunchedEffect(tick) { streamSize = withContext(Dispatchers.IO) { fmt(ctx.cacheDir.resolve("movio-torrent").walkTopDown().filter { it.isFile }.sumOf { it.length() }) } }
                    SRow("Streamed torrents", "Pieces kept while a P2P stream plays: $streamSize")
                    SRow("Clear streamed torrents", "Deletes the pieces kept for P2P playback. Do not do this while a torrent is playing.", onClick = {
                        ctx.cacheDir.resolve("movio-torrent").listFiles()?.forEach { it.deleteRecursively() }
                        tick++
                    }) { Ico("trash-bin", 22.dp, C.dim) }
                    SRow("Clear cache", "Frees the space; everything is downloaded again when needed.", onClick = {
                        listOf("img", "http", "json", "providers", "image_cache").forEach { d -> ctx.cacheDir.resolve(d).deleteRecursively() }
                        ctx.cacheDir.resolve("json").mkdirs(); ctx.cacheDir.resolve("providers").mkdirs()
                        tick++
                    }) { Ico("trash-bin", 22.dp, C.dim) }
                }
                Page.About -> {
                    val v = remember { runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull().orEmpty() }
                    Section("Movio")
                    SRow("Version", v)
                    SRow("Check for updates", "Looks for a newer Movio on GitHub Releases.", onClick = { app.movio.android.data.Updater.check(ctx) { msg -> m.message = msg } }) { Ico("refresh", 22.dp, C.dim) }
                    SRow("Built with", "Kotlin, Jetpack Compose, ExoPlayer, and the same Go ranking code as the desktop app")
                }
            }
        }
    }
}

private fun fmt(b: Long): String = when {
    b >= 1L shl 30 -> "%.1f GB".format(b / 1073741824.0)
    b >= 1L shl 20 -> "%.1f MB".format(b / 1048576.0)
    b >= 1L shl 10 -> "%d KB".format(b shr 10)
    else -> "$b B"
}

// ------------------------------------------------------------------ install on TV

/** Puts Movio on a TV from this phone: find the TV on Wi-Fi, pair with its code if it asks, send this phone's copy of Movio. Only the buttons are tappable. */
@Composable
private fun TvInstallPage(m: AppModel, ctx: Context) {
    val ti = app.movio.android.data.TvInstall
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    var code by remember { mutableStateOf("") }
    var addr by remember { mutableStateOf("") }
    var pairing by remember { mutableStateOf<app.movio.android.data.TvInstall.Found?>(null) }
    androidx.compose.runtime.DisposableEffect(Unit) { ti.startScan(ctx); onDispose { ti.stopScan() } }
    val card = Modifier.fillMaxWidth().padding(horizontal = SIDE).clip(SquircleShape(24.dp)).background(C.surface).padding(18.dp)
    fun install(host: String, port: Int) { if (!ti.busy) scope.launch { ti.install(ctx, host, port).onSuccess { m.message = "Movio is on your TV" } } }

    Text("Send Movio from this phone to your TV over Wi-Fi. Set the TV up once, then it takes a minute.", color = C.dim, fontSize = 14.sp, lineHeight = 20.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 12.dp))

    // 1. what to do on the TV: plain text, not buttons
    Column(card, verticalArrangement = Arrangement.spacedBy(14.dp)) {
        Text("On the TV", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        for ((n, s) in listOf(
            "Open Settings, Device preferences, About. Press Build 7 times.",
            "Go back and open Developer options. Turn on Wireless debugging (older TVs: Network debugging).",
            "If the TV offers Pair device with pairing code, choose it and leave that screen open.",
        ).withIndex()) {
            Row(verticalAlignment = Alignment.Top) {
                Box(Modifier.size(24.dp).clip(SquircleShape(12.dp)).background(C.ink), contentAlignment = Alignment.Center) { Text("${n + 1}", color = C.onInk, fontSize = 12.sp, fontWeight = FontWeight.Bold) }
                Text(s, color = C.ink, fontSize = 14.sp, lineHeight = 20.sp, modifier = Modifier.padding(start = 12.dp).weight(1f))
            }
        }
    }

    // 2. the TVs that answered, each with its own button
    Row(Modifier.fillMaxWidth().padding(horizontal = SIDE).padding(top = 26.dp, bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Text("TVs on your Wi-Fi", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
        Pill(if (ti.scanning) "Looking\u2026" else "Look again", false) { ti.startScan(ctx) }
    }
    if (ti.found.isEmpty()) Text(if (ti.scanning) "Looking for TVs\u2026" else "No TV found yet. Finish the steps above, or type the address below.", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 6.dp))
    for (f in ti.found) {
        Row(Modifier.fillMaxWidth().padding(horizontal = SIDE, vertical = 6.dp).clip(SquircleShape(22.dp)).background(C.surface).padding(start = 18.dp, end = 10.dp, top = 10.dp, bottom = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Ico("monitor", 24.dp, C.ink)
            Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                Text(f.name, color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(if (f.pairing) "${f.host} \u00B7 waiting for its pairing code" else "${f.host} \u00B7 ready", color = C.dim, fontSize = 12.sp)
            }
            if (f.pairing) Pill("Enter code", false) { pairing = f; code = "" } else Pill(if (ti.busy) "Working\u2026" else "Install", true) { install(f.host, f.port) }
        }
    }

    // pairing code, only while a TV is waiting for it
    pairing?.let { p ->
        Column(card, verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text("Pairing code for ${p.name}", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
            Text("Type the 6 digits the TV shows.", color = C.dim, fontSize = 13.sp)
            InstallField(code, "123456", true) { code = it.filter { c -> c.isDigit() }.take(6) }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Pill(if (ti.busy) "Pairing\u2026" else "Pair", true) { if (!ti.busy && code.length == 6) scope.launch { ti.pair(ctx, p.host, p.port, code).onSuccess { pairing = null; code = ""; ti.startScan(ctx) } } }
                Pill("Cancel", false) { pairing = null; code = "" }
            }
        }
    }

    // 3. or type it
    Text("Or type the TV address", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(horizontal = SIDE).padding(top = 26.dp, bottom = 4.dp))
    Text("Like 192.168.1.20. Add the port if the TV shows one, like 192.168.1.20:41263.", color = C.dim, fontSize = 13.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 4.dp))
    Box(Modifier.padding(horizontal = SIDE, vertical = 8.dp)) { InstallField(addr, "192.168.1.20", false) { addr = it } }
    Row(Modifier.padding(horizontal = SIDE)) {
        Pill(if (ti.busy) "Working\u2026" else "Install on this TV", true) { val hp = ti.parse(addr); if (hp == null) m.message = "Type the TV address first" else install(hp.first, hp.second) }
    }

    // what is happening
    if (ti.status.isNotBlank()) Column(Modifier.padding(top = 22.dp).then(card)) {
        Text(if (ti.done) "Done" else if (ti.busy) "Working" else "Message", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        Text(ti.status, color = C.dim, fontSize = 13.sp, lineHeight = 19.sp, modifier = Modifier.padding(top = 4.dp))
    }
    Text("The first time, the TV asks Allow USB debugging. Choose Always allow and press Allow with its remote.", color = C.dim, fontSize = 12.sp, lineHeight = 17.sp, modifier = Modifier.padding(horizontal = SIDE, vertical = 16.dp))
}
@Composable
private fun InstallField(value: String, hint: String, number: Boolean, onChange: (String) -> Unit) {
    Box(Modifier.fillMaxWidth().height(48.dp).focusRing(24.dp).clip(SquircleShape(24.dp)).border(1.dp, C.surface2, SquircleShape(24.dp)).padding(horizontal = 18.dp), contentAlignment = Alignment.CenterStart) {
        if (value.isEmpty()) Text(hint, color = C.dim, fontSize = 15.sp)
        BasicTextField(value, onChange, singleLine = true, textStyle = TextStyle(color = C.ink, fontSize = 16.sp), cursorBrush = SolidColor(C.ink), modifier = Modifier.fillMaxWidth(),
            keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = if (number) androidx.compose.ui.text.input.KeyboardType.NumberPassword else androidx.compose.ui.text.input.KeyboardType.Uri))
    }
}