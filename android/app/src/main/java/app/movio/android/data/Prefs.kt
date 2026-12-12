package app.movio.android.data

import android.content.Context
import app.movio.android.sources.Scraper
import org.json.JSONArray

/** Settings kept on the phone. */
object Prefs {
    private fun sp(c: Context) = c.getSharedPreferences("prefs", Context.MODE_PRIVATE)
    fun quality(c: Context) = sp(c).getString("quality", "Auto") ?: "Auto"
    fun setQuality(c: Context, v: String) = sp(c).edit().putString("quality", v).apply()
    /** Every repository the person knows about (the built-in ones plus those they added), in order. */
    fun allRepos(c: Context): List<String> {
        val s = sp(c).getString("repos", null) ?: return Scraper.defaultRepos
        return runCatching { JSONArray(s).let { a -> List(a.length()) { a.getString(it) } } }.getOrDefault(Scraper.defaultRepos).ifEmpty { Scraper.defaultRepos }
    }
    /** Repositories switched off: until the person decides, the built-in ones that are not on by default. */
    fun offRepos(c: Context): Set<String> {
        val s = sp(c).getString("reposOff", null) ?: return Scraper.defaultOff
        return runCatching { JSONArray(s).let { a -> List(a.length()) { a.getString(it) }.toSet() } }.getOrDefault(Scraper.defaultOff)
    }
    fun setOffRepos(c: Context, off: Set<String>) = sp(c).edit().putString("reposOff", JSONArray(off.toList()).toString()).apply()
    /** The repositories that are searched: only the ones switched on. */
    fun repos(c: Context): List<String> { val off = offRepos(c); return allRepos(c).filter { it !in off } }
    fun setRepos(c: Context, l: List<String>) = sp(c).edit().putString("repos", JSONArray(l).toString()).apply()
    /** Stremio-compatible addons you added (name and manifest link): streams come from base/stream/type/id.json. */
    fun addons(c: Context): List<Pair<String, String>> = runCatching { JSONArray(sp(c).getString("addons", "[]")).let { a -> List(a.length()) { a.getJSONObject(it).let { o -> o.optString("name") to o.optString("url") } } } }.getOrDefault(emptyList())
    fun setAddons(c: Context, l: List<Pair<String, String>>) = sp(c).edit().putString("addons", JSONArray(l.map { org.json.JSONObject().put("name", it.first).put("url", it.second) }).toString()).apply()
    fun subsOn(c: Context) = sp(c).getBoolean("subs", false)
    fun setSubsOn(c: Context, v: Boolean) = sp(c).edit().putBoolean("subs", v).apply()
    fun glassPlayer(c: Context) = sp(c).getBoolean("glassPlayer", false)
    fun setGlassPlayer(c: Context, v: Boolean) = sp(c).edit().putBoolean("glassPlayer", v).apply()
    fun glass(c: Context) = sp(c).getBoolean("glass", false)
    fun setGlass(c: Context, v: Boolean) = sp(c).edit().putBoolean("glass", v).apply()
    fun posterSize(c: Context) = sp(c).getString("posterSize", "Balanced") ?: "Balanced"
    fun setPosterSize(c: Context, v: String) = sp(c).edit().putString("posterSize", v).apply()
    fun profile(c: Context) = sp(c).getString("profile", "") ?: ""
    fun setProfile(c: Context, v: String) = sp(c).edit().putString("profile", v).apply()
    fun onboarded(c: Context) = sp(c).getBoolean("onboarded", false)
    fun setOnboarded(c: Context) = sp(c).edit().putBoolean("onboarded", true).apply()

    // the provider that worked last (picked by hand) and how often each one played: the top one is tried first
    fun lastSource(c: Context) = sp(c).getString("lastSource", "") ?: ""
    fun lastLang(c: Context) = sp(c).getString("lastLang", "") ?: ""
    fun setLast(c: Context, src: String, lang: String) = sp(c).edit().putString("lastSource", src).putString("lastLang", lang).apply()
    fun hits(c: Context): Map<String, Int> = runCatching { org.json.JSONObject(sp(c).getString("hits", "{}")).let { o -> o.keys().asSequence().associateWith { o.getInt(it) } } }.getOrDefault(emptyMap())
    fun addHit(c: Context, src: String, n: Int) { if (src.isEmpty()) return; val h = hits(c).toMutableMap(); h[src] = (h[src] ?: 0) + n; sp(c).edit().putString("hits", org.json.JSONObject(h as Map<*, *>).toString()).apply() }

    // --- Provider management (per-provider on/off + user-defined priority order) ---

    /** Provider IDs the user switched off. Empty = all on. */
    fun offProviders(c: Context): Set<String> {
        val s = sp(c).getString("provOff", null) ?: return emptySet()
        return runCatching { JSONArray(s).let { a -> List(a.length()) { a.getString(it) }.toSet() } }.getOrDefault(emptySet())
    }
    fun setOffProviders(c: Context, off: Set<String>) = sp(c).edit().putString("provOff", JSONArray(off.toList()).toString()).apply()

    /** User-defined order: a list of provider IDs from top priority to lowest. IDs not in the list get default priority. */
    fun providerOrder(c: Context): List<String> {
        val s = sp(c).getString("provOrder", null) ?: return emptyList()
        return runCatching { JSONArray(s).let { a -> List(a.length()) { a.getString(it) } } }.getOrDefault(emptyList())
    }
    fun setProviderOrder(c: Context, order: List<String>) = sp(c).edit().putString("provOrder", JSONArray(order).toString()).apply()
}
