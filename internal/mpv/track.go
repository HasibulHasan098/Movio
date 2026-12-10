package mpv

import (
	"fmt"
	"strings"
)

// Track is one audio/subtitle/video track reported by libmpv.
type Track struct {
	ID       int
	Type     string
	Lang     string
	Title    string
	Codec    string
	Selected bool
	External bool
}

func (p *Player) Tracks(typ string) []Track {
	n := int(p.Float("track-list/count"))
	var out []Track
	for i := 0; i < n; i++ {
		pre := fmt.Sprintf("track-list/%d/", i)
		if p.Get(pre+"type") != typ {
			continue
		}
		out = append(out, Track{
			ID: int(p.Float(pre + "id")), Type: typ, Lang: p.Get(pre + "lang"), Title: p.Get(pre + "title"),
			Codec: p.Get(pre + "codec"), Selected: p.Bool(pre + "selected"), External: p.Bool(pre + "external"),
		})
	}
	return out
}

func (t Track) Label() string {
	var parts []string
	if t.Lang != "" {
		parts = append(parts, strings.ToUpper(t.Lang))
	}
	if t.Title != "" {
		parts = append(parts, t.Title)
	}
	if t.Codec != "" {
		parts = append(parts, t.Codec)
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Track %d", t.ID)
	}
	return strings.Join(parts, " · ")
}
