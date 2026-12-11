package app.movio.android

import app.movio.core.mobilecore.Mobilecore

import app.movio.android.sources.JsEngine
import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import app.movio.android.data.Catalog
import app.movio.android.data.Profiles
import app.movio.android.data.Countries
import app.movio.android.data.Meta
import app.movio.android.data.Mini
import app.movio.android.data.Net
import app.movio.android.data.Prefs
import app.movio.android.sources.Scraper
import app.movio.android.data.Progress
import app.movio.android.data.Store
import app.movio.android.data.Sync
import app.movio.android.data.Downloads
import app.movio.android.ui.Glass
import app.movio.android.ui.UiPrefs
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

sealed interface Route {
    data object Home : Route
    data object Movies : Route
    data object Series : Route
    data object Anime : Route
    data object MyList : Route
    data object Search : Route
    data object Settings : Route
    data class Title(val meta: Meta) : Route
    /** The folder of one downloaded series: its seasons and the episodes saved so far. */
    data class SavedSeries(val id: String) : Route
    data class Play(val meta: Meta, val season: Int, val episode: Int) : Route
}

data class Shelf(val title: String, val items: List<Meta>)

/** One Movies / Series / Anime page: a genre filter and an endless vertical grid. */
class BrowseState(val key: String) {
    var genre by mutableStateOf("All")
    var year by mutableStateOf("")
    val items = mutableStateListOf<Meta>()
    var loading by mutableStateOf(false)
    var done = false
    var skip = 0
    var gen = 0
}

val GENRES = listOf("All", "Action", "Adventure", "Animation", "Comedy", "Crime", "Documentary", "Drama", "Family", "Fantasy", "History", "Horror", "Mystery", "Romance", "Sci-Fi", "Thriller", "War", "Western")

class AppModel(app: Application) : AndroidViewModel(app) {
    val store = Store(app)

    val stack = mutableStateListOf<Route>(Route.Home)
    val route: Route get() = stack.last()

    var heroes by mutableStateOf<List<Meta>>(emptyList()); private set
    val homeShelves = mutableStateListOf<Shelf>()
    val movieShelves = mutableStateListOf<Shelf>()
    val seriesShelves = mutableStateListOf<Shelf>()
    val animeShelves = mutableStateListOf<Shelf>()
    var listVersion by mutableStateOf(0); private set          // bumps when the watchlist / history change
    var detail by mutableStateOf<Meta?>(null); private set
    var query by mutableStateOf("")
    var results by mutableStateOf<List<Meta>>(emptyList()); private set
    var searching by mutableStateOf(false); private set
    val forYou = mutableStateListOf<Shelf>()
    /** True while the welcome questions are on screen. [welcomeEdit] reopens them from the genres with the answers already picked. */
    var welcome by mutableStateOf(false)
    var welcomeEdit by mutableStateOf(false)
    var settingsPage by mutableStateOf("")
    var message by mutableStateOf<String?>(null)

    val browse = mapOf("movie" to BrowseState("movie"), "series" to BrowseState("series"), "anime" to BrowseState("anime"))

    private var searchJob: Job? = null

    init { app.let { Downloads.init(it) }; Profiles.init(app); store.switchProfile(Profiles.active); welcome = !Profiles.taste().onboarded; loadForYou(); Sync.init(app, store); Sync.onChanged = { listVersion++ }; Sync.auto(); UiPrefs.poster = UiPrefs.widthFor(Prefs.posterSize(app)); Glass.on = Glass.supported && Prefs.glass(app); Glass.player = Glass.supported && Prefs.glassPlayer(app); Net.init(app); Thread { runCatching { Mobilecore.torrentSetup(app.cacheDir.absolutePath) } }.start(); Scraper.warmUp(app, Prefs.repos(app)); loadHome() }

    fun go(r: Route) {
        if (stack.lastOrNull() is Route.Play) { playModel?.close(); playModel = null }
        if (r is Route.Home || r is Route.Movies || r is Route.Series || r is Route.Anime || r is Route.MyList) stack.clear().also { stack.add(r) } else stack.add(r)
        if (r is Route.Title) openDetail(r.meta)
    }

    var playModel by mutableStateOf<PlayModel?>(null)

    /** Starts playback of a title (a film, or one episode). */
    fun play(meta: Meta, season: Int = 0, episode: Int = 0, offline: Downloads.Item? = null) {
        playModel?.close()
        val full = detail?.takeIf { it.id == meta.id } ?: meta
        val pm = PlayModel(getApplication(), viewModelScope, full, season, episode, store, offline) { s, e -> val d = Downloads.find(full.id, s, e); if (d != null && d.done) play(full, s, e, d) else play(full, s, e) }
        playModel = pm
        if (stack.lastOrNull() is Route.Play) stack.removeAt(stack.lastIndex)
        stack.add(Route.Play(full, season, episode))
        pm.start()
    }

    /** Plays a saved film or episode from the phone. */
    fun playSaved(d: Downloads.Item) = play(d.mini.toMeta(), d.season, d.episode, d)

    fun removeHistory(id: String) { store.remove(id); listVersion++ }

    fun back(): Boolean {
        if (stack.size <= 1) return false
        if (stack.last() is Route.Play) { playModel?.close(); playModel = null }
        stack.removeAt(stack.lastIndex)
        return true
    }

    private fun loadHeroes() = viewModelScope.launch {
        // the desktop billboard: this week's trending films and series side by side, only titles with both a poster and a backdrop
        val wm = async { Catalog.tmdbList("trending/movie/week", 20) }; val wt = async { Catalog.tmdbList("trending/tv/week", 20) }
        val mv = wm.await(); val tv = wt.await()
        val hs = ArrayList<Meta>(); val seenBg = HashSet<String>()
        for (k in 0 until 20) for (l in listOf(mv, tv)) l.getOrNull(k)?.let { if (hs.size < 8 && it.background.isNotBlank() && it.poster.isNotBlank() && seenBg.add(it.background)) hs.add(it) }
        if (hs.size >= 3) heroes = hs
    }

    private fun loadHome() = viewModelScope.launch {
        val topMovies = async { Catalog.catalog("movie") }
        val topSeries = async { Catalog.catalog("series") }
        val top10 = async { Catalog.tmdbList("movie/popular", 10) }
        val trendTv = async { Catalog.tmdbList("trending/tv/day", 20) }
        // everything Home needs is started now, side by side: the hero, trending films and the "Because You Watched" row used to wait in line behind each other
        loadHeroes()
        val trendMoviesJob = async { Catalog.tmdbList("trending/movie/day", 20) }
        val watchedFirst = store.watched().firstOrNull()
        val becauseJob = async { watchedFirst?.let { p -> Catalog.similar(p.mini.type, p.mini.id) }.orEmpty() }
        // every genre row is asked at once instead of one after another, so Home fills in a fraction of the time
        val animationJob = async { Catalog.catalog("series", "top", mapOf("genre" to "Animation")) }
        val homeGenres = listOf("Action", "Comedy", "Horror", "Sci-Fi", "Thriller", "Romance", "Documentary", "Fantasy")
        val genreJobs = homeGenres.map { g -> async { Catalog.catalog("movie", "top", mapOf("genre" to g)) } }
        val animeMoviesJob = async { Catalog.catalog("movie", "top", mapOf("genre" to "Animation")) }
        // the first screen shows as soon as its own lists are in, not after every genre row
        val tm = topMovies.await(); val ts = topSeries.await()
        val t10 = top10.await(); val tt = trendTv.await(); val trendMovies = trendMoviesJob.await()
        homeShelves.clear()
        if (t10.isNotEmpty()) homeShelves.add(Shelf("Top 10 Today", t10))
        if (trendMovies.isNotEmpty()) homeShelves.add(Shelf("Trending Movies", trendMovies))
        if (tt.isNotEmpty()) homeShelves.add(Shelf("Trending Series", tt))
        // a row for what you watched last, like the desktop's personal rows; it slides in when it is ready
        launch { val r = becauseJob.await(); val p = watchedFirst; if (p != null && r.isNotEmpty()) homeShelves.add(minOf(1, homeShelves.size), Shelf("Because You Watched ${p.mini.name}", r)) }
        val animation = animationJob.await()
        if (animation.isNotEmpty()) homeShelves.add(Shelf("Anime & Animation", animation))
        homeGenres.forEachIndexed { i, g -> val m = genreJobs[i].await(); if (m.isNotEmpty()) homeShelves.add(Shelf("$g Movies", m)) }
        // the Movies, Series and Anime pages are filled after Home, so their requests never slow it down
        val moreGenres = listOf("Action", "Comedy", "Crime", "Drama", "Horror", "Sci-Fi", "Thriller", "Romance")
        val moreJobs = moreGenres.map { g -> async { Catalog.catalog("movie", "top", mapOf("genre" to g)) } to async { Catalog.catalog("series", "top", mapOf("genre" to g)) } }
        movieShelves.clear(); movieShelves.add(Shelf("Popular", tm))
        seriesShelves.clear(); seriesShelves.add(Shelf("Popular", ts))
        animeShelves.clear()
        animeShelves.add(Shelf("Anime Series", animation))
        animeMoviesJob.await().let { if (it.isNotEmpty()) animeShelves.add(Shelf("Animated Movies", it)) }
        moreGenres.forEachIndexed { i, g ->
            val m = moreJobs[i].first.await(); if (m.isNotEmpty()) movieShelves.add(Shelf(g, m))
            val s = moreJobs[i].second.await(); if (s.isNotEmpty()) seriesShelves.add(Shelf(g, s))
        }
    }
    /** Loads the next page of a browse grid (or restarts it when a filter changed): TMDB's popularity order, released titles only, like the desktop. */
    fun browseLoad(key: String, reset: Boolean = false) {
        val st = browse[key] ?: return
        if (reset) { st.gen++; st.items.clear(); st.skip = 0; st.done = false; st.loading = false }
        if (st.loading || st.done) return
        st.loading = true
        val gen = st.gen
        val page = st.skip / 20 + 1
        viewModelScope.launch {
            val lists = Catalog.discover(key, st.genre, st.year, page)
            if (gen != st.gen) return@launch
            val known = st.items.map { it.id }.toHashSet()
            val fresh = mutableListOf<Meta>()
            for (k in 0 until (lists.maxOfOrNull { it.size } ?: 0)) for (l in lists) l.getOrNull(k)?.let { if (known.add(it.id)) fresh.add(it) }
            st.items.addAll(fresh)
            st.skip += 20
            if (fresh.isEmpty() || page >= 25) st.done = true
            st.loading = false
        }
    }

    fun setYear(key: String, y: String) { browse[key]?.let { it.year = y }; browseLoad(key, reset = true) }
    fun setGenre(key: String, g: String) { browse[key]?.let { it.genre = g }; browseLoad(key, reset = true) }

    private fun openDetail(m: Meta) {
        detail = m
        viewModelScope.launch { Catalog.meta(m.type, m.id)?.let { d -> if (route is Route.Title) detail = d.copy(poster = d.poster.ifBlank { m.poster }) } }
    }

    // ---------------------------------------------------------------- profiles, the welcome questions and "Picked for you"

    fun switchProfile(n: String) {
        Profiles.select(n); store.switchProfile(n); listVersion++
        forYou.clear(); welcomeEdit = false; welcome = !Profiles.taste().onboarded; loadForYou()
    }
    fun addProfile(n: String): Boolean {
        if (!Profiles.add(n)) return false
        store.switchProfile(Profiles.active); listVersion++; forYou.clear(); welcomeEdit = false; welcome = true
        return true
    }
    fun deleteProfile(n: String) {
        val was = Profiles.active
        Profiles.delete(n); store.eraseProfile(n)
        if (was == n) { store.switchProfile(Profiles.active); listVersion++; forYou.clear(); welcome = !Profiles.taste().onboarded; loadForYou() }
    }
    /** Saves the answers (or a skip) and builds the rows. */
    fun finishWelcome(t: Profiles.Taste) { Profiles.setTaste(t); welcome = false; welcomeEdit = false; loadForYou() }

    private fun interleave(lists: List<List<Meta>>, skip: (Meta) -> Boolean, limit: Int): List<Meta> {
        val out = ArrayList<Meta>(); val seen = HashSet<String>(); var k = 0
        while (out.size < limit) {
            var more = false
            for (l in lists) {
                if (k >= l.size) continue
                more = true
                val x = l[k]
                if (x.id.isBlank() || !seen.add(x.id) || skip(x)) continue
                out.add(x); if (out.size >= limit) break
            }
            if (!more) break
            k++
        }
        return out
    }

    /** "Picked for you" and its sister rows from the welcome answers: genres, kinds and countries. Titles already watched are left out. */
    fun loadForYou() {
        val t = Profiles.taste()
        if (t.likes.isEmpty() && t.kinds.isEmpty() && t.langs.isEmpty()) { forYou.clear(); return }
        val typs = ArrayList<String>(); var wantAnime = false
        for (kd in t.kinds) when (kd) { "Movies" -> typs.add("movie"); "Series" -> typs.add("series"); "Anime" -> wantAnime = true }
        if (typs.isEmpty() && !wantAnime) { typs.add("movie"); typs.add("series") }
        val likes = t.likes.take(5)
        val genres = likes.ifEmpty { listOf("") }
        val langs = t.langs.take(3).ifEmpty { listOf("") }
        class Job(val typ: String, val genre: String, val lang: String)
        val jobs = ArrayList<Job>()
        for (g in genres) for (ty in typs) for (l in langs) jobs.add(Job(ty, g, l))
        val capped = jobs.take(28).toMutableList()
        if (wantAnime) capped.add(Job("anime", "", ""))
        viewModelScope.launch {
            val sem = kotlinx.coroutines.sync.Semaphore(4)
            val res = capped.map { j -> async { sem.acquire(); try { runCatching { Catalog.browseLang(j.typ, j.genre, j.lang) }.getOrDefault(emptyList()) } finally { sem.release() } } }.map { it.await() }
            val watched = { x: Meta -> store.latest(x.id) != null }
            val all = ArrayList<List<Meta>>(); val byGenre = HashMap<String, MutableList<List<Meta>>>(); val byLang = HashMap<String, MutableList<List<Meta>>>(); var anime = emptyList<Meta>()
            capped.forEachIndexed { i, j ->
                if (j.typ == "anime") { anime = res[i]; return@forEachIndexed }
                all.add(res[i]); byGenre.getOrPut(j.genre) { mutableListOf() }.add(res[i]); byLang.getOrPut(j.lang) { mutableListOf() }.add(res[i])
            }
            val rows = ArrayList<Shelf>()
            interleave(all, watched, 20).takeIf { it.isNotEmpty() }?.let { rows.add(Shelf("Picked for you", it)) }
            for (g in likes) { if (rows.size > 3) break; interleave(byGenre[g].orEmpty(), watched, 18).takeIf { it.size >= 4 }?.let { rows.add(Shelf("Because you like $g", it)) } }
            for (l in t.langs) { if (rows.size > 5 || l.isEmpty()) continue; interleave(byLang[l].orEmpty(), watched, 18).takeIf { it.size >= 4 }?.let { rows.add(Shelf("${Countries.label(l)} picks", it)) } }
            interleave(listOf(anime), watched, 18).takeIf { it.size >= 4 }?.let { rows.add(Shelf("Anime for you", it)) }
            forYou.clear(); forYou.addAll(rows)
        }
    }

    /** The type chip on the search page: All, Movies, Series or Anime. */
    var searchType by mutableStateOf("All")
    fun searchShown(): List<Meta> = when (searchType) {
        "Movies" -> results.filter { it.type == "movie" }
        "Series" -> results.filter { it.type == "series" }
        "Anime" -> results.filter { "Animation" in it.genres }
        else -> results
    }
    /** Details a search result lacks (rating, genres, runtime, description, cast), filled in four at a time for the first results. */
    private fun enrich(list: List<Meta>) {
        val sem = kotlinx.coroutines.sync.Semaphore(4)
        for (x in list.take(24)) viewModelScope.launch {
            sem.acquire()
            try {
                val full = Catalog.meta(x.type, x.id) ?: return@launch
                results = results.map { r -> if (r.id == x.id) r.copy(description = full.description.ifBlank { r.description }, genres = full.genres.ifEmpty { r.genres }, runtime = full.runtime, rating = full.rating.ifBlank { r.rating }, cast = full.cast, detailed = true) else r }
            } finally { sem.release() }
        }
    }

    private var searchGen = 0

    fun onQuery(q: String) {
        query = q
        searchJob?.cancel()
        val t = q.trim()
        if (t.isBlank()) { results = emptyList(); searching = false; return }
        searching = true
        // Results stream in source by source (see Catalog.searchBatch): the first batch paints
        // as soon as it lands, later batches merge in and re-rank. The short delay only coalesces
        // fast typing; a generation token keeps a stale keystroke's batches off the screen.
        val gen = ++searchGen
        searchJob = viewModelScope.launch {
            delay(150)
            val seen = HashSet<String>(); val acc = ArrayList<Meta>()
            Catalog.searchBatch(t) { batch ->
                if (gen != searchGen) return@searchBatch
                for (x in batch) if (seen.add(x.id)) acc.add(x)
                results = Catalog.rankResults(acc.toList(), t)
            }
            if (gen == searchGen) { searching = false; enrich(results) }
        }
    }

    fun refreshLists() { listVersion++ }
    fun toggleList(m: Mini) { val added = store.toggleList(m); listVersion++; Sync.listChanged(m, added) }
    fun saveProgress(p: Progress) { store.setProgress(p); listVersion++ }
}