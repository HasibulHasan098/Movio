package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.data.Updater

/** The update card at the lower right, as on the desktop: "Update available", then the download, then the installer. */
@Composable
fun UpdateCard() {
    val st = Updater.stage
    if (st == 0) return
    val ctx = LocalContext.current
    val (title, sub) = when (st) {
        1 -> "Update available" to "Movio ${Updater.tag} is ready to install."
        2 -> "Downloading update\u2026" to "${Updater.pct}%"
        3 -> "Installing update\u2026" to "Android will ask you to confirm."
        else -> "Update failed" to Updater.err
    }
    Box(Modifier.fillMaxSize()) { Column(
        Modifier.align(Alignment.BottomEnd).navigationBarsPadding().padding(16.dp).widthIn(max = 380.dp).clip(SquircleShape(26.dp)).background(C.surface).padding(horizontal = 22.dp, vertical = 18.dp),
    ) {
        Text(title, color = C.ink, fontSize = 16.sp, fontWeight = FontWeight.Bold)
        Text(sub, color = C.dim, fontSize = 14.sp, maxLines = 3, modifier = Modifier.padding(top = 4.dp))
        if (st == 2) Box(Modifier.padding(top = 12.dp).fillMaxWidth().height(4.dp).background(C.surface2)) { Box(Modifier.fillMaxWidth(Updater.pct / 100f).height(4.dp).background(C.accent)) }
        if (st == 1 || st == 4) Row(Modifier.padding(top = 14.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(Modifier.height(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).background(C.ink).clickable { Updater.start(ctx) }.padding(horizontal = 18.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(if (st == 4) "Retry" else "Update now", color = C.onInk, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
            }
            Row(Modifier.height(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).background(C.surface2).clickable { Updater.later() }.padding(horizontal = 18.dp), verticalAlignment = Alignment.CenterVertically) {
                Text("Later", color = C.ink, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
            }
        }
    } }
}
