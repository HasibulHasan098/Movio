package app.movio.android.ui

import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.IntOffset

/**
 * Restrained motion tokens: critically damped / subtle curves so transitions stay crisp
 * and responsive without sluggish overshoots or bouncy wobble.
 */
object Motion {
    val easeOut = CubicBezierEasing(0.2f, 0f, 0f, 1f)
    /** Fast cross-fade for pages, overlays and status changes. */
    val fadeFast: FiniteAnimationSpec<Float> = tween(140, easing = easeOut)
    /** Page entrance / directional slide: short, crisp, no overshoot. */
    val springPage: FiniteAnimationSpec<Float> = tween(150, easing = easeOut)
    /** Everyday spatial state changes: critically damped, no bounce. */
    val springStandard: FiniteAnimationSpec<Float> = spring(dampingRatio = 1f, stiffness = 750f)
    /** Small fast spatial moves: focus swell, icon emphasis. */
    val springSnappy: FiniteAnimationSpec<Float> = spring(dampingRatio = 1f, stiffness = 950f)
    /** Subtle tactile press feedback without jelly wobble. */
    val springBouncy: FiniteAnimationSpec<Float> = spring(dampingRatio = 0.85f, stiffness = 800f)
    /** List/grid item placement while rows arrive or reorder. */
    val springLayout: FiniteAnimationSpec<Float> = spring(dampingRatio = 1f, stiffness = 650f)
    /** Lazy-list placement is offset-based, so it needs the IntOffset flavour of the same spec. */
    val springLayoutOffset: FiniteAnimationSpec<IntOffset> = spring(dampingRatio = 1f, stiffness = 650f)
    /** Colour version of the effects spec: critically damped, never overshoots. */
    val springColorSnappy: androidx.compose.animation.core.AnimationSpec<Color> = spring(dampingRatio = 1f, stiffness = 900f)
}

/** Subtle scale while pressed on touch devices; skipped on TV where D-pad focus highlights the target. */
fun Modifier.pressScale(interaction: MutableInteractionSource, pressedScale: Float = 0.96f): Modifier = composed {
    if (isTv()) return@composed this
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) pressedScale else 1f, Motion.springBouncy, label = "pressScale")
    graphicsLayer { scaleX = scale; scaleY = scale }
}

@Composable
fun rememberInteraction(): MutableInteractionSource = remember { MutableInteractionSource() }
