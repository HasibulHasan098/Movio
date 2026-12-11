package app.movio.android

import android.graphics.Color
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.compose.runtime.getValue
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.runtime.setValue
import com.kyant.backdrop.backdrops.layerBackdrop
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.movio.android.ui.BottomNav
import app.movio.android.ui.BrowseGridScreen
import app.movio.android.ui.C
import app.movio.android.ui.HomeScreen
import app.movio.android.ui.MovioTheme
import app.movio.android.ui.MyListScreen
import app.movio.android.ui.SearchScreen
import app.movio.android.ui.TitleScreen
import coil.Coil
import coil.ImageLoader
import coil.disk.DiskCache
import coil.memory.MemoryCache
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private val model by viewModels<AppModel>()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        app.movio.android.ui.Glass.tv = (resources.configuration.uiMode and android.content.res.Configuration.UI_MODE_TYPE_MASK) == android.content.res.Configuration.UI_MODE_TYPE_TELEVISION
        // transparent system bars: the page draws under them, so the hero and the status bar are one picture
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
        )
        Coil.setImageLoader(
            ImageLoader.Builder(this)
                .okHttpClient { Net.client }
                .memoryCache { MemoryCache.Builder(this).maxSizePercent(0.25).build() }
                .diskCache { DiskCache.Builder().directory(cacheDir.resolve("img")).maxSizeBytes(300L shl 20).build() }
                .crossfade(120).allowRgb565(true).respectCacheHeaders(false)
                .build(),
        )
        setContent { MovioTheme { Root(model) } }
    }

    /** Picture-in-picture: the film keeps playing in a small window while you use another app. */
    fun enterPip() {
        if (android.os.Build.VERSION.SDK_INT < 26) return
        runCatching { enterPictureInPictureMode(android.app.PictureInPictureParams.Builder().setAspectRatio(android.util.Rational(16, 9)).build()) }
    }
    override fun onUserLeaveHint() {
        super.onUserLeaveHint()
        if (model.route is Route.Play && model.playModel?.player?.isPlaying == true) enterPip()
    }
    override fun onPictureInPictureModeChanged(isInPictureInPictureMode: Boolean, newConfig: android.content.res.Configuration) {
        super.onPictureInPictureModeChanged(isInPictureInPictureMode, newConfig)
        app.movio.android.ui.Pip.on = isInPictureInPictureMode
    }
}

private typealias Net = app.movio.android.data.Net

@Composable
private fun Root(m: AppModel) {
    val ctx = LocalContext.current
    BackHandler(enabled = m.stack.size > 1) { m.back() }
    LaunchedEffect(m.message) { m.message?.let { Toast.makeText(ctx, it, Toast.LENGTH_SHORT).show(); m.message = null } }
    val route = m.route
    var quick by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf<app.movio.android.data.Meta?>(null) }
    val tv = app.movio.android.ui.isTv()
    var splash by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(!tv) }
    val navPad = if (tv) 24.dp else 110.dp
    val rail = tv && route !is Route.Play
    val backdrop = com.kyant.backdrop.backdrops.rememberLayerBackdrop { drawRect(C.bg); drawContent() }
    // a remote: Back from a page walks to the side rail (where Settings is); Back again leaves. The Menu key opens Settings from anywhere.
    val railFocus = androidx.compose.runtime.remember { androidx.compose.ui.focus.FocusRequester() }
    var railHas by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(false) }
    BackHandler(enabled = rail && !railHas && m.stack.size <= 1 && !m.welcome) { runCatching { railFocus.requestFocus() } }
    // a keyboard (or a TV remote with digits): / opens search, 1 to 5 jump between the main pages, comma opens Settings; only on the main pages, so typing is never taken
    val mainPage = route is Route.Home || route is Route.Movies || route is Route.Series || route is Route.Anime || route is Route.MyList
    androidx.compose.foundation.layout.Row(Modifier.fillMaxSize().background(C.bg).onPreviewKeyEvent { e ->
        if (e.type == androidx.compose.ui.input.key.KeyEventType.KeyDown && e.key == androidx.compose.ui.input.key.Key.Menu && !m.welcome && route !is Route.Play && route != Route.Settings) { m.go(Route.Settings); return@onPreviewKeyEvent true }
        if (!mainPage || m.welcome || e.type != androidx.compose.ui.input.key.KeyEventType.KeyDown || e.isCtrlPressed || e.isAltPressed || e.isMetaPressed) return@onPreviewKeyEvent false
        val to: Route? = when (e.key) {
            androidx.compose.ui.input.key.Key.Slash -> Route.Search; androidx.compose.ui.input.key.Key.Comma -> Route.Settings
            androidx.compose.ui.input.key.Key.One -> Route.Home; androidx.compose.ui.input.key.Key.Two -> Route.Movies; androidx.compose.ui.input.key.Key.Three -> Route.Series
            androidx.compose.ui.input.key.Key.Four -> Route.Anime; androidx.compose.ui.input.key.Key.Five -> Route.MyList
            else -> null
        }
        if (to != null && to != route) { m.go(to); true } else false
    }) {
    if (rail) app.movio.android.ui.SideNav(route, m::go, focus = railFocus, onFocus = { railHas = it })
    Box(Modifier.weight(1f).fillMaxHeight()) {
        val flat = com.kyant.backdrop.backdrops.rememberLayerBackdrop { drawRect(C.bg); drawContent() }
        if (app.movio.android.ui.Glass.on) Box(Modifier.fillMaxSize().layerBackdrop(flat))
        androidx.compose.runtime.CompositionLocalProvider(app.movio.android.ui.LocalFlatBackdrop provides (if (app.movio.android.ui.Glass.on) flat else null)) {
        Box(Modifier.fillMaxSize().then(if (app.movio.android.ui.Glass.on) Modifier.layerBackdrop(backdrop) else Modifier)) {
        androidx.compose.runtime.CompositionLocalProvider(app.movio.android.ui.LocalQuick provides { x -> quick = x }) {
        // Directional page physics: pushing a page slides it in from the right, Back from the left,
        // tab switches rise; all on the slow spatial spring so the page overshoots a touch and settles.
        var prevStack by androidx.compose.runtime.remember { androidx.compose.runtime.mutableIntStateOf(m.stack.size) }
        val pageDir = (m.stack.size - prevStack).coerceIn(-1, 1).toFloat()
        androidx.compose.runtime.SideEffect { prevStack = m.stack.size }
        androidx.compose.runtime.key(route) {
        val excluded = route is Route.Play || app.movio.android.ui.Glass.on
        val ease = androidx.compose.runtime.remember { androidx.compose.animation.core.Animatable(if (excluded) 1f else 0f) }
        val slide = androidx.compose.runtime.remember { androidx.compose.animation.core.Animatable(if (excluded) 0f else pageDir) }
        val slidePx = with(androidx.compose.ui.platform.LocalDensity.current) { 110.dp.toPx() }
        val risePx = with(androidx.compose.ui.platform.LocalDensity.current) { 22.dp.toPx() }
        LaunchedEffect(Unit) {
            if (!excluded) {
                launch { ease.animateTo(1f, app.movio.android.ui.Motion.springPage) }
                launch { slide.animateTo(0f, app.movio.android.ui.Motion.springPage) }
            }
        }
        Box(Modifier.fillMaxSize().graphicsLayer { alpha = ease.value.coerceIn(0f, 1f); translationX = slide.value * slidePx; translationY = if (pageDir == 0f) (1f - ease.value) * risePx else 0f; val sc = 0.97f + 0.03f * ease.value; scaleX = sc; scaleY = sc }) {
        when (route) {
            Route.Home -> HomeScreen(m, navPad)
            Route.Movies -> BrowseGridScreen("Movies", "movie", m, navPad)
            Route.Series -> BrowseGridScreen("Series", "series", m, navPad)
            Route.Anime -> BrowseGridScreen("Anime", "anime", m, navPad)
            Route.MyList -> MyListScreen(m, navPad)
            Route.Search -> SearchScreen(m, navPad)
            Route.Settings -> app.movio.android.ui.SettingsScreen(m, navPad)
            is Route.Title -> TitleScreen(m, route.meta)
            is Route.SavedSeries -> app.movio.android.ui.SavedSeriesScreen(m, route.id)
            is Route.Play -> m.playModel?.let { app.movio.android.ui.PlayerScreen(m, it) }
        }
        }
        }
        } } }
        quick?.let { x -> app.movio.android.ui.QuickMenu(m, x) { quick = null } }
        if (m.welcome) app.movio.android.ui.WelcomeScreen(m)
        LaunchedEffect(Unit) { app.movio.android.data.Updater.autoCheck(ctx) }
        if (route !is Route.Play) app.movio.android.ui.UpdateCard()
        androidx.compose.runtime.CompositionLocalProvider(app.movio.android.ui.LocalBackdrop provides (if (app.movio.android.ui.Glass.on) backdrop else null)) {
            if (!m.welcome) app.movio.android.ui.Overlay.items.entries.toList().forEach { (_, c) -> Box(Modifier.fillMaxSize()) { c() } }
        }
        if (route !is Route.Home && route !is Route.Title && route !is Route.Play) androidx.compose.foundation.layout.Box(Modifier.fillMaxWidth().windowInsetsTopHeight(WindowInsets.statusBars).background(C.bg))
        if (!m.welcome && !tv && route !is Route.Title && route !is Route.SavedSeries && route !is Route.Search && route !is Route.Settings && route !is Route.Play) androidx.compose.runtime.CompositionLocalProvider(app.movio.android.ui.LocalBackdrop provides (if (app.movio.android.ui.Glass.on) backdrop else null)) { BottomNav(route, m::go, Modifier.align(Alignment.BottomCenter)) }
        if (splash) app.movio.android.ui.SplashScreen { splash = false }
    }
    }
}