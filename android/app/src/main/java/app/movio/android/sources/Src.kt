package app.movio.android.sources

/** One playable source (a provider stream or an addon stream). */
class Src {
    var id = ""
    var name = ""
    var title = ""
    var url = ""
    var key = ""
    var torrent = false
    var magnet = ""
    var infoHash = ""
    var fileIdx: Int? = null
    var seeders = 0
    var quality = ""
    var hls = false
    var subs: List<SubTrack> = emptyList()
    var source = ""
    var repo = ""
    var headers: Map<String, String> = emptyMap()
    var filename = ""
    var description = ""
    var addonNames: List<String> = emptyList()

    // runtime state (probe / scoring)
    var probed = false
    var ok = false
    var health = ""
    var ms = 0
    var matchScore = 0.0
    var matchAccepted = false
    var score = 0.0

    // computed by the desktop's Go ranking code (GoRank.apply); empty until a source has been ranked
    var lang = ""            // Src.Language()
    var display = ""         // Src.DisplayName()
    var qpx = 0              // Src.QualityPx()
    var badgeList: List<String> = emptyList()
    var gb = 0.0             // ParseSizeGB(name, title)
    var langTier = 0         // LangTier()
    var primeFirst = false   // IsPrimeCandidate(first = true)
    var primeRest = false    // IsPrimeCandidate(first = false)
    var plainSrc = ""        // Plain(source)
    var desc = ""            // StripLangTags(Label())

    val isTorrent get() = torrent || infoHash.isNotEmpty()

    fun label(): String {
        val t = title.replace("\n", " \u00B7 ")
        return if (t.length > 110) t.take(110) + "\u2026" else t
    }
}

data class SubTrack(val url: String, val lang: String)

/** What the title is, so streams can be checked against it. */
class Hints(
    val titles: List<String>,
    val type: String,
    var year: Int = 0,
    var premiereYr: Int = 0,
    val season: Int = 0,
    val episode: Int = 0,
    var seasonTitle: String = "",
    val seasonNames: Map<Int, String> = emptyMap(),
)