package app.movio.android.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.icontree.animate.Icon
import com.icontree.animate.IconMode
import com.icontree.animate.IconType

/** IconTree icon, one colour. Outline everywhere; duotone only for the bottom navigation.
 *  Still by default. With [IconMode.OnClick] the library plays the icon's animation and calls
 *  [onClick] on the same tap (its own handler consumes the glyph, so a parent clickable around
 *  it would never fire — the action belongs here, per the library's skill doc). */
@Composable
fun Ico(id: String, size: Dp = 24.dp, tint: Color = C.ink, modifier: Modifier = Modifier, duo: Boolean = false, mode: IconMode = IconMode.Static, onClick: (() -> Unit)? = null) {
    Icon(id = id, modifier = modifier, size = size, color = tint, mode = mode, onClick = onClick, type = if (duo) IconType.Duotone else IconType.Outline)
}

/** A round icon button whose glyph animates on tap while the action runs at the same moment.
 *  The caller supplies the button's look and size (glass fill); the icon's own tap box is stretched
 *  to [box] so taps on the glyph animate and act through the library handler. The outer box keeps
 *  a plain clickable for taps on the button's ring (and TV D-pad focus) — the glyph handler
 *  consumes glyph taps, so exactly one handler fires per tap. */
@Composable
fun TapIco(id: String, iconSize: Dp = 24.dp, tint: Color = C.ink, modifier: Modifier = Modifier, box: Dp = 44.dp, onClick: () -> Unit) {
    Box(modifier.clickable(onClick = onClick), contentAlignment = Alignment.Center) {
        Ico(id, iconSize, tint, modifier = Modifier.size(box), mode = IconMode.OnClick, onClick = onClick)
    }
}
