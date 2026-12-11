package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.movio.android.data.Updater

/** The update pop-up, centred on a dimmed screen: "Update available", then the download, then the installer. */
@Composable
fun UpdateCard() {
    val st = Updater.stage
    if (st == 0) return
    val ctx = LocalContext.current
    val btnFocus = remember { FocusRequester() }
    LaunchedEffect(st) { if (st == 1 || st == 4) { kotlinx.coroutines.delay(50); runCatching { btnFocus.requestFocus() } } }
    val (title, sub) = when (st) {
        1 -> "Update available" to "Movio ${Updater.tag} is ready to install."
        2 -> "Downloading update\u2026" to "${Updater.pct}%"
        3 -> "Installing update\u2026" to "Android will ask you to confirm."
        else -> "Update failed" to Updater.err
    }
    Dialog(
        onDismissRequest = { if (st == 1 || st == 4) Updater.later() },
        properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false),
    ) {
        Box(
            Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.6f)),
            contentAlignment = Alignment.Center,
        ) {
            Column(
                Modifier.padding(24.dp).widthIn(max = 340.dp).clip(SquircleShape(30.dp)).background(C.surface).padding(horizontal = 26.dp, vertical = 24.dp).focusGroup(),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(title, color = C.ink, fontSize = 20.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
                Text(sub, color = C.dim, fontSize = 15.sp, maxLines = 3, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 6.dp))
                if (st == 2) Box(Modifier.padding(top = 16.dp).fillMaxWidth().height(4.dp).background(C.surface2)) { Box(Modifier.fillMaxWidth(Updater.pct / 100f).height(4.dp).background(C.accent)) }
                if (st == 1 || st == 4) Row(Modifier.padding(top = 20.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(Modifier.height(44.dp).focusRequester(btnFocus).focusRing(22.dp).clip(SquircleShape(22.dp)).background(C.ink).clickable { Updater.start(ctx) }.padding(horizontal = 22.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text(if (st == 4) "Retry" else "Update now", color = C.onInk, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                    }
                    Row(Modifier.height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(C.surface2).clickable { Updater.later() }.padding(horizontal = 22.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text("Later", color = C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                    }
                }
            }
        }
    }
}
