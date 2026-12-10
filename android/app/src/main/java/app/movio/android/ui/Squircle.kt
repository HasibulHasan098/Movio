package app.movio.android.ui

import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.sign
import kotlin.math.sin

/**
 * PLAINspoken corner: a continuous superellipse (CSS superellipse(1.5), exponent 2^1.5) instead of a plain arc.
 * Pass half the component's height for capsules and buttons.
 */
class SquircleShape(private val radius: Dp) : Shape {
    // equal radii are equal shapes (so a modifier built again on recomposition is not seen as a change), and an outline is built once per size
    override fun equals(other: Any?) = other is SquircleShape && other.radius == radius
    override fun hashCode() = radius.hashCode()
    private var lastKey = 0L
    private var lastOutline: Outline? = null

    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline {
        val r = min(with(density) { radius.toPx() }, min(size.width, size.height) / 2f)
        val key = (size.width.toRawBits().toLong() shl 32) xor size.height.toRawBits().toLong() xor (r.toRawBits().toLong() * 31)
        lastOutline?.let { if (key == lastKey) return it }
        val n = 2.0.pow(1.5)
        val p = Path()
        val steps = 14
        fun corner(cx: Float, cy: Float, startDeg: Double) {
            for (i in 0..steps) {
                val a = Math.toRadians(startDeg + 90.0 * i / steps)
                val c = cos(a); val s = sin(a)
                val x = cx + r * (sign(c) * abs(c).pow(2.0 / n)).toFloat()
                val y = cy + r * (sign(s) * abs(s).pow(2.0 / n)).toFloat()
                if (p.isEmpty) p.moveTo(x, y) else p.lineTo(x, y)
            }
        }
        corner(size.width - r, size.height - r, 0.0)
        corner(r, size.height - r, 90.0)
        corner(r, r, 180.0)
        corner(size.width - r, r, 270.0)
        p.close()
        return Outline.Generic(p).also { lastKey = key; lastOutline = it }
    }
}