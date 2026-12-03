package ui

import (
	"movio/internal/sources"
	"strings"
)

// A provider such as MovieBox lists each dub as its own entry ("MovieBox [HIN]", "MovieBox [ENG]"). The source list shows
// them as one "MovieBox [Multi]" row and the player's audio selector switches between the dubs.

// dubKey identifies one provider's language-tagged entries (every quality, every dub); "" for the rest.
func dubKey(s *sources.Src) string {
	if s.IsTorrent() || s.Source == "" {
		return ""
	}
	return s.Source
}

func isMultiLang(s *sources.Src) bool { return strings.EqualFold(s.Language(), "multi") }

// dubGroups returns, per dubKey, the sources of every group that really has two or more languages.
func dubGroups(streams []*sources.Src) map[string][]*sources.Src {
	all := map[string][]*sources.Src{}
	for _, s := range streams {
		if k := dubKey(s); k != "" {
			all[k] = append(all[k], s)
		}
	}
	out := map[string][]*sources.Src{}
	for k, g := range all {
		if len(g) > 1 { // a provider's streams (qualities, dubs) are one row; the quality and audio buttons pick among them
			out[k] = g
		}
	}
	return out
}

// collapseDubs keeps one row per dub group: the playing one, else an English/original dub, else the first.
func collapseDubs(list []*sources.Src, groups map[string][]*sources.Src, curID string) (out []*sources.Src, multi map[*sources.Src]bool) {
	multi = map[*sources.Src]bool{}
	leader := map[string]*sources.Src{}
	for k, g := range groups {
		var pick *sources.Src
		for _, s := range g {
			if s.ID == curID {
				pick = s
				break
			}
		}
		if pick == nil {
			for _, s := range g {
				if sources.LangTier(s) == 0 {
					pick = s
					break
				}
			}
		}
		if pick == nil {
			pick = g[0]
		}
		leader[k] = pick
	}
	for _, s := range list {
		k := dubKey(s)
		if _, ok := groups[k]; ok && k != "" {
			if leader[k] != s {
				continue
			}
			multi[s] = multiGroup(groups[k])
		}
		out = append(out, s)
	}
	return out, multi
}

// multiGroup says whether a provider's streams carry several audio languages (several dubs, or multi-audio streams).
func multiGroup(g []*sources.Src) bool {
	seen := map[string]bool{}
	multis := 0
	for _, s := range g {
		if l := strings.ToLower(s.Language()); l != "" {
			seen[l] = true
		}
		if isMultiLang(s) {
			multis++
		}
	}
	return len(seen) > 1 || multis > 0
}

var langNames = map[string]string{
	"hin": "Hindi", "eng": "English", "en": "English", "spa": "Spanish", "es": "Spanish", "fra": "French", "fr": "French",
	"deu": "German", "de": "German", "ger": "German", "ita": "Italian", "it": "Italian", "por": "Portuguese", "pt": "Portuguese",
	"rus": "Russian", "ru": "Russian", "jpn": "Japanese", "ja": "Japanese", "kor": "Korean", "ko": "Korean", "tam": "Tamil",
	"tel": "Telugu", "mal": "Malayalam", "kan": "Kannada", "ben": "Bengali", "ara": "Arabic", "tur": "Turkish", "tha": "Thai",
	"chi": "Chinese", "zho": "Chinese", "ind": "Indonesian", "pol": "Polish", "ukr": "Ukrainian", "urd": "Urdu", "pun": "Punjabi",
}

func langName(code string) string {
	if n, ok := langNames[strings.ToLower(strings.TrimSpace(code))]; ok {
		return n
	}
	return code
}
