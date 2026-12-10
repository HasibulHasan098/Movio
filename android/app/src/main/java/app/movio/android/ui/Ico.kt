package app.movio.android.ui

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.icontree.animate.Icon
import com.icontree.animate.IconMode
import com.icontree.animate.IconType

/** IconTree icon, one colour, drawn still. Outline everywhere; duotone only for the bottom navigation. */
@Composable
fun Ico(id: String, size: Dp = 24.dp, tint: Color = C.ink, modifier: Modifier = Modifier, duo: Boolean = false) {
    Icon(id = id, modifier = modifier, size = size, color = tint, mode = IconMode.Static, type = if (duo) IconType.Duotone else IconType.Outline)
}