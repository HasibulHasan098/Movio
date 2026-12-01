package sources

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var wordToArab = map[string]int{"i": 1, "one": 1, "ii": 2, "two": 2, "iii": 3, "three": 3, "iv": 4, "four": 4, "v": 5, "five": 5, "vi": 6, "six": 6, "vii": 7, "seven": 7, "viii": 8, "eight": 8, "ix": 9, "nine": 9, "x": 10, "ten": 10}

func clamp01(n float64) float64 { return math.Max(0, math.Min(1, n)) }

var (
	reLeadBr   = regexp.MustCompile(`^\[[^\]]+\]\s*`)
	reHex8     = regexp.MustCompile(`\[[0-9a-fA-F]{8}\]`)
	reCh       = regexp.MustCompile(`(?i)\b[1257]\.[01]\b`)
	reAud      = regexp.MustCompile(`(?i)\b(?:ddp?|eac3|ac3|aac|dts)[\s._-]?[1257][\s._-]?[01]\b`)
	reUnit     = regexp.MustCompile(`(?i)\b\d+(?:\.\d+)?\s*(?:gbps|mbps|kbps|gb|mb|kb|gib|mib|kib|bit|fps|hz|ch)\b`)
	reCodec    = regexp.MustCompile(`(?i)\b(?:h\.?26[45]|x26[45]|av1|mpeg[24]|hevc|avc)\b`)
	reRes      = regexp.MustCompile(`(?i)\b(?:2160|1440|1080|720|576|480|360)p?\b`)
	reYearPar  = regexp.MustCompile(`\((?:19|20)\d{2}\)`)
	reYearBr   = regexp.MustCompile(`\[(?:19|20)\d{2}\]`)
	reTags     = regexp.MustCompile(`\b(?:4k|uhd|fhd|hd|bluray|blu-ray|web-dl|webrip|brrip|dvdrip|hdtv|remux|hdr|sdr|aac|atmos|truehd|dovi|dv)\b`)
	rePart     = regexp.MustCompile(`\b(part|chapter|vol|volume)\s+(i{1,3}|iv|v|vi{1,3}|ix|x|one|two|three|four|five|six|seven|eight|nine|ten)\b`)
	reNumeral  = regexp.MustCompile(`\b(?:i{1,3}|iv|v|vi{1,3}|ix|x|one|two|three|four|five|six|seven|eight|nine|ten)\b`)
	reNonWord  = regexp.MustCompile(`[^\p{L}\p{Nd}\s]`)
	reThe      = regexp.MustCompile(`\bthe\b`)
	reSpaces   = regexp.MustCompile(`\s+`)
	ReYear4    = regexp.MustCompile(`(?:19|20)\d{2}`)
	reSE       = regexp.MustCompile(`(?i)\bS(\d{1,2})[\s._-]*E(\d{1,3})\b`)
	reSeasonEp = regexp.MustCompile(`(?i)\bSeason\s*(\d{1,2})\s*Episode\s*(\d{1,3})\b`)
	reNxM      = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{1,3})\b`)
)

func stripTech(s string) string {
	s = reLeadBr.ReplaceAllString(s, "")
	for _, re := range []*regexp.Regexp{reHex8, reCh, reAud, reUnit, reCodec, reRes} {
		s = re.ReplaceAllString(s, " ")
	}
	return s
}

func normalizeTitle(in string) string {
	s := strings.ToLower(strings.TrimSpace(in))
	s = strings.ReplaceAll(s, "&", " and ")
	s = stripTech(s)
	s = reYearPar.ReplaceAllString(s, " ")
	s = reYearBr.ReplaceAllString(s, " ")
	s = reTags.ReplaceAllString(s, " ")
	s = rePart.ReplaceAllStringFunc(s, func(m string) string {
		sm := rePart.FindStringSubmatch(m)
		if n, ok := wordToArab[sm[2]]; ok {
			return sm[1] + " " + strconv.Itoa(n)
		}
		return m
	})
	s = reNumeral.ReplaceAllStringFunc(s, func(m string) string {
		if n, ok := wordToArab[strings.ToLower(m)]; ok {
			return strconv.Itoa(n)
		}
		return m
	})
	s = reNonWord.ReplaceAllString(s, " ")
	s = reThe.ReplaceAllString(s, " ")
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

func jaro(a, b string) float64 {
	s1, s2 := []rune(a), []rune(b)
	if len(s1) == 0 && len(s2) == 0 {
		return 1
	}
	if len(s1) == 0 || len(s2) == 0 {
		return 0
	}
	dist := int(math.Max(float64(len(s1)), float64(len(s2)))/2) - 1
	if dist < 0 {
		dist = 0
	}
	m1, m2 := make([]bool, len(s1)), make([]bool, len(s2))
	matches := 0
	for i := range s1 {
		start, end := maxI(0, i-dist), minI(i+dist+1, len(s2))
		for j := start; j < end; j++ {
			if m2[j] || s1[i] != s2[j] {
				continue
			}
			m1[i], m2[j] = true, true
			matches++
			break
		}
	}
	if matches == 0 {
		return 0
	}
	trans, k := 0, 0
	for i := range s1 {
		if !m1[i] {
			continue
		}
		for !m2[k] {
			k++
		}
		if s1[i] != s2[k] {
			trans++
		}
		k++
	}
	m := float64(matches)
	return (m/float64(len(s1)) + m/float64(len(s2)) + (m-float64(trans)/2)/m) / 3
}

func jaroWinkler(a, b string) float64 {
	j := jaro(a, b)
	if j < 0.7 {
		return j
	}
	ra, rb := []rune(a), []rune(b)
	prefix := 0
	for i := 0; i < minI(4, minI(len(ra), len(rb))); i++ {
		if ra[i] == rb[i] {
			prefix++
		} else {
			break
		}
	}
	return j + float64(prefix)*0.1*(1-j)
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var (
	reSeqEnd  = regexp.MustCompile(`(?:part\s+|chapter\s+|vol\s+|volume\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)$`)
	reSeqBase = regexp.MustCompile(`\s+(?:part\s+|chapter\s+|vol\s+|volume\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)$`)
	reSeqRem  = regexp.MustCompile(`(?i)^(?:part\s+|chapter\s+|vol\s+|volume\s+)?([2-9]|1[0-9]|ii|iii|iv|v|vi|vii|viii|ix|x)\b`)
)

func arab(tok string) string {
	tok = strings.ToLower(tok)
	if n, ok := wordToArab[tok]; ok {
		return strconv.Itoa(n)
	}
	return tok
}

func sequelSuffix(title string) string {
	m := reSeqEnd.FindStringSubmatch(strings.ToLower(strings.TrimSpace(title)))
	if m == nil {
		return ""
	}
	return arab(m[1])
}

func baseTitle(title string) string {
	return strings.TrimSpace(reSeqBase.ReplaceAllString(strings.ToLower(strings.TrimSpace(title)), ""))
}

func adjacentSequel(base, cand string) string {
	base, cand = strings.TrimSpace(base), strings.TrimSpace(cand)
	if cand == base {
		return ""
	}
	rem := ""
	if strings.HasPrefix(cand, base+" ") {
		rem = strings.TrimSpace(cand[len(base):])
	} else {
		bt, ct := strings.Fields(base), strings.Fields(cand)
		if len(ct) > len(bt) {
			ok := true
			for i, w := range bt {
				if ct[i] != w {
					ok = false
				}
			}
			if ok {
				rem = strings.Join(ct[len(bt):], " ")
			}
		}
	}
	if rem == "" {
		return ""
	}
	m := reSeqRem.FindStringSubmatch(rem)
	if m == nil {
		return ""
	}
	return arab(m[1])
}

func numeralMismatch(hints []string, cand string) bool {
	nc := normalizeTitle(cand)
	if nc == "" || len(hints) == 0 {
		return false
	}
	targets := map[string]bool{}
	for _, h := range hints {
		if s := sequelSuffix(normalizeTitle(h)); s != "" {
			targets[s] = true
		}
	}
	for _, h := range hints {
		base := baseTitle(normalizeTitle(h))
		if base == "" {
			continue
		}
		found := adjacentSequel(base, nc)
		if found == "" {
			continue
		}
		if len(targets) == 0 || !targets[found] {
			return true
		}
	}
	return false
}

func setOf(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var genericExact = setOf(`server stream default embed direct auto hls fast vip source vidmoly streamtape filemoon doodstream mixdrop superstream upcloud megacloud rabbitstream adaptive torrent voe streamwish luluvdo vidsrc player hubcloud gdflix pixeldrain gofile fsl vcloud gdrive drive fastcloud worker cf cloudflare r2 desiupload indiashare filepress drop mirror instant download 10gbps 1gbps backup main alpha beta line speed ultra high bandwidth cdn cloud`)

var scraperTokens = setOf(`4khdhub moviesdrive uhdmovies moviesmod hdhub4u katmoviehd vegamovies multimovies streamflix vidlink vixsrc vidzee primesrc consumet aniwave hianime gogoanime animepahe torrentio mediafusion comet annatar knightcrawler jackettio stremthru nuvio`)

var (
	rg1 = regexp.MustCompile(`\b(?:server|source|stream|link|mirror|worker|drop|direct|download|backup|main|alpha|beta)\s*\d*\b`)
	rg2 = regexp.MustCompile(`\b(?:hubcloud|gdflix|pixeldrain|gofile|fsl|vcloud|gdrive|drive|fastcloud|cf|cloudflare|r2|desiupload|indiashare|filepress|10gbps|1gbps|line|speed|ultra|high|bandwidth|cdn|cloud)\b`)
	rg3 = regexp.MustCompile(`\b(?:4k|2160p?|1440p?|1080p?|720p?|480p?|360p?|uhd|fhd|hd|sd|auto|hls|m3u8|embed|direct|fast|vip|normal|default|bluray|web-?dl|webrip|brrip|dvdrip|remux|hevc|x265|x264|avc|10bit|hdr|dovi|sdr|aac|atmos|truehd|ddp|multi|dual\s*audio|english|hindi|tamil|telugu|sub|dub|uncensored|seeds?|peers?)\b`)
	rg4 = regexp.MustCompile(`(?i)[💾👤👥]|size:?|\d+(?:\.\d+)?\s*(?:gbps|mbps|kbps|gb|mb|gib|mib|kb|kib|bit|fps|hz|ch)`)
)

// yearsIn returns 4-digit years not adjacent to other digits (and optionally not followed by 'p').
func yearsIn(s string, notP bool) []int {
	var out []int
	for _, loc := range ReYear4.FindAllStringIndex(s, -1) {
		a, b := loc[0], loc[1]
		if a > 0 && unicode.IsDigit(rune(s[a-1])) {
			continue
		}
		if b < len(s) && (unicode.IsDigit(rune(s[b])) || (notP && s[b] == 'p')) {
			continue
		}
		n, _ := strconv.Atoi(s[a:b])
		out = append(out, n)
	}
	return out
}

func isGenericLabel(text, scraper string, years map[int]bool) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return false
	}
	if genericExact[lower] || scraperTokens[lower] {
		return true
	}
	st := rg1.ReplaceAllString(lower, " ")
	st = rg2.ReplaceAllString(st, " ")
	st = rg3.ReplaceAllString(st, " ")
	st = rg4.ReplaceAllString(st, " ")
	// drop years that are not part of the requested title
	var sb strings.Builder
	last := 0
	for _, loc := range ReYear4.FindAllStringIndex(st, -1) {
		a, b := loc[0], loc[1]
		if (a > 0 && unicode.IsDigit(rune(st[a-1]))) || (b < len(st) && unicode.IsDigit(rune(st[b]))) {
			continue
		}
		n, _ := strconv.Atoi(st[a:b])
		sb.WriteString(st[last:a])
		if years[n] {
			sb.WriteString(st[a:b])
		} else {
			sb.WriteString(" ")
		}
		last = b
	}
	sb.WriteString(st[last:])
	st = sb.String()
	for tok := range scraperTokens {
		st = regexp.MustCompile(`\b`+regexp.QuoteMeta(tok)+`\b`).ReplaceAllString(st, " ")
	}
	st = strings.TrimSpace(reSpaces.ReplaceAllString(reNonWord.ReplaceAllString(st, " "), " "))
	if st == "" || genericExact[st] || scraperTokens[st] {
		return true
	}
	words := strings.Fields(st)
	all := len(words) > 0
	for _, w := range words {
		if !genericExact[w] && !scraperTokens[w] {
			all = false
		}
	}
	if all {
		return true
	}
	if scraper != "" {
		clean := strings.ToLower(strings.TrimSpace(scraper))
		if clean != "" {
			rem := strings.TrimSpace(strings.Replace(st, clean, "", 1))
			if st == clean || rem == "" || genericExact[rem] || scraperTokens[rem] {
				return true
			}
		}
	}
	return len(st) < 3
}

var (
	rt1 = regexp.MustCompile(`\b(?:2160p?|1440p?|1080p?|720p?|576p?|480p?|360p?|4k|2k|uhd|fhd|hd|sd|cam|ts|hdts|hdrip)\b`)
	rt2 = regexp.MustCompile(`\b(?:web-?dl|webrip|bluray|blu-ray|bdrip|brrip|dvdrip|remux|hdtv|dash|hls|m3u8|mkv|mp4|avi|ts)\b`)
	rt3 = regexp.MustCompile(`\b(?:hdr10\+?|hdr|hlg|dovi|dolby\s*vision|dv|sdr|10bit|8bit|hevc|avc|av1|vp9|[hx]\.?265|[hx]\.?264)\b`)
	rt4 = regexp.MustCompile(`\b(?:ddp\d*(?:\.\d)?|dd\+?|dts-?hd(?:\s*ma)?|dts|atmos|truehd|eac3|ac3|aac|flac|opus|mp3|multi|dual\s*audio)\b`)
	rt5 = regexp.MustCompile(`~?\d+(?:\.\d+)?\s*(?:gbps|mbps|kbps|gb|mb|gib|mib|kb|kib|fps|hz|ch)`)
	rt6 = regexp.MustCompile(`\b(?:source|audio|subtitles?|lang|server|mirror)\s*:`)
)

func hasTitleTokens(raw string) bool {
	c := strings.ToLower(raw)
	for _, re := range []*regexp.Regexp{rt1, rt2, rt3, rt4, rt5, rt6} {
		c = re.ReplaceAllString(c, " ")
	}
	c = strings.TrimSpace(reSpaces.ReplaceAllString(reNonWord.ReplaceAllString(c, " "), " "))
	return len([]rune(c)) >= 2
}

var (
	reMedia1 = regexp.MustCompile(`(?i)\.(mkv|mp4|avi|ts)(\?|$)`)
	reMedia2 = regexp.MustCompile(`(?i)\bS\d{1,2}[\s._-]*E\d{1,3}\b`)
	reMedia3 = regexp.MustCompile(`(?i)\b(?:2160p|1080p|720p|bluray|web-?dl|remux)\b`)
	reDn     = regexp.MustCompile(`(?i)[?&]dn=([^&]+)`)
)

func mediaLine(lines []string, scraper string, years map[int]bool) string {
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if l == "" || isGenericLabel(l, scraper, years) || !hasTitleTokens(l) {
			continue
		}
		if reMedia1.MatchString(l) || reMedia2.MatchString(l) || (reMedia3.MatchString(l) && len(strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == '.' || r == '_' })) >= 3) {
			return l
		}
	}
	return ""
}
