package main

// Port of src/match-scorer.js and src/source-ranking.js (Euthopiar's "perfect source" logic).

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Src is one playable source (Nuvio provider stream or Stremio addon stream).
type Src struct {
	ID, Name, Title, URL, Key string
	Torrent                   bool
	Magnet, InfoHash          string
	FileIdx                   *int
	Seeders                   int
	Quality                   string
	Hls                       bool
	Subs                      []SubTrack
	Source, Repo              string
	Headers                   map[string]string
	Filename, Description     string
	AddonNames                []string

	// runtime state (probe / scoring)
	Probed        bool
	OK            bool
	Health        string
	MS            int
	MatchScore    float64
	MatchAccepted bool
	score         float64
}

// Label is the short text shown in the Sources panel.
func (s *Src) Label() string {
	t := strings.ReplaceAll(s.Title, "\n", " · ")
	r := []rune(t)
	if len(r) > 110 {
		t = string(r[:110]) + "…"
	}
	return t
}

func (s *Src) isTorrent() bool { return s.Torrent || s.InfoHash != "" }

type Hints struct {
	Titles      []string
	Type        string
	Year        int
	PremiereYr  int
	Season      int
	Episode     int
	SeasonTitle string
	SeasonNames map[int]string
}

// ---------- match scorer ----------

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
	reYear4    = regexp.MustCompile(`(?:19|20)\d{2}`)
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
	for _, loc := range reYear4.FindAllStringIndex(s, -1) {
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
	for _, loc := range reYear4.FindAllStringIndex(st, -1) {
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

type scoreResult struct {
	score    float64
	accepted bool
	reason   string
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func scoreStream(h *Hints, x *Src) scoreResult {
	if h == nil || len(h.Titles) == 0 {
		return scoreResult{0.9, true, "No metadata hints"}
	}
	isMovie := strings.ToLower(h.Type) == "movie"
	var raws []string
	seen := map[string]bool{}
	add := func(t string) {
		if t != "" && !seen[t] {
			seen[t] = true
			raws = append(raws, t)
		}
	}
	for _, t := range h.Titles {
		add(t)
	}
	for _, t := range h.SeasonNames {
		add(t)
	}
	add(h.SeasonTitle)
	years := map[int]bool{}
	for _, t := range raws {
		for _, y := range yearsIn(t, false) {
			years[y] = true
		}
	}
	scraper := firstNonEmpty(x.Source, firstNonEmpty(strings.Join(x.AddonNames, ""), x.Name))
	magnetDn := ""
	magSrc := x.Magnet
	if magSrc == "" && strings.HasPrefix(strings.ToLower(x.Key), "magnet:") {
		magSrc = x.Key
	}
	if m := reDn.FindStringSubmatch(magSrc); m != nil && strings.HasPrefix(strings.ToLower(magSrc), "magnet:") {
		magnetDn, _ = url.QueryUnescape(strings.ReplaceAll(m[1], "+", " "))
	}
	filename := strings.TrimSpace(firstNonEmpty(x.Filename, magnetDn))
	if filename == "" {
		var lines []string
		for _, t := range []string{x.Title, x.Description} {
			if t != "" {
				lines = append(lines, strings.Split(strings.ReplaceAll(t, "\r\n", "\n"), "\n")...)
			}
		}
		filename = strings.TrimSpace(mediaLine(lines, scraper, years))
	}
	if filename == "" && x.Key != "" && !strings.HasPrefix(strings.ToLower(x.Key), "magnet:") {
		if u, err := url.Parse(x.Key); err == nil {
			seg := u.Path[strings.LastIndex(u.Path, "/")+1:]
			if seg != "" && (reMedia1.MatchString(seg) || regexp.MustCompile(`(?i)1080p|2160p`).MatchString(seg)) {
				filename, _ = url.PathUnescape(seg)
			}
		}
	}
	streamTitle := strings.TrimSpace(firstNonEmpty(x.Title, x.Name))
	candText := strings.TrimSpace(strings.Join(filterEmpty(filename, streamTitle, x.Description), " "))
	if candText == "" {
		return scoreResult{0.65, true, "Empty stream label"}
	}
	titleGeneric := streamTitle != "" && isGenericLabel(streamTitle, scraper, years)
	dnGeneric := magnetDn == "" || isGenericLabel(magnetDn, scraper, years)
	if titleGeneric && dnGeneric {
		combined := strings.Join(filterEmpty(streamTitle, x.Description, filename), " ")
		if m := reSE.FindStringSubmatch(combined); m != nil {
			sn, en := atoi(m[1]), atoi(m[2])
			if isMovie {
				return scoreResult{0, false, "TV markers on movie"}
			}
			if h.Season > 0 && sn != h.Season {
				return scoreResult{0, false, fmt.Sprintf("Season mismatch S%d", sn)}
			}
			if h.Episode > 0 && en != h.Episode {
				return scoreResult{0, false, fmt.Sprintf("Episode mismatch E%d", en)}
			}
		}
		pure := regexp.MustCompile(`(?i)vidmoly|streamtape|filemoon|doodstream|server 1|server 2|^(auto|hls|default)$`).MatchString(streamTitle)
		if pure {
			return scoreResult{0.65, true, "Generic embed pass-through"}
		}
		return scoreResult{0.78, true, "Host label trusted"}
	}
	rel := filename
	if rel == "" && !strings.Contains(streamTitle, "\n") {
		rel = streamTitle
	}
	if rel == "" {
		for _, line := range strings.Split(strings.ReplaceAll(streamTitle, "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !isGenericLabel(line, scraper, years) && hasTitleTokens(line) {
				rel = line
				break
			}
		}
		if rel == "" {
			rel = streamTitle
		}
	}

	rangeRe1 := regexp.MustCompile(`(?i)\bS(\d{1,2})[\s._-]*E(\d{1,3})\s*[-~]\s*E?(\d{1,3})\b`)
	rangeRe2 := regexp.MustCompile(`(?i)\bE(?:pisode)?[\s._-]*(\d{1,3})\s*[-~]\s*E?(\d{1,3})\b`)
	rangeRe3 := regexp.MustCompile(`(?:\b|\[)(\d{1,3})\s*[-~]\s*(\d{1,3})(?:\b|\])`)
	isRange := false
	if !isMovie {
		var season, start, end int
		var have bool
		if m := rangeRe1.FindStringSubmatch(rel); m != nil {
			season, start, end, have = atoi(m[1]), atoi(m[2]), atoi(m[3]), true
		} else if m := rangeRe2.FindStringSubmatch(rel); m != nil {
			start, end, have = atoi(m[1]), atoi(m[2]), true
		} else if m := rangeRe3.FindStringSubmatch(rel); m != nil {
			start, end, have = atoi(m[1]), atoi(m[2]), true
		}
		if have && start <= end && h.Episode > 0 && h.Episode >= start && h.Episode <= end && (season == 0 || h.Season == 0 || season == h.Season) {
			isRange = true
		}
	}
	isComplete := regexp.MustCompile(`(?i)complete series|complete season|season complete|\b(?:complete|batch|full\s*season|all\s*episodes)\b`).MatchString(rel)
	seasonOnly := regexp.MustCompile(`(?i)\bS(?:eason)?\s*(\d{1,2})\b`).FindStringSubmatch(rel)
	streamSeasonOnly := 0
	if seasonOnly != nil {
		streamSeasonOnly = atoi(seasonOnly[1])
	}
	hasExplicitEp := regexp.MustCompile(`(?i)\bE(\d{1,3})\b|\b(?:ep|episode)\s*(\d{1,3})\b`).MatchString(rel)
	isSeasonPack := !isMovie && (isComplete || (streamSeasonOnly > 0 && !hasExplicitEp)) && (h.Season == 0 || streamSeasonOnly == 0 || streamSeasonOnly == h.Season)

	var streamSeason, streamEpisode int
	if m := reSE.FindStringSubmatch(rel); m != nil {
		streamSeason, streamEpisode = atoi(m[1]), atoi(m[2])
	} else if m := reSeasonEp.FindStringSubmatch(rel); m != nil {
		streamSeason, streamEpisode = atoi(m[1]), atoi(m[2])
	} else if m := reNxM.FindStringSubmatch(rel); m != nil {
		streamSeason, streamEpisode = atoi(m[1]), atoi(m[2])
	} else {
		streamSeason = streamSeasonOnly
		codec := map[int]bool{240: true, 360: true, 480: true, 576: true, 720: true, 1080: true, 1440: true, 2160: true, 264: true, 265: true}
		if m := regexp.MustCompile(`(?i)\b(?:ep|episode|e)[\s._-]*(\d{1,3})\b`).FindStringSubmatch(rel); m != nil {
			streamEpisode = atoi(m[1])
		} else if m := regexp.MustCompile(`\[(\d{1,3})\]`).FindStringSubmatch(rel); m != nil && !codec[atoi(m[1])] && atoi(m[1]) > 0 {
			streamEpisode = atoi(m[1])
		} else if m := regexp.MustCompile(`\s-\s+(\d{1,3})\b`).FindStringSubmatch(rel); m != nil {
			streamEpisode = atoi(m[1])
		}
	}
	if isMovie && (reSE.MatchString(rel) || regexp.MustCompile(`(?i)\bSeason\s*\d+\b`).MatchString(rel) || isComplete) {
		return scoreResult{0, false, "TV markers on movie"}
	}
	episodeBonus := 0.0
	if !isMovie {
		switch {
		case isRange:
			episodeBonus = 0.25
		case isSeasonPack:
			episodeBonus = 0.2
		default:
			if streamSeason > 0 && h.Season > 0 && streamSeason != h.Season {
				return scoreResult{0, false, fmt.Sprintf("Season mismatch S%d", streamSeason)}
			}
			if streamEpisode > 0 && h.Episode > 0 {
				if streamEpisode != h.Episode {
					return scoreResult{0, false, fmt.Sprintf("Episode mismatch E%d", streamEpisode)}
				}
				episodeBonus = 0.25
			} else if streamSeason > 0 && streamSeason == h.Season && h.Episode == 0 {
				episodeBonus = 0.15
			}
		}
	}
	rawRel := rel
	epCut := regexp.MustCompile(`(?i)\bS\d{1,2}[\s._-]*E\d{1,3}\b|\b(?:ep|episode|e)[\s._-]*\d{1,3}\b|\s-\s+\d{1,3}\b|\[\d{1,3}\]`).FindStringIndex(rawRel)
	if epCut != nil && epCut[0] > 1 {
		rawRel = rawRel[:epCut[0]]
	} else {
		for _, y := range yearsIn(rawRel, true) {
			if !years[y] {
				if idx := strings.Index(rawRel, strconv.Itoa(y)); idx > 2 {
					rawRel = rawRel[:idx]
				}
				break
			}
		}
	}
	rawRel = strings.TrimSpace(strings.NewReplacer(".", " ", "_", " ").Replace(rawRel))
	normCand := firstNonEmpty(normalizeTitle(rawRel), normalizeTitle(rel))
	var allHints []string
	for _, t := range raws {
		if n := normalizeTitle(t); n != "" {
			allHints = append(allHints, n)
		}
	}
	maxSim := 0.0
	for _, t := range allHints {
		maxSim = math.Max(maxSim, jaroWinkler(t, normCand))
	}
	candYears := yearsIn(rel, true)
	streamYear := 0
	for _, y := range candYears {
		if !years[y] {
			streamYear = y
			break
		}
	}
	if streamYear == 0 && len(candYears) > 0 && (len(years) == 0 || len(candYears) > 1) {
		streamYear = candYears[0]
	}
	var targets []int
	for _, y := range []int{h.PremiereYr, h.Year} {
		if y > 0 {
			targets = append(targets, y)
		}
	}
	yearBonus := 0.0
	if streamYear > 0 && len(targets) > 0 {
		diff := 9999
		for _, y := range targets {
			if d := absI(streamYear - y); d < diff {
				diff = d
			}
		}
		hintWords := map[string]bool{}
		for _, t := range allHints {
			for _, w := range strings.Fields(t) {
				hintWords[w] = true
			}
		}
		extra := 0
		for _, w := range strings.Fields(normCand) {
			if !hintWords[w] {
				extra++
			}
		}
		strict := diff > 1 && (maxSim < 0.75 || extra > 0)
		if (isMovie && diff > 2) || strict {
			return scoreResult{0, false, fmt.Sprintf("Year mismatch %d", streamYear)}
		}
		switch {
		case diff == 0:
			yearBonus = 0.2
		case diff == 1:
			yearBonus = 0.1
		default:
			yearBonus = -0.15
		}
	}
	seqMis := numeralMismatch(raws, rawRel)
	if seqMis {
		inTargets := false
		for _, y := range targets {
			if y == streamYear {
				inTargets = true
			}
		}
		if (streamYear > 0 && len(targets) > 0 && !inTargets) || maxSim < 0.45 {
			return scoreResult{0, false, "Sequel mismatch"}
		}
	}
	penalty := 0.0
	if seqMis {
		penalty = -0.3
	}
	final := clamp01(maxSim*0.7 + yearBonus + episodeBonus + penalty)
	var accepted bool
	if isRange || isSeasonPack {
		accepted = maxSim >= 0.5
	} else {
		accepted = maxSim >= 0.35 && final >= 0.35
	}
	score := final
	if (isRange || isSeasonPack) && accepted {
		score = math.Max(0.8, final)
	}
	return scoreResult{score, accepted, ""}
}

func absI(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// ---------- source ranking ----------

var (
	reH4k   = regexp.MustCompile(`(?i)4k|2160|uhd`)
	reH2k   = regexp.MustCompile(`(?i)1440|2k|qhd`)
	reH1080 = regexp.MustCompile(`(?i)1080|fhd`)
	reH720  = regexp.MustCompile(`(?i)720|hd`)
	reH480  = regexp.MustCompile(`(?i)480|sd`)
	reHp    = regexp.MustCompile(`(?i)(\d{3,4})p`)
)

func parseResHeight(label string) int {
	s := strings.ToLower(label)
	switch {
	case reH4k.MatchString(s):
		return 2160
	case reH2k.MatchString(s):
		return 1440
	case reH1080.MatchString(s):
		return 1080
	case reH720.MatchString(s):
		return 720
	case reH480.MatchString(s):
		return 480
	case strings.Contains(s, "360"):
		return 360
	}
	if m := reHp.FindStringSubmatch(s); m != nil {
		return atoi(m[1])
	}
	return 0
}

func heightForPref(v string) int {
	s := strings.ToLower(v)
	switch {
	case strings.Contains(s, "4k") || strings.Contains(s, "2160"):
		return 2160
	case strings.Contains(s, "2k") || strings.Contains(s, "1440"):
		return 1440
	case strings.Contains(s, "720"):
		return 720
	case strings.Contains(s, "480"):
		return 480
	}
	return 1080
}

var reSize = regexp.MustCompile(`(?i)([\d.]+)\s*(gb|mb|tb|g|m|t)\b`)

func parseSizeGB(vals ...string) float64 {
	for _, v := range vals {
		if m := reSize.FindStringSubmatch(v); m != nil {
			n, _ := strconv.ParseFloat(m[1], 64)
			u := strings.ToLower(m[2])
			switch {
			case strings.HasPrefix(u, "t"):
				return n * 1024
			case strings.HasPrefix(u, "m"):
				return n / 1024
			}
			if n > 0 {
				return n
			}
		}
	}
	return 0
}

func (x *Src) quality() int {
	return parseResHeight(x.Quality)
}

func scoreSource(x *Src, pref int, failed map[string]bool) float64 {
	score := 0.0
	if x.Health == "UNWATCHABLE" || failed[x.ID] {
		score -= 1000
	} else if !x.isTorrent() {
		switch x.Health {
		case "EXCELLENT":
			score += 320
		case "AVERAGE":
			score += 300
		case "POOR":
			score += 150
		default:
			score += 250
		}
	} else {
		s := x.Seeders
		switch {
		case s >= 50:
			score += 150
		case s >= 25:
			score += 100
		case s >= 10:
			score += 50
		case s >= 3:
			score += 20
		default:
			score -= 50
		}
	}
	if !x.MatchAccepted {
		score -= 500
	}
	m := x.MatchScore
	switch {
	case m >= 0.8:
		score += 200
	case m >= 0.65:
		score += 100
	case m > 0:
		score += m * 100
	}
	h := x.quality()
	combined := strings.ToLower(x.Name + " " + x.Title)
	remux := strings.Contains(combined, "remux")
	dvOnly := regexp.MustCompile(`(dovi|\bdv\b|dolby vision)`).MatchString(combined) && !strings.Contains(combined, "hdr")
	gb := parseSizeGB(x.Name, x.Title)
	if remux && (gb > 20 || gb == 0) {
		score -= 40
	}
	if dvOnly {
		score -= 30
	}
	var scale map[int]float64
	switch {
	case pref >= 2160:
		scale = map[int]float64{2160: 220, 1440: 160, 1080: 120, 720: 80, 480: 40, 0: 90}
	case pref == 1440:
		scale = map[int]float64{1440: 220, 1080: 150, 2160: 130, 720: 90, 480: 50, 0: 100}
	case pref == 720:
		scale = map[int]float64{720: 220, 1080: 130, 480: 110, 1440: 70, 2160: 70, 0: 100}
	case pref == 480:
		scale = map[int]float64{480: 220, 720: 140, 360: 110, 1080: 90, 2160: 40, 0: 90}
	default:
		scale = map[int]float64{1080: 200, 720: 130, 2160: 110, 480: 80, 0: 115}
	}
	if v, ok := scale[h]; ok {
		score += v
	} else if h > 2160 {
		score += scale[2160]
	} else {
		score += 50
	}
	return score
}

func isPrimeCandidate(x *Src, pref int, first bool) bool {
	if x.MatchScore < 0.75 || !x.MatchAccepted {
		return false
	}
	if x.isTorrent() && x.Seeders < 3 && !first {
		return false
	}
	h := x.quality()
	if h <= 0 {
		return false
	}
	matches := h == pref
	if pref >= 2160 {
		matches = h >= 2160
	}
	if !matches || x.Health == "UNWATCHABLE" {
		return false
	}
	if strings.Contains(strings.ToLower(x.Name+" "+x.Title), "remux") {
		if gb := parseSizeGB(x.Name, x.Title); gb > 20 || gb == 0 {
			return false
		}
	}
	return true
}

func releaseTier(t string) int {
	s := strings.ToLower(t)
	switch {
	case strings.Contains(s, "remux"):
		return 0
	case regexp.MustCompile(`dovi|dolby vision|\bdv\b`).MatchString(s):
		return 1
	case strings.Contains(s, "hdr"):
		return 2
	case strings.Contains(s, "web-dl") || strings.Contains(s, "webrip"):
		return 3
	case strings.Contains(s, "bluray") || strings.Contains(s, "bdrip"):
		return 4
	}
	return 5
}

var transientQ = map[string]bool{"token": true, "_t": true, "expires": true, "auth": true, "sign": true, "signature": true, "key": true, "timestamp": true, "session": true, "sig": true, "h": true, "ip": true}

func normalizeKey(raw string) string {
	raw = strings.TrimSpace(raw)
	i := strings.Index(raw, "?")
	base := raw
	if i >= 0 {
		base = raw[:i]
	}
	base = strings.TrimRight(strings.ToLower(base), "/")
	if i < 0 {
		return base
	}
	var keep []string
	for _, p := range strings.Split(raw[i+1:], "&") {
		if !transientQ[strings.ToLower(strings.SplitN(p, "=", 2)[0])] {
			keep = append(keep, p)
		}
	}
	sort.Strings(keep)
	if len(keep) == 0 {
		return base
	}
	return base + "?" + strings.Join(keep, "&")
}

func transportKey(x *Src) string {
	if x.InfoHash != "" {
		idx := 0
		if x.FileIdx != nil {
			idx = *x.FileIdx
		}
		return fmt.Sprintf("torrent:%s:%d", x.InfoHash, idx)
	}
	return "url:" + normalizeKey(x.Key)
}

// rankSources ports rankSources(): score match, merge identical transports, then tiered sort.
func rankSources(in []*Src, pref int, hints *Hints, failed map[string]bool) []*Src {
	for i, x := range in {
		if x.ID == "" {
			x.ID = firstNonEmpty(x.Key, fmt.Sprintf("s%d", i))
		}
		r := scoreStream(hints, x)
		x.MatchScore, x.MatchAccepted = r.score, r.accepted
		if len(x.AddonNames) == 0 {
			x.AddonNames = []string{firstNonEmpty(x.Source, x.Name)}
		}
	}
	groups := map[string][]*Src{}
	var order []string
	for _, x := range in {
		k := transportKey(x)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], x)
	}
	var list []*Src
	for _, k := range order {
		g := groups[k]
		best := g[0]
		for _, c := range g[1:] {
			if c.Seeders != best.Seeders {
				if c.Seeders > best.Seeders {
					best = c
				}
				continue
			}
			if len(firstNonEmpty(c.Title, c.Name)) >= len(firstNonEmpty(best.Title, best.Name)) {
				best = c
			}
		}
		for _, c := range g {
			if c.Seeders > best.Seeders {
				best.Seeders = c.Seeders
			}
			if best.Health == "" && c.Health != "" {
				best.Health, best.MS, best.OK, best.Probed = c.Health, c.MS, c.OK, c.Probed
			}
		}
		list = append(list, best)
	}
	for _, x := range list {
		x.score = scoreSource(x, pref, failed)
	}
	resTier := func(x *Src) float64 {
		h := parseResHeight(x.Quality + " " + x.Title)
		if h == 0 {
			return 9
		}
		switch {
		case pref >= 2160:
			if h >= 2160 {
				return 0
			}
			return float64(2160-h) / 360
		case h == pref:
			return 0
		case h > pref:
			return 1 + float64(h-pref)/720
		}
		return 2 + float64(pref-h)/360
	}
	matchTier := func(x *Src) int {
		switch {
		case !x.MatchAccepted:
			return 3
		case x.MatchScore >= 0.8:
			return 0
		case x.MatchScore >= 0.65:
			return 1
		}
		return 2
	}
	torrentTier := func(x *Src) int {
		switch {
		case !x.isTorrent():
			return 0
		case x.Seeders >= 10:
			return 1
		case x.Seeders >= 3:
			return 2
		}
		return 3
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if d := matchTier(a) - matchTier(b); d != 0 {
			return d < 0
		}
		if d := torrentTier(a) - torrentTier(b); d != 0 {
			return d < 0
		}
		if d := resTier(a) - resTier(b); d != 0 {
			return d < 0
		}
		if d := releaseTier(a.Name+" "+a.Title) - releaseTier(b.Name+" "+b.Title); d != 0 {
			return d < 0
		}
		if a.score != b.score {
			return a.score > b.score
		}
		if a.MatchScore != b.MatchScore {
			return a.MatchScore > b.MatchScore
		}
		if a.Seeders != b.Seeders {
			return a.Seeders > b.Seeders
		}
		return a.Name < b.Name
	})
	return list
}

// probeSrc range-probes one source (torrents use the seed count, like the web).
func probeSrc(x *Src) {
	if x.isTorrent() {
		x.OK, x.Probed = true, true
		if x.Seeders >= 10 {
			x.Health, x.MS = "AVERAGE", 250
		} else {
			x.Health, x.MS = "POOR", 500
		}
		return
	}
	if strings.Contains(x.URL, "/p/") {
		x.MS, x.Health, x.OK = ProbeURL(x.URL)
	} else {
		x.OK, x.Health = true, "AVERAGE"
	}
	x.Probed = true
}
