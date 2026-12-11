package app.movio.android.data

import android.content.Context
import android.content.SharedPreferences
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import okhttp3.CacheControl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.net.URLEncoder
import java.time.Instant

/**
 * Trakt and Simkl, the way the desktop's track package does it: sign in with a code on the service's own page (no
 * password ever touches Movio), send finished titles, My List changes and what is playing, and pull My List,
 * watched history and resume points back.
 */
object Sync {
    enum class Svc(val label: String, val base: String) { Trakt("Trakt", "https://api.trakt.tv"), Simkl("Simkl", "https://api.simkl.com") }

    private const val TRAKT_ID = "mqcF2yHDzahs5gO2k8v7cx_GsXQj36UHPG6_HlRrM5w" // Movio's Trakt app (public ID, device flow needs no secret)
    private const val SIMKL_ID = "d8a53e7e2040ed11b1bf0885f74bcf0fe4d856160c8554798dd171eb33294872" // Movio's Simkl app (public ID)
    private val JSON = "application/json".toMediaType()

    private lateinit var sp: SharedPreferences
    private lateinit var store: Store
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var appVersion = "3.2.0"

    // One refresh at a time, and remember when each service last issued a token: Trakt replaces the refresh token on
    // every use, so two refreshes racing each other leave one of them holding a token that is already dead.
    private val tokenLock = Any()
    private val lastRefreshMs = HashMap<Svc, Long>()

    /** Bumps whenever a link, a pending sign-in or the syncing flag changes, so the settings page redraws. */
    var version by mutableIntStateOf(0); private set
    var syncing by mutableStateOf(false); private set
    var lastMessage by mutableStateOf("")

    fun init(ctx: Context, s: Store) {
        sp = ctx.getSharedPreferences("sync", Context.MODE_PRIVATE); store = s
        appVersion = runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull().orEmpty().ifEmpty { appVersion }
    }

    private fun key(s: Svc, k: String) = "${s.name}.$k"
    fun connected(s: Svc) = sp.getString(key(s, "access"), "").orEmpty().isNotEmpty()
    fun user(s: Svc) = sp.getString(key(s, "user"), "").orEmpty()
    fun anyConnected() = Svc.entries.any { connected(it) }
    var noMark: Boolean get() = sp.getBoolean("noMark", false); set(v) { sp.edit().putBoolean("noMark", v).apply() }
    var noList: Boolean get() = sp.getBoolean("noList", false); set(v) { sp.edit().putBoolean("noList", v).apply() }
    var lastSync: Long get() = sp.getLong("lastSync", 0); private set(v) { sp.edit().putLong("lastSync", v).apply() }

    fun disconnect(s: Svc) {
        sp.edit().remove(key(s, "access")).remove(key(s, "refresh")).remove(key(s, "expires")).remove(key(s, "user")).apply()
        version++
    }

    private fun clientId(s: Svc) = if (s == Svc.Simkl) SIMKL_ID else TRAKT_ID

    // ------------------------------------------------------------------ requests

    private class Api(val code: Int, val body: String)

    private fun postRaw(url: String, body: JSONObject): Api {
        val req = Request.Builder().url(url).post(body.toString().toRequestBody(JSON)).header("User-Agent", "Movio/$appVersion").cacheControl(CacheControl.FORCE_NETWORK).build()
        return Net.client.newCall(req).execute().use { Api(it.code, it.body?.string().orEmpty()) }
    }

    /** Simkl's v2 OAuth endpoints take form fields, not JSON. */
    private fun postForm(url: String, fields: Map<String, String>): Api {
        val body = okhttp3.FormBody.Builder().also { b -> fields.forEach { (k, v) -> b.add(k, v) } }.build()
        val req = Request.Builder().url(url).post(body).header("User-Agent", "Movio/$appVersion").cacheControl(CacheControl.FORCE_NETWORK).build()
        return Net.client.newCall(req).execute().use { Api(it.code, it.body?.string().orEmpty()) }
    }

    /**
     * Renews a token that is close to expiry (or, with [force], one the service has just rejected). Returns true when a
     * usable token is stored afterwards. A 7-day token is not refreshed just because it is not an 8-day one: the old
     * "less than a week left" rule fired on every call the moment sign-in finished, and the rotating refresh tokens
     * then invalidated each other.
     */
    private fun refresh(s: Svc, force: Boolean = false): Boolean = synchronized(tokenLock) {
        val now = System.currentTimeMillis() / 1000
        val exp = sp.getLong(key(s, "expires"), 0)
        val fresh = exp > 0 && exp - now > 6 * 3600
        if (fresh && !force) return@synchronized false
        // a request that was already in flight when another thread renewed the token: retry with the new one
        if (force && fresh && now - (lastRefreshMs[s] ?: 0) < 15) return@synchronized true
        val ref = sp.getString(key(s, "refresh"), "").orEmpty()
        if (ref.isEmpty()) return@synchronized false
        val r = if (s == Svc.Trakt) {
            runCatching {
                postRaw("https://api.trakt.tv/oauth/token", JSONObject().put("refresh_token", ref).put("client_id", TRAKT_ID)
                    .put("redirect_uri", "urn:ietf:wg:oauth:2.0:oob").put("grant_type", "refresh_token"))
            }.getOrNull()
        } else {
            runCatching {
                postForm("https://api.simkl.com/oauth2/token", mapOf("grant_type" to "refresh_token", "client_id" to SIMKL_ID, "refresh_token" to ref))
            }.getOrNull()
        } ?: return@synchronized false
        if (r.code != 200) return@synchronized false
        val o = runCatching { JSONObject(r.body) }.getOrNull() ?: return@synchronized false
        if (o.optString("access_token").isEmpty()) return@synchronized false
        if (s == Svc.Trakt) saveTrakt(o) else saveSimkl(o, v2 = true)
        lastRefreshMs[s] = now
        true
    }

    private fun saveTrakt(o: JSONObject) {
        val now = System.currentTimeMillis() / 1000
        val created = o.optLong("created_at").takeIf { it > 0 } ?: now
        // Trakt's access token is good for 7 days; a response without expires_in still gets a sane window instead of
        // expiring in 1970 and forcing a refresh on every request.
        val ttl = o.optLong("expires_in").takeIf { it > 0 } ?: 7 * 24 * 3600
        val e = sp.edit().putString(key(Svc.Trakt, "access"), o.optString("access_token"))
            .putLong(key(Svc.Trakt, "expires"), created + ttl)
        o.optString("refresh_token").takeIf { it.isNotEmpty() }?.let { e.putString(key(Svc.Trakt, "refresh"), it) }
        e.apply()
    }

    /** Simkl v2 hands out a refresh token; the old PIN flow does not (its token does not expire). */
    private fun saveSimkl(o: JSONObject, v2: Boolean) {
        val e = sp.edit().putString(key(Svc.Simkl, "access"), o.optString("access_token"))
        if (v2) {
            o.optString("refresh_token").takeIf { it.isNotEmpty() }?.let { e.putString(key(Svc.Simkl, "refresh"), it) }
            val ttl = o.optLong("expires_in").takeIf { it > 0 } ?: 7 * 24 * 3600
            e.putLong(key(Svc.Simkl, "expires"), System.currentTimeMillis() / 1000 + ttl)
        } else {
            e.remove(key(Svc.Simkl, "refresh")).remove(key(Svc.Simkl, "expires"))
        }
        e.apply()
    }

    /** One request as the signed-in user. Throws with a readable message when it fails. */
    private fun call(s: Svc, method: String, path: String, body: JSONObject? = null, fatal: Boolean = true): String {
        if (sp.getString(key(s, "access"), "").orEmpty().isEmpty()) throw IllegalStateException("${s.label} is not connected")
        refresh(s)
        var r = execute(s, method, path, body)
        if (r.code == 401) { // expired, or another grant refreshed it: renew once and retry before giving up the account
            if (refresh(s, force = true)) r = execute(s, method, path, body)
        }
        if (r.code == 403 && s == Svc.Simkl) throw IllegalStateException("Simkl access is read-only: disconnect and connect again to allow writing")
        if (r.code == 401) {
            if (fatal) disconnect(s)
            throw IllegalStateException("${s.label} access was revoked")
        }
        if (r.code >= 300) throw IllegalStateException("${s.label}: HTTP ${r.code} ${r.body.take(100).replace(Regex("\\s+"), " ")}")
        return r.body
    }

    private fun execute(s: Svc, method: String, path: String, body: JSONObject?): Api {
        var p = path
        if (s == Svc.Simkl) p += (if ('?' in p) "&" else "?") + "client_id=$SIMKL_ID&app-name=movio&app-version=" + URLEncoder.encode(appVersion, "UTF-8")
        val rb = if (method == "GET") null else (body?.toString() ?: "{}").toRequestBody(JSON)
        val b = Request.Builder().url(s.base + p).method(method, rb).header("User-Agent", "Movio/$appVersion").header("Content-Type", "application/json")
            .header("Authorization", "Bearer " + sp.getString(key(s, "access"), "")).cacheControl(CacheControl.FORCE_NETWORK)
        if (s == Svc.Trakt) b.header("trakt-api-version", "2").header("trakt-api-key", TRAKT_ID) else b.header("simkl-api-key", SIMKL_ID)
        return Net.client.newCall(b.build()).execute().use { Api(it.code, it.body?.string().orEmpty()) }
    }

    // ------------------------------------------------------------------ sign in with a code

    class Device(val svc: Svc, val code: String, val url: String, val interval: Int, val until: Long, val device: String, val v2: Boolean) {
        /** The sign-in page with the code filled in, so the person only has to approve. */
        fun link(): String {
            if (code.isEmpty() || url.contains(code)) return url
            if (url.contains("simkl")) return url.trimEnd('/') + "/" + URLEncoder.encode(code, "UTF-8")
            return url.replace("://trakt.tv/", "://auth.trakt.tv/") + "?user_code=" + URLEncoder.encode(code, "UTF-8")
        }
    }

    var pending: Map<Svc, Device> by mutableStateOf(emptyMap()); private set
    var failure: Map<Svc, String> by mutableStateOf(emptyMap()); private set

    private fun setPending(s: Svc, d: Device?) { pending = pending.toMutableMap().also { if (d == null) it.remove(s) else it[s] = d }; version++ }
    private fun setFailure(s: Svc, m: String?) { failure = failure.toMutableMap().also { if (m == null) it.remove(s) else it[s] = m }; version++ }

    private fun startLogin(s: Svc): Device {
        val id = clientId(s)
        if (s == Svc.Simkl) {
            runCatching {
                val r = postForm("https://api.simkl.com/oauth2/device", mapOf("client_id" to id, "scope" to "media:read media:write"))
                val o = JSONObject(r.body)
                if (r.code == 200 && o.optString("user_code").isNotEmpty()) return Device(s, o.optString("user_code"), o.optString("verification_uri_complete").ifEmpty { o.optString("verification_uri").ifEmpty { "https://simkl.com/pin" } }, maxOf(o.optInt("interval"), 5), System.currentTimeMillis() + o.optLong("expires_in") * 1000, o.optString("device_code"), true)
            }
            val req = Request.Builder().url("https://api.simkl.com/oauth/pin?client_id=$id").header("User-Agent", "Movio/$appVersion").cacheControl(CacheControl.FORCE_NETWORK).build()
            val o = Net.client.newCall(req).execute().use { JSONObject(it.body?.string().orEmpty()) }
            if (o.optString("user_code").isEmpty()) throw IllegalStateException("Simkl did not give a code")
            return Device(s, o.optString("user_code"), o.optString("verification_url").ifEmpty { "https://simkl.com/pin" }, maxOf(o.optInt("interval"), 5), System.currentTimeMillis() + o.optLong("expires_in") * 1000, o.optString("user_code"), false)
        }
        val r = postRaw("https://api.trakt.tv/oauth/device/code", JSONObject().put("client_id", id))
        val o = runCatching { JSONObject(r.body) }.getOrDefault(JSONObject())
        if (r.code != 200 || o.optString("user_code").isEmpty()) throw IllegalStateException("Trakt refused the app key (HTTP ${r.code})")
        return Device(s, o.optString("user_code"), o.optString("verification_url").ifEmpty { "https://trakt.tv/activate" }, maxOf(o.optInt("interval"), 5), System.currentTimeMillis() + o.optLong("expires_in") * 1000, o.optString("device_code"), false)
    }

    /** One check of a pending sign-in: true once linked, false to keep waiting, an exception when it is over. */
    private fun poll(d: Device): Boolean {
        if (System.currentTimeMillis() > d.until) throw IllegalStateException("the code expired")
        val s = d.svc; val id = clientId(s)
        if (s == Svc.Simkl && d.v2) {
            val r = runCatching { postForm("https://api.simkl.com/oauth2/token", mapOf("client_id" to id, "device_code" to d.device, "grant_type" to "urn:ietf:params:oauth:grant-type:device_code")) }.getOrNull() ?: return false
            val o = runCatching { JSONObject(r.body) }.getOrDefault(JSONObject())
            if (r.code == 200 && o.optString("access_token").isNotEmpty()) {
                if (!o.optString("scope").contains("media:write")) throw IllegalStateException("Simkl gave read-only access")
                saveSimkl(o, v2 = true); who(s); return true
            }
            return false
        }
        if (s == Svc.Simkl) {
            val req = Request.Builder().url("https://api.simkl.com/oauth/pin/${URLEncoder.encode(d.device, "UTF-8")}?client_id=$id").header("User-Agent", "Movio/$appVersion").cacheControl(CacheControl.FORCE_NETWORK).build()
            val o = runCatching { Net.client.newCall(req).execute().use { JSONObject(it.body?.string().orEmpty()) } }.getOrNull() ?: return false
            if (o.optString("access_token").isEmpty()) return false
            saveSimkl(o, v2 = false); who(s); return true
        }
        val r = runCatching { postRaw("https://api.trakt.tv/oauth/device/token", JSONObject().put("code", d.device).put("client_id", id)) }.getOrNull() ?: return false
        when (r.code) {
            200 -> { saveTrakt(JSONObject(r.body)); who(s); return true }
            404, 409 -> throw IllegalStateException("the code is not valid any more")
            410 -> throw IllegalStateException("the code expired")
            418 -> throw IllegalStateException("sign-in was denied")
        }
        return false
    }

    private fun who(s: Svc) {
        val name = runCatching {
            // not fatal: /users/settings failing once should never wipe the token the person just approved
            val o = JSONObject(call(s, "GET", "/users/settings", fatal = false)).optJSONObject("user")
            if (s == Svc.Trakt) o?.optString("name").orEmpty().ifEmpty { o?.optString("username").orEmpty() } else o?.optString("name").orEmpty()
        }.getOrDefault("")
        sp.edit().putString(key(s, "user"), name.ifEmpty { "Connected" }).apply()
    }

    /** Asks the service for a code and waits (in the background) until the person approves it on its page. [open] shows the page. */
    fun connect(s: Svc, open: (String) -> Unit) {
        scope.launch {
            setFailure(s, null)
            val d = try { startLogin(s) } catch (e: Exception) { setFailure(s, "Could not start sign-in: ${e.message}"); return@launch }
            setPending(s, d)
            open(d.link())
            while (pending[s] === d) {
                delay(d.interval * 1000L)
                if (pending[s] !== d) return@launch
                try {
                    if (poll(d)) { setPending(s, null); syncNow(); return@launch }
                } catch (e: Exception) { setPending(s, null); setFailure(s, "Sign-in failed: ${e.message}"); return@launch }
            }
        }
    }

    fun cancel(s: Svc) = setPending(s, null)

    // ------------------------------------------------------------------ pushing

    private fun ids(m: Mini) = JSONObject().put("ids", JSONObject().put("imdb", m.id))
    private fun each(f: (Svc) -> Unit) { for (s in Svc.entries) if (connected(s)) scope.launch { runCatching { f(s) } } }

    /** A film or episode was finished. */
    fun markWatched(m: Mini, season: Int, episode: Int) {
        if (noMark || !m.id.startsWith("tt") || !anyConnected()) return
        each { s ->
            val body = if (m.type == "series" || season > 0)
                JSONObject().put("shows", JSONArray().put(ids(m).put("seasons", JSONArray().put(JSONObject().put("number", season).put("episodes", JSONArray().put(JSONObject().put("number", episode)))))))
            else JSONObject().put("movies", JSONArray().put(ids(m)))
            call(s, "POST", "/sync/history", body)
        }
    }

    /** My List gained or lost a title. */
    fun listChanged(m: Mini, added: Boolean) {
        if (noList || !m.id.startsWith("tt") || !anyConnected()) return
        val key = if (m.type == "series") "shows" else "movies"
        each { s ->
            when {
                s == Svc.Trakt && added -> call(s, "POST", "/sync/watchlist", JSONObject().put(key, JSONArray().put(ids(m))))
                s == Svc.Trakt -> call(s, "POST", "/sync/watchlist/remove", JSONObject().put(key, JSONArray().put(ids(m))))
                added -> call(s, "POST", "/sync/add-to-list", JSONObject().put(key, JSONArray().put(ids(m).put("to", "plantowatch")))) // Simkl cannot take a title off, so removals stay local
            }
        }
    }

    /** Playback report: "start" (shows as watching now), "pause" (saves the resume point), "stop" (closed). */
    fun scrobble(action: String, m: Mini, season: Int, episode: Int, pct: Double) {
        if (noMark || !m.id.startsWith("tt") || pct < 0 || pct > 100 || !anyConnected()) return
        val body = JSONObject().put("progress", (pct * 100).toInt() / 100.0)
        if (m.type == "series" || season > 0) body.put("show", ids(m)).put("episode", JSONObject().put("season", season).put("number", episode)) else body.put("movie", ids(m))
        if (connected(Svc.Trakt)) when {
            action == "start" -> scope.launch { runCatching { call(Svc.Trakt, "POST", "/scrobble/start", body) } }
            pct >= 3 && pct < 90 -> scope.launch { runCatching { call(Svc.Trakt, "POST", "/scrobble/pause", body) } }
        }
        if (connected(Svc.Simkl) && (action == "start" || pct >= 1)) scope.launch { runCatching { call(Svc.Simkl, "POST", "/scrobble/$action", body) } }
    }

    // ------------------------------------------------------------------ pulling

    private fun parseTime(s: String): Long = runCatching { Instant.parse(s).toEpochMilli() }.getOrDefault(System.currentTimeMillis())

    /** A signed-in Trakt GET (used by the personal Home rows). */
    fun traktGet(path: String): String = call(Svc.Trakt, "GET", path)

    private fun mini(e: JSONObject?, type: String): Mini? {
        val imdb = e?.optJSONObject("ids")?.optString("imdb").orEmpty()
        if (!imdb.startsWith("tt")) return null
        return Mini(imdb, type, e!!.optString("title"), e.optInt("year").takeIf { it > 0 }?.toString().orEmpty())
    }

    private fun pullList(want: (Svc) -> Boolean): Int {
        val found = ArrayList<Mini>()
        var err: Exception? = null
        if (connected(Svc.Trakt) && want(Svc.Trakt)) for (t in listOf("movies", "shows")) try {
            val a = JSONArray(call(Svc.Trakt, "GET", "/sync/watchlist/$t/added/desc?limit=1000"))
            for (i in 0 until a.length()) { val x = a.getJSONObject(i); (mini(x.optJSONObject("movie"), "movie") ?: mini(x.optJSONObject("show"), "series"))?.let { found += it } }
        } catch (e: Exception) { err = e }
        if (connected(Svc.Simkl) && want(Svc.Simkl)) for (kind in listOf("movies", "shows")) try {
            val o = JSONObject(call(Svc.Simkl, "GET", "/sync/all-items/$kind/plantowatch"))
            o.optJSONArray("movies")?.let { a -> for (i in 0 until a.length()) mini(a.getJSONObject(i).optJSONObject("movie"), "movie")?.let { found += it } }
            o.optJSONArray("shows")?.let { a -> for (i in 0 until a.length()) mini(a.getJSONObject(i).optJSONObject("show"), "series")?.let { found += it } }
        } catch (e: Exception) { err = e }
        val n = if (noList) 0 else store.addToList(found)
        if (err != null && found.isEmpty()) throw err
        return n
    }

    /** Repeats removals made here that a service may have missed; Simkl has no remove call, so there the note only keeps the title from coming back. Notes older than 30 days are dropped. */
    private fun pushRemovals() {
        if (noList) return
        val now = System.currentTimeMillis() / 1000
        val stale = ArrayList<String>(); val ids2 = ArrayList<String>(); val list = JSONArray()
        for ((id, at) in store.gone()) {
            if (now - at > 30 * 86400) stale += id else if (id.startsWith("tt")) { ids2 += id; list.put(JSONObject().put("ids", JSONObject().put("imdb", id))) }
        }
        if (list.length() > 0 && connected(Svc.Trakt)) {
            val ok = runCatching { call(Svc.Trakt, "POST", "/sync/watchlist/remove", JSONObject().put("movies", list).put("shows", list)) }.isSuccess
            if (ok && !connected(Svc.Simkl)) stale += ids2
        }
        if (stale.isNotEmpty()) store.forgetGone(stale)
    }

    private fun pushList() {
        pushRemovals()
        if (noList) return
        val movies = JSONArray(); val shows = JSONArray()
        for (m in store.watchlist()) { if (!m.id.startsWith("tt")) continue; if (m.type == "series") shows.put(ids(m)) else movies.put(ids(m)) }
        if (movies.length() + shows.length() == 0) return
        if (connected(Svc.Trakt)) call(Svc.Trakt, "POST", "/sync/watchlist", JSONObject().put("movies", movies).put("shows", shows))
        if (connected(Svc.Simkl)) {
            fun tag(a: JSONArray) = JSONArray().also { n -> for (i in 0 until a.length()) n.put(a.getJSONObject(i).put("to", "plantowatch")) }
            call(Svc.Simkl, "POST", "/sync/add-to-list", JSONObject().put("movies", tag(movies)).put("shows", tag(shows)))
        }
    }

    /** Everything the account marked as watched. */
    private fun fetchWatched(s: Svc): List<Progress> {
        val out = ArrayList<Progress>()
        fun film(m: Mini, at: Long) = out.add(Progress(m, 0, 0, 1, 1, at))
        fun show(x: JSONObject, last: String) {
            val m = mini(x.optJSONObject("show"), "series") ?: return
            val ss = x.optJSONArray("seasons") ?: return
            for (i in 0 until ss.length()) {
                val se = ss.getJSONObject(i); val n = se.optInt("number"); if (n <= 0) continue
                val eps = se.optJSONArray("episodes") ?: continue
                for (k in 0 until eps.length()) { val e = eps.getJSONObject(k); out.add(Progress(m, n, e.optInt("number"), 1, 1, parseTime(e.optString("last_watched_at").ifEmpty { e.optString("watched_at").ifEmpty { last } }))) }
            }
        }
        if (s == Svc.Trakt) {
            JSONArray(call(s, "GET", "/sync/watched/movies")).let { a -> for (i in 0 until a.length()) { val x = a.getJSONObject(i); mini(x.optJSONObject("movie"), "movie")?.let { film(it, parseTime(x.optString("last_watched_at"))) } } }
            JSONArray(call(s, "GET", "/sync/watched/shows")).let { a -> for (i in 0 until a.length()) show(a.getJSONObject(i), a.getJSONObject(i).optString("last_watched_at")) }
        } else {
            JSONObject(call(s, "GET", "/sync/all-items/movies/completed")).optJSONArray("movies")?.let { a -> for (i in 0 until a.length()) { val x = a.getJSONObject(i); mini(x.optJSONObject("movie"), "movie")?.let { film(it, parseTime(x.optString("last_watched_at"))) } } }
            JSONObject(call(s, "GET", "/sync/all-items/shows?extended=full&episode_watched_at=yes&include_all_episodes=yes")).optJSONArray("shows")?.let { a -> for (i in 0 until a.length()) show(a.getJSONObject(i), a.getJSONObject(i).optString("last_watched_at")) }
        }
        return out
    }

    /** Resume points the services hold (their Continue Watching), for titles started in another app. */
    private fun pullPlayback(want: (Svc) -> Boolean): Int {
        val items = ArrayList<Progress>()
        for (s in Svc.entries) {
            if (!connected(s) || !want(s)) continue
            val a = runCatching { JSONArray(call(s, "GET", if (s == Svc.Trakt) "/sync/playback?extended=full" else "/sync/playback")) }.getOrNull() ?: continue
            for (i in 0 until a.length()) {
                val x = a.getJSONObject(i); val pct = x.optDouble("progress")
                if (pct < 1 || pct >= 95) continue
                val at = parseTime(x.optString("paused_at"))
                if (x.optString("type") == "movie") {
                    val m = mini(x.optJSONObject("movie"), "movie") ?: continue
                    val run = x.optJSONObject("movie")?.optInt("runtime") ?: 0
                    if (run > 0) items.add(Progress(m, 0, 0, (run * 60000L * pct / 100).toLong(), run * 60000L, at))
                } else if (x.optString("type") == "episode") {
                    val m = mini(x.optJSONObject("show") ?: x.optJSONObject("anime"), "series") ?: continue
                    val ep = x.optJSONObject("episode") ?: continue
                    val run = ep.optInt("runtime"); if (ep.optInt("season") < 1 || run <= 0) continue
                    items.add(Progress(m, ep.optInt("season"), ep.optInt("number"), (run * 60000L * pct / 100).toLong(), run * 60000L, at))
                }
            }
        }
        return store.mergeProgress(items, onlyMissing = false)
    }

    /** Sends what was finished here and is not on the account yet. */
    private fun pushLocal(want: (Svc) -> Boolean): Int {
        val done = sp.getStringSet("synced", emptySet())!!.toMutableSet()
        var pulled = 0
        for (s in Svc.entries) {
            if (!connected(s)) continue
            val tag = s.name.take(1) + "|"
            // nothing changed on the service and nothing new here: no request at all
            val fresh = store.allProgress().any { it.mini.id.startsWith("tt") && it.durationMs > 0 && it.fraction >= 0.9f && (tag + it.key) !in done }
            if (!want(s) && !fresh) continue
            val remote = fetchWatched(s)
            val onService = remote.map { it.key }.toHashSet()
            pulled += store.mergeProgress(remote, onlyMissing = true)
            val movies = JSONArray(); val shows = HashMap<String, JSONObject>(); val keys = ArrayList<String>()
            for (p in store.allProgress()) {
                if (!p.mini.id.startsWith("tt") || p.durationMs <= 0 || p.fraction < 0.9f || p.key in onService || (tag + p.key) in done) continue
                val at = Instant.ofEpochMilli(p.at).toString()
                if (p.season == 0 && p.mini.type != "series") movies.put(ids(p.mini).put("watched_at", at))
                else {
                    val sh = shows.getOrPut(p.mini.id) { ids(p.mini).put("seasons", JSONArray()) }
                    val ss = sh.getJSONArray("seasons")
                    var season: JSONObject? = null
                    for (i in 0 until ss.length()) if (ss.getJSONObject(i).optInt("number") == p.season) season = ss.getJSONObject(i)
                    if (season == null) { season = JSONObject().put("number", p.season).put("episodes", JSONArray()); ss.put(season) }
                    season.getJSONArray("episodes").put(JSONObject().put("number", p.episode).put("watched_at", at))
                }
                keys += tag + p.key
            }
            if (keys.isNotEmpty()) {
                val body = JSONObject().put("movies", movies).put("shows", JSONArray(shows.values.toList()))
                call(s, "POST", "/sync/history", body)
                done += keys
            }
            // titles still being watched: Trakt keeps the resume point, Simkl lists the show as "watching"
            val watching = JSONArray(); var sent = 0
            for (p in store.allProgress()) {
                val k = tag + "p${p.at}|${p.key}"
                if (!p.mini.id.startsWith("tt") || p.durationMs <= 0 || p.fraction < 0.03f || p.fraction >= 0.9f || k in done || sent >= 25) continue
                sent++
                if (s == Svc.Trakt) scrobble("stop", p.mini, p.season, p.episode, p.fraction * 100.0)
                else if (p.mini.type == "series" || p.season > 0) watching.put(ids(p.mini).put("to", "watching"))
                done += k
            }
            if (s == Svc.Simkl && watching.length() > 0) call(s, "POST", "/sync/add-to-list", JSONObject().put("shows", watching))
        }
        sp.edit().putStringSet("synced", done).apply()
        return pulled
    }

    /** Trakt own Continue Watching: for each show the episode to watch next. The show moves there when that is further along than what this phone has. */
    private fun pullUpNext(want: (Svc) -> Boolean): Int {
        if (!connected(Svc.Trakt) || !want(Svc.Trakt)) return 0
        val a = JSONArray(call(Svc.Trakt, "GET", "/sync/progress/up_next?intent=continue&limit=40"))
        var n = 0
        for (i in 0 until a.length()) {
            val x = a.getJSONObject(i)
            val m = mini(x.optJSONObject("show"), "series") ?: continue
            val pr = x.optJSONObject("progress") ?: continue
            val next = pr.optJSONObject("next_episode") ?: continue
            val s = next.optInt("season"); val e = next.optInt("number")
            if (s < 1) continue
            val cur = store.latest(m.id)
            val further = cur == null || s > cur.season || (s == cur.season && e > cur.episode)
            if (cur != null && cur.durationMs > 0 && cur.fraction < 0.95f && !further) continue // a resume point here is at or past it
            if (cur != null && cur.season == s && cur.episode == e) continue
            store.setProgress(Progress(m, s, e, 11, 10000, parseTime(pr.optString("last_watched_at")))) // a sliver, so the show is listed under Continue Watching at the next episode
            n++
        }
        return n
    }

    /** The service tiny "something changed" stamp (empty when it cannot be read). */
    private fun activities(s: Svc): String = runCatching { JSONObject(call(s, "GET", if (s == Svc.Simkl) "/sync/activities" else "/sync/last_activities")).optString("all") }.getOrDefault("")

    /** The whole round trip. Returns a one-line result for the page. */
    fun syncNow(force: Boolean = true) {
        if (syncing || !anyConnected()) return
        syncing = true
        scope.launch {
            var msg: String
            try {
                var list = 0; var watched = 0; var err: Exception? = null
                for (s in Svc.entries) if (connected(s) && user(s).isBlank()) runCatching { who(s) }
                // a service is only asked for its lists when its "last activity" stamp moved (the services ask apps to work this way)
                val stamps = HashMap<Svc, String>(); val changed = HashSet<Svc>()
                for (s in Svc.entries) if (connected(s)) {
                    val st = activities(s); stamps[s] = st
                    if (force || st.isEmpty() || st != sp.getString(key(s, "stamp"), "")) changed += s
                }
                val want = { s: Svc -> s in changed }
                try { list = pullList(want) } catch (e: Exception) { err = e }
                if (changed.isNotEmpty()) try { pushList() } catch (e: Exception) { if (err == null) err = e }
                try { watched += pushLocal(want) } catch (e: Exception) { if (err == null) err = e }
                try { watched += pullPlayback(want) } catch (e: Exception) { if (err == null) err = e }
                try { watched += pullUpNext(want) } catch (e: Exception) { if (err == null) err = e }
                if (err == null) for ((s, v) in stamps) if (v.isNotEmpty()) sp.edit().putString(key(s, "stamp"), v).apply() // read before fetching, so a change made meanwhile is picked up next round
                lastSync = System.currentTimeMillis()
                msg = if (err != null) "Sync problem: ${err.message}" else if (list + watched > 0) "Synced · $list new on My List, $watched watched" else "Synced · everything is up to date"
            } catch (e: Exception) { msg = "Sync problem: ${e.message}" }
            lastMessage = msg
            syncing = false
            version++
            onChanged()
        }
    }

    /** Called when a sync brought something new, so the lists redraw. */
    var onChanged: () -> Unit = {}

    /** Continuous sync while the app is open: shortly after launch, then every few minutes. */
    fun auto() {
        scope.launch {
            delay(6000)
            while (true) {
                if (anyConnected()) syncNow(force = false)
                delay(5 * 60 * 1000L)
            }
        }
    }
}
