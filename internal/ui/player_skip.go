package ui

// Skip Intro / Skip Recap / Next Episode: a button on the timeline that appears while the intro, the recap or the end
// credits are playing. The times come from the community databases IntroDB and TheIntroDB (looked up by IMDb id,
// season and episode) and, when they know nothing, from chapters named like "Opening" or "Credits" inside the file.

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"movio/internal/util"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type skipSeg struct {
	kind string // "intro", "recap" or "credits"
	a, b float64
}

var skipClient = &http.Client{Timeout: 8 * time.Second}

func skipGet(u string, out any) bool {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", util.UserAgent)
	r, err := skipClient.Do(req)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return false
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	return json.Unmarshal(b, out) == nil
}

// introDB: {"intro":{"start_sec":..,"end_sec":..},"recap":..,"outro":..}
type introSeg struct {
	Start *float64 `json:"start_sec"`
	End   *float64 `json:"end_sec"`
}

// theIntroDB: {"intro":[{"start_ms":..,"end_ms":..}],"recap":[..],"credits":[..]}
type tidbSeg struct {
	Start *float64 `json:"start_ms"`
	End   *float64 `json:"end_ms"`
}

func addSeg(l []skipSeg, kind string, a, b *float64, dur float64) []skipSeg {
	if a == nil {
		return l
	}
	end := dur
	if b != nil && *b > 0 {
		end = *b
	}
	if end <= *a || end-*a < 3 {
		return l
	}
	return append(l, skipSeg{kind, *a, end})
}

func fetchSegs(imdb string, season, episode int, dur float64) []skipSeg {
	var out []skipSeg
	if !strings.HasPrefix(imdb, "tt") {
		return nil
	}
	q := url.Values{"imdb_id": {imdb}}
	if season > 0 {
		q.Set("season", fmt.Sprint(season))
		q.Set("episode", fmt.Sprint(episode))
		var x struct {
			Intro  *introSeg `json:"intro"`
			Recap  *introSeg `json:"recap"`
			Outro  *introSeg `json:"outro"`
			PostCr *introSeg `json:"post_credits"`
		}
		if skipGet("https://api.introdb.app/segments?"+q.Encode(), &x) {
			if x.Recap != nil {
				out = addSeg(out, "recap", x.Recap.Start, x.Recap.End, dur)
			}
			if x.Intro != nil {
				out = addSeg(out, "intro", x.Intro.Start, x.Intro.End, dur)
			}
			if x.Outro != nil {
				out = addSeg(out, "credits", x.Outro.Start, x.Outro.End, dur)
			}
		}
	}
	have := func(kind string) bool {
		for _, s := range out {
			if s.kind == kind {
				return true
			}
		}
		return false
	}
	if !have("intro") || !have("credits") { // the second database fills in what the first one lacks
		var x struct {
			Intro   []tidbSeg `json:"intro"`
			Recap   []tidbSeg `json:"recap"`
			Credits []tidbSeg `json:"credits"`
		}
		if skipGet("https://api.theintrodb.org/v2/media?"+q.Encode(), &x) {
			sec := func(v *float64) *float64 {
				if v == nil {
					return nil
				}
				s := *v / 1000
				return &s
			}
			add := func(kind string, l []tidbSeg) {
				if have(kind) {
					return
				}
				for _, s := range l {
					out = addSeg(out, kind, sec(s.Start), sec(s.End), dur)
				}
			}
			add("recap", x.Recap)
			add("intro", x.Intro)
			add("credits", x.Credits)
		}
	}
	return out
}

var (
	reIntro   = regexp.MustCompile(`(?i)\b(intro|opening|op|title sequence|theme)\b`)
	reRecap   = regexp.MustCompile(`(?i)\b(recap|previously)\b`)
	reCredits = regexp.MustCompile(`(?i)\b(credits|ending|outro|ed)\b`)
)

// chapterSegs reads the chapter names mpv found in the file.
func chapterSegs(pl *PlayerState) []skipSeg {
	p := pl.p
	if p == nil || p.H == 0 {
		return nil
	}
	n := int(p.Float("chapter-list/count"))
	var out []skipSeg
	for i := 0; i < n && i < 60; i++ {
		title := p.Get(fmt.Sprintf("chapter-list/%d/title", i))
		a := p.Float(fmt.Sprintf("chapter-list/%d/time", i))
		b := pl.dur
		if i+1 < n {
			b = p.Float(fmt.Sprintf("chapter-list/%d/time", i+1))
		}
		kind := ""
		switch {
		case reRecap.MatchString(title):
			kind = "recap"
		case reIntro.MatchString(title):
			kind = "intro"
		case reCredits.MatchString(title):
			kind = "credits"
		}
		if kind != "" && b-a >= 5 && (kind != "credits" || a > pl.dur*0.5) && (kind == "credits" || b-a < 300) {
			out = append(out, skipSeg{kind, a, b})
		}
	}
	return out
}

// loadSegs looks the skip times up once per episode, in the background.
func (a *App) loadSegs(pl *PlayerState) {
	k := pl.key()
	if pl.segsFor == k || pl.dur <= 0 {
		return
	}
	pl.segsFor = k
	id, s, e, dur := pl.r.id, pl.r.season, pl.r.episode, pl.dur
	go func() {
		segs := fetchSegs(id, s, e, dur)
		if len(segs) == 0 {
			segs = chapterSegs(pl)
		}
		pl.mu.Lock()
		if pl.segsFor == k {
			pl.segs = segs
		}
		pl.mu.Unlock()
		util.Dbg(fmt.Sprintf("skip segments for %s: %v", k, segs))
		a.inv()
	}()
}

// skipNow is the button to offer at this moment: "skip" (jump to the end of the intro or recap) or "nextep".
func (a *App) skipNow(pl *PlayerState) (id, label string, to float64) {
	if pl.dur <= 0 || pl.pip {
		return
	}
	pl.mu.Lock()
	segs := append([]skipSeg(nil), pl.segs...)
	pl.mu.Unlock()
	hasNext := false
	if pl.r.season > 0 {
		_, _, hasNext = a.nextAfter(pl)
	}
	creditsKnown := false
	for _, s := range segs {
		switch s.kind {
		case "intro", "recap":
			if pl.pos >= s.a-1 && pl.pos < s.b-1.5 {
				l := "Skip Intro"
				if s.kind == "recap" {
					l = "Skip Recap"
				}
				return "skip", l, s.b
			}
		case "credits":
			creditsKnown = true
			if hasNext && pl.pos >= s.a-1 {
				return "nextep", "Next Episode", 0
			}
		}
	}
	if !creditsKnown && hasNext && pl.dur > 600 && pl.dur-pl.pos <= 45 { // no credits time known: offer it for the last 45 s
		return "nextep", "Next Episode", 0
	}
	return
}

// skipDo runs the button's action.
func (a *App) skipDo(pl *PlayerState, id string, to float64) {
	switch id {
	case "skip":
		if pl.p != nil {
			pl.p.SeekTo(to)
		}
	case "nextep":
		if s, e, ok := a.nextAfter(pl); ok {
			a.saveProgress(pl)
			a.gotoEpisode(pl, s, e)
		}
	}
}

// skipOverlay draws the button (layer 3, shown even when the controls are hidden) and records its hit area.
func (a *App) skipOverlay(pl *PlayerState, rect image.Rectangle, s float64, cur image.Point, inWin bool) {
	p := pl.p
	if p == nil || p.H == 0 {
		return
	}
	W, H := rect.Dx(), rect.Dy()
	id, label, to := a.skipNow(pl)
	if id == "" || W < 300 || H < 200 {
		pl.skipID = ""
		pl.ovSend(3, "", W, H)
		return
	}
	px := func(v float64) int { return int(v * s) }
	fs := px(21)
	w := int(float64(len([]rune(label)))*float64(fs)*0.56) + px(56)
	h := px(48)
	x := W - px(44) - w
	y := H - px(188)
	pl.skipID, pl.skipTo = id, to
	pl.skipBtn = ovBtn{id, x, y, w, h}
	pt := cur.Sub(rect.Min)
	op := 235
	if inWin && pt.X >= x && pt.X < x+w && pt.Y >= y && pt.Y < y+h {
		op = 255
	}
	var b assBuf
	b.shape(assRect(x-px(2), y-px(2), w+px(4), h+px(4)), "000000", 90)
	b.shape(assRect(x, y, w, h), "FFFFFF", op)
	b.text(x+w/2, y+h/2, 5, fs, "Segoe UI", "141414", 255, true, label)
	pl.ovSend(3, strings.Join(b.lines, "\n"), W, H)
}
