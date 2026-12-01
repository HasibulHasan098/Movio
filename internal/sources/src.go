// Package sources finds, scores, de-duplicates and ranks stream sources (Nuvio providers, Stremio addons).
package sources

import (
	"strings"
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

func (s *Src) IsTorrent() bool { return s.Torrent || s.InfoHash != "" }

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
