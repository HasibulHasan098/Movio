package app.movio.android.data

import org.json.JSONArray
import org.json.JSONObject

/** A movie or series as the catalog describes it (Cinemeta shape). */
data class Meta(
    val id: String,
    val type: String,
    val name: String,
    val year: String = "",
    val rating: String = "",
    val poster: String = "",
    val background: String = "",
    val logo: String = "",
    val description: String = "",
    val genres: List<String> = emptyList(),
    val runtime: String = "",
    val cast: List<String> = emptyList(),
    val detailed: Boolean = false,
    val director: List<String> = emptyList(),
    val videos: List<Video> = emptyList(),
    val trailer: String = "",
) {
    val isSeries get() = type == "series"
    fun mini() = Mini(id, type, name, year, rating, poster)
}

data class Video(
    val id: String,
    val title: String,
    val season: Int,
    val episode: Int,
    val thumb: String,
    val overview: String,
)

/** The small record kept for lists and history. */
data class Mini(
    val id: String,
    val type: String,
    val name: String,
    val year: String = "",
    val rating: String = "",
    val poster: String = "",
) {
    /** A title kept without artwork (one pulled from Trakt or Simkl) borrows the poster and backdrop of its IMDb id. */
    fun toMeta() = Meta(id = id, type = type, name = name, year = year, rating = rating,
        poster = poster.ifBlank { if (id.startsWith("tt")) "https://images.metahub.space/poster/medium/$id/img" else "" })
    fun toJson() = JSONObject().put("id", id).put("type", type).put("name", name).put("year", year)
        .put("rating", rating).put("poster", poster)

    companion object {
        fun from(o: JSONObject) = Mini(
            o.optString("id"), o.optString("type"), o.optString("name"),
            o.optString("year"), o.optString("rating"), o.optString("poster"),
        )
    }
}

/** Where a person stopped watching. */
data class Progress(
    val mini: Mini,
    val season: Int = 0,
    val episode: Int = 0,
    val positionMs: Long = 0,
    val durationMs: Long = 0,
    val at: Long = System.currentTimeMillis(),
) {
    val fraction get() = if (durationMs > 0) (positionMs.toFloat() / durationMs).coerceIn(0f, 1f) else 0f
    val key get() = if (mini.type == "series") "${mini.id}:$season:$episode" else mini.id
    fun toJson() = JSONObject().put("m", mini.toJson()).put("s", season).put("e", episode)
        .put("p", positionMs).put("d", durationMs).put("t", at)

    companion object {
        fun from(o: JSONObject) = Progress(
            Mini.from(o.getJSONObject("m")), o.optInt("s"), o.optInt("e"),
            o.optLong("p"), o.optLong("d"), o.optLong("t"),
        )
    }
}

internal fun JSONArray?.strings(): List<String> =
    if (this == null) emptyList() else List(length()) { optString(it) }.filter { it.isNotBlank() }

internal fun JSONObject.toMeta(type: String): Meta {
    val vids = optJSONArray("videos")
    val videos = if (vids == null) emptyList() else List(vids.length()) { i ->
        val v = vids.getJSONObject(i)
        Video(
            v.optString("id"), v.optString("title").ifBlank { v.optString("name") },
            v.optInt("season"), v.optInt("episode"), v.optString("thumbnail"), v.optString("overview"),
        )
    }
    return Meta(
        id = optString("id"), type = type, name = optString("name"),
        year = optString("year").ifBlank { optString("releaseInfo") },
        rating = optString("imdbRating"), poster = optString("poster"),
        background = optString("background"), logo = optString("logo"),
        description = optString("description"), genres = optJSONArray("genres").strings(),
        runtime = optString("runtime"), cast = optJSONArray("cast").strings(),
        director = optJSONArray("director").strings(), videos = videos,
        trailer = trailerId(),
    )
}
/** The YouTube id of the trailer, as the desktop reads it (trailers first, then trailerStreams). */
private fun JSONObject.trailerId(): String {
    optJSONArray("trailers")?.let { a -> for (i in 0 until a.length()) a.optJSONObject(i)?.optString("source")?.takeIf { it.isNotBlank() }?.let { return it } }
    optJSONArray("trailerStreams")?.let { a -> for (i in 0 until a.length()) a.optJSONObject(i)?.optString("ytId")?.takeIf { it.isNotBlank() }?.let { return it } }
    return ""
}

/** The title's own logo picture (Cinemeta's art host has one for every IMDb id). */
fun Meta.logoUrl(): String = logo.ifBlank { if (id.startsWith("tt")) "https://images.metahub.space/logo/medium/$id/img" else "" }
