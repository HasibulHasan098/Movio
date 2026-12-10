package app.movio.android.data

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.TextStyle
import java.util.Locale

/** What Trakt knows about this person (the desktop track/personal.go): recommendations, the calendar of followed shows, and lifetime totals. */
object Personal {
    class Soon(val mini: Mini, val season: Int, val episode: Int, val at: Long) {
        fun label(): String = "S$season \u00B7 E$episode \u00B7 ${whenText()}"
        private fun whenText(): String {
            val z = ZoneId.systemDefault(); val t = Instant.ofEpochMilli(at).atZone(z)
            val d = java.time.temporal.ChronoUnit.DAYS.between(LocalDate.now(z), t.toLocalDate())
            val h = t.hour % 12; val clock = "${if (h == 0) 12 else h}:%02d ${if (t.hour < 12) "AM" else "PM"}".format(t.minute)
            return when { d < 1 -> "Today $clock"; d < 2 -> "Tomorrow $clock"; d < 7 -> t.dayOfWeek.getDisplayName(TextStyle.SHORT, Locale.ENGLISH) + " " + clock; else -> "${t.dayOfMonth} " + t.month.getDisplayName(TextStyle.SHORT, Locale.ENGLISH) }
        }
    }
    class Stats(val movies: Int, val episodes: Int, val minutes: Int, val rated: Int) { fun hours() = minutes / 60 }

    var recs by mutableStateOf<List<Mini>>(emptyList()); private set
    var soon by mutableStateOf<List<Soon>>(emptyList()); private set
    var stats by mutableStateOf<Stats?>(null); private set
    private var at = 0L
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private fun mini(e: JSONObject?, type: String): Mini? {
        val imdb = e?.optJSONObject("ids")?.optString("imdb").orEmpty()
        if (!imdb.startsWith("tt")) return null
        return Mini(imdb, type, e!!.optString("title"), e.optInt("year").takeIf { it > 0 }?.toString().orEmpty())
    }

    /** Reloads everything; does nothing for 30 minutes after a good run unless [force]. */
    fun refresh(force: Boolean = false) {
        if (!Sync.connected(Sync.Svc.Trakt)) { recs = emptyList(); soon = emptyList(); stats = null; at = 0; return }
        if (!force && System.currentTimeMillis() - at < 30 * 60_000) return
        at = System.currentTimeMillis()
        scope.launch {
            runCatching {
                val movies = runCatching { JSONArray(Sync.traktGet("/recommendations/movies?limit=20&ignore_collected=true")) }.getOrDefault(JSONArray())
                val shows = runCatching { JSONArray(Sync.traktGet("/recommendations/shows?limit=20&ignore_collected=true")) }.getOrDefault(JSONArray())
                val r = ArrayList<Mini>()
                for (i in 0 until maxOf(movies.length(), shows.length())) {   // films and series alternate so the row is mixed
                    if (i < shows.length()) mini(shows.getJSONObject(i), "series")?.let { r += it }
                    if (i < movies.length()) mini(movies.getJSONObject(i), "movie")?.let { r += it }
                }
                recs = r
                val day = LocalDate.now().minusDays(1).toString()
                runCatching {
                    val cal = JSONArray(Sync.traktGet("/calendars/my/shows/$day/21"))
                    val s = ArrayList<Soon>()
                    for (i in 0 until cal.length()) {
                        val c = cal.getJSONObject(i)
                        val t = runCatching { Instant.parse(c.optString("first_aired")).toEpochMilli() }.getOrNull() ?: continue
                        if (t < System.currentTimeMillis() - 6 * 3600_000L) continue
                        val ep = c.optJSONObject("episode")
                        mini(c.optJSONObject("show"), "series")?.let { s += Soon(it, ep?.optInt("season") ?: 0, ep?.optInt("number") ?: 0, t) }
                    }
                    soon = s.sortedBy { it.at }
                }
                runCatching {
                    val o = JSONObject(Sync.traktGet("/users/me/stats"))
                    val m = o.optJSONObject("movies"); val e = o.optJSONObject("episodes")
                    stats = Stats(m?.optInt("watched") ?: 0, e?.optInt("watched") ?: 0, (m?.optInt("minutes") ?: 0) + (e?.optInt("minutes") ?: 0), o.optJSONObject("ratings")?.optInt("total") ?: 0)
                }
            }
        }
    }

    /** "3 days 4 h" or "5 h 20 min". */
    fun watchTime(minutes: Int): String {
        val d = minutes / 1440; val h = minutes % 1440 / 60; val m = minutes % 60
        return when { d > 0 -> "$d day${if (d == 1) "" else "s"} $h h"; h > 0 -> "$h h $m min"; else -> "$m min" }
    }
}
