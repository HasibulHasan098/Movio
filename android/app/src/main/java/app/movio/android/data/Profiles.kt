package app.movio.android.data

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import org.json.JSONArray
import org.json.JSONObject

/** Who is watching (the desktop profiles): each profile has a name, the answers to the welcome questions, and its own list and progress (see Store). */
object Profiles {
    const val MAIN = "Main"
    class Taste(val name: String = "", val likes: List<String> = emptyList(), val kinds: List<String> = emptyList(), val langs: List<String> = emptyList(), val onboarded: Boolean = false)

    private lateinit var sp: android.content.SharedPreferences
    val names = mutableStateListOf(MAIN)
    var active by mutableStateOf(MAIN); private set
    private val data = HashMap<String, Taste>()

    fun init(ctx: Context) {
        sp = ctx.getSharedPreferences("profiles", Context.MODE_PRIVATE)
        runCatching {
            val o = JSONObject(sp.getString("v", "{}")!!)
            o.optJSONArray("profiles")?.let { a -> names.clear(); for (i in 0 until a.length()) names.add(a.getString(i)) }
            if (names.isEmpty()) names.add(MAIN)
            active = o.optString("active").takeIf { it in names } ?: names[0]
            o.optJSONObject("data")?.let { d -> d.keys().forEach { k -> val t = d.getJSONObject(k); data[k] = Taste(t.optString("name"), t.optJSONArray("likes").list(), t.optJSONArray("kinds").list(), t.optJSONArray("langs").list(), t.optBoolean("onboarded")) } }
        }
    }
    private fun JSONArray?.list(): List<String> = if (this == null) emptyList() else List(length()) { getString(it) }

    private fun save() {
        val d = JSONObject()
        for ((k, t) in data) d.put(k, JSONObject().put("name", t.name).put("likes", JSONArray(t.likes)).put("kinds", JSONArray(t.kinds)).put("langs", JSONArray(t.langs)).put("onboarded", t.onboarded))
        sp.edit().putString("v", JSONObject().put("profiles", JSONArray(names.toList())).put("active", active).put("data", d).toString()).apply()
    }

    fun taste(profile: String = active): Taste = data[profile] ?: Taste()
    fun setTaste(t: Taste, profile: String = active) { data[profile] = t; save() }
    fun select(n: String) { if (n in names) { active = n; save() } }
    fun add(n: String): Boolean { val s = n.trim(); if (s.isEmpty() || names.any { it.equals(s, true) }) return false; names.add(s); active = s; save(); return true }
    fun delete(n: String) { if (names.size <= 1) return; names.remove(n); data.remove(n); if (active == n) active = names[0]; save() }
}

/** The countries the welcome questions offer: the label people know and the original-language code TMDB filters on. */
object Countries {
    val all = listOf("en" to "Hollywood", "hi" to "Bollywood", "ko" to "Korea", "ja" to "Japan", "zh" to "China", "es" to "Spain & Latin America",
        "fr" to "France", "tr" to "Turkey", "de" to "Germany", "it" to "Italy", "th" to "Thailand", "ta" to "Tamil",
        "te" to "Telugu", "ml" to "Malayalam", "kn" to "Kannada", "bn" to "Bengali", "ur" to "Pakistan (Urdu)", "pt" to "Brazil & Portugal",
        "ru" to "Russia", "ar" to "Arabic world", "fa" to "Iran", "he" to "Israel", "id" to "Indonesia", "vi" to "Vietnam",
        "tl" to "Philippines", "pl" to "Poland", "sv" to "Sweden", "da" to "Denmark", "no" to "Norway", "fi" to "Finland",
        "nl" to "Netherlands", "el" to "Greece", "uk" to "Ukraine", "cs" to "Czech Republic", "hu" to "Hungary", "ro" to "Romania")
    fun label(code: String) = all.firstOrNull { it.first == code }?.second ?: code
    fun code(label: String) = all.firstOrNull { it.second == label }?.first.orEmpty()
}
