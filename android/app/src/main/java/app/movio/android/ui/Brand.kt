package app.movio.android.ui

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.graphics.withSave
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Dp
import androidx.compose.foundation.layout.size
import org.json.JSONObject

/** Service logos the icon set does not have (Trakt, Simkl), drawn from the same vector paths the desktop uses. */
@Composable
fun BrandLogo(name: String, size: Dp, color: Color, modifier: Modifier = Modifier) {
    val ctx = LocalContext.current
    val paths = remember(name) {
        runCatching {
            val o = JSONObject(ctx.assets.open("brand.json").bufferedReader().use { it.readText() }).getJSONObject(name.lowercase())
            val a = o.getJSONArray("items")
            List(a.length()) { PathParser().parsePathString(a.getJSONObject(it).getString("d")).toPath() }
        }.getOrDefault(emptyList<Path>())
    }
    Canvas(modifier.size(size)) {
        val k = this.size.width / 24f
        drawContext.canvas.withSave { drawContext.canvas.scale(k, k); for (p in paths) drawContext.canvas.drawPath(p, androidx.compose.ui.graphics.Paint().also { it.color = color; it.isAntiAlias = true }) }
    }
}

/** The colour each service is known by. */
fun brandColor(name: String) = if (name.equals("Simkl", true)) Color(0xFF1F8FE0) else Color(0xFFED1C24)
