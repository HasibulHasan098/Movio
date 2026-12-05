package ui

// Next-episode prefetch: while a series episode plays, the sources of the next two episodes are searched on the
// provider that is playing and the best few are tested, so starting the next episode needs no search and no test.

import (
	"fmt"
	"movio/internal/catalog"
	"movio/internal/sources"
	"sync"
	"time"
)

type epEntry struct {
	only string // the provider that was searched ("" = all)
	list []*sources.Src
	at   time.Time
}

var epCache = struct {
	sync.Mutex
	m       map[string]epEntry
	running map[string]bool
}{m: map[string]epEntry{}, running: map[string]bool{}}

const epTTL = 40 * time.Minute

func epKey(id string, season, episode int) string { return fmt.Sprintf("%s:%d:%d", id, season, episode) }

// prefetchTick is called while the video plays. It starts the prefetch 30 seconds into every episode, and
// again near the end when the links found earlier are getting old.
func (a *App) prefetchTick(pl *PlayerState) {
	if pl.r.season <= 0 || pl.dur < 300 || pl.pos < 30 {
		return
	}
	late := pl.pos/pl.dur >= 0.75
	if pl.prefStage == 0 || (pl.prefStage == 1 && late) {
		pl.prefStage++
		if late {
			pl.prefStage = 2
		}
		pl.mu.Lock()
		meta := pl.meta
		pl.mu.Unlock()
		only := a.lastSource
		if only == "" {
			pl.prefStage = 0 // not known yet which provider is playing
			return
		}
		go a.prefetchNext(pl.r, meta, only)
	}
}

func (a *App) prefetchNext(rt route, meta catalog.Meta, only string) {
	s, e := rt.season, rt.episode
	for n := 0; n < 2; n++ {
		var ok bool
		if s, e, ok = nextEpisode(meta.Videos, s, e); !ok {
			return
		}
		key := epKey(rt.id, s, e)
		epCache.Lock()
		old, have := epCache.m[key]
		busy := epCache.running[key]
		fresh := have && old.only == only && time.Since(old.at) < epTTL-15*time.Minute && len(old.list) > 0
		if busy || fresh {
			epCache.Unlock()
			continue
		}
		epCache.running[key] = true
		epCache.Unlock()
		a.prefetchOne(rt, meta, s, e, only)
		epCache.Lock()
		delete(epCache.running, key)
		epCache.Unlock()
	}
}

func (a *App) prefetchOne(rt route, meta catalog.Meta, s, e int, only string) {
	r := rt
	r.season, r.episode = s, e
	sp := &PlayerState{r: r, meta: meta} // a shadow of the real player: only used for its search and ranking
	cs := sp.cs()
	cs.hints = buildHints(sp, meta)
	var mu sync.Mutex
	var found []*sources.Src
	a.searchSourcesTo(sp, only, func(l []*sources.Src) {
		mu.Lock()
		found = append(found, l...)
		mu.Unlock()
	})
	if len(found) == 0 {
		return
	}
	top := sources.RankSources(found, cs.pref, cs.hints, cs.failed)
	if len(top) > 4 {
		top = top[:4]
	}
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, x := range top { // test them now: a tested source starts at once
		x := x
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if !x.Probed {
				sources.ProbeSrc(x)
			}
		}()
	}
	wg.Wait()
	epCache.Lock()
	epCache.m[epKey(rt.id, s, e)] = epEntry{only, found, time.Now()}
	epCache.Unlock()
}

// useEpCache feeds a freshly opened episode with the sources the prefetch found. It reports true when that is
// enough to start (the remembered provider answered); the full search still runs later from the sources panel.
func (a *App) useEpCache(pl *PlayerState) bool {
	if pl.wantSrc == "" {
		return false
	}
	epCache.Lock()
	en, ok := epCache.m[epKey(pl.r.id, pl.r.season, pl.r.episode)]
	epCache.Unlock()
	if !ok || en.only != pl.wantSrc || time.Since(en.at) > epTTL || len(en.list) == 0 {
		return false
	}
	a.feed(pl, en.list)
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
	pl.mu.Unlock()
	if have {
		sources.ResetEngine()
		a.inv()
	}
	return have
}
