package sources

import (
	"fmt"
	"math"
	"movio/internal/util"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type scoreResult struct {
	score    float64
	accepted bool
	reason   string
}

// The patterns are compiled once: scoreStream used to compile about fifteen regexps for every stream, which made a
// list of a hundred sources cost milliseconds of pure setup on both the desktop and the phone.
var (
	scResSeg      = regexp.MustCompile(`(?i)1080p|2160p`)
	scPureEmbed   = regexp.MustCompile(`(?i)vidmoly|streamtape|filemoon|doodstream|server 1|server 2|^(auto|hls|default)$`)
	scRange1      = regexp.MustCompile(`(?i)\bS(\d{1,2})[\s._-]*E(\d{1,3})\s*[-~]\s*E?(\d{1,3})\b`)
	scRange2      = regexp.MustCompile(`(?i)\bE(?:pisode)?[\s._-]*(\d{1,3})\s*[-~]\s*E?(\d{1,3})\b`)
	scRange3      = regexp.MustCompile(`(?:\b|\[)(\d{1,3})\s*[-~]\s*(\d{1,3})(?:\b|\])`)
	scComplete    = regexp.MustCompile(`(?i)complete series|complete season|season complete|\b(?:complete|batch|full\s*season|all\s*episodes)\b`)
	scSeasonOnly  = regexp.MustCompile(`(?i)\bS(?:eason)?\s*(\d{1,2})\b`)
	scExplicitEp  = regexp.MustCompile(`(?i)\bE(\d{1,3})\b|\b(?:ep|episode)\s*(\d{1,3})\b`)
	scEpNum       = regexp.MustCompile(`(?i)\b(?:ep|episode|e)[\s._-]*(\d{1,3})\b`)
	scBracketNum  = regexp.MustCompile(`\[(\d{1,3})\]`)
	scDashNum     = regexp.MustCompile(`\s-\s+(\d{1,3})\b`)
	scSeasonWord  = regexp.MustCompile(`(?i)\bSeason\s*\d+\b`)
	scEpCut       = regexp.MustCompile(`(?i)\bS\d{1,2}[\s._-]*E\d{1,3}\b|\b(?:ep|episode|e)[\s._-]*\d{1,3}\b|\s-\s+\d{1,3}\b|\[\d{1,3}\]`)
)

func Atoi(s string) int { n, _ := strconv.Atoi(s); return n }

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
	scraper := util.FirstNonEmpty(x.Source, util.FirstNonEmpty(strings.Join(x.AddonNames, ""), x.Name))
	magnetDn := ""
	magSrc := x.Magnet
	if magSrc == "" && strings.HasPrefix(strings.ToLower(x.Key), "magnet:") {
		magSrc = x.Key
	}
	if m := reDn.FindStringSubmatch(magSrc); m != nil && strings.HasPrefix(strings.ToLower(magSrc), "magnet:") {
		magnetDn, _ = url.QueryUnescape(strings.ReplaceAll(m[1], "+", " "))
	}
	filename := strings.TrimSpace(util.FirstNonEmpty(x.Filename, magnetDn))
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
			if seg != "" && (reMedia1.MatchString(seg) || scResSeg.MatchString(seg)) {
				filename, _ = url.PathUnescape(seg)
			}
		}
	}
	streamTitle := strings.TrimSpace(util.FirstNonEmpty(x.Title, x.Name))
	candText := strings.TrimSpace(strings.Join(util.FilterEmpty(filename, streamTitle, x.Description), " "))
	if candText == "" {
		return scoreResult{0.65, true, "Empty stream label"}
	}
	titleGeneric := streamTitle != "" && isGenericLabel(streamTitle, scraper, years)
	dnGeneric := magnetDn == "" || isGenericLabel(magnetDn, scraper, years)
	if titleGeneric && dnGeneric {
		combined := strings.Join(util.FilterEmpty(streamTitle, x.Description, filename), " ")
		if m := reSE.FindStringSubmatch(combined); m != nil {
			sn, en := Atoi(m[1]), Atoi(m[2])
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
		pure := scPureEmbed.MatchString(streamTitle)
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

	rangeRe1, rangeRe2, rangeRe3 := scRange1, scRange2, scRange3
	isRange := false
	if !isMovie {
		var season, start, end int
		var have bool
		if m := rangeRe1.FindStringSubmatch(rel); m != nil {
			season, start, end, have = Atoi(m[1]), Atoi(m[2]), Atoi(m[3]), true
		} else if m := rangeRe2.FindStringSubmatch(rel); m != nil {
			start, end, have = Atoi(m[1]), Atoi(m[2]), true
		} else if m := rangeRe3.FindStringSubmatch(rel); m != nil {
			start, end, have = Atoi(m[1]), Atoi(m[2]), true
		}
		if have && start <= end && h.Episode > 0 && h.Episode >= start && h.Episode <= end && (season == 0 || h.Season == 0 || season == h.Season) {
			isRange = true
		}
	}
	isComplete := scComplete.MatchString(rel)
	seasonOnly := scSeasonOnly.FindStringSubmatch(rel)
	streamSeasonOnly := 0
	if seasonOnly != nil {
		streamSeasonOnly = Atoi(seasonOnly[1])
	}
	hasExplicitEp := scExplicitEp.MatchString(rel)
	isSeasonPack := !isMovie && (isComplete || (streamSeasonOnly > 0 && !hasExplicitEp)) && (h.Season == 0 || streamSeasonOnly == 0 || streamSeasonOnly == h.Season)

	var streamSeason, streamEpisode int
	if m := reSE.FindStringSubmatch(rel); m != nil {
		streamSeason, streamEpisode = Atoi(m[1]), Atoi(m[2])
	} else if m := reSeasonEp.FindStringSubmatch(rel); m != nil {
		streamSeason, streamEpisode = Atoi(m[1]), Atoi(m[2])
	} else if m := reNxM.FindStringSubmatch(rel); m != nil {
		streamSeason, streamEpisode = Atoi(m[1]), Atoi(m[2])
	} else {
		streamSeason = streamSeasonOnly
		codec := map[int]bool{240: true, 360: true, 480: true, 576: true, 720: true, 1080: true, 1440: true, 2160: true, 264: true, 265: true}
		if m := scEpNum.FindStringSubmatch(rel); m != nil {
			streamEpisode = Atoi(m[1])
		} else if m := scBracketNum.FindStringSubmatch(rel); m != nil && !codec[Atoi(m[1])] && Atoi(m[1]) > 0 {
			streamEpisode = Atoi(m[1])
		} else if m := scDashNum.FindStringSubmatch(rel); m != nil {
			streamEpisode = Atoi(m[1])
		}
	}
	if isMovie && (reSE.MatchString(rel) || scSeasonWord.MatchString(rel) || isComplete) {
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
	epCut := scEpCut.FindStringIndex(rawRel)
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
	normCand := util.FirstNonEmpty(normalizeTitle(rawRel), normalizeTitle(rel))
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
