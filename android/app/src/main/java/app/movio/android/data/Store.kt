package app.movio.android.data

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

/** Watchlist and watch progress, kept as one small JSON document in app storage. */
class Store(ctx: Context) {
    private val prefs = ctx.getSharedPreferences("movio", Context.MODE_PRIVATE)
    /** Each profile keeps its own list, progress and playlists: the first ("Main") uses the plain keys, the others a suffix. */
    private var pid = Profiles.MAIN
    private fun k(base: String) = if (pid == Profiles.MAIN) base else "$base:$pid"
    private var list: MutableList<Mini> = load("list") { Mini.from(it) }
    private var history: MutableList<Progress> = load("history") { Progress.from(it) }

    /** Playlists you name yourself (the desktop store.go playlists): name to titles, in the order added. */
    private val playlists: MutableMap<String, MutableList<Mini>> = LinkedHashMap<String, MutableList<Mini>>().also { m ->
        runCatching { val o = JSONObject(prefs.getString(k("playlists"), "{}")); o.keys().forEach { k -> val a = o.getJSONArray(k); m[k] = MutableList(a.length()) { i -> Mini.from(a.getJSONObject(i)) } } }
    }

    /** Makes another profile's lists the current ones. */
    fun switchProfile(id: String) {
        if (id == pid) return
        pid = id
        list = load("list") { Mini.from(it) }
        history = load("history") { Progress.from(it) }
        gone.clear(); runCatching { val o = JSONObject(prefs.getString(k("gone"), "{}")); o.keys().forEach { key -> gone[key] = o.getLong(key) } }
        playlists.clear(); runCatching { val o = JSONObject(prefs.getString(k("playlists"), "{}")); o.keys().forEach { key -> val a = o.getJSONArray(key); playlists[key] = MutableList(a.length()) { i -> Mini.from(a.getJSONObject(i)) } } }
    }
    /** Forgets everything a removed profile kept. */
    fun eraseProfile(id: String) { if (id != Profiles.MAIN) prefs.edit().remove("list:$id").remove("history:$id").remove("gone:$id").remove("playlists:$id").apply() }
    fun playlistNames(): List<String> = playlists.keys.sortedBy { it.lowercase() }
    fun playlist(name: String): List<Mini> = playlists[name]?.toList().orEmpty()
    fun inPlaylist(name: String, id: String) = playlists[name]?.any { it.id == id } == true
    fun togglePlaylist(name: String, m: Mini) {
        val l = playlists.getOrPut(name) { mutableListOf() }
        if (!l.removeAll { it.id == m.id }) l.add(m)
        save()
    }
    fun newPlaylist(name: String, m: Mini) { val l = playlists.getOrPut(name) { mutableListOf() }; if (l.none { it.id == m.id }) l.add(m); save() }
    fun deletePlaylist(name: String) { playlists.remove(name); save() }

    /** Titles taken off My List on purpose (id to time): a service that still lists one must not bring it back. */
    private val gone: MutableMap<String, Long> = HashMap<String, Long>().also { m -> runCatching { val o = JSONObject(prefs.getString(k("gone"), "{}")); o.keys().forEach { k -> m[k] = o.getLong(k) } } }
    fun gone(): Map<String, Long> = gone.toMap()
    fun forgetGone(ids: Collection<String>) { if (gone.keys.removeAll(ids.toSet())) save() }

    private fun <T> load(key: String, f: (JSONObject) -> T): MutableList<T> {
        val a = runCatching { JSONArray(prefs.getString(k(key), "[]")) }.getOrDefault(JSONArray())
        return MutableList(a.length()) { f(a.getJSONObject(it)) }
    }

    private class Snap(val kl: String, val kh: String, val kg: String, val kp: String, val l: List<Mini>, val h: List<Progress>, val g: Map<String, Long>, val p: Map<String, List<Mini>>)
    private val latest = java.util.concurrent.ConcurrentHashMap<String, Snap>() // newest unsaved copy per profile
    private val io = java.util.concurrent.Executors.newSingleThreadExecutor { r -> Thread(r, "store-save").also { it.isDaemon = true } }

    /**
     * Copies what changed (cheap) and writes it on a background thread: turning the whole history into JSON used to run on the main
     * thread every few seconds while a film played, a regular stutter. Several quick saves collapse into the newest one.
     */
    private fun save() {
        val snap = Snap(k("list"), k("history"), k("gone"), k("playlists"), list.toList(), history.toList(), HashMap(gone), playlists.mapValues { it.value.toList() })
        latest[snap.kl] = snap
        io.execute {
            for (key in latest.keys.toList()) { val s = latest.remove(key) ?: continue
            runCatching {
                prefs.edit()
                    .putString(s.kl, JSONArray(s.l.map { it.toJson() }).toString())
                    .putString(s.kh, JSONArray(s.h.map { it.toJson() }).toString())
                    .putString(s.kg, JSONObject(s.g as Map<*, *>).toString())
                    .putString(s.kp, JSONObject().also { o -> s.p.forEach { (k, v) -> o.put(k, JSONArray(v.map { it.toJson() })) } }.toString())
                    .apply()
            } }
        }
    }

    fun watchlist(): List<Mini> = list.toList()
    fun inList(id: String) = list.any { it.id == id }

    fun toggleList(m: Mini): Boolean {
        val had = list.removeAll { it.id == m.id }
        if (!had) { list.add(0, m); gone.remove(m.id) } else gone[m.id] = System.currentTimeMillis() / 1000
        save()
        return !had
    }

    fun setProgress(p: Progress) {
        history.removeAll { it.key == p.key }
        history.add(0, p)
        if (history.size > 200) history = history.take(200).toMutableList()
        save()
    }

    /** Unfinished titles, newest first, one entry per title. */
    fun continueWatching(): List<Progress> =
        history.filter { it.durationMs > 0 && it.fraction in 0.02f..0.93f }.distinctBy { it.mini.id }

    /** Everything watched, newest first, one entry per title. */
    fun watched(): List<Progress> = history.distinctBy { it.mini.id }

    fun latest(id: String): Progress? = history.firstOrNull { it.mini.id == id }

    /** Where one episode (or a film) was left, by its progress key. */
    fun progressOf(key: String): Progress? = history.firstOrNull { it.key == key }

    fun allProgress(): List<Progress> = history.toList()

    /** Adds titles that are not on My List yet (at the end); returns how many were new. */
    fun addToList(minis: List<Mini>): Int {
        val have = list.map { it.id }.toHashSet(); have.addAll(gone.keys); var n = 0
        for (m in minis) if (have.add(m.id)) { list.add(m); n++ }
        if (n > 0) save()
        return n
    }

    /**
     * Brings in what a service reports. With [onlyMissing] a title this phone already knows is left alone; otherwise a row
     * is replaced only when the service has a newer one at a different spot. Returns how many rows were new or replaced.
     */
    fun mergeProgress(items: List<Progress>, onlyMissing: Boolean): Int {
        var n = 0
        val byKey = HashMap<String, Progress>().also { m -> history.forEach { m[it.key] = it } }
        for (p in items) {
            val old = byKey[p.key]
            if (old != null) {
                if (onlyMissing || old.at >= p.at) continue
                if (old.durationMs > 0 && kotlin.math.abs(old.fraction - p.fraction) < 0.01f) continue
            }
            byKey[p.key] = p; n++
        }
        if (n > 0) { history = byKey.values.sortedByDescending { it.at }.take(2000).toMutableList(); save() }
        return n
    }

    fun clearList() { list.clear(); save() }
    fun clearHistory() { history.clear(); save() }

    /** Everything kept, as one document (for a backup file). */
    fun export(): String = JSONObject().put("list", JSONArray(list.map { it.toJson() })).put("history", JSONArray(history.map { it.toJson() }))
        .put("playlists", JSONObject().also { o -> playlists.forEach { (k, v) -> o.put(k, JSONArray(v.map { it.toJson() })) } }).toString()

    /** Replaces the lists with those of a backup; false when the file is not one of ours. */
    fun import(text: String): Boolean = runCatching {
        val o = JSONObject(text)
        val l = o.getJSONArray("list"); val h = o.getJSONArray("history")
        list = MutableList(l.length()) { Mini.from(l.getJSONObject(it)) }
        history = MutableList(h.length()) { Progress.from(h.getJSONObject(it)) }
        playlists.clear()
        o.optJSONObject("playlists")?.let { p -> p.keys().forEach { k -> val a = p.getJSONArray(k); playlists[k] = MutableList(a.length()) { i -> Mini.from(a.getJSONObject(i)) } } }
        save()
    }.isSuccess

    fun remove(id: String) { history.removeAll { it.mini.id == id }; save() }
}