package app.movio.android.ui

import android.content.res.Configuration
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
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

/**
 * High-contrast selection ring and gentle swell for whatever the remote is pointing at.
 * Draws a crisp white outer ring separated from the target by a dark gap so the selection
 * box stays unmistakable even on solid white buttons. Put it before `.clickable`.
 */
@Composable
fun Modifier.focusRing(radius: Dp = 16.dp): Modifier {
    // a touch phone held upright has no focus to show; skipping the ring saves a state, an animation and a layer on every poster, card and button
    if (!isTv()) return this
    var f by remember { mutableStateOf(false) }
    val s by animateFloatAsState(if (f) 1.035f else 1f, Motion.springSnappy, label = "focus")
    return this.onFocusChanged { f = it.hasFocus }
        .graphicsLayer { scaleX = s; scaleY = s }
        .drawWithContent {
            drawContent()
            if (f) {
                val r = radius.toPx()
                val outer = 2.5.dp.toPx()
                val gap = 1.75.dp.toPx()
                drawRoundRect(
                    color = C.bg,
                    topLeft = Offset(outer + gap / 2f, outer + gap / 2f),
                    size = Size((size.width - outer * 2f - gap).coerceAtLeast(0f), (size.height - outer * 2f - gap).coerceAtLeast(0f)),
                    cornerRadius = CornerRadius((r - outer).coerceAtLeast(0f), (r - outer).coerceAtLeast(0f)),
                    style = Stroke(width = gap),
                )
                drawRoundRect(
                    color = Color.White,
                    topLeft = Offset(outer / 2f, outer / 2f),
                    size = Size((size.width - outer).coerceAtLeast(0f), (size.height - outer).coerceAtLeast(0f)),
                    cornerRadius = CornerRadius((r - outer / 2f).coerceAtLeast(0f), (r - outer / 2f).coerceAtLeast(0f)),
                    style = Stroke(width = outer),
                )
            }
        }
}
