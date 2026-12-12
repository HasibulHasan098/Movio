package ui

import (
	"fmt"
	"movio/internal/catalog"
	"movio/internal/sources"
	"movio/internal/util"
	"movio/internal/winapi"
	"strings"
	"sync"
	"time"
)

type coreState struct {
	all          []*sources.Src
	failed       map[string]bool
	explicit     bool
	counted      bool // this title already voted for its source
	upgraded     bool
	algoStarted  bool
	playbackAt   time.Time
	frameAt      time.Time
	retries      int
	switching    bool
	pref         int
	hints        *sources.Hints
	resume       float64
	bwChecked    bool
	curID        string
	startedFirst bool
}

func (pl *PlayerState) cs() *coreState {
	if pl.core == nil {
		pl.core = &coreState{failed: map[string]bool{}, pref: sources.HeightForPref(catalog.DB.Quality)}
	}
	return pl.core
}

func (a *App) startPlayback(pl *PlayerState) {
	winapi.PlaybackPower(true) // Efficiency mode off while a video plays: throttled decode reads as laggy playback
	m, err := catalog.GetMeta(pl.r.typ, pl.r.id)
	if err == nil {
		pl.mu.Lock()
		pl.meta = m
		pl.title = m.Name
		if pl.r.season > 0 {
			pl.title = fmt.Sprintf("%s · S%d E%d", m.Name, pl.r.season, pl.r.episode)
		}
		pl.mu.Unlock()
		if m.Type == "series" { // real episode stills for the episode list, filled in without holding playback back
			go func() {
				m2 := m
				m2.Videos = append([]catalog.Video(nil), m.Videos...)
				catalog.EnrichMeta(&m2)
				pl.mu.Lock()
				pl.meta = m2
				pl.mu.Unlock()
				a.inv()
			}()
		}
	}
	cs := pl.cs()
	cs.hints = buildHints(pl, m)
	if p, ok := catalog.DB.Get(pl.key()); ok && p.D > 0 && p.T/p.D < 0.95 {
		if p.Frac {
			pl.fracAt = p.T / p.D
		} else {
			cs.resume = p.T
		}
	}
	pl.setStatus("Searching sources…")
	pl.mu.Lock()
	pl.searching = true
	pl.mu.Unlock()
	a.inv()
	go a.loadExtSubs(pl)

	if a.useEpCache(pl) { // the next-episode prefetch already found and tested this episode's sources
		return
	}
	if pl.wantSrc != "" { // the source that worked last time answers alone first: no need to search every server
		a.searchSources(pl, pl.wantSrc)
		pl.mu.Lock()
		have := false
		for _, x := range pl.streams {
			if x.Source == pl.wantSrc {
				have = true
			}
		}
		if have {
			pl.narrow = true
			pl.searching = false
		}
		panelOpen := pl.panel == "sources"
		pl.mu.Unlock()
		if have {
			sources.ResetEngine()
			if panelOpen { // the list was opened during the quick search: run the full search now
				go a.searchMore(pl)
			}
			a.inv()
			return
		}
	}
	pl.mu.Lock()
	pl.moreRan = true
	pl.mu.Unlock()
	a.searchSources(pl, "")
	a.finishSearch(pl)
}

// searchMore runs the full search once (sources panel opened, or the remembered source did not work out).
func (a *App) searchMore(pl *PlayerState) {
	pl.mu.Lock()
	if !pl.narrow || pl.moreRan || pl.closed {
		pl.mu.Unlock()
		return
	}
	pl.moreRan, pl.searching = true, true
	pl.mu.Unlock()
	a.inv()
	a.searchSources(pl, "")
	pl.mu.Lock()
	cs := pl.cs()
	idle := cs.frameAt.IsZero()
	if idle { // nothing is playing: pick again among everything
		pl.wantSrc, pl.wantLang = "", ""
		cs.playbackAt, cs.switching = time.Time{}, false
	}
	pl.mu.Unlock()
	a.finishSearch(pl)
	if idle {
		a.tryFastStart(pl)
	}
}

func (a *App) finishSearch(pl *PlayerState) {
	sources.ResetEngine()
	pl.mu.Lock()
	pl.searching = false
	n := len(pl.streams)
	pl.mu.Unlock()
	if n == 0 {
		pl.setStatus("No playable sources found. Add a source in Settings.")
	}
	a.inv()
}

// searchSources asks the providers (only = the one shown under that name; "" = all of them) and waits for them.
func (a *App) searchSources(pl *PlayerState, only string) {
	a.searchSourcesTo(pl, only, func(list []*sources.Src) { a.feed(pl, list) })
}

// searchSourcesTo is searchSources with the results handed to feed (the next-episode prefetch collects them).
func (a *App) searchSourcesTo(pl *PlayerState, only string, feed func([]*sources.Src)) {
	// One scope for the whole search: a provider that several repos list runs once (falling back to another
	// repo's copy only when the first returns nothing), instead of every copy racing the others.
	scope := sources.NewProviderScope()
	var wg sync.WaitGroup
	for _, ad := range catalog.DB.AddonList() {
		ad := ad
		if ad.Off {
			continue
		}
		if only != "" && ad.Kind != "nuvio" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ad.Kind == "nuvio" {
				s, e := "", ""
				if pl.r.season > 0 {
					s, e = fmt.Sprint(pl.r.season), fmt.Sprint(pl.r.episode)
				}
				scope.ScrapeNuvioOnly(ad.URL, pl.r.typ, pl.r.id, s, e, only, feed)
				return
			}
			feed(FetchStremio(ad, pl.r.typ, pl.stremioID()))
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(45 * time.Second):
	}
}

func buildHints(pl *PlayerState, m catalog.Meta) *sources.Hints {
	h := &sources.Hints{Titles: []string{m.Name}, Type: map[bool]string{true: "movie", false: "series"}[pl.r.typ == "movie"], Season: pl.r.season, Episode: pl.r.episode}
	if y := sources.ReYear4.FindString(m.YearStr()); y != "" {
		h.Year = sources.Atoi(y)
	}
	h.SeasonNames = map[int]string{}
	for _, v := range m.Videos {
		if v.Season == pl.r.season && v.Name != "" {
			h.SeasonNames[v.Episode] = v.Name
		}
		if v.Season == pl.r.season && v.Episode == pl.r.episode {
			h.SeasonTitle = v.Name
		}
	}
	return h
}

// feed adds a provider batch, re-ranks everything and triggers start / probing.
func (a *App) feed(pl *PlayerState, list []*sources.Src) {
	cs := pl.cs()
	pl.mu.Lock()
	if pl.closed {
		pl.mu.Unlock()
		return
	}
	seen := map[string]bool{}
	for _, x := range cs.all {
		seen[util.FirstNonEmpty(x.Key, x.URL)] = true
	}
	var fresh []*sources.Src
	for _, x := range list {
		k := util.FirstNonEmpty(x.Key, x.URL)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		cs.all = append(cs.all, x)
		fresh = append(fresh, x)
	}
	if len(fresh) == 0 && len(pl.streams) > 0 {
		pl.mu.Unlock()
		return
	}
	cur := cs.curID
	pl.streams = sources.RankSources(cs.all, cs.pref, cs.hints, cs.failed)
	pl.sel = 0
	for i, x := range pl.streams {
		if x.ID == cur {
			pl.sel = i
		}
	}
	started := cs.algoStarted
	cs.algoStarted = true
	top := append([]*sources.Src(nil), pl.streams...)
	pl.mu.Unlock()
	a.inv()

	if !started {
		pl.setStatus("Checking the fastest sources…")
		go func() {
			a.probeTop(pl, top, 8, 3)
			a.probeRest(pl, top)
		}()
		time.AfterFunc(1200*time.Millisecond, func() { a.tryFastStart(pl) })
		go a.applyNetworkQuality(pl)
		return
	}
	if len(fresh) > 0 {
		freshSet := map[*sources.Src]bool{}
		for _, x := range fresh {
			freshSet[x] = true
		}
		var targets []*sources.Src
		for _, x := range top {
			if freshSet[x] {
				targets = append(targets, x)
			}
		}
		go func() {
			a.probeTop(pl, targets, 8, 3)
			a.probeRest(pl, targets)
		}()
		if cs.playbackAt.IsZero() && !cs.explicit {
			time.AfterFunc(400*time.Millisecond, func() { a.tryFastStart(pl) })
		}
	}
}

func (a *App) probeTop(pl *PlayerState, list []*sources.Src, limit, conc int) {
	if len(list) > limit {
		list = list[:limit]
	}
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
	cs := pl.cs()
	for _, x := range list {
		x := x
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if !x.Probed {
				sources.ProbeSrc(x)
			}
			a.inv()
			pl.mu.Lock()
			closed := pl.closed
			start := cs.playbackAt.IsZero() && !cs.explicit && x.OK && sources.IsPrimeCandidate(x, cs.pref, len(pl.streams) > 0 && pl.streams[0] == x) && inPool(autoPool(pl), x) && (langOK(autoPool(pl), x) || (pl.wantLang != "" && x.Source == pl.wantSrc && strings.EqualFold(x.Language(), pl.wantLang))) && (pl.wantSrc == "" || x.Source == pl.wantSrc || !pl.searching || time.Since(pl.openedAt) > 9*time.Second)
			pl.mu.Unlock()
			if closed {
				return
			}
			if start {
				a.beginPlayback(pl, x)
			} else {
				a.maybeUpgrade(pl)
			}
		}()
	}
	wg.Wait()
	a.maybeUpgrade(pl)
}

func inPool(pool []*sources.Src, x *sources.Src) bool {
	for _, p := range pool {
		if p == x {
			return true
		}
	}
	return false
}

// autoPool (caller holds pl.mu): direct sources first; torrents only with a real swarm.
func autoPool(pl *PlayerState) []*sources.Src {
	cs := pl.core
	var alive []*sources.Src
	for _, x := range pl.streams {
		if x == nil || cs.failed[x.ID] || (x.Probed && !x.OK) || x.Health == "UNWATCHABLE" || !x.MatchAccepted {
			continue
		}
		alive = append(alive, x)
	}
	var direct []*sources.Src
	for _, x := range alive {
		if !x.IsTorrent() {
			direct = append(direct, x)
		}
	}
	if len(direct) > 0 {
		return direct
	}
	var out []*sources.Src
	for _, x := range alive {
		if !x.IsTorrent() || x.Seeders >= 10 {
			out = append(out, x)
		}
	}
	return out
}

func (a *App) tryFastStart(pl *PlayerState) {
	cs := pl.cs()
	pl.mu.Lock()
	if pl.closed || !cs.playbackAt.IsZero() || cs.explicit || len(pl.streams) == 0 {
		pl.mu.Unlock()
		return
	}
	alive := autoPool(pl)
	var confirmed []*sources.Src
	for _, x := range alive {
		if x.Probed && x.OK {
			confirmed = append(confirmed, x)
		}
	}
	pool := alive
	if len(confirmed) > 0 {
		pool = confirmed
	}
	if want := pl.wantSrc; want != "" {
		var same []*sources.Src
		for _, x := range pool {
			if x.Source == want {
				same = append(same, x)
			}
		}
		if len(same) > 0 {
			pool = same
			if pl.wantLang != "" {
				var lg []*sources.Src
				for _, x := range same {
					if strings.EqualFold(x.Language(), pl.wantLang) {
						lg = append(lg, x)
					}
				}
				if len(lg) > 0 {
					pool = lg
					pl.langPicked = true
				}
			}
		} else if pl.searching && time.Since(pl.openedAt) < 9*time.Second {
			// the provider of the previous episode has not answered yet: give it a moment instead of jumping elsewhere
			pl.mu.Unlock()
			time.AfterFunc(500*time.Millisecond, func() { a.tryFastStart(pl) })
			return
		}
	}
	if !pl.langPicked {
		pool = englishFirst(pool)
	}
	var best *sources.Src
	for _, x := range pool {
		if best == nil || sources.ScoreSource(x, cs.pref, cs.failed) >= sources.ScoreSource(best, cs.pref, cs.failed) {
			best = x
		}
	}
	if best == nil {
		for _, x := range pl.streams {
			if !cs.failed[x.ID] && !(x.Probed && !x.OK) && x.MatchAccepted {
				best = x
				break
			}
		}
	}
	pl.mu.Unlock()
	if best != nil {
		a.beginPlayback(pl, best)
	}
}

func (a *App) beginPlayback(pl *PlayerState, x *sources.Src) {
	cs := pl.cs()
	pl.mu.Lock()
	if !cs.playbackAt.IsZero() {
		pl.mu.Unlock()
		return
	}
	cs.playbackAt = time.Now()
	pl.mu.Unlock()
	go a.loadSrc(pl, x, cs.resume)
}

func (a *App) failoverCandidate(pl *PlayerState) *sources.Src {
	cs := pl.core
	pool := autoPool(pl)
	var confirmed []*sources.Src
	for _, x := range pool {
		if x.Probed && x.OK {
			confirmed = append(confirmed, x)
		}
	}
	if len(confirmed) > 0 {
		pool = confirmed
	}
	var best *sources.Src
	for _, x := range pool {
		if best == nil || sources.ScoreSource(x, cs.pref, cs.failed) > sources.ScoreSource(best, cs.pref, cs.failed) {
			best = x
		}
	}
	if best == nil {
		for _, x := range pl.streams {
			if !cs.failed[x.ID] && !(x.Probed && !x.OK) && x.MatchAccepted {
				return x
			}
		}
	}
	return best
}

// probeRest checks the remaining sources a few at a time, so every row gets a real status
// (instead of staying at "Checking…") without opening dozens of connections at once.
func (a *App) probeRest(pl *PlayerState, list []*sources.Src) {
	var rest []*sources.Src
	for i, x := range list {
		if i >= 8 && !x.Probed {
			rest = append(rest, x)
		}
	}
	if len(rest) > 48 {
		rest = rest[:48]
	}
	a.probeTop(pl, rest, len(rest), 3)
}

// langOK says whether x may be the automatic pick: English / original / untagged audio always, another dub only
// when there is no such source at all.
func langOK(pool []*sources.Src, x *sources.Src) bool {
	if sources.LangTier(x) == 0 {
		return true
	}
	for _, p := range pool {
		if sources.LangTier(p) == 0 {
			return false
		}
	}
	return true
}

// englishFirst narrows a pool to English / original / untagged audio when it has any.
func englishFirst(pool []*sources.Src) []*sources.Src {
	var en []*sources.Src
	for _, x := range pool {
		if sources.LangTier(x) == 0 {
			en = append(en, x)
		}
	}
	if len(en) > 0 {
		return en
	}
	return pool
}
