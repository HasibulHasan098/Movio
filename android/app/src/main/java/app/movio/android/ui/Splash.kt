package app.movio.android.ui

import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.R
import kotlinx.coroutines.delay

/** Phone launch screen: logo and wordmark on the app background, easing in, then fading out over the home page underneath. */
@Composable
fun SplashScreen(onDone: () -> Unit) {
    val fade = remember { Animatable(0f) }
    LaunchedEffect(Unit) {
        fade.animateTo(1f, Motion.springStandard)
        delay(900)
        fade.animateTo(0f, Motion.springStandard)
        onDone()
    }
    Box(
        Modifier.fillMaxSize().background(C.bg).graphicsLayer { alpha = fade.value },
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Image(
                painterResource(R.drawable.logo), "Movio",
                Modifier.size(112.dp).graphicsLayer {
                    val s = 0.92f + 0.08f * fade.value
                    scaleX = s; scaleY = s
                },
            )
            Spacer(Modifier.height(20.dp))
            Text("MOVIO", color = C.accent, fontSize = 32.sp, fontWeight = FontWeight.Black)
            Spacer(Modifier.height(28.dp))
            CircularProgressIndicator(color = C.accent, modifier = Modifier.size(28.dp), strokeWidth = 3.dp)
        }
    }
}
