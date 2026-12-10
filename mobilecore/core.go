// Package mobilecore exposes the desktop's source ranking to the Android app (built with gomobile bind), so both apps rank
// streams with exactly the same code. Everything crosses the boundary as JSON.
package mobilecore

import (
	"encoding/json"
	"movio/internal/sources"
)

// Info is what Go computes about one input source; Kotlin keeps its own object and copies these fields onto it.
type Info struct {
	ID         string   `json:"id"`
	Match      float64  `json:"match"`
	Accepted   bool     `json:"accepted"`
	Addons     []string `json:"addons"`
	Language   string   `json:"lang"`
	DisplayN   string   `json:"display"`
	QualityPx  int      `json:"qpx"`
	Badges     []string `json:"badges"`
	Label      string   `json:"label"`
	SizeGB     float64  `json:"gb"`
	LangTier   int      `json:"lt"`
	Score      float64  `json:"score"`
	PrimeFirst bool     `json:"primeF"`
	PrimeRest  bool     `json:"primeR"`
	PlainSrc   string   `json:"plainSrc"`
	Desc       string   `json:"desc"`
}

// Row is one entry of the ranked list: the index of the input it stands for, plus what merging duplicates changed.
type Row struct {
	I       int     `json:"i"`
	Seeders int     `json:"seeders"`
	Health  string  `json:"health"`
	MS      int     `json:"ms"`
	OK      bool    `json:"ok"`
	Probed  bool    `json:"probed"`
	Score   float64 `json:"score"`
}

type ranked struct {
	Inputs []Info `json:"inputs"`
	Order  []Row  `json:"order"`
}

func failedSet(failedJSON string) map[string]bool {
	var l []string
	_ = json.Unmarshal([]byte(failedJSON), &l)
	m := make(map[string]bool, len(l))
	for _, s := range l {
		m[s] = true
	}
	return m
}

func info(x *sources.Src, pref int, failed map[string]bool) Info {
	return Info{
		ID: x.ID, Match: x.MatchScore, Accepted: x.MatchAccepted, Addons: x.AddonNames,
		Language: x.Language(), DisplayN: x.DisplayName(), QualityPx: x.QualityPx(), Badges: x.Badges(), Label: x.Label(),
		SizeGB: sources.ParseSizeGB(x.Name, x.Title), LangTier: sources.LangTier(x),
		Score:      sources.ScoreSource(x, pref, failed),
		PrimeFirst: sources.IsPrimeCandidate(x, pref, true), PrimeRest: sources.IsPrimeCandidate(x, pref, false),
		PlainSrc: sources.Plain(x.Source), Desc: sources.StripLangTags(x.Label()),
	}
}

// Rank is sources.RankSources: srcs is a JSON array of sources (the Go field names), hints a JSON Hints, failed a JSON
// array of source ids. It returns the ranked order and the per-source values Go computed.
func Rank(srcsJSON, hintsJSON string, pref int, failedJSON string) string {
	var in []*sources.Src
	if json.Unmarshal([]byte(srcsJSON), &in) != nil {
		return "{}"
	}
	var h sources.Hints
	_ = json.Unmarshal([]byte(hintsJSON), &h)
	failed := failedSet(failedJSON)
	out := sources.RankSources(in, pref, &h, failed)
	idx := make(map[*sources.Src]int, len(in))
	for i, x := range in {
		idx[x] = i
	}
	r := ranked{Inputs: make([]Info, len(in)), Order: make([]Row, 0, len(out))}
	for i, x := range in {
		r.Inputs[i] = info(x, pref, failed)
	}
	for _, x := range out {
		r.Order = append(r.Order, Row{I: idx[x], Seeders: x.Seeders, Health: x.Health, MS: x.MS, OK: x.OK, Probed: x.Probed, Score: sources.ScoreSource(x, pref, failed)})
	}
	b, _ := json.Marshal(r)
	return string(b)
}

// Rescore recomputes the values that depend on the current health (after a probe): same JSON in, JSON array of Info out.
func Rescore(srcsJSON string, pref int, failedJSON string) string {
	var in []*sources.Src
	if json.Unmarshal([]byte(srcsJSON), &in) != nil {
		return "[]"
	}
	failed := failedSet(failedJSON)
	out := make([]Info, len(in))
	for i, x := range in {
		out[i] = info(x, pref, failed)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// HeightForPref is sources.HeightForPref ("Auto", "4K", "1080p"... -> pixels).
func HeightForPref(v string) int { return sources.HeightForPref(v) }

// YearOf is the first four-digit year in s (0 if none), exactly as the desktop reads release years.
func YearOf(s string) int {
	if y := sources.ReYear4.FindString(s); y != "" {
		return sources.Atoi(y)
	}
	return 0
}
