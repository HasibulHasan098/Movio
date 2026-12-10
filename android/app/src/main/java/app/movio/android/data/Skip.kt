package app.movio.android.data

import org.json.JSONArray
import org.json.JSONObject
import java.net.URLEncoder

/**
 * Skip Intro / Skip Recap / Next Episode (ported from the desktop player_skip.go). The times come from the community databases IntroDB and
 * TheIntroDB, looked up by IMDb id, season and episode. All times here are in seconds.
 */
object Skip {
    class Seg(val kind: String, val a: Double, val b: Double)
    /** What the button on the picture offers right now: "skip" jumps to [to]; "nextep" opens the next episode. */
    class Offer(val id: String, val label: String, val to: Double, val key: String, val from: Double, val end: Double)

    private fun addSeg(l: MutableList<Seg>, kind: String, a: Double?, b: Double?, dur: Double) {
        if (a == null) return
        if (kind == "credits" && dur > 0 && a < dur * 0.5) return   // the show's own opening credits are not the end credits
        val end = if (b != null && b > 0) b else if (kind == "credits") dur else return
        if (end <= a || end - a < 3) return                          // "no recap" is a 0 to 0 entry
        if (kind != "credits" && end - a > 420) return               // an intro or recap is never seven minutes long
        l.add(Seg(kind, a, end))
    }

    private fun num(o: JSONObject?, k: String): Double? = if (o != null && o.has(k) && !o.isNull(k)) o.optDouble(k).takeIf { !it.isNaN() } else null

    fun fetch(imdb: String, season: Int, episode: Int, dur: Double): List<Seg> {
        if (!imdb.startsWith("tt")) return emptyList()
        val out = ArrayList<Seg>()
        val q = "imdb_id=" + URLEncoder.encode(imdb, "UTF-8") + if (season > 0) "&season=$season&episode=$episode" else ""
        if (season > 0) runCatching {
            val j = JSONObject(Net.get("https://api.introdb.app/segments?$q", 6 * 3600_000L) ?: return@runCatching)
            for ((kind, key) in listOf("recap" to "recap", "intro" to "intro", "credits" to "outro")) {
                val s = j.optJSONObject(key) ?: continue
                addSeg(out, kind, num(s, "start_sec"), num(s, "end_sec"), dur)
            }
        }
        fun have(k: String) = out.any { it.kind == k }
        if (!have("intro") || !have("recap") || !have("credits")) runCatching {
            val j = JSONObject(Net.get("https://api.theintrodb.org/v2/media?$q", 6 * 3600_000L) ?: return@runCatching)
            for (kind in listOf("recap", "intro", "credits")) {
                if (have(kind)) continue
                val a: JSONArray = j.optJSONArray(kind) ?: continue
                for (i in 0 until a.length()) {
                    val s = a.optJSONObject(i) ?: continue
                    val st = (num(s, "start_ms") ?: 0.0) / 1000       // a missing start means from the very beginning
                    val en = num(s, "end_ms")?.let { it / 1000 }
                    addSeg(out, kind, st, en, dur)
                }
            }
        }
        return out
    }

    /** Which button to show at this moment (null for none). */
    fun now(segs: List<Seg>, pos: Double, dur: Double, hasNext: Boolean, used: Set<String>): Offer? {
        if (dur <= 0) return null
        var creditsKnown = false
        for (s in segs) {
            val key = "%s%.0f".format(s.kind, s.a)
            when (s.kind) {
                "intro", "recap" -> {
                    if (key in used || s.b >= dur - 30) continue
                    if (pos >= s.a - 1 && pos < s.b - 1.5) return Offer("skip", if (s.kind == "recap") "Skip Recap" else "Skip Intro", s.b, key, s.a, s.b)
                }
                "credits" -> {
                    creditsKnown = true
                    if (hasNext && pos >= s.a - 1) return Offer("nextep", "Next Episode", 0.0, key, s.a, dur)
                }
            }
        }
        if (!creditsKnown && hasNext && dur > 600 && dur - pos <= 45) return Offer("nextep", "Next Episode", 0.0, "tail", dur - 45, dur)
        return null
    }
}
