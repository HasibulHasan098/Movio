package sources

import (
	"fmt"
	"movio/internal/proxy"
	"movio/internal/util"
	"regexp"
	"sort"
	"strings"
)

// scraperPriority orders preferred providers first.
// Movy is kept but pushed below the rest since its API blocks non-browser clients.
func scraperPriority(vals ...string) int {
	for _, v := range vals {
		s := strings.ToLower(strings.TrimSpace(v))
		switch {
		case strings.Contains(s, "moviebox") || strings.Contains(s, "freekz"):
			return 0
		case strings.Contains(s, "bingr"):
			return 1
		case strings.Contains(s, "7movies"):
			return 2
		case strings.Contains(s, "vidbolt"):
			return 3
		case strings.Contains(s, "ctg"):
			return 4
		case strings.Contains(s, "castle"):
			return 5
		case strings.Contains(s, "fmovies"):
			return 6
		case strings.Contains(s, "desiflix"):
			return 7
		case strings.Contains(s, "movix") || strings.Contains(s, "vf"):
			return 8
		case strings.Contains(s, "movy"):
			return 9
		// movieblast CDN (spacemb.site) is offline: keep the slot but push it past unknowns
		// so it doesn't block good sources; it auto-promotes if the CDN returns
		case strings.Contains(s, "movieblast"):
			return 11
		}
	}
	return 10
}

func sourcePriority(x *Src) int {
	if p := scraperPriority(x.Source, x.Name); p < 6 {
		return p
	}
	return scraperPriority(x.AddonNames...)
}

func ScoreSource(x *Src, pref int, failed map[string]bool) float64 {
	score := 0.0
	if x.Health == "UNWATCHABLE" || failed[x.ID] {
		score -= 1000
	} else if !x.IsTorrent() {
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
	h := x.QualityPx()
	combined := strings.ToLower(x.Name + " " + x.Title)
	remux := strings.Contains(combined, "remux")
	dvOnly := regexp.MustCompile(`(dovi|\bdv\b|dolby vision)`).MatchString(combined) && !strings.Contains(combined, "hdr")
	gb := ParseSizeGB(x.Name, x.Title)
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
	switch sourcePriority(x) {
	case 0:
		score += 350
	case 1:
		score += 310
	case 2:
		score += 280
	case 3:
		score += 250
	case 4:
		score += 220
	case 5:
		score += 190
	case 6:
		score += 160
	case 7:
		score += 130
	case 8:
		score += 100
	}
	return score
}

func IsPrimeCandidate(x *Src, pref int, first bool) bool {
	if x.MatchScore < 0.75 || !x.MatchAccepted {
		return false
	}
	if x.IsTorrent() && x.Seeders < 3 && !first {
		return false
	}
	h := x.QualityPx()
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
		if gb := ParseSizeGB(x.Name, x.Title); gb > 20 || gb == 0 {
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
	if x.Title != "" && x.Source != "" { // rows that read exactly the same (provider, language, quality, file name, size) are one source
		return "same:" + x.Source + "|" + x.Name + "|" + strings.ToLower(x.Quality) + "|" + x.Title
	}
	k := "url:" + normalizeKey(x.Key)
	if l := x.Language(); l != "" { // the same stream offered as different languages or qualities stays as separate rows
		k += "|" + strings.ToLower(l) + "|" + strings.ToLower(x.Quality)
	}
	return k
}

// rankSources ports rankSources(): score match, merge identical transports, then tiered sort.
func RankSources(in []*Src, pref int, hints *Hints, failed map[string]bool) []*Src {
	for i, x := range in {
		if x.ID == "" {
			x.ID = util.FirstNonEmpty(x.Key, fmt.Sprintf("s%d", i))
		}
		r := scoreStream(hints, x)
		x.MatchScore, x.MatchAccepted = r.score, r.accepted
		if len(x.AddonNames) == 0 {
			x.AddonNames = []string{util.FirstNonEmpty(x.Source, x.Name)}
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
			if len(util.FirstNonEmpty(c.Title, c.Name)) >= len(util.FirstNonEmpty(best.Title, best.Name)) {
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
		x.score = ScoreSource(x, pref, failed)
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
		case !x.IsTorrent():
			return 0
		case x.Seeders >= 10:
			return 1
		case x.Seeders >= 3:
			return 2
		}
		return 3
	}
	isDead := func(x *Src) bool { return x.Health == "UNWATCHABLE" || failed[x.ID] }
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		// 1. titles that really match come before ones that do not
		if (matchTier(a) == 3) != (matchTier(b) == 3) {
			return matchTier(a) != 3
		}
		// 2. direct links always come before torrents (a torrent needs time to find peers and buffer), however good
		//    the torrent's match is; torrents form the bottom of the list, best-seeded first
		if a.IsTorrent() != b.IsTorrent() {
			return !a.IsTorrent()
		}
		// 3. working sources before dead/failed ones so failover skips broken links
		if isDead(a) != isDead(b) {
			return !isDead(a)
		}
		// 4. preferred source priority: MovieBox -> Bingr -> 7Movies -> CTG -> Castle -> FMovies -> MovieBlast -> DesiFlix -> MovixVF -> Movy -> all others
		if d := sourcePriority(a) - sourcePriority(b); d != 0 {
			return d < 0
		}
		if d := matchTier(a) - matchTier(b); d != 0 {
			return d < 0
		}
		if d := torrentTier(a) - torrentTier(b); d != 0 {
			return d < 0
		}
		if d := resTier(a) - resTier(b); d != 0 {
			return d < 0
		}
		if d := LangTier(a) - LangTier(b); d != 0 { // same picture quality: English or untagged audio before other dubs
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
func ProbeSrc(x *Src) {
	if x.IsTorrent() {
		x.OK, x.Probed = true, true
		if x.Seeders >= 10 {
			x.Health, x.MS = "AVERAGE", 250
		} else {
			x.Health, x.MS = "POOR", 500
		}
		return
	}
	if strings.Contains(x.URL, "/p/") {
		x.MS, x.Health, x.OK = proxy.ProbeURL(x.URL)
	} else {
		x.OK, x.Health = true, "AVERAGE"
	}
	x.Probed = true
}

// LangTier is 0 for sources with English, original or no audio-language tag, 1 for other languages.
func LangTier(x *Src) int {
	switch strings.ToLower(x.Language()) {
	case "", "eng", "en", "english", "ost", "original", "original audio", "multi":
		return 0
	}
	return 1
}
