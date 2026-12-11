package app.movio.android.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.net.URLEncoder

/** Titles from Cinemeta (no key) and TMDB's daily lists through the same keyless proxy the desktop app uses. */
object Catalog {
    private const val CINE = "https://v3-cinemeta.strem.io"
    private const val TMDB = "https://db.wecollege.net/3"
    private const val MIN = 60_000L

    private fun enc(s: String) = URLEncoder.encode(s, "UTF-8").replace("+", "%20")

    suspend fun catalog(type: String, cat: String = "top", extra: Map<String, String> = emptyMap()): List<Meta> =
        withContext(Dispatchers.IO) {
            var path = "$CINE/catalog/$type/$cat"
            if (extra.isNotEmpty()) path += "/" + extra.toSortedMap().entries.joinToString("&") { "${it.key}=${enc(it.value)}" }
            val body = Net.get("$path.json", 10 * MIN, stale = true) ?: return@withContext emptyList()
            val a = runCatching { JSONObject(body).optJSONArray("metas") }.getOrNull() ?: return@withContext emptyList()
            List(a.length()) { a.getJSONObject(it).toMeta(type) }.filter { it.id.isNotBlank() && it.poster.isNotBlank() }
        }

    private val jwGenre = mapOf("act" to "Action", "ani" to "Animation", "cmy" to "Comedy", "crm" to "Crime", "doc" to "Documentary", "drm" to "Drama", "fnt" to "Fantasy",
        "hrr" to "Horror", "msc" to "Music", "rma" to "Romance", "scf" to "Sci-Fi", "trl" to "Thriller", "war" to "War", "wsn" to "Western", "fml" to "Family",
        "hst" to "History", "rly" to "Reality", "spt" to "Sport", "mys" to "Mystery")
    private val jwHttp = okhttp3.OkHttpClient.Builder().callTimeout(12, java.util.concurrent.TimeUnit.SECONDS).build()
    private val jwCache = java.util.concurrent.ConcurrentHashMap<String, Pair<Long, List<Meta>>>()

    private fun jwQuery(filter: String, n: Int) = "query { popularTitles(country: US, first: $n, filter: $filter) { edges { node { objectType content(country: US, language: en) { title originalReleaseYear shortDescription posterUrl genres { shortName } externalIds { imdbId } scoring { imdbScore } } } } } }"

    /** JustWatch (public GraphQL, no key): a broad title search over films, series and anime, every result with an IMDb id. */
    suspend fun jwSearch(text: String): List<Meta> = withContext(Dispatchers.IO) {
        val t = text.trim(); if (t.isEmpty()) return@withContext emptyList()
        val key = "q|" + t.lowercase()
        jwCache[key]?.let { if (System.currentTimeMillis() - it.first < 30 * MIN) return@withContext it.second }
        val out = runCatching { jwPost(jwQuery("{searchQuery: ${JSONObject.quote(t)}}", 60)) }.getOrDefault(emptyList())
        if (out.isNotEmpty()) jwCache[key] = System.currentTimeMillis() to out
        out
    }

    /** The daily popularity ranking of films ("MOVIE") or series ("SHOW"). */
    suspend fun jwPopular(kind: String, n: Int): List<Meta> = withContext(Dispatchers.IO) {
        val key = "pop|$kind|$n"
        jwCache[key]?.let { if (System.currentTimeMillis() - it.first < 30 * MIN) return@withContext it.second }
        val out = runCatching { jwPost(jwQuery("{objectTypes: [$kind]}", n)) }.getOrDefault(emptyList())
        if (out.isNotEmpty()) jwCache[key] = System.currentTimeMillis() to out
        out
    }

    private fun jwPost(query: String): List<Meta> {
        val body = JSONObject().put("query", query).toString().toRequestBody("application/json".toMediaType())
        val txt = jwHttp.newCall(okhttp3.Request.Builder().url("https://apis.justwatch.com/graphql").post(body).header("User-Agent", "Mozilla/5.0").build()).execute().use { it.body?.string().orEmpty() }
        val edges = JSONObject(txt).getJSONObject("data").getJSONObject("popularTitles").getJSONArray("edges")
        val seen = HashSet<String>(); val out = ArrayList<Meta>()
        for (i in 0 until edges.length()) {
            val node = edges.getJSONObject(i).getJSONObject("node"); val c = node.optJSONObject("content") ?: continue
            val id = c.optJSONObject("externalIds")?.optString("imdbId").orEmpty()
            val poster = c.optString("posterUrl")
            if (!id.startsWith("tt") || poster.isBlank() || !seen.add(id)) continue
            val type = when (node.optString("objectType")) { "MOVIE" -> "movie"; "SHOW" -> "series"; else -> continue }
            val gs = c.optJSONArray("genres")?.let { a -> List(a.length()) { a.getJSONObject(it).optString("shortName") }.mapNotNull { jwGenre[it] } } ?: emptyList()
            out.add(Meta(id = id, type = type, name = c.optString("title"), year = c.optInt("originalReleaseYear").takeIf { it > 0 }?.toString() ?: "",
                rating = c.optJSONObject("scoring")?.optDouble("imdbScore")?.takeIf { it > 0 }?.let { "%.1f".format(it) } ?: "",
                poster = "https://images.justwatch.com" + poster.replace("{profile}", "s332").replace("{format}", "webp"),
                background = "https://images.metahub.space/background/large/$id/img", description = c.optString("shortDescription"), genres = gs))
        }
        return out
    }

    private fun relevance(name: String, q: String): Int { val n = name.lowercase(); return when { n == q -> 1000; n.startsWith(q) -> 800; n.contains(q) -> 600; else -> 0 } }

    /** Cinemeta plus JustWatch, best match first: an exact or starting title beats a loose one, and titles with art beat those without. */
    suspend fun search(q: String): List<Meta> {
        val all = ArrayList<Meta>()
        searchBatch(q) { batch -> for (x in batch) if (all.none { it.id == x.id }) all.add(x) }
        return rankResults(all, q).take(80)
    }

    /** Best match first: an exact or starting title beats a loose one, and titles with art beat the rest. */
    fun rankResults(list: List<Meta>, q: String): List<Meta> {
        val ql = q.trim().lowercase()
        return list.sortedByDescending { x -> relevance(x.name, ql).let { if (it == 1000) 800 else it } + if (x.poster.isNotBlank()) 100 else 0 }.take(80)
    }

    /**
     * Search that reports each source the moment it lands (Cinemeta movies, Cinemeta series,
     * JustWatch) instead of waiting for the slowest, so the page fills in live while typing.
     * Cancelling the caller cancels the in-flight sources.
     */
    suspend fun searchBatch(q: String, onBatch: (List<Meta>) -> Unit) = coroutineScope {
        val t = q.trim()
        if (t.isEmpty()) return@coroutineScope
        val jobs = listOf(
            launch { runCatching { catalog("movie", "top", mapOf("search" to t)) }.getOrDefault(emptyList()).takeIf { it.isNotEmpty() }?.let(onBatch) },
            launch { runCatching { catalog("series", "top", mapOf("search" to t)) }.getOrDefault(emptyList()).takeIf { it.isNotEmpty() }?.let(onBatch) },
            launch { runCatching { jwSearch(t) }.getOrDefault(emptyList()).takeIf { it.isNotEmpty() }?.let(onBatch) },
        )
        jobs.joinAll()
    }

    suspend fun meta(type: String, id: String): Meta? = withContext(Dispatchers.IO) {
        val body = Net.get("$CINE/meta/$type/${enc(id)}.json", 30 * MIN, stale = true) ?: return@withContext null
        runCatching { JSONObject(body).getJSONObject("meta").toMeta(type) }.getOrNull()
    }

    /** TMDB's daily list (e.g. "movie/popular", "trending/tv/day") turned into titles with IMDb ids. */
    suspend fun tmdbList(path: String, n: Int = 20): List<Meta> = coroutineScope {
        val kind = if (path.startsWith("tv/") || path.contains("/tv")) "tv" else "movie"
        val type = if (kind == "tv") "series" else "movie"
        val body = withContext(Dispatchers.IO) { Net.get("$TMDB/$path", 30 * MIN, stale = true) } ?: return@coroutineScope emptyList()
        val arr = runCatching { JSONObject(body).optJSONArray("results") }.getOrNull() ?: return@coroutineScope emptyList()
        val items = List(minOf(arr.length(), n + 6)) { arr.getJSONObject(it) }.filter { it.optString("poster_path").isNotBlank() }
        items.map { o ->
            async(Dispatchers.IO) {
                val ext = Net.get("$TMDB/$kind/${o.optInt("id")}/external_ids", 24 * 60 * MIN, stale = true)
                val imdb = ext?.let { runCatching { JSONObject(it).optString("imdb_id") }.getOrNull() }.orEmpty()
                if (!imdb.startsWith("tt")) return@async null
                val date = o.optString("release_date").ifBlank { o.optString("first_air_date") }
                Meta(
                    id = imdb, type = type, name = o.optString("title").ifBlank { o.optString("name") },
                    year = date.take(4), rating = o.optDouble("vote_average").takeIf { it > 0 }?.let { "%.1f".format(it) } ?: "",
                    poster = "https://image.tmdb.org/t/p/w500" + o.optString("poster_path"),
                    background = o.optString("backdrop_path").takeIf { it.isNotBlank() }?.let { "https://image.tmdb.org/t/p/w1280$it" } ?: "",
                    description = o.optString("overview"),
                    genres = o.optJSONArray("genre_ids")?.let { a -> List(a.length()) { a.optInt(it) }.mapNotNull { gid -> idGenre[gid] }.distinct() } ?: emptyList(),
                )
            }
        }.awaitAll().filterNotNull().take(n)
    }

    private val idGenre = mapOf(28 to "Action", 12 to "Adventure", 16 to "Animation", 35 to "Comedy", 80 to "Crime", 99 to "Documentary", 18 to "Drama", 10751 to "Family", 14 to "Fantasy", 36 to "History", 27 to "Horror", 10402 to "Music", 9648 to "Mystery", 10749 to "Romance", 878 to "Sci-Fi", 53 to "Thriller", 10752 to "War", 37 to "Western", 10759 to "Action", 10765 to "Sci-Fi", 10768 to "War")
    private val tmdbGenre = mapOf("Action" to 28, "Adventure" to 12, "Animation" to 16, "Comedy" to 35, "Crime" to 80, "Documentary" to 99, "Drama" to 18,
        "Family" to 10751, "Fantasy" to 14, "History" to 36, "Horror" to 27, "Music" to 10402, "Mystery" to 9648, "Romance" to 10749, "Sci-Fi" to 878,
        "Thriller" to 53, "War" to 10752, "Western" to 37)

    /** One page of the browse lists, as the desktop builds them: TMDB discover by popularity, only released titles, optional genre and year. */
    suspend fun discover(key: String, genre: String, year: String, page: Int): List<List<Meta>> = coroutineScope {
        val today = java.time.LocalDate.now().toString()
        fun path(kind: String, extra: String): String {
            var q = "discover/$kind?sort_by=popularity.desc&include_adult=false&vote_count.gte=20&page=$page$extra"
            if (kind == "movie") { q += "&primary_release_date.lte=$today"; if (year.length == 4) q += "&primary_release_year=$year" }
            else { q += "&first_air_date.lte=$today"; if (year.length == 4) q += "&first_air_date_year=$year" }
            return q
        }
        fun genreFor(kind: String): String? {
            if (genre == "All") return ""
            if (kind == "tv") when (genre) { "Action", "Adventure" -> return "&with_genres=10759"; "Sci-Fi", "Fantasy" -> return "&with_genres=10765"; "War" -> return "&with_genres=10768" }
            return tmdbGenre[genre]?.let { "&with_genres=$it" }
        }
        val paths = ArrayList<String>()
        when (key) {
            "anime" -> { paths += path("tv", "&with_genres=16&with_original_language=ja"); paths += path("movie", "&with_genres=16&with_original_language=ja") }
            "movie" -> genreFor("movie")?.let { paths += path("movie", it) }
            else -> genreFor("tv")?.let { paths += path("tv", it) }
        }
        paths.map { p -> async { runCatching { tmdbList(p, 20) }.getOrDefault(emptyList()) } }.awaitAll()
    }

    /** The welcome-question lists: popular titles of one kind, genre and original language ("" for any), as the desktop TMDBBrowseLang. */
    suspend fun browseLang(typ: String, genre: String, lang: String): List<Meta> = coroutineScope {
        val today = java.time.LocalDate.now().toString()
        fun p(kind: String, extra: String): String {
            var q = "discover/$kind?sort_by=popularity.desc&include_adult=false&vote_count.gte=20&page=1$extra"
            if (lang.isNotEmpty() && typ != "anime") q += "&with_original_language=$lang"
            q += if (kind == "movie") "&primary_release_date.lte=$today" else "&first_air_date.lte=$today"
            return q
        }
        fun gid(kind: String): String {
            if (genre.isEmpty()) return ""
            if (kind == "tv") when (genre) { "Action", "Adventure" -> return "&with_genres=10759"; "Sci-Fi", "Fantasy" -> return "&with_genres=10765"; "War" -> return "&with_genres=10768" }
            return tmdbGenre[genre]?.let { "&with_genres=$it" } ?: ""
        }
        val paths = when (typ) {
            "anime" -> listOf(p("tv", "&with_genres=16&with_original_language=ja"), p("movie", "&with_genres=16&with_original_language=ja"))
            "movie" -> listOf(p("movie", gid("movie")))
            else -> listOf(p("tv", gid("tv")))
        }
        val lists = paths.map { x -> async { runCatching { tmdbList(x, 20) }.getOrDefault(emptyList()) } }.awaitAll()
        buildList { for (i in 0 until (lists.maxOfOrNull { it.size } ?: 0)) for (l in lists) l.getOrNull(i)?.let(::add) }
    }

    /** The TMDB id Cinemeta knows for an IMDb id (what the providers ask for). */
    suspend fun tmdbId(type: String, imdb: String): String? = withContext(Dispatchers.IO) {
        val meta = Net.get("$CINE/meta/$type/${enc(imdb)}.json", 30 * MIN, stale = true)?.let { runCatching { JSONObject(it).optJSONObject("meta") }.getOrNull() }
        meta?.optString("moviedb_id").orEmpty().ifBlank { meta?.optString("tmdb_id").orEmpty() }.takeIf { it.isNotBlank() && it != "0" }
    }

    /** Titles TMDB recommends alongside this one. */
    suspend fun similar(type: String, id: String): List<Meta> {
        val tid = tmdbId(type, id) ?: return emptyList()
        val kind = if (type == "series") "tv" else "movie"
        return tmdbList("$kind/$tid/recommendations", 14).filter { it.id != id }
    }

    class Art(val backdrop: String, val logo: String)
    private val arts = java.util.concurrent.ConcurrentHashMap<String, Art>()

    /** The title's banner and logo as the desktop picks them: TMDB's gallery, a textless wide picture rated best, and the best English logo. */
    suspend fun art(type: String, id: String): Art {
        if (!id.startsWith("tt")) return Art("", "")
        arts[id]?.let { return it }
        val out = withContext(Dispatchers.IO) {
            runCatching {
                val kind = if (type == "series") "tv" else "movie"
                val tid = tmdbId(type, id) ?: return@runCatching Art("", "")
                val im = Net.get("$TMDB/$kind/$tid/images?include_image_language=en,null", 6 * 60 * MIN, stale = true)?.let { JSONObject(it) } ?: return@runCatching Art("", "")
                fun score(o: JSONObject): Double {
                    val w = o.optInt("width"); val lang = o.optString("iso_639_1")
                    var s = o.optDouble("vote_average")
                    if ((lang.isEmpty() || lang == "null") && w >= 1920) s += 100 else if (w >= 1920) s += 20
                    return s
                }
                var bd = ""
                im.optJSONArray("backdrops")?.let { a ->
                    var best: JSONObject? = null
                    for (k in 0 until a.length()) { val o = a.getJSONObject(k); if (best == null || score(o) > score(best)) best = o }
                    if (best != null) bd = "https://image.tmdb.org/t/p/w1920" + best.optString("file_path")
                }
                var logo = ""
                im.optJSONArray("logos")?.let { a ->
                    var best: JSONObject? = null
                    for (k in 0 until a.length()) { val o = a.getJSONObject(k); if (o.optString("iso_639_1") != "en") continue; if (best == null || score(o) > score(best)) best = o }
                    if (best != null) logo = "https://image.tmdb.org/t/p/w500" + best.optString("file_path")
                }
                Art(bd, logo)
            }.getOrDefault(Art("", ""))
        }
        arts[id] = out
        return out
    }

    private val photos = java.util.concurrent.ConcurrentHashMap<String, String>()

    /** A person's picture, looked up on IMDb's suggestion service like the desktop's cast row (empty when there is none). */
    suspend fun personPhoto(name: String): String {
        val n = name.trim()
        if (n.isEmpty()) return ""
        val key = n.lowercase()
        photos[key]?.let { return it }
        val first = key.take(1)
        if (first !in "abcdefghijklmnopqrstuvwxyz0123456789") return ""
        val res = withContext(Dispatchers.IO) {
            val body = Net.get("https://v2.sg.media-imdb.com/suggestion/$first/${enc(n)}.json", 24 * 60 * MIN) ?: return@withContext ""
            runCatching {
                val d = JSONObject(body).optJSONArray("d") ?: return@runCatching ""
                for (i in 0 until d.length()) {
                    val o = d.getJSONObject(i)
                    val url = o.optJSONObject("i")?.optString("imageUrl").orEmpty()
                    if (o.optString("id").startsWith("nm") && url.isNotBlank() && o.optString("l").trim().equals(n, true)) return@runCatching url.replace("._V1_.", "._V1_UX300_.")
                }
                ""
            }.getOrDefault("")
        }
        photos[key] = res
        return res
    }

    suspend fun logo(type: String, id: String): String = art(type, id).logo}
