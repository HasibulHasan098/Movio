package app.movio.android.sources

/**
 * The stream ranking, in Kotlin (see [Rank]). It used to call the desktop's Go code through gomobile: one call across
 * that bridge costs 25-60 ms on a phone, and the player ranks again for every batch and every probe, which made the
 * source list slow to settle. This object keeps the old names so the player and the download sheet do not change.
 */
object GoRank {
    /** sources.RankSources: scores, merges identical streams and orders them. Returns the app's own objects in ranked order. */
    fun rank(input: List<Src>, pref: Int, hints: Hints?, failed: Set<String>): List<Src> = Rank.rank(input, pref, hints, failed)

    /** Recomputes the health-dependent values (scores, prime flags) of these sources, e.g. right after they were probed. */
    fun refresh(list: List<Src>, pref: Int, failed: Set<String>) = Rank.refresh(list, pref, failed)

    fun heightForPref(v: String): Int = Rank.heightForPref(v)
    fun yearOf(s: String): Int = Rank.yearOf(s)
}
