package app.movio.android.sources

import app.movio.core.mobilecore.Mobilecore
import org.json.JSONArray
import org.json.JSONObject

/**
 * The ranking is not written twice: this calls the desktop's own Go code (internal/sources, built into rankcore.aar with
 * gomobile) and copies what it computed onto the app's source objects.
 */
object GoRank {
    private fun srcJson(x: Src) = JSONObject()
        .put("ID", x.id).put("Name", x.name).put("Title", x.title).put("URL", x.url).put("Key", x.key)
        .put("Torrent", x.torrent).put("Magnet", x.magnet).put("InfoHash", x.infoHash).put("Seeders", x.seeders)
        .put("Quality", x.quality).put("Hls", x.hls).put("Source", x.source).put("Repo", x.repo)
        .put("Filename", x.filename).put("Description", x.description)
        .put("AddonNames", JSONArray(x.addonNames))
        .put("Probed", x.probed).put("OK", x.ok).put("Health", x.health).put("MS", x.ms)
        .put("MatchScore", x.matchScore).put("MatchAccepted", x.matchAccepted)
        .also { o -> x.fileIdx?.let { o.put("FileIdx", it) } }

    private fun listJson(l: List<Src>) = JSONArray().also { a -> l.forEach { a.put(srcJson(it)) } }.toString()
    private fun hintsJson(h: Hints?) = JSONObject()
        .put("Titles", JSONArray(h?.titles ?: emptyList<String>())).put("Type", h?.type ?: "")
        .put("Year", h?.year ?: 0).put("PremiereYr", h?.premiereYr ?: 0).put("Season", h?.season ?: 0).put("Episode", h?.episode ?: 0)
        .put("SeasonTitle", h?.seasonTitle ?: "")
        .put("SeasonNames", JSONObject().also { o -> h?.seasonNames?.forEach { (k, v) -> o.put(k.toString(), v) } }).toString()

    private fun apply(x: Src, o: JSONObject) {
        x.id = o.optString("id", x.id)
        x.matchScore = o.optDouble("match", 0.0); x.matchAccepted = o.optBoolean("accepted")
        x.lang = o.optString("lang"); x.display = o.optString("display"); x.qpx = o.optInt("qpx")
        x.gb = o.optDouble("gb", 0.0); x.langTier = o.optInt("lt"); x.score = o.optDouble("score", 0.0)
        x.primeFirst = o.optBoolean("primeF"); x.primeRest = o.optBoolean("primeR")
        x.plainSrc = o.optString("plainSrc"); x.desc = o.optString("desc")
        val b = o.optJSONArray("badges"); x.badgeList = if (b == null) emptyList() else List(b.length()) { b.getString(it) }
        val a = o.optJSONArray("addons"); if (a != null) x.addonNames = List(a.length()) { a.getString(it) }
    }

    /** sources.RankSources: scores, merges identical streams and orders them. Returns the app's own objects in ranked order. */
    fun rank(input: List<Src>, pref: Int, hints: Hints?, failed: Set<String>): List<Src> {
        if (input.isEmpty()) return emptyList()
        val r = JSONObject(Mobilecore.rank(listJson(input), hintsJson(hints), pref.toLong(), JSONArray(failed.toList()).toString()))
        val infos = r.optJSONArray("inputs") ?: return emptyList()
        for (i in input.indices) apply(input[i], infos.getJSONObject(i))
        val order = r.optJSONArray("order") ?: return emptyList()
        return List(order.length()) { k ->
            val row = order.getJSONObject(k)
            input[row.getInt("i")].also { x ->
                x.seeders = row.optInt("seeders"); x.health = row.optString("health"); x.ms = row.optInt("ms")
                x.ok = row.optBoolean("ok"); x.probed = row.optBoolean("probed"); x.score = row.optDouble("score", 0.0)
            }
        }
    }

    /** Recomputes the health-dependent values (scores, prime flags) of these sources, e.g. right after they were probed. */
    fun refresh(list: List<Src>, pref: Int, failed: Set<String>) {
        if (list.isEmpty()) return
        val a = JSONArray(Mobilecore.rescore(listJson(list), pref.toLong(), JSONArray(failed.toList()).toString()))
        for (i in list.indices) { // only what depends on the health: the match and the names were fixed by the ranking
            val o = a.getJSONObject(i); val x = list[i]
            x.score = o.optDouble("score", 0.0); x.primeFirst = o.optBoolean("primeF"); x.primeRest = o.optBoolean("primeR")
        }
    }

    fun heightForPref(v: String): Int = Mobilecore.heightForPref(v).toInt()
    fun yearOf(s: String): Int = Mobilecore.yearOf(s).toInt()
}
