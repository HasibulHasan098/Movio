package app.movio.android.sources

import java.net.URLDecoder
import kotlin.math.max
import kotlin.math.min

/**
 * The stream ranking, in Kotlin. It is the same logic as the desktop's internal/sources (rank, score, match, quality
 * and display). It used to call that Go code through gomobile, but one call across that bridge costs 25-60 ms on a
 * phone, and the player ranks again for every batch and every probe; in Kotlin the same work takes well under a
 * millisecond.
 */
object Rank {
    /** The user's provider order (Settings > Priority), so the list follows it. Set by Scraper before a search. */
    @Volatile
    var order: List<String> = emptyList()

    private val prioCache = HashMap<String, Map<String, Int>>()

    // ---------------------------------------------------------------- small helpers

    private fun first(a: String, b: String) = if (a.isNotEmpty()) a else b
    private fun clamp01(n: Double) = max(0.0, min(1.0, n))
    private fun absI(a: Int) = if (a < 0) -a else a
    private fun maxI(a: Int, b: Int) = if (a > b) a else b
    private fun minI(a: Int, b: Int) = if (a < b) a else b
    private fun fields(s: String) = s.trim().split(Regex("\\s+")).filter { it.isNotEmpty() }
    private fun reAll(re: Regex, s: String, with: String) = re.replace(s, with)

    private fun queryUnescape(s: String): String = try {
        s.replace("+", " ").let { URLDecoder.decode(it, "UTF-8") }
    } catch (_: Throwable) { s }

    private fun pathUnescape(s: String): String = try {
        URLDecoder.decode(s, "UTF-8")
    } catch (_: Throwable) { s }

    // ---------------------------------------------------------------- quality (Go quality.go)

    private val reH4k = Regex("(?i)4k|2160|uhd")
    private val reH2k = Regex("(?i)1440|2k|qhd")
    private val reH1080 = Regex("(?i)1080|fhd")
    private val reH720 = Regex("(?i)720|hd")
    private val reH480 = Regex("(?i)480|sd")
    private val reHp = Regex("(?i)(\\d{3,4})p")

    fun parseResHeight(label: String): Int {
        val s = label.lowercase()
        return when {
            reH4k.containsMatchIn(s) -> 2160
            reH2k.containsMatchIn(s) -> 1440
            reH1080.containsMatchIn(s) -> 1080
            reH720.containsMatchIn(s) -> 720
            reH480.containsMatchIn(s) -> 480
            s.contains("360") -> 360
            else -> reHp.find(s)?.groupValues?.get(1)?.toIntOrNull() ?: 0
        }
    }

    fun heightForPref(v: String): Int {
        val s = v.lowercase()
        return when {
            s.contains("4k") || s.contains("2160") -> 2160
            s.contains("2k") || s.contains("1440") -> 1440
            s.contains("720") -> 720
            s.contains("480") -> 480
            else -> 1080
        }
    }

    private val reSize = Regex("(?i)([\\d.]+)\\s*(gb|mb|tb|g|m|t)\\b")

    fun parseSizeGB(vararg vals: String): Double {
        for (v in vals) {
            val m = reSize.find(v) ?: continue
            val n = m.groupValues[1].toDoubleOrNull() ?: 0.0
            val u = m.groupValues[2].lowercase()
            when {
                u.startsWith("t") -> return n * 1024
                u.startsWith("m") -> return n / 1024
            }
            if (n > 0) return n
        }
        return 0.0
    }

    private fun qualityPx(x: Src) = parseResHeight(x.quality)

    fun yearOf(s: String): Int = reYear4.find(s)?.value?.toIntOrNull() ?: 0

    // ---------------------------------------------------------------- display (Go display.go)

    // The invisible joiners and variation selectors: they show as stray boxes in the font. Flags and skin tones are left
    // alone here; they are rare in provider names and the desktop keeps them too.
    private val emojiRe = Regex("[\uFE0F\u200D]")
    private val reSpaces = Regex("\\s+")

    fun plain(s: String): String = reSpaces.replace(emojiRe.replace(s, ""), " ").trim()

    private val reLangTag = Regex("\\[([^\\]]{2,20})\\]")
    private val reMultiTag = Regex("(?i)multi|dual|\\+|,|/|&|\\band\\b|\\s-\\s")
    private val reMultiTitle = Regex("(?i)\\b(multi|dual)[ ._-]?(audio|lang|language)s?\\b")

    fun language(s: Src): String {
        val m = reLangTag.find(s.name)
        if (m != null) {
            val t = m.groupValues[1].trim()
            return if (reMultiTag.containsMatchIn(t)) "Multi" else t
        }
        return if (reMultiTitle.containsMatchIn(s.name + " " + s.title)) "Multi" else ""
    }

    private val reBracket = Regex("\\s*\\[[^\\]]*\\]")
    private val reQualTag = Regex("(?i)^\\s*\\[\\s*(\\d{3,4}p|[248]k|hdr|dv|hevc|\\d+(\\.\\d+)?\\s*(gb|mb))")

    private fun stripLangTags(t: String) = reBracket.replace(t) { m ->
        if (reQualTag.containsMatchIn(m.value)) m.value else ""
    }

    private fun displayName(s: Src): String {
        var n = plain(first(s.source, first(s.name, s.repo))).ifEmpty { "Source" }
        val l = language(s)
        if (l.isNotEmpty()) n += " [$l]"
        return n
    }

    private fun sizeText(gb: Double): String = when {
        gb >= 10 -> "%.0f GB".format(gb)
        gb >= 1 -> "%.1f GB".format(gb)
        gb > 0 -> "${(gb * 1024).toInt()} MB"
        else -> ""
    }

    private val reHDR10p = Regex("(?i)hdr10\\+")
    private val reHDR10 = Regex("(?i)hdr10")
    private val reHDR = Regex("(?i)\\bhdr\\b")
    private val reHEVC = Regex("(?i)x265|hevc")
    private val reAVC = Regex("(?i)h264|avc|x264")
    private val reAtmos = Regex("(?i)atmos")
    private val re51 = Regex("(?i)\\b5\\.1\\b")
    private val re71 = Regex("(?i)\\b7\\.1\\b")
    private val reMulti = Regex("(?i)multi")

    private fun badges(s: Src): List<String> {
        val t = s.title + " " + s.name
        val b = ArrayList<String>()
        when {
            reHDR10p.containsMatchIn(t) -> b.add("HDR10+")
            reHDR10.containsMatchIn(t) -> b.add("HDR10")
            reHDR.containsMatchIn(t) -> b.add("HDR")
        }
        when {
            reHEVC.containsMatchIn(t) -> b.add("HEVC")
            reAVC.containsMatchIn(t) -> b.add("H.264")
        }
        when {
            reAtmos.containsMatchIn(t) -> b.add("ATMOS")
            re51.containsMatchIn(t) -> b.add("5.1")
            re71.containsMatchIn(t) -> b.add("7.1")
            reMulti.containsMatchIn(t) -> b.add("MULTI")
        }
        val sz = sizeText(parseSizeGB(s.name, s.title))
        if (sz.isNotEmpty()) b.add(sz)
        if (s.isTorrent && s.seeders > 0) b.add("${s.seeders} seeders")
        return b
    }

    // ---------------------------------------------------------------- title matching (Go match.go)

    private val wordToArab = mapOf(
        "i" to 1, "one" to 1, "ii" to 2, "two" to 2, "iii" to 3, "three" to 3, "iv" to 4, "four" to 4,
        "v" to 5, "five" to 5, "vi" to 6, "six" to 6, "vii" to 7, "seven" to 7, "viii" to 8, "eight" to 8,
        "ix" to 9, "nine" to 9, "x" to 10, "ten" to 10,
    )

    private val reLeadBr = Regex("^\\[[^\\]]+\\]\\s*")
    private val reHex8 = Regex("\\[[0-9a-fA-F]{8}\\]")
    private val reCh = Regex("(?i)\\b[1257]\\.[01]\\b")
    private val reAud = Regex("(?i)\\b(?:ddp?|eac3|ac3|aac|dts)[\\s._-]?[1257][\\s._-]?[01]\\b")
    private val reUnit = Regex("(?i)\\b\\d+(?:\\.\\d+)?\\s*(?:gbps|mbps|kbps|gb|mb|kb|gib|mib|kib|bit|fps|hz|ch)\\b")
    private val reCodec = Regex("(?i)\\b(?:h\\.?26[45]|x26[45]|av1|mpeg[24]|hevc|avc)\\b")
    private val reRes = Regex("(?i)\\b(?:2160|1440|1080|720|576|480|360)p?\\b")
    private val reYearPar = Regex("\\((?:19|20)\\d{2}\\)")
    private val reYearBr = Regex("\\[(?:19|20)\\d{2}\\]")
    private val reTags = Regex("\\b(?:4k|uhd|fhd|hd|bluray|blu-ray|web-dl|webrip|brrip|dvdrip|hdtv|remux|hdr|sdr|aac|atmos|truehd|dovi|dv)\\b")
    private val rePart = Regex("\\b(part|chapter|vol|volume)\\s+(i{1,3}|iv|v|vi{1,3}|ix|x|one|two|three|four|five|six|seven|eight|nine|ten)\\b")
    private val reNumeral = Regex("\\b(?:i{1,3}|iv|v|vi{1,3}|ix|x|one|two|three|four|five|six|seven|eight|nine|ten)\\b")
    private val reNonWord = Regex("[^\\p{L}\\p{Nd}\\s]")
    private val reThe = Regex("\\bthe\\b")
    private val reYear4 = Regex("(?:19|20)\\d{2}")
    private val reSE = Regex("(?i)\\bS(\\d{1,2})[\\s._-]*E(\\d{1,3})\\b")
    private val reSeasonEp = Regex("(?i)\\bSeason\\s*(\\d{1,2})\\s*Episode\\s*(\\d{1,3})\\b")
    private val reNxM = Regex("(?i)\\b(\\d{1,2})x(\\d{1,3})\\b")

    private fun stripTech(input: String): String {
        var s = reLeadBr.replace(input, "")
        for (re in listOf(reHex8, reCh, reAud, reUnit, reCodec, reRes)) s = re.replace(s, " ")
        return s
    }

    fun normalizeTitle(input: String): String {
        var s = input.trim().lowercase().replace("&", " and ")
        s = stripTech(s)
        s = reYearPar.replace(s, " ")
        s = reYearBr.replace(s, " ")
        s = reTags.replace(s, " ")
        s = rePart.replace(s) { m ->
            val n = wordToArab[m.groupValues[2].lowercase()]
            if (n != null) m.groupValues[1] + " " + n else m.value
        }
        s = reNumeral.replace(s) { m -> wordToArab[m.value.lowercase()]?.toString() ?: m.value }
        s = reNonWord.replace(s, " ")
        s = reThe.replace(s, " ")
        return reSpaces.replace(s, " ").trim()
    }

    private fun jaro(a: String, b: String): Double {
        val s1 = a.toCharArray()
        val s2 = b.toCharArray()
        if (s1.isEmpty() && s2.isEmpty()) return 1.0
        if (s1.isEmpty() || s2.isEmpty()) return 0.0
        var dist = (max(s1.size, s2.size) / 2) - 1
        if (dist < 0) dist = 0
        val m1 = BooleanArray(s1.size)
        val m2 = BooleanArray(s2.size)
        var matches = 0
        for (i in s1.indices) {
            val start = maxI(0, i - dist)
            val end = minI(i + dist + 1, s2.size)
            for (j in start until end) {
                if (m2[j] || s1[i] != s2[j]) continue
                m1[i] = true; m2[j] = true; matches++
                break
            }
        }
        if (matches == 0) return 0.0
        var trans = 0
        var k = 0
        for (i in s1.indices) {
            if (!m1[i]) continue
            while (!m2[k]) k++
            if (s1[i] != s2[k]) trans++
            k++
        }
        val m = matches.toDouble()
        return (m / s1.size + m / s2.size + (m - trans / 2.0) / m) / 3.0
    }

    private fun jaroWinkler(a: String, b: String): Double {
        val j = jaro(a, b)
        if (j < 0.7) return j
        val ra = a.toCharArray()
        val rb = b.toCharArray()
        var prefix = 0
        for (i in 0 until minI(4, minI(ra.size, rb.size))) {
            if (ra[i] == rb[i]) prefix++ else break
        }
        return j + prefix * 0.1 * (1 - j)
    }

    private val reSeqEnd = Regex("(?:part\\s+|chapter\\s+|vol\\s+|volume\\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)$")
    private val reSeqBase = Regex("\\s+(?:part\\s+|chapter\\s+|vol\\s+|volume\\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)$")
    private val reSeqRem = Regex("(?i)^(?:part\\s+|chapter\\s+|vol\\s+|volume\\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)\\b")

    private fun arab(tok: String): String = wordToArab[tok.lowercase()]?.toString() ?: tok.lowercase()

    private fun sequelSuffix(title: String): String =
        reSeqEnd.find(title.trim().lowercase())?.groupValues?.get(1)?.let { arab(it) } ?: ""

    private fun baseTitle(title: String): String =
        reSeqBase.replace(title.trim().lowercase(), "").trim()

    private fun adjacentSequel(base0: String, cand0: String): String {
        val base = base0.trim()
        val cand = cand0.trim()
        if (cand == base) return ""
        var rem = ""
        if (cand.startsWith("$base ")) {
            rem = cand.substring(base.length).trim()
        } else {
            val bt = fields(base)
            val ct = fields(cand)
            if (ct.size > bt.size) {
                var ok = true
                for (i in bt.indices) if (ct[i] != bt[i]) ok = false
                if (ok) rem = ct.subList(bt.size, ct.size).joinToString(" ")
            }
        }
        if (rem.isEmpty()) return ""
        val m = reSeqRem.find(rem) ?: return ""
        return arab(m.groupValues[1])
    }

    private fun numeralMismatch(hints: List<String>, cand: String): Boolean {
        val nc = normalizeTitle(cand)
        if (nc.isEmpty() || hints.isEmpty()) return false
        val targets = HashSet<String>()
        for (h in hints) sequelSuffix(normalizeTitle(h)).takeIf { it.isNotEmpty() }?.let { targets.add(it) }
        for (h in hints) {
            val base = baseTitle(normalizeTitle(h))
            if (base.isEmpty()) continue
            val found = adjacentSequel(base, nc)
            if (found.isEmpty()) continue
            if (targets.isEmpty() || !targets.contains(found)) return true
        }
        return false
    }

    private fun wordsOf(s: String): Set<String> = fields(s).toHashSet()

    private val genericExact = wordsOf(
        "server stream default embed direct auto hls fast vip source vidmoly streamtape filemoon doodstream mixdrop " +
            "superstream upcloud megacloud rabbitstream adaptive torrent voe streamwish luluvdo vidsrc player hubcloud " +
            "gdflix pixeldrain gofile fsl vcloud gdrive drive fastcloud worker cf cloudflare r2 desiupload indiashare " +
            "filepress drop mirror instant download 10gbps 1gbps backup main alpha beta line speed ultra high " +
            "bandwidth cdn cloud"
    )
    private val scraperTokens = wordsOf(
        "4khdhub moviesdrive uhdmovies moviesmod hdhub4u katmoviehd vegamovies multimovies streamflix vidlink " +
            "vixsrc vidzee primesrc consumet aniwave hianime gogoanime animepahe torrentio mediafusion comet annatar " +
            "knightcrawler jackettio stremthru nuvio"
    )
    private val scraperTokenRes = scraperTokens.map { Regex("\\b" + Regex.escape(it) + "\\b") }

    private val rg1 = Regex("\\b(?:server|source|stream|link|mirror|worker|drop|direct|download|backup|main|alpha|beta)\\s*\\d*\\b")
    private val rg2 = Regex("\\b(?:hubcloud|gdflix|pixeldrain|gofile|fsl|vcloud|gdrive|drive|fastcloud|cf|cloudflare|r2|desiupload|indiashare|filepress|10gbps|1gbps|line|speed|ultra|high|bandwidth|cdn|cloud)\\b")
    private val rg3 = Regex("\\b(?:4k|2160p?|1440p?|1080p?|720p?|480p?|360p?|uhd|fhd|hd|sd|auto|hls|m3u8|embed|direct|fast|vip|normal|default|bluray|web-?dl|webrip|brrip|dvdrip|remux|hevc|x265|x264|avc|10bit|hdr|dovi|sdr|aac|atmos|truehd|ddp|multi|dual\\s*audio|english|hindi|tamil|telugu|sub|dub|uncensored|seeds?|peers?)\\b")
    private val rg4 = Regex("(?i)[\uD83D\uDCBE\uD83D\uDC64\uD83D\uDC65]|size:?|\\d+(?:\\.\\d+)?\\s*(?:gbps|mbps|kbps|gb|mb|gib|mib|kb|kib|bit|fps|hz|ch)")

    private fun isDigit(c: Char) = c in '0'..'9'

    private fun yearsIn(s: String, notP: Boolean): List<Int> {
        val out = ArrayList<Int>()
        for (m in reYear4.findAll(s)) {
            val a = m.range.first
            val b = m.range.last + 1
            if (a > 0 && isDigit(s[a - 1])) continue
            if (b < s.length && (isDigit(s[b]) || (notP && s[b] == 'p'))) continue
            m.value.toIntOrNull()?.let { out.add(it) }
        }
        return out
    }

    private fun isGenericLabel(text: String, scraper: String, years: Set<Int>): Boolean {
        val lower = text.trim().lowercase()
        if (lower.isEmpty()) return false
        if (genericExact.contains(lower) || scraperTokens.contains(lower)) return true
        var st = rg1.replace(lower, " ")
        st = rg2.replace(st, " ")
        st = rg3.replace(st, " ")
        st = rg4.replace(st, " ")
        // drop years that are not part of the requested title
        val sb = StringBuilder()
        var last = 0
        for (m in reYear4.findAll(st)) {
            val a = m.range.first
            val b = m.range.last + 1
            if ((a > 0 && isDigit(st[a - 1])) || (b < st.length && isDigit(st[b]))) continue
            val n = m.value.toIntOrNull() ?: 0
            sb.append(st, last, a)
            if (years.contains(n)) sb.append(st, a, b) else sb.append(' ')
            last = b
        }
        sb.append(st.substring(last))
        st = sb.toString()
        for (re in scraperTokenRes) st = re.replace(st, " ")
        st = reSpaces.replace(reNonWord.replace(st, " "), " ").trim()
        if (st.isEmpty() || genericExact.contains(st) || scraperTokens.contains(st)) return true
        val words = fields(st)
        if (words.isNotEmpty() && words.all { genericExact.contains(it) || scraperTokens.contains(it) }) return true
        if (scraper.isNotEmpty()) {
            val clean = scraper.trim().lowercase()
            if (clean.isNotEmpty()) {
                val rem = st.replaceFirst(clean, "").trim()
                if (st == clean || rem.isEmpty() || genericExact.contains(rem) || scraperTokens.contains(rem)) return true
            }
        }
        return st.length < 3
    }

    private val rt1 = Regex("\\b(?:2160p?|1440p?|1080p?|720p?|576p?|480p?|360p?|4k|2k|uhd|fhd|hd|sd|cam|ts|hdts|hdrip)\\b")
    private val rt2 = Regex("\\b(?:web-?dl|webrip|bluray|blu-ray|bdrip|brrip|dvdrip|remux|hdtv|dash|hls|m3u8|mkv|mp4|avi|ts)\\b")
    private val rt3 = Regex("\\b(?:hdr10\\+?|hdr|hlg|dovi|dolby\\s*vision|dv|sdr|10bit|8bit|hevc|avc|av1|vp9|[hx]\\.?265|[hx]\\.?264)\\b")
    private val rt4 = Regex("\\b(?:ddp\\d*(?:\\.\\d)?|dd\\+?|dts-?hd(?:\\s*ma)?|dts|atmos|truehd|eac3|ac3|aac|flac|opus|mp3|multi|dual\\s*audio)\\b")
    private val rt5 = Regex("~?\\d+(?:\\.\\d+)?\\s*(?:gbps|mbps|kbps|gb|mb|gib|mib|kb|kib|fps|hz|ch)")
    private val rt6 = Regex("\\b(?:source|audio|subtitles?|lang|server|mirror)\\s*:")

    private fun hasTitleTokens(raw: String): Boolean {
        var c = raw.lowercase()
        for (re in listOf(rt1, rt2, rt3, rt4, rt5, rt6)) c = re.replace(c, " ")
        c = reSpaces.replace(reNonWord.replace(c, " "), " ").trim()
        return c.length >= 2
    }

    private val reMedia1 = Regex("(?i)\\.(mkv|mp4|avi|ts)(\\?|$)")
    private val reMedia2 = Regex("(?i)\\bS\\d{1,2}[\\s._-]*E\\d{1,3}\\b")
    private val reMedia3 = Regex("(?i)\\b(?:2160p|1080p|720p|bluray|web-?dl|remux)\\b")
    private val reDn = Regex("(?i)[?&]dn=([^&]+)")

    private fun mediaLine(lines: List<String>, scraper: String, years: Set<Int>): String {
        for (line in lines) {
            val l = line.trim()
            if (l.isEmpty() || isGenericLabel(l, scraper, years) || !hasTitleTokens(l)) continue
            val parts = l.split(' ', '.', '_').filter { it.isNotEmpty() }
            if (reMedia1.containsMatchIn(l) || reMedia2.containsMatchIn(l) || (reMedia3.containsMatchIn(l) && parts.size >= 3)) return l
        }
        return ""
    }

    // ---------------------------------------------------------------- info match score (Go score.go)

    private val scResSeg = Regex("(?i)1080p|2160p")
    private val scPureEmbed = Regex("(?i)vidmoly|streamtape|filemoon|doodstream|server 1|server 2|^(auto|hls|default)$")
    private val scRange1 = Regex("(?i)\\bS(\\d{1,2})[\\s._-]*E(\\d{1,3})\\s*[-~]\\s*E?(\\d{1,3})\\b")
    private val scRange2 = Regex("(?i)\\bE(?:pisode)?[\\s._-]*(\\d{1,3})\\s*[-~]\\s*E?(\\d{1,3})\\b")
    private val scRange3 = Regex("(?:\\b|\\[)(\\d{1,3})\\s*[-~]\\s*(\\d{1,3})(?:\\b|\\])")
    private val scComplete = Regex("(?i)complete series|complete season|season complete|\\b(?:complete|batch|full\\s*season|all\\s*episodes)\\b")
    private val scSeasonOnly = Regex("(?i)\\bS(?:eason)?\\s*(\\d{1,2})\\b")
    private val scExplicitEp = Regex("(?i)\\bE(\\d{1,3})\\b|\\b(?:ep|episode)\\s*(\\d{1,3})\\b")
    private val scEpNum = Regex("(?i)\\b(?:ep|episode|e)[\\s._-]*(\\d{1,3})\\b")
    private val scBracketNum = Regex("\\[(\\d{1,3})\\]")
    private val scDashNum = Regex("\\s-\\s+(\\d{1,3})\\b")
    private val scSeasonWord = Regex("(?i)\\bSeason\\s*\\d+\\b")
    private val scEpCut = Regex("(?i)\\bS\\d{1,2}[\\s._-]*E\\d{1,3}\\b|\\b(?:ep|episode|e)[\\s._-]*\\d{1,3}\\b|\\s-\\s+\\d{1,3}\\b|\\[\\d{1,3}\\]")

    private class Match(val score: Double, val accepted: Boolean)

    private fun scoreStream(h: Hints?, x: Src): Match {
        if (h == null || h.titles.isEmpty()) return Match(0.9, true)
        val isMovie = h.type.lowercase() == "movie"
        val raws = LinkedHashSet<String>()
        for (t in h.titles) if (t.isNotEmpty()) raws.add(t)
        for (t in h.seasonNames.values) if (t.isNotEmpty()) raws.add(t)
        if (h.seasonTitle.isNotEmpty()) raws.add(h.seasonTitle)
        val rawList = raws.toList()
        val years = HashSet<Int>()
        for (t in rawList) years.addAll(yearsIn(t, false))
        val scraper = first(x.source, first(x.addonNames.joinToString(""), x.name))
        var magnetDn = ""
        var magSrc = x.magnet
        if (magSrc.isEmpty() && x.key.lowercase().startsWith("magnet:")) magSrc = x.key
        if (magSrc.lowercase().startsWith("magnet:")) {
            val m = reDn.find(magSrc)
            if (m != null) magnetDn = queryUnescape(m.groupValues[1].replace("+", " "))
        }
        var filename = first(x.filename, magnetDn).trim()
        if (filename.isEmpty()) {
            val lines = ArrayList<String>()
            for (t in listOf(x.title, x.description)) if (t.isNotEmpty()) lines.addAll(t.replace("\r\n", "\n").split("\n"))
            filename = mediaLine(lines, scraper, years).trim()
        }
        if (filename.isEmpty() && x.key.isNotEmpty() && !x.key.lowercase().startsWith("magnet:")) {
            val path = x.key.substringBefore('#').substringBefore('?')
            val seg = path.substringAfterLast('/')
            if (seg.isNotEmpty() && (reMedia1.containsMatchIn(seg) || scResSeg.containsMatchIn(seg))) filename = pathUnescape(seg)
        }
        val streamTitle = first(x.title, x.name).trim()
        val candParts = listOf(filename, streamTitle, x.description).filter { it.isNotEmpty() }
        val candText = candParts.joinToString(" ").trim()
        if (candText.isEmpty()) return Match(0.65, true)
        val titleGeneric = streamTitle.isNotEmpty() && isGenericLabel(streamTitle, scraper, years)
        val dnGeneric = magnetDn.isEmpty() || isGenericLabel(magnetDn, scraper, years)
        if (titleGeneric && dnGeneric) {
            val combined = listOf(streamTitle, x.description, filename).filter { it.isNotEmpty() }.joinToString(" ")
            val m = reSE.find(combined)
            if (m != null) {
                val sn = m.groupValues[1].toIntOrNull() ?: 0
                val en = m.groupValues[2].toIntOrNull() ?: 0
                if (isMovie) return Match(0.0, false)
                if (h.season > 0 && sn != h.season) return Match(0.0, false)
                if (h.episode > 0 && en != h.episode) return Match(0.0, false)
            }
            if (scPureEmbed.containsMatchIn(streamTitle)) return Match(0.65, true)
            return Match(0.78, true)
        }
        var rel = filename
        if (rel.isEmpty() && !streamTitle.contains("\n")) rel = streamTitle
        if (rel.isEmpty()) {
            for (line0 in streamTitle.replace("\r\n", "\n").split("\n")) {
                val line = line0.trim()
                if (line.isNotEmpty() && !isGenericLabel(line, scraper, years) && hasTitleTokens(line)) { rel = line; break }
            }
            if (rel.isEmpty()) rel = streamTitle
        }
        var isRange = false
        if (!isMovie) {
            var season = 0; var start = 0; var end = 0; var have = false
            scRange1.find(rel)?.let { m ->
                season = m.groupValues[1].toIntOrNull() ?: 0
                start = m.groupValues[2].toIntOrNull() ?: 0
                end = m.groupValues[3].toIntOrNull() ?: 0
                have = true
            } ?: scRange2.find(rel)?.let { m ->
                start = m.groupValues[1].toIntOrNull() ?: 0
                end = m.groupValues[2].toIntOrNull() ?: 0
                have = true
            } ?: scRange3.find(rel)?.let { m ->
                start = m.groupValues[1].toIntOrNull() ?: 0
                end = m.groupValues[2].toIntOrNull() ?: 0
                have = true
            }
            if (have && start <= end && h.episode > 0 && h.episode >= start && h.episode <= end && (season == 0 || h.season == 0 || season == h.season)) isRange = true
        }
        val isComplete = scComplete.containsMatchIn(rel)
        val streamSeasonOnly = scSeasonOnly.find(rel)?.groupValues?.get(1)?.toIntOrNull() ?: 0
        val hasExplicitEp = scExplicitEp.containsMatchIn(rel)
        val isSeasonPack = !isMovie && (isComplete || (streamSeasonOnly > 0 && !hasExplicitEp)) && (h.season == 0 || streamSeasonOnly == 0 || streamSeasonOnly == h.season)
        var streamSeason = 0
        var streamEpisode = 0
        val mse = reSE.find(rel)
        if (mse != null) {
            streamSeason = mse.groupValues[1].toIntOrNull() ?: 0
            streamEpisode = mse.groupValues[2].toIntOrNull() ?: 0
        } else {
            val msp = reSeasonEp.find(rel)
            val mnx = reNxM.find(rel)
            if (msp != null) {
                streamSeason = msp.groupValues[1].toIntOrNull() ?: 0
                streamEpisode = msp.groupValues[2].toIntOrNull() ?: 0
            } else if (mnx != null) {
                streamSeason = mnx.groupValues[1].toIntOrNull() ?: 0
                streamEpisode = mnx.groupValues[2].toIntOrNull() ?: 0
            } else {
                streamSeason = streamSeasonOnly
                val codec = setOf(240, 360, 480, 576, 720, 1080, 1440, 2160, 264, 265)
                val mep = scEpNum.find(rel)
                val mbr = scBracketNum.find(rel)
                val mda = scDashNum.find(rel)
                if (mep != null) streamEpisode = mep.groupValues[1].toIntOrNull() ?: 0
                else if (mbr != null && !codec.contains(mbr.groupValues[1].toIntOrNull() ?: 0) && (mbr.groupValues[1].toIntOrNull() ?: 0) > 0) streamEpisode = mbr.groupValues[1].toIntOrNull() ?: 0
                else if (mda != null) streamEpisode = mda.groupValues[1].toIntOrNull() ?: 0
            }
        }
        if (isMovie && (reSE.containsMatchIn(rel) || scSeasonWord.containsMatchIn(rel) || isComplete)) return Match(0.0, false)
        var episodeBonus = 0.0
        if (!isMovie) {
            when {
                isRange -> episodeBonus = 0.25
                isSeasonPack -> episodeBonus = 0.2
                else -> {
                    if (streamSeason > 0 && h.season > 0 && streamSeason != h.season) return Match(0.0, false)
                    if (streamEpisode > 0 && h.episode > 0) {
                        if (streamEpisode != h.episode) return Match(0.0, false)
                        episodeBonus = 0.25
                    } else if (streamSeason > 0 && streamSeason == h.season && h.episode == 0) episodeBonus = 0.15
                }
            }
        }
        var rawRel = rel
        val epCut = scEpCut.find(rawRel)
        if (epCut != null && epCut.range.first > 1) {
            rawRel = rawRel.substring(0, epCut.range.first)
        } else {
            for (y in yearsIn(rawRel, true)) {
                if (!years.contains(y)) {
                    val idx = rawRel.indexOf(y.toString())
                    if (idx > 2) rawRel = rawRel.substring(0, idx)
                    break
                }
            }
        }
        rawRel = rawRel.replace(".", " ").replace("_", " ").trim()
        val normCand = first(normalizeTitle(rawRel), normalizeTitle(rel))
        val allHints = ArrayList<String>()
        for (t in rawList) normalizeTitle(t).takeIf { it.isNotEmpty() }?.let { allHints.add(it) }
        var maxSim = 0.0
        for (t in allHints) maxSim = max(maxSim, jaroWinkler(t, normCand))
        val candYears = yearsIn(rel, true)
        var streamYear = 0
        for (y in candYears) if (!years.contains(y)) { streamYear = y; break }
        if (streamYear == 0 && candYears.isNotEmpty() && (years.isEmpty() || candYears.size > 1)) streamYear = candYears[0]
        val targets = listOf(h.premiereYr, h.year).filter { it > 0 }
        var yearBonus = 0.0
        if (streamYear > 0 && targets.isNotEmpty()) {
            var diff = 9999
            for (y in targets) { val d = absI(streamYear - y); if (d < diff) diff = d }
            val hintWords = HashSet<String>()
            for (t in allHints) hintWords.addAll(fields(t))
            var extra = 0
            for (w in fields(normCand)) if (!hintWords.contains(w)) extra++
            val strict = diff > 1 && (maxSim < 0.75 || extra > 0)
            if ((isMovie && diff > 2) || strict) return Match(0.0, false)
            yearBonus = when (diff) { 0 -> 0.2; 1 -> 0.1; else -> -0.15 }
        }
        val seqMis = numeralMismatch(rawList, rawRel)
        if (seqMis) {
            val inTargets = streamYear > 0 && targets.contains(streamYear)
            if ((streamYear > 0 && targets.isNotEmpty() && !inTargets) || maxSim < 0.45) return Match(0.0, false)
        }
        val penalty = if (seqMis) -0.3 else 0.0
        val final = clamp01(maxSim * 0.7 + yearBonus + episodeBonus + penalty)
        val accepted = if (isRange || isSeasonPack) maxSim >= 0.5 else maxSim >= 0.35 && final >= 0.35
        var score = final
        if ((isRange || isSeasonPack) && accepted) score = max(0.8, final)
        return Match(score, accepted)
    }

    // ---------------------------------------------------------------- source priority and score (Go rank.go)

    private fun scraperPriority(vararg vals: String): Int {
        for (v in vals) {
            val s = v.trim().lowercase()
            when {
                s.contains("moviebox") || s.contains("freekz") -> return 0
                s.contains("bingr") -> return 1
                s.contains("7movies") -> return 2
                s.contains("vidbolt") -> return 3
                s.contains("ctg") -> return 4
                s.contains("castle") -> return 5
                s.contains("fmovies") -> return 6
                s.contains("desiflix") -> return 7
                s.contains("movix") || s.contains("vf") -> return 8
                s.contains("movy") -> return 9
                s.contains("movieblast") -> return 11
            }
        }
        return 10
    }

    private fun sourcePriority(x: Src): Int {
        val p = scraperPriority(x.source, x.name)
        if (p < 6) return p
        return scraperPriority(*x.addonNames.toTypedArray())
    }

    private fun providerLabel(id: String, name: String) = if (id.equals("freekz", true)) "MovieBox" else name

    private fun userPriorityMap(): Map<String, Int> {
        val order = this.order
        val key = order.joinToString(",")
        synchronized(prioCache) {
            prioCache[key]?.let { return it }
            val m = HashMap<String, Int>(order.size * 2)
            for ((i, raw) in order.withIndex()) {
                val id = raw.trim().lowercase()
                if (id.isEmpty()) continue
                if (!m.containsKey(id)) m[id] = i
                val label = providerLabel(id, id).lowercase()
                if (label != id && !m.containsKey(label)) m[label] = i
            }
            if (prioCache.size > 8) prioCache.clear()
            prioCache[key] = m
            return m
        }
    }

    private fun providerPriority(x: Src, ord: Map<String, Int>): Int {
        if (ord.isNotEmpty()) {
            for (v in listOf(x.source) + x.addonNames) {
                ord[v.trim().lowercase()]?.let { return it }
            }
            return 1000 + sourcePriority(x)
        }
        return sourcePriority(x)
    }

    private val dvRe = Regex("(?i)(dovi|\\bdv\\b|dolby vision)")
    private val releaseDv = Regex("(?i)dovi|dolby vision|\\bdv\\b")

    private fun scoreSource(x: Src, pref: Int, failed: Set<String>): Double {
        var score = 0.0
        if (x.health == "UNWATCHABLE" || failed.contains(x.id)) {
            score -= 1000.0
        } else if (!x.isTorrent) {
            score += when (x.health) {
                "EXCELLENT" -> 320.0
                "AVERAGE" -> 300.0
                "POOR" -> 150.0
                else -> 250.0
            }
        } else {
            val s = x.seeders
            score += when {
                s >= 50 -> 150.0
                s >= 25 -> 100.0
                s >= 10 -> 50.0
                s >= 3 -> 20.0
                else -> -50.0
            }
        }
        if (!x.matchAccepted) score -= 500
        val m = x.matchScore
        score += when {
            m >= 0.8 -> 200.0
            m >= 0.65 -> 100.0
            m > 0 -> m * 100
            else -> 0.0
        }
        val h = qualityPx(x)
        val combined = (x.name + " " + x.title).lowercase()
        val remux = combined.contains("remux")
        val dvOnly = dvRe.containsMatchIn(combined) && !combined.contains("hdr")
        val gb = parseSizeGB(x.name, x.title)
        if (remux && (gb > 20 || gb == 0.0)) score -= 40
        if (dvOnly) score -= 30
        val scale: Map<Int, Double> = when {
            pref >= 2160 -> mapOf(2160 to 220.0, 1440 to 160.0, 1080 to 120.0, 720 to 80.0, 480 to 40.0, 0 to 90.0)
            pref == 1440 -> mapOf(1440 to 220.0, 1080 to 150.0, 2160 to 130.0, 720 to 90.0, 480 to 50.0, 0 to 100.0)
            pref == 720 -> mapOf(720 to 220.0, 1080 to 130.0, 480 to 110.0, 1440 to 70.0, 2160 to 70.0, 0 to 100.0)
            pref == 480 -> mapOf(480 to 220.0, 720 to 140.0, 360 to 110.0, 1080 to 90.0, 2160 to 40.0, 0 to 90.0)
            else -> mapOf(1080 to 200.0, 720 to 130.0, 2160 to 110.0, 480 to 80.0, 0 to 115.0)
        }
        score += scale[h] ?: (if (h > 2160) scale[2160]!! else 50.0)
        val p = providerPriority(x, userPriorityMap())
        score += when {
            p < 9 -> 200 - p * 15.0
            else -> when (sourcePriority(x)) {
                0 -> 150.0
                1 -> 130.0
                2 -> 115.0
                3 -> 100.0
                4 -> 90.0
                5 -> 80.0
                6 -> 70.0
                7 -> 60.0
                8 -> 50.0
                else -> 0.0
            }
        }
        return score
    }

    private fun isPrimeCandidate(x: Src, pref: Int, first: Boolean): Boolean {
        if (x.matchScore < 0.75 || !x.matchAccepted) return false
        if (x.isTorrent && x.seeders < 3 && !first) return false
        val h = qualityPx(x)
        if (h <= 0) return false
        val matches = if (pref >= 2160) h >= 2160 else h == pref
        if (!matches || x.health == "UNWATCHABLE") return false
        if ((x.name + " " + x.title).lowercase().contains("remux")) {
            val gb = parseSizeGB(x.name, x.title)
            if (gb > 20 || gb == 0.0) return false
        }
        return true
    }

    private fun releaseTier(t: String): Int {
        val s = t.lowercase()
        return when {
            s.contains("remux") -> 0
            releaseDv.containsMatchIn(s) -> 1
            s.contains("hdr") -> 2
            s.contains("web-dl") || s.contains("webrip") -> 3
            s.contains("bluray") || s.contains("bdrip") -> 4
            else -> 5
        }
    }

    private val transientQ = setOf("token", "_t", "expires", "auth", "sign", "signature", "key", "timestamp", "session", "sig", "h", "ip")

    private fun normalizeKey(raw0: String): String {
        val raw = raw0.trim()
        val i = raw.indexOf('?')
        val base = (if (i >= 0) raw.substring(0, i) else raw).lowercase().trimEnd('/')
        if (i < 0) return base
        val keep = raw.substring(i + 1).split("&")
            .filter { !transientQ.contains(it.substringBefore("=").lowercase()) }
            .sorted()
        if (keep.isEmpty()) return base
        return base + "?" + keep.joinToString("&")
    }

    private fun transportKey(x: Src): String {
        if (x.infoHash.isNotEmpty()) {
            val idx = x.fileIdx ?: 0
            return "torrent:${x.infoHash}:$idx"
        }
        if (x.title.isNotEmpty() && x.source.isNotEmpty()) {
            return "same:${x.source}|${x.name}|${x.quality.lowercase()}|${x.title}"
        }
        var k = "url:" + normalizeKey(x.key)
        val l = language(x)
        if (l.isNotEmpty()) k += "|" + l.lowercase() + "|" + x.quality.lowercase()
        return k
    }

    /**
     * The same steps as the desktop: score the title match, merge rows that are the same stream, then order by title
     * match, direct before torrent, health, picture quality, language, the user's provider order, release and score.
     */
    fun rank(input: List<Src>, pref: Int, hints: Hints?, failed: Set<String>): List<Src> {
        for ((i, x) in input.withIndex()) {
            if (x.id.isEmpty()) x.id = if (x.key.isNotEmpty()) x.key else "s$i"
            val r = scoreStream(hints, x)
            x.matchScore = r.score
            x.matchAccepted = r.accepted
            if (x.addonNames.isEmpty()) x.addonNames = listOf(first(x.source, x.name))
        }
        val groups = LinkedHashMap<String, MutableList<Src>>()
        for (x in input) groups.getOrPut(transportKey(x)) { ArrayList() }.add(x)
        val list = ArrayList<Src>(groups.size)
        for (g in groups.values) {
            var best = g[0]
            for (c in g.drop(1)) {
                if (c.seeders != best.seeders) {
                    if (c.seeders > best.seeders) best = c
                    continue
                }
                if (first(c.title, c.name).length >= first(best.title, best.name).length) best = c
            }
            for (c in g) {
                if (c.seeders > best.seeders) best.seeders = c.seeders
                if (best.health.isEmpty() && c.health.isNotEmpty()) {
                    best.health = c.health; best.ms = c.ms; best.ok = c.ok; best.probed = c.probed
                }
            }
            list.add(best)
        }
        val ord = userPriorityMap()
        class Key(
            val x: Src, val match: Int, val direct: Boolean, val dead: Boolean, val res: Double, val lang: Int,
            val pri: Int, val rel: Int, val score: Double, val mscore: Double, val seed: Int, val name: String,
            val torrentTier: Int,
        )
        fun matchTier(x: Src) = when {
            !x.matchAccepted -> 3
            x.matchScore >= 0.8 -> 0
            x.matchScore >= 0.65 -> 1
            else -> 2
        }
        fun resTier(x: Src): Double {
            val h = parseResHeight(x.quality + " " + x.title)
            if (h == 0) return 9.0
            return when {
                pref >= 2160 -> if (h >= 2160) 0.0 else (2160 - h) / 360.0
                h == pref -> 0.0
                h > pref -> 1 + (h - pref) / 720.0
                else -> 2 + (pref - h) / 360.0
            }
        }
        fun torrentTier(x: Src) = when {
            !x.isTorrent -> 0
            x.seeders >= 10 -> 1
            x.seeders >= 3 -> 2
            else -> 3
        }
        val keys = ArrayList<Key>(list.size)
        for (x in list) {
            x.score = scoreSource(x, pref, failed)
            keys.add(
                Key(
                    x, matchTier(x), !x.isTorrent, x.health == "UNWATCHABLE" || failed.contains(x.id),
                    resTier(x), langTier(x), providerPriority(x, ord), releaseTier(x.name + " " + x.title),
                    x.score, x.matchScore, x.seeders, x.name, torrentTier(x),
                )
            )
        }
        keys.sortWith(Comparator { a, b ->
            if ((a.match == 3) != (b.match == 3)) return@Comparator if (a.match == 3) 1 else -1
            if (a.direct != b.direct) return@Comparator if (a.direct) -1 else 1
            if (a.dead != b.dead) return@Comparator if (a.dead) 1 else -1
            if (a.match != b.match) return@Comparator if (a.match < b.match) -1 else 1
            if (a.torrentTier != b.torrentTier) return@Comparator if (a.torrentTier < b.torrentTier) -1 else 1
            if (a.res != b.res) return@Comparator if (a.res < b.res) -1 else 1
            if (a.lang != b.lang) return@Comparator if (a.lang < b.lang) -1 else 1
            if (a.pri != b.pri) return@Comparator if (a.pri < b.pri) -1 else 1
            if (a.rel != b.rel) return@Comparator if (a.rel < b.rel) -1 else 1
            if (a.score != b.score) return@Comparator if (a.score > b.score) -1 else 1
            if (a.mscore != b.mscore) return@Comparator if (a.mscore > b.mscore) -1 else 1
            if (a.seed != b.seed) return@Comparator if (a.seed > b.seed) -1 else 1
            a.name.compareTo(b.name)
        })
        val out = keys.map { it.x }
        for (x in out) fill(x, pref, failed)
        return out
    }

    /** Recomputes the health-dependent values (score and prime flags) of these sources, e.g. right after a probe. */
    fun refresh(list: List<Src>, pref: Int, failed: Set<String>) {
        for (x in list) {
            x.score = scoreSource(x, pref, failed)
            x.primeFirst = isPrimeCandidate(x, pref, true)
            x.primeRest = isPrimeCandidate(x, pref, false)
        }
    }

    fun langTier(x: Src): Int = when (language(x).lowercase()) {
        "", "eng", "en", "english", "ost", "original", "original audio", "multi" -> 0
        else -> 1
    }

    /** Copies the values the screens read (name, language, quality, size, badges, scores) onto one source. */
    private fun fill(x: Src, pref: Int, failed: Set<String>) {
        x.lang = language(x)
        x.display = displayName(x)
        x.qpx = qualityPx(x)
        x.gb = parseSizeGB(x.name, x.title)
        x.langTier = langTier(x)
        x.badgeList = badges(x)
        x.plainSrc = plain(x.source)
        x.desc = stripLangTags(x.label())
        x.score = scoreSource(x, pref, failed)
        x.primeFirst = isPrimeCandidate(x, pref, true)
        x.primeRest = isPrimeCandidate(x, pref, false)
    }
}
