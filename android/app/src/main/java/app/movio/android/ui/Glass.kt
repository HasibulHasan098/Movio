package app.movio.android.ui

import android.os.Build
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.sp
import androidx.compose.ui.graphics.lerp
import kotlin.math.roundToInt
import androidx.compose.foundation.border
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.kyant.backdrop.backdrops.LayerBackdrop
import com.kyant.backdrop.drawBackdrop
import com.kyant.backdrop.effects.blur
import com.kyant.backdrop.effects.lens
import com.kyant.backdrop.effects.vibrancy

/**
 * Liquid glass (Settings > Appearance), drawn with Kyant0's Backdrop library. Real glass needs Android 13 for the lens effect and
 * a phone that can keep up, so it is off until the person turns it on.
 */
object Glass {
    /** Lens refraction uses a RuntimeShader: Android 13 and newer. */
    val supported get() = !tv && Build.VERSION.SDK_INT >= 33
    /** A real television: glass is off for good there (costly to redraw, and not worth it on a big screen). Set once at start. */
    var tv = false
    private var onRaw by mutableStateOf(false)
    private var playerRaw by mutableStateOf(false)
    /** Glass in the app screens. */
    var on: Boolean
        get() = onRaw && !tv
        set(v) { onRaw = v }
    /** Glass in the player (its controls and panels). Chosen separately. */
    var player: Boolean
        get() = playerRaw && !tv
        set(v) { playerRaw = v }
}

/** True inside the player screen, so glass there follows its own setting. */
val LocalInPlayer = compositionLocalOf { false }

/** Whether glass is on for the screen being drawn: the player has its own switch. */
@Composable
fun glassOn(): Boolean = if (LocalInPlayer.current) Glass.player else Glass.on

/** The picture of the page behind the floating controls. Only set outside the layer it records (a surface cannot read its own page). */
val LocalBackdrop = compositionLocalOf<LayerBackdrop?> { null }

/** A layer holding only the plain page colour, recorded beside (not around) the page. Controls inside the page use it so they still get the real glass class without reading themselves. */
val LocalFlatBackdrop = compositionLocalOf<LayerBackdrop?> { null }

/**
 * The surface of a card, button or bar. Glass off: the flat squircle it always was. Glass on and a backdrop in reach: the page behind is
 * blurred, tinted and refracted through a lens. Glass on inside the page itself: frosted glass with a bright edge.
 */
@Composable
fun Modifier.glass(radius: Dp, tint: Color = C.surface, strength: Float = 1f, light: Float = 0f, full: Boolean = false): Modifier = this.focusRing(radius).glassCore(radius, tint, strength, light, full)

@Composable
private fun Modifier.glassCore(radius: Dp, tint: Color, strength: Float, light: Float, full: Boolean): Modifier {
    if (!glassOn()) return this.clip(SquircleShape(radius)).background(tint)
    val bd = LocalBackdrop.current ?: LocalFlatBackdrop.current
    val shape = RoundedCornerShape(radius)
    if (bd == null) {
        return this.clip(shape).background(Color.White.copy(alpha = if (full) 0.09f else 0.02f + light * 0.6f))
            .border(1.dp, Brush.linearGradient(listOf(Color.White.copy(alpha = 0.34f), Color.White.copy(alpha = 0.04f), Color.White.copy(alpha = 0.16f))), shape)
    }
    return this.drawBackdrop(
        backdrop = bd,
        shape = { shape },
        highlight = { com.kyant.backdrop.highlight.Highlight.Default },
        effects = {
            // full (the nav bar background only): blur, tint and lens. Everything else: the lens alone, no blur and no fill
            if (full) { vibrancy(); blur(10f.dp.toPx()) }
            lens(minOf(radius.toPx() * 0.7f, 16f.dp.toPx()), minOf(radius.toPx() * 1.4f, 32f.dp.toPx()), chromaticAberration = true)
        },
        onDrawSurface = { if (full) drawRect(Color(0xFF121212).copy(alpha = 0.34f * strength)); if (light > 0f) drawRect(Color.White.copy(alpha = light * 0.6f)) },
    )
}

private fun edge() = Brush.linearGradient(listOf(Color.White.copy(alpha = 0.55f), Color.White.copy(alpha = 0.08f), Color.White.copy(alpha = 0.3f)))

/** The switch in glass mode: a frosted track, and a glass knob that grows while it is held and can be dragged. */
@Composable
fun GlassToggle(on: Boolean, onChange: (Boolean) -> Unit) {
    val haptic = LocalHapticFeedback.current
    val trackW = 64.dp; val travel = with(LocalDensity.current) { 20.dp.toPx() }
    var pressed by remember { mutableStateOf(false) }
    var drag by remember { mutableStateOf<Float?>(null) }
    val frac by animateFloatAsState(drag ?: if (on) 1f else 0f, spring(dampingRatio = 0.62f, stiffness = 520f), label = "glassKnob")
    val grow by animateFloatAsState(if (pressed) 1.2f else 1f, spring(dampingRatio = 0.55f, stiffness = 600f), label = "glassGrow")
    val track = RoundedCornerShape(16.dp)
    Box(Modifier.size(width = trackW + 6.dp, height = 48.dp), contentAlignment = Alignment.Center) {
        Box(
            Modifier.size(trackW, 32.dp).clip(track)
                .background(lerp(Color.White.copy(alpha = 0.14f), Color(0xFF34C759).copy(alpha = 0.86f), frac))
                .border(1.dp, edge(), track)
                .pointerInput(on) { detectTapGestures(onPress = { pressed = true; tryAwaitRelease(); pressed = false }, onTap = { runCatching { haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove) }; onChange(!on) }) }
                .pointerInput(on) {
                    detectHorizontalDragGestures(
                        onDragStart = { pressed = true; drag = if (on) 1f else 0f },
                        onDragEnd = { val v = drag ?: 0f; drag = null; pressed = false; if ((v > 0.5f) != on) { runCatching { haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove) }; onChange(v > 0.5f) } },
                        onDragCancel = { drag = null; pressed = false },
                        onHorizontalDrag = { _, d -> drag = ((drag ?: 0f) + d / travel).coerceIn(0f, 1f) },
                    )
                },
            contentAlignment = Alignment.CenterStart,
        ) {
            Box(
                Modifier.padding(start = 2.dp).graphicsLayer { translationX = frac * travel; scaleX = grow; scaleY = grow }.size(40.dp, 28.dp)
                    .clip(RoundedCornerShape(14.dp)).background(Color.White.copy(alpha = if (pressed) 0.78f else 0.95f)).border(1.dp, Color.White.copy(alpha = 0.6f), RoundedCornerShape(14.dp)),
            )
        }
    }
}

/** A button face: a solid colour with glass off; tinted glass with glass on (the chosen or main one is brighter). */
@Composable
fun Modifier.glassBtn(radius: Dp, solid: Color, bright: Boolean = false): Modifier =
    if (!glassOn()) this.focusRing(radius).clip(SquircleShape(radius)).background(solid) else this.glass(radius, strength = 0.7f, light = if (bright) 0.22f else 0.04f)

/** Text and icons that sat black on a white button are white on a glass one. */
val Glass.onWhite: Color get() = if (on) Color.White else Color.Black
val Glass.onInk: Color get() = if (on) Color.White else C.onInk

/**
 * Controls that float over the page (top bar, back button). With glass on they are drawn by Root, outside the recorded page, so they get the
 * real backdrop and bend the posters under them. With glass off they stay where they are.
 */
object Overlay { val items = androidx.compose.runtime.mutableStateMapOf<String, @Composable androidx.compose.foundation.layout.BoxScope.() -> Unit>() }

@Composable
fun GlassOverlay(key: String, content: @Composable androidx.compose.foundation.layout.BoxScope.() -> Unit) {
    if (!Glass.on) { Box(Modifier.fillMaxSize(), content = content); return }
    androidx.compose.runtime.SideEffect { Overlay.items[key] = content }
    androidx.compose.runtime.DisposableEffect(key) { onDispose { Overlay.items.remove(key) } }
}

/** An icon button: plain when glass is off, a lens over whatever is behind it when glass is on. */
@Composable
fun Modifier.glassIcon(radius: Dp): Modifier = if (glassOn()) this.glass(radius) else this.focusRing(radius).clip(SquircleShape(radius))

/** A control face: its old flat fill with glass off; the lens alone (no fill) with glass on. */
@Composable
fun Modifier.glassOr(radius: Dp, fill: Color): Modifier = if (glassOn()) this.glass(radius) else this.focusRing(radius).clip(SquircleShape(radius)).background(fill)
