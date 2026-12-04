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
	if kind == "credits" && dur > 0 && *a < dur*0.5 {
		return l // the show's own opening credits are not the end credits: "Next Episode" must not show at the start
	}
	end := dur // only the end credits may simply run to the end of the film
	if b != nil && *b > 0 {
		end = *b
	} else if kind != "credits" {
		return l // no end time: skipping would jump to the end of the episode
	}
	if end <= *a || end-*a < 3 {
		return l // TheIntroDB marks "no recap" as a 0 to 0 entry
	}
	if kind != "credits" && end-*a > 420 {
		return l // an intro or recap is never seven minutes long: a wrong entry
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
	if !have("intro") || !have("recap") || !have("credits") { // the second database fills in what the first one lacks
		var x struct {
			Intro   []tidbSeg `json:"intro"`
			Recap   []tidbSeg `json:"recap"`
			Credits []tidbSeg `json:"credits"`
		}
		if skipGet("https://api.theintrodb.org/v2/media?"+q.Encode(), &x) {
			sec := func(v *float64) *float64 {
				if v == nil { // a missing start means "from the very beginning"
					z := 0.0
					return &z
				}
				s := *v / 1000
				return &s
			}
			add := func(kind string, l []tidbSeg) {
				if have(kind) {
					return
				}
				for _, s := range l {
					e := s.End
					if e != nil {
						e = sec(e)
					}
					out = addSeg(out, kind, sec(s.Start), e, dur)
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

// skipOffer is the button to show at this moment.
type skipOffer struct {
	id, label string  // id: "skip" (jump to the end of an intro or recap) or "nextep"
	to        float64 // where "skip" lands
	from, end float64 // the stretch the button belongs to, for its little progress line
	key       string  // what to remember once it was used
}

// skipNow says which button to offer now (a zero offer means none).
func (a *App) skipNow(pl *PlayerState) (o skipOffer) {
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
		key := fmt.Sprintf("%s%.0f", s.kind, s.a)
		switch s.kind {
		case "intro", "recap":
			if pl.skipUsed[key] || s.b >= pl.dur-30 { // a recap or intro never runs to the end of the episode
				continue
			}
			if pl.pos >= s.a-1 && pl.pos < s.b-1.5 {
				l := "Skip Intro"
				if s.kind == "recap" {
					l = "Skip Recap"
				}
				return skipOffer{"skip", l, s.b, s.a, s.b, key}
			}
		case "credits":
			creditsKnown = true
			if hasNext && pl.pos >= s.a-1 {
				return skipOffer{"nextep", "Next Episode", 0, s.a, pl.dur, key}
			}
		}
	}
	if !creditsKnown && hasNext && pl.dur > 600 && pl.dur-pl.pos <= 45 { // no credits time known: offer it for the last 45 s
		return skipOffer{"nextep", "Next Episode", 0, pl.dur - 45, pl.dur, "tail"}
	}
	return
}

// skipDo runs the button's action; an intro or recap button is not offered again after it was used.
func (a *App) skipDo(pl *PlayerState, o skipOffer) {
	switch o.id {
	case "skip":
		if pl.skipUsed == nil {
			pl.skipUsed = map[string]bool{}
		}
		pl.skipUsed[o.key] = true
		if pl.p != nil {
			pl.p.SeekTo(o.to)
		}
	case "nextep":
		if s, e, ok := a.nextAfter(pl); ok {
			a.saveProgress(pl)
			a.gotoEpisode(pl, s, e)
		}
	}
}

// assPill is a rounded bar (radius r) as an ASS path.
func assPill(x, y, w, h, r int) string {
	if r > h/2 {
		r = h / 2
	}
	k := int(float64(r) * 0.5523)
	return fmt.Sprintf("m %d %d l %d %d b %d %d %d %d %d %d l %d %d b %d %d %d %d %d %d l %d %d b %d %d %d %d %d %d l %d %d b %d %d %d %d %d %d",
		x+r, y, x+w-r, y,
		x+w-r+k, y, x+w, y+r-k, x+w, y+r,
		x+w, y+h-r,
		x+w, y+h-r+k, x+w-r+k, y+h, x+w-r, y+h,
		x+r, y+h,
		x+r-k, y+h, x, y+h-r+k, x, y+h-r,
		x, y+r,
		x, y+r-k, x+r-k, y, x+r, y)
}

// skipOverlay draws the button (layer 3, shown even when the controls are hidden) and records its hit area.
func (a *App) skipOverlay(pl *PlayerState, rect image.Rectangle, s float64, cur image.Point, inWin bool) {
	p := pl.p
	if p == nil || p.H == 0 {
		return
	}
	W, H := rect.Dx(), rect.Dy()
	o := a.skipNow(pl)
	if o.id == "" || W < 300 || H < 200 {
		pl.skipID = ""
		pl.ovSend(3, "", W, H)
		return
	}
	// the same look as the Play button on the title page: a solid off-white pill, black icon, bold capitals
	px := func(v float64) int { return int(v * s) }
	label := strings.ToUpper(o.label)
	fs := px(18)
	ic := px(22)
	padL, gap, padR := px(26), px(10), px(32)
	tw := int(float64(len([]rune(label)))*float64(fs)*0.62)
	w := padL + ic + gap + tw + padR
	h := px(48)
	x := W - px(44) - w
	y := H - px(190)
	pl.skipID, pl.skipOffer = o.id, o
	pl.skipBtn = ovBtn{o.id, x, y, w, h}
	pt := cur.Sub(rect.Min)
	hover := inWin && pt.X >= x && pt.X < x+w && pt.Y >= y && pt.Y < y+h
	fill := "E5E5E5"
	if hover {
		fill = "FFFFFF"
	}
	var b assBuf
	b.shape(assPill(x, y, w, h, h/2), fill, 255)
	// solid skip icon: a triangle and a bar
	ix, iy := x+padL, y+(h-ic)/2
	b.shape(fmt.Sprintf("m %d %d l %d %d l %d %d", ix, iy, ix+ic*8/10, iy+ic/2, ix, iy+ic), "000000", 255)
	b.shape(assRect(ix+ic*88/100, iy, ic*14/100+1, ic), "000000", 255)
	b.text(x+padL+ic+gap, y+h/2, 4, fs, "Segoe UI", "000000", 255, true, label)
	pl.ovSend(3, strings.Join(b.lines, "\n"), W, H)
}
