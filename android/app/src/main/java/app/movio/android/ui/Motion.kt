package app.movio.android.ui

import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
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
 * The app's one motion language: real springs (velocity-aware and interruptible, so a
 * retargeted animation keeps its momentum instead of stopping dead) tuned per job.
 *
 * Values follow Material's expressive motion scheme (developer.android.com "Customize
 * animations" + m3 motion): spatial springs overshoot and bounce into place (default
 * damping 0.8 / stiffness 380, fast 0.6 / 800), effects springs (colour, alpha) never
 * bounce (damping 1). Material3 1.3 has no MotionScheme token API, so the tokens live here.
 */
object Motion {
    /** Page entrance / directional slide: a full-screen spatial spring that settles with a visible overshoot. */
    val springPage: FiniteAnimationSpec<Float> = spring(stiffness = 300f, dampingRatio = 0.8f)
    /** Everyday spatial state changes (Material expressive "default spatial"). */
    val springStandard: FiniteAnimationSpec<Float> = spring(dampingRatio = 0.8f, stiffness = 380f)
    /** Small fast spatial moves: focus swell, trailing-icon pops (Material expressive "fast spatial"). */
    val springSnappy: FiniteAnimationSpec<Float> = spring(dampingRatio = 0.65f, stiffness = 700f)
    /** Presses and emphasis: strongly under-damped, so release visibly wobbles past rest and settles. */
    val springBouncy: FiniteAnimationSpec<Float> = spring(dampingRatio = 0.45f, stiffness = 520f)
    /** List/grid item placement while rows arrive or reorder. */
    val springLayout: FiniteAnimationSpec<Float> = spring(dampingRatio = 0.75f, stiffness = 340f)
    /** Lazy-list placement is offset-based, so it needs the IntOffset flavour of the same spring. */
    val springLayoutOffset: FiniteAnimationSpec<IntOffset> = spring(dampingRatio = 0.75f, stiffness = 340f)
    /** Colour version of the effects spec: critically damped, never overshoots. */
    val springColorSnappy: androidx.compose.animation.core.AnimationSpec<Color> = spring(dampingRatio = 1f, stiffness = 900f)
    val easeOut = CubicBezierEasing(0.2f, 0f, 0f, 1f)
}

/** Scales with a spring while pressed, so taps feel like pushing a real surface. Pair with a clickable sharing [interaction]. */
fun Modifier.pressScale(interaction: MutableInteractionSource, pressedScale: Float = 0.95f): Modifier = composed {
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) pressedScale else 1f, Motion.springBouncy, label = "pressScale")
    graphicsLayer { scaleX = scale; scaleY = scale }
}

@Composable
fun rememberInteraction(): MutableInteractionSource = remember { MutableInteractionSource() }
