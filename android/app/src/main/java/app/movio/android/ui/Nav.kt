package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.foundation.focusGroup
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.offset
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import com.kyant.backdrop.drawBackdrop
import com.kyant.backdrop.backdrops.layerBackdrop
import com.kyant.backdrop.effects.lens
import com.kyant.backdrop.effects.vibrancy
import kotlinx.coroutines.launch
import kotlin.math.roundToInt
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.Route
import com.icontree.animate.IconMode

private data class Tab(val label: String, val icon: String, val route: Route)

// the same five sections as the desktop app
private val tabs = listOf(
    Tab("Home", "home", Route.Home),
    Tab("Movies", "video-play", Route.Movies),
    Tab("Series", "monitor", Route.Series),
    Tab("Anime", "magic-star", Route.Anime),
    Tab("My List", "bookmark", Route.MyList),
)

/**
 * Floating bar like modern iOS: one slim capsule holds the tabs, the current tab sits in a Movio-red squircle tile, and
 * search is its own small squircle beside it. Duotone icons are used here only. Flat solid fills.
 */
@Composable
fun BottomNav(current: Route, onGo: (Route) -> Unit, modifier: Modifier = Modifier) {
    if (Glass.on) { GlassNav(current, onGo, modifier); return }
    Row(
        modifier.navigationBarsPadding().padding(horizontal = 12.dp, vertical = 8.dp).fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            Modifier.weight(1f).height(60.dp).glass(30.dp).padding(4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            tabs.forEach { t ->
                val on = t.route == current
                val bg by androidx.compose.animation.animateColorAsState(if (on) C.surface2 else C.surface, Motion.springColorSnappy, label = "tabBg")
                val fg by androidx.compose.animation.animateColorAsState(if (on) C.accent else C.dim, Motion.springColorSnappy, label = "tabFg")
                val iconPop by androidx.compose.animation.core.animateFloatAsState(if (on) 1.08f else 1f, Motion.springSnappy, label = "tabPop")
                val interaction = rememberInteraction()
                Column(
                    Modifier.weight(1f).height(52.dp).pressScale(interaction, 0.96f).clip(SquircleShape(26.dp))
                        .background(bg).clickable(interactionSource = interaction, indication = null) { onGo(t.route) },
                    horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
                ) {
                    Ico(t.icon, 24.dp, fg, duo = true, mode = IconMode.OnClick, onClick = { onGo(t.route) }, modifier = Modifier.graphicsLayer { scaleX = iconPop; scaleY = iconPop })
                    Text(t.label, color = if (on) C.ink else C.dim, fontSize = 10.sp, fontWeight = if (on) FontWeight.Bold else FontWeight.Medium, maxLines = 1)
                }
            }
        }
    }
}

/**
 * The glass bar: a glass lens rides under the current tab. Hold it and it swells and bends the icons around it; drag it along the bar and
 * it follows your finger, then settles on the nearest tab and opens it.
 */
@Composable
private fun GlassNav(current: Route, onGo: (Route) -> Unit, modifier: Modifier) {
    val index = tabs.indexOfFirst { it.route == current }.coerceAtLeast(0)
    val density = androidx.compose.ui.platform.LocalDensity.current
    val backdrop = LocalBackdrop.current
    val tabsLayer = com.kyant.backdrop.backdrops.rememberLayerBackdrop()
    val pos = remember { androidx.compose.animation.core.Animatable(index.toFloat()) }
    var held by remember { androidx.compose.runtime.mutableStateOf(false) }
    var dragging by remember { androidx.compose.runtime.mutableStateOf(false) }
    val grow by androidx.compose.animation.core.animateFloatAsState(if (held) 1.34f else 1f, androidx.compose.animation.core.spring(0.5f, 540f), label = "lens")
    androidx.compose.runtime.LaunchedEffect(index) { if (!dragging) pos.animateTo(index.toFloat(), androidx.compose.animation.core.spring(0.65f, 480f)) }
    Box(modifier.navigationBarsPadding().padding(horizontal = 12.dp, vertical = 8.dp).fillMaxWidth().height(64.dp)) {
        // the bar itself is a sibling, so the lens above it is not clipped by the bar and can pop out past its edges
        Box(Modifier.matchParentSize().glass(32.dp, full = true))
        androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxWidth().height(64.dp).padding(4.dp)) {
            val tabW = with(density) { maxWidth.toPx() } / tabs.size
            val scope = androidx.compose.runtime.rememberCoroutineScope()
            val spring = androidx.compose.animation.core.spring<Float>(0.6f, 550f)
            // Touch anywhere on the bar: the glass pops up under the finger at once. Slide and it follows; let go and it settles on the nearest tab and opens it. A plain tap just opens that tab.
            Box(Modifier.matchParentSize().pointerInput(tabW, index) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    held = true
                    var moved = false
                    val toTab = { x: Float -> ((x / tabW) - 0.5f).coerceIn(0f, (tabs.size - 1).toFloat()) }
                    drag(down.id) { c ->
                        if (!moved && kotlin.math.abs(c.position.x - down.position.x) > viewConfiguration.touchSlop) { moved = true; dragging = true; scope.launch { pos.animateTo(toTab(c.position.x), spring) } }
                        else if (moved) scope.launch { pos.snapTo(toTab(c.position.x)) }
                        if (moved) c.consume()
                    }
                    held = false
                    val t = if (moved) pos.value.roundToInt().coerceIn(0, tabs.size - 1) else (down.position.x / tabW).toInt().coerceIn(0, tabs.size - 1)
                    scope.launch { pos.animateTo(t.toFloat(), spring); dragging = false; if (t != index) onGo(tabs[t].route) }
                }
            })
            // a hidden copy of the tabs, recorded so the lens can magnify the icons under it
            Row(Modifier.fillMaxWidth().height(56.dp).graphicsLayer { alpha = 0f }.layerBackdrop(tabsLayer), verticalAlignment = Alignment.CenterVertically) {
                tabs.forEachIndexed { i, t ->
                    val near = kotlin.math.abs(pos.value - i) < 0.5f
                    val nearF = (1f - kotlin.math.abs(pos.value - i)).coerceIn(0f, 1f)
                    val pop = 1f + 0.3f * nearF
                    Column(Modifier.weight(1f).height(56.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center) {
                        Ico(t.icon, 24.dp, androidx.compose.ui.graphics.lerp(C.dim, C.accent, nearF), duo = true, modifier = Modifier.graphicsLayer { scaleX = pop; scaleY = pop })
                        Text(t.label, color = androidx.compose.ui.graphics.lerp(C.dim, C.ink, nearF), fontSize = 10.sp, fontWeight = if (near) FontWeight.Bold else FontWeight.Medium, maxLines = 1)
                    }
                }
            }
            // the lens
            val lensShape = androidx.compose.foundation.shape.RoundedCornerShape(28.dp)
            Box(
                Modifier.offset { androidx.compose.ui.unit.IntOffset((pos.value * tabW).toInt(), 0) }
                    .width(with(density) { tabW.toDp() }).height(56.dp)
                    .graphicsLayer { scaleX = grow; scaleY = grow }
                    .let { m ->
                        if (backdrop != null) m.drawBackdrop(
                            backdrop = com.kyant.backdrop.backdrops.rememberCombinedBackdrop(backdrop, tabsLayer), shape = { lensShape },
                            effects = {
                                val p = ((grow - 1f) / 0.45f).coerceIn(0f, 1f)
                                vibrancy()
                                lens((10f + 14f * p).dp.toPx(), (16f + 26f * p).dp.toPx(), chromaticAberration = p > 0.3f)
                            },
                            onDrawSurface = { drawRect(Color.White.copy(alpha = if (held) 0.03f else 0.12f)) },
                        ) else m.clip(lensShape).background(Color.White.copy(alpha = 0.16f))
                    }
            )
            Row(Modifier.fillMaxWidth().height(56.dp), verticalAlignment = Alignment.CenterVertically) {
                tabs.forEachIndexed { i, t ->
                    val near = kotlin.math.abs(pos.value - i) < 0.5f
                    val nearF = (1f - kotlin.math.abs(pos.value - i)).coerceIn(0f, 1f)
                    val pop = 1f + 0.3f * nearF
                    Column(
                        Modifier.weight(1f).height(56.dp),
                        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
                    ) {
                        Ico(t.icon, 24.dp, androidx.compose.ui.graphics.lerp(C.dim, C.accent, nearF), duo = true, modifier = Modifier.graphicsLayer { scaleX = pop; scaleY = pop })
                        Text(t.label, color = androidx.compose.ui.graphics.lerp(C.dim, C.ink, nearF), fontSize = 10.sp, fontWeight = if (near) FontWeight.Bold else FontWeight.Medium, maxLines = 1)
                    }
                }
            }
        }
    }
}

/** The side rail for a television or a phone on its side: the logo, then every section as an icon and a name that a remote can walk down. */
@Composable
fun SideNav(current: Route, onGo: (Route) -> Unit, modifier: Modifier = Modifier, focus: androidx.compose.ui.focus.FocusRequester? = null, onFocus: (Boolean) -> Unit = {}) {
    val items = listOf(Tab("Search", "search-normal", Route.Search)) + tabs + Tab("Settings", "setting-2", Route.Settings)
    Column(
        modifier.fillMaxHeight().width(RAIL).background(C.surface).statusBarsPadding().navigationBarsPadding().padding(horizontal = 12.dp, vertical = 16.dp)
            .onFocusChanged { onFocus(it.hasFocus) }.focusGroup(),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Row(Modifier.padding(start = 6.dp, bottom = 14.dp), verticalAlignment = Alignment.CenterVertically) {
            androidx.compose.foundation.Image(androidx.compose.ui.res.painterResource(app.movio.android.R.drawable.logo), "Movio", Modifier.size(34.dp))
            Text("MOVIO", color = C.accent, fontSize = 20.sp, fontWeight = FontWeight.Black, modifier = Modifier.padding(start = 8.dp))
        }
        for (t in items) {
            val on = t.route == current
            val pop by androidx.compose.animation.core.animateFloatAsState(if (on) 1.06f else 1f, Motion.springSnappy, label = "railPop")
            Row(
                Modifier.fillMaxWidth().height(48.dp).then(if (on && focus != null) Modifier.focusRequester(focus) else Modifier).focusRing(24.dp).clip(SquircleShape(24.dp)).background(if (on) C.surface2 else Color.Transparent).clickable { onGo(t.route) }.padding(horizontal = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Ico(t.icon, 24.dp, if (on) C.accent else C.dim, duo = true, modifier = Modifier.graphicsLayer { scaleX = pop; scaleY = pop })
                Text(t.label, color = if (on) C.ink else C.dim, fontSize = 15.sp, fontWeight = if (on) FontWeight.Bold else FontWeight.Medium, maxLines = 1, modifier = Modifier.padding(start = 12.dp))
            }
        }
    }
}
