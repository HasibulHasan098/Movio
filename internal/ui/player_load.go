package ui

import (
	"fmt"
	"movio/internal/catalog"
	"movio/internal/p2p"
	"movio/internal/sources"
	"movio/internal/util"
	"time"
)

// loadSrc resolves and plays one source, then watches it; on failure it fails over.
func (a *App) loadSrc(pl *PlayerState, x *sources.Src, at float64) {
	cs := pl.cs()
	pl.mu.Lock()
	pl.gen++
	gen := pl.gen
	cs.curID = x.ID
	for i, s := range pl.streams {
		if s == x {
			pl.sel = i
		}
	}
	p := pl.p
	closed := pl.closed
	pl.mu.Unlock()
	if closed || p == nil {
		return
	}
	pl.setStatus("Opening " + x.Name + " · " + x.Label())
	a.inv()
	u := x.URL
	if x.IsTorrent() {
		var err error
		u, err = p2p.TorrentURL(x, pl.r.season, pl.r.episode)
		if err != nil {
			a.fail(pl, x, gen, err.Error())
			return
		}
	}
	pl.mu.Lock()
	if pl.gen != gen || pl.closed {
		pl.mu.Unlock()
		return
	}
	pl.streamURL = u
	pl.mu.Unlock()
	p.SetTitle(pl.title)
	p.Load(u, at)
	for _, sb := range x.Subs {
		p.Cmd("sub-add", sb.URL, "auto", sb.Lang, sb.Lang)
	}
	// watch startup
	start := time.Now()
	var lastBytes int64
	lastMove := time.Now()
	for {
		time.Sleep(500 * time.Millisecond)
		pl.mu.Lock()
		stale := pl.closed || pl.gen != gen
		pl.mu.Unlock()
		if stale {
			return
		}
		if p.Get("duration") != "" && p.Get("time-pos") != "" {
			pl.setStatus("")
			util.Dbg(fmt.Sprintf("PLAYING %s %s dur=%s hwdec=%s", x.Source, x.Quality, p.Get("duration"), p.Get("hwdec-current")))
			go func() {
				for k := 0; k < 3; k++ {
					time.Sleep(3 * time.Second)
					util.Dbg(fmt.Sprintf("VIDEO hwdec=%s codec=%s %sx%s vo=%s", p.Get("hwdec-current"), p.Get("video-codec"), p.Get("video-params/w"), p.Get("video-params/h"), p.Get("current-vo")))
					util.Dbg(fmt.Sprintf("AUDIO ao=%s aid=%s vol=%s mute=%s sr=%s ach=%s codec=%s pos=%s avsync=%s", p.Get("current-ao"), p.Get("aid"), p.Get("volume"), p.Get("mute"), p.Get("audio-params/samplerate"), p.Get("audio-params/channel-count"), p.Get("audio-codec-name"), p.Get("time-pos"), p.Get("avsync")))
				}
			}()
			pl.mu.Lock()
			cs.frameAt = time.Now()
			a.lastSource, a.lastLang = x.Source, x.Language()
			if src := x.Source; src != "" && !cs.counted {
				cs.counted = true // one vote per title, however often the source switches
				go catalog.DB.Set(func() {
					if catalog.DB.SourceHits == nil {
						catalog.DB.SourceHits = map[string]int{}
					}
					catalog.DB.SourceHits[src]++
				})
			}
			cs.switching = false
			pl.mu.Unlock()
			a.inv()
			go a.watchPlayback(pl, x, gen)
			return
		}
		if p.Get("idle-active") == "yes" && time.Since(start) > 1500*time.Millisecond {
			a.fail(pl, x, gen, "Source failed to open")
			return
		}
		limit := 12 * time.Second
		if x.IsTorrent() {
			st, done := p2p.TorrentStats()
			if done > lastBytes {
				lastBytes, lastMove = done, time.Now()
			}
			if st != "" {
				pl.setStatus("Buffering · " + st)
				a.inv()
			}
			if time.Since(lastMove) < 60*time.Second && time.Since(start) < 5*time.Minute {
				continue
			}
			limit = 0
		}
		if limit > 0 && time.Since(start) > limit {
			a.fail(pl, x, gen, "No data received from source")
			return
		}
		if limit == 0 {
			a.fail(pl, x, gen, "No peers sending data")
			return
		}
	}
}

// watchPlayback detects mid-stream stalls and playback errors.
func (a *App) watchPlayback(pl *PlayerState, x *sources.Src, gen int) {
	p := pl.p
	var lastPos float64 = -1
	stuck := time.Now()
	for {
		time.Sleep(time.Second)
		pl.mu.Lock()
		stale := pl.closed || pl.gen != gen
		pl.mu.Unlock()
		if stale {
			return
		}
		if p.Get("idle-active") == "yes" {
			a.fail(pl, x, gen, "Playback stopped")
			return
		}
		pos := p.Float("time-pos")
		if p.Bool("pause") || p.Bool("eof-reached") || pos != lastPos {
			lastPos, stuck = pos, time.Now()
			continue
		}
		grace := 20 * time.Second
		if x.IsTorrent() {
			grace = 60 * time.Second
		}
		if time.Since(stuck) > grace && !p.Bool("pause") {
			a.fail(pl, x, gen, "Playback stalled")
			return
		}
	}
}

func (a *App) fail(pl *PlayerState, x *sources.Src, gen int, reason string) {
	cs := pl.cs()
	pl.mu.Lock()
	if pl.closed || pl.gen != gen || cs.switching {
		pl.mu.Unlock()
		return
	}
	cs.failed[x.ID] = true
	x.Health = "UNWATCHABLE"
	nxt := a.failoverCandidate(pl)
	if nxt != nil && cs.retries < 12 {
		cs.switching = true
		cs.retries++
		pl.mu.Unlock()
		pl.setStatus("Switching · " + nxt.Name + " · " + reason)
		a.inv()
		time.Sleep(600 * time.Millisecond)
		a.loadSrc(pl, nxt, pl.pos)
		return
	}
	pl.panel = "sources"
	pl.mu.Unlock()
	go a.searchMore(pl)
	pl.setStatus(reason + " — pick another source")
	a.inv()
}

func (a *App) matchesPref(x *sources.Src, pref int) bool {
	h := x.QualityPx()
	return h > 0 && (pref >= 2160 && h >= 2160 || pref < 2160 && h == pref)
}

// maybeUpgrade: the web's one-shot "perfect source" upgrade, only while the first window settles.
func (a *App) maybeUpgrade(pl *PlayerState) {
	// Disabled on purpose: once the film has started it must never jump to another server by itself (it used to
	// play for a second and then restart on a "better" source). Failover on errors and picking a source by hand
	// still work.
	if true {
		return
	}
	cs := pl.cs()
	pl.mu.Lock()
	if pl.closed || cs.explicit || cs.upgraded || cs.playbackAt.IsZero() {
		pl.mu.Unlock()
		return
	}
	if !cs.frameAt.IsZero() && time.Since(cs.playbackAt) > 8*time.Second {
		pl.mu.Unlock()
		return
	}
	var cur *sources.Src
	for _, x := range pl.streams {
		if x.ID == cs.curID {
			cur = x
		}
	}
	if cur == nil {
		pl.mu.Unlock()
		return
	}
	var best *sources.Src
	for _, x := range autoPool(pl) {
		if x == cur {
			continue
		}
		if best == nil || sources.ScoreSource(x, cs.pref, cs.failed) >= sources.ScoreSource(best, cs.pref, cs.failed) {
			best = x
		}
	}
	if best == nil {
		pl.mu.Unlock()
		return
	}
	sb, sc := sources.ScoreSource(best, cs.pref, cs.failed), sources.ScoreSource(cur, cs.pref, cs.failed)
	should := (!a.matchesPref(cur, cs.pref) && a.matchesPref(best, cs.pref) && sb >= sc+45 && best.MatchScore >= 0.75) ||
		(cur.MatchScore < 0.8 && best.MatchScore >= 0.8 && sb >= sc+60)
	if !should {
		pl.mu.Unlock()
		return
	}
	cs.upgraded = true
	pl.mu.Unlock()
	a.toast("Upgraded source · " + best.Name)
	go a.loadSrc(pl, best, pl.pos)
}

// switchStream: the user picked a source manually.
func (a *App) switchStream(pl *PlayerState, i int) {
	cs := pl.cs()
	pl.mu.Lock()
	if i < 0 || i >= len(pl.streams) {
		pl.mu.Unlock()
		return
	}
	x := pl.streams[i]
	cs.explicit = true
	cs.failed[x.ID] = false
	cs.switching = false
	if cs.playbackAt.IsZero() {
		cs.playbackAt = time.Now()
	}
	pl.mu.Unlock()
	src, lang := x.Source, x.Language()
	catalog.DB.Set(func() {
		catalog.DB.LastSource, catalog.DB.LastLang = src, lang
		if catalog.DB.SourceHits == nil {
			catalog.DB.SourceHits = map[string]int{}
		}
		catalog.DB.SourceHits[src] += 2 // a hand pick counts more than an automatic one
	}) // remembered for the next title
	go a.loadSrc(pl, x, pl.pos)
}
