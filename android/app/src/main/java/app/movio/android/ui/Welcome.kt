package app.movio.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.movio.android.AppModel
import app.movio.android.GENRES
import app.movio.android.data.Countries
import app.movio.android.data.Profiles

@Composable
private fun Chip(text: String, on: Boolean, onClick: () -> Unit) {
    Box(Modifier.height(40.dp).focusRing(20.dp).clip(SquircleShape(20.dp)).background(if (on) C.ink else C.surface).clickable(onClick = onClick).padding(horizontal = 18.dp), contentAlignment = Alignment.Center) {
        Text(text, color = if (on) C.onInk else C.ink, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
    }
}

@Composable
private fun Big(text: String, primary: Boolean = true, onClick: () -> Unit) {
    Box(Modifier.height(44.dp).focusRing(22.dp).clip(SquircleShape(22.dp)).background(if (primary) C.ink else C.surface2).clickable(onClick = onClick).padding(horizontal = 28.dp), contentAlignment = Alignment.Center) {
        Text(text, color = if (primary) C.onInk else C.ink, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
    }
}

/** The first-run welcome: a name, the kinds of titles and genres, optionally the countries; then Home gets its "Picked for you" rows. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun WelcomeScreen(m: AppModel) {
    val t0 = remember { Profiles.taste() }
    var step by remember { mutableIntStateOf(if (m.welcomeEdit) 1 else 0) }
    var name by remember { mutableStateOf(t0.name) }
    var kinds by remember { mutableStateOf(t0.kinds.toSet()) }
    var likes by remember { mutableStateOf(t0.likes.toSet()) }
    var langs by remember { mutableStateOf(t0.langs.toSet()) }
    var query by remember { mutableStateOf("") }
    val who = name.trim().ifEmpty { "there" }
    fun taste() = Profiles.Taste(name.trim(), GENRES.filter { it in likes }, listOf("Movies", "Series", "Anime").filter { it in kinds }, Countries.all.map { it.first }.filter { it in langs }, true)
    LaunchedEffect(step) { if (step == 3) { kotlinx.coroutines.delay(1800); m.finishWelcome(taste()); m.message = "You\u2019re all set, $who!" } }

    Box(Modifier.fillMaxSize().background(C.bg).clickable(enabled = false) {}) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().verticalScroll(rememberScrollState()).padding(horizontal = 24.dp, vertical = 20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            if (step < 3) Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                Text("Skip", color = C.dim, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.focusRing(14.dp).clip(SquircleShape(14.dp)).clickable { m.finishWelcome(Profiles.Taste(name.trim().ifEmpty { t0.name }, emptyList(), emptyList(), emptyList(), true)) }.padding(horizontal = 12.dp, vertical = 8.dp))
            }
            Column(Modifier.widthIn(max = 560.dp).fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                when (step) {
                    0 -> {
                        Text("Welcome to Movio", color = C.accent, fontSize = 15.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 56.dp))
                        Text("What\u2019s your name?", color = C.dim, fontSize = 24.sp, modifier = Modifier.padding(top = 10.dp, bottom = 22.dp))
                        Box(Modifier.fillMaxWidth().height(52.dp).clip(SquircleShape(26.dp)).background(C.surface).padding(horizontal = 22.dp), contentAlignment = Alignment.CenterStart) {
                            if (name.isEmpty()) Text("Enter your name", color = C.dim, fontSize = 18.sp)
                            BasicTextField(name, { name = it.take(24) }, Modifier.fillMaxWidth(), singleLine = true, textStyle = TextStyle(color = C.ink, fontSize = 18.sp), cursorBrush = SolidColor(C.accent), keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next))
                        }
                        Box(Modifier.padding(top = 28.dp)) { Big("Next") { if (name.isBlank()) m.message = "Enter your name first" else step = 1 } }
                    }
                    1 -> {
                        Text("Nice to meet you, $who.", color = C.dim, fontSize = 17.sp, modifier = Modifier.padding(top = 24.dp))
                        Text("What do you like to watch?", color = C.ink, fontSize = 28.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 6.dp, bottom = 18.dp))
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            for (k in listOf("Movies", "Series", "Anime")) Chip(k, k in kinds) { kinds = if (k in kinds) kinds - k else kinds + k }
                        }
                        Text("Choose your genres" + if (likes.isNotEmpty()) " (${likes.size} picked)" else "", color = C.dim, fontSize = 18.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(top = 26.dp, bottom = 12.dp))
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            for (g in GENRES.filter { it != "All" }) Chip(g, g in likes) { likes = if (g in likes) likes - g else likes + g }
                        }
                        Row(Modifier.padding(top = 28.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            if (!m.welcomeEdit) Big("Back", false) { step = 0 }
                            Big("Next") { if (likes.isEmpty()) m.message = "Pick at least one genre" else step = 2 }
                        }
                    }
                    2 -> {
                        val shown = Countries.all.filter { query.isBlank() || it.second.contains(query.trim(), true) || it.first == query.trim().lowercase() }
                        Text("Almost there, $who.", color = C.dim, fontSize = 17.sp, modifier = Modifier.padding(top = 24.dp))
                        Text("Which countries\u2019 movies do you like?", color = C.ink, fontSize = 28.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 6.dp, bottom = 8.dp))
                        Text(if (langs.isEmpty()) "Optional. Pick a few, or skip to see everything." else "${langs.size} picked. You can search for more.", color = C.dim, fontSize = 14.sp, modifier = Modifier.padding(bottom = 14.dp))
                        Box(Modifier.fillMaxWidth().height(46.dp).clip(SquircleShape(23.dp)).background(C.surface).padding(horizontal = 18.dp), contentAlignment = Alignment.CenterStart) {
                            if (query.isEmpty()) Text("Search countries", color = C.dim, fontSize = 16.sp)
                            BasicTextField(query, { query = it }, Modifier.fillMaxWidth(), singleLine = true, textStyle = TextStyle(color = C.ink, fontSize = 16.sp), cursorBrush = SolidColor(C.accent))
                        }
                        Box(Modifier.padding(top = 14.dp)) {
                            if (shown.isEmpty()) Text("No country found", color = C.dim, fontSize = 16.sp)
                            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                for ((code, label) in shown) Chip(label, code in langs) { langs = if (code in langs) langs - code else langs + code }
                            }
                        }
                        Row(Modifier.padding(top = 28.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            Big("Back", false) { step = 1 }
                            Big(if (langs.isEmpty()) "Skip" else "Finish") { step = 3 }
                        }
                    }
                    else -> {
                        Text("Personalizing your preferences", color = C.ink, fontSize = 30.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 120.dp))
                        Text("You will get the best experience, $who.", color = C.dim, fontSize = 17.sp, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 12.dp, bottom = 28.dp))
                        val gl = GENRES.filter { it in likes }
                        Text("Reading your taste in " + (if (gl.isEmpty()) "movies and series" else if (gl.size == 1) gl[0] else gl.dropLast(1).joinToString(", ") + " and " + gl.last()), color = C.dim, fontSize = 15.sp)
                        if (langs.isNotEmpty()) Text("Matching titles from " + langs.map { Countries.label(it) }.take(3).joinToString(", "), color = C.dim, fontSize = 15.sp, modifier = Modifier.padding(top = 6.dp))
                        Text("Building your Home page", color = C.dim, fontSize = 15.sp, modifier = Modifier.padding(top = 6.dp))
                    }
                }
            }
        }
    }
}
