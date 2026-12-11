package app.movio.android.ui

import android.content.res.Configuration
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * The big-screen layout: on a television, and on a phone or tablet turned on its side. It swaps the bottom bar for a side rail,
 * widens the grids and the shelves, and gives everything a focus ring so a remote (or a keyboard) can drive it.
 */
@Composable
fun isTv(): Boolean {
    val c = LocalConfiguration.current
    return (c.uiMode and Configuration.UI_MODE_TYPE_MASK) == Configuration.UI_MODE_TYPE_TELEVISION || c.orientation == Configuration.ORIENTATION_LANDSCAPE
}

@Composable
fun gridCells(): GridCells = if (isTv()) GridCells.Adaptive(150.dp) else GridCells.Fixed(3)

/** The scale to widen posters and cards by on the big screen. */
@Composable
fun tvScale(): Float = if (isTv()) 1.35f else 1f

val RAIL = 188.dp

/** A white ring and a small swell on whatever the remote is pointing at. Put it before `.clickable`. */
@Composable
fun Modifier.focusRing(radius: Dp = 16.dp): Modifier {
    // a touch phone held upright has no focus to show; skipping the ring saves a state, an animation and a layer on every poster, card and button
    if (!isTv()) return this
    var f by remember { mutableStateOf(false) }
    val s by animateFloatAsState(if (f) 1.05f else 1f, Motion.springSnappy, label = "focus")
    return this.onFocusChanged { f = it.hasFocus }
        .graphicsLayer { scaleX = s; scaleY = s }
        .then(if (f) Modifier.border(3.dp, Color.White, RoundedCornerShape(radius)) else Modifier)
}
