package app.movio.android.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

/** The desktop app's palette (neutral near-black, Netflix red), flat solid fills, PLAINspoken shapes. */
object C {
    val bg = Color(0xFF0A0A0A)
    val surface = Color(0xFF171717)
    val surface2 = Color(0xFF262626)
    val ink = Color(0xFFFFFFFF)
    val dim = Color(0xFFA3A3A3)
    val onInk = Color(0xFF0A0A0A)
    val accent = Color(0xFFE50914)   // Movio's primary colour
    val s3 = Color(0xFF404040)
}

@Composable
fun MovioTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = darkColorScheme(
            primary = C.ink, onPrimary = C.onInk, background = C.bg, surface = C.surface,
            onBackground = C.ink, onSurface = C.ink,
        ),
        content = content,
    )
}