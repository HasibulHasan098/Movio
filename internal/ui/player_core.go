package ui

import (
	"fmt"
	"io"
	"movio/internal/catalog"
	"movio/internal/p2p"
	"movio/internal/proxy"
	"movio/internal/sources"
	"movio/internal/util"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type coreState struct {
	all          []*sources.Src
	failed       map[string]bool
	explicit     bool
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
	m, err := catalog.GetMeta(pl.r.typ, pl.r.id)
	if err == nil {
		pl.mu.Lock()
		pl.meta = m
		pl.title = m.Name
		if pl.r.season > 0 {
			pl.title = fmt.Sprintf("%s · S%d E%d", m.Name, pl.r.season, pl.r.episode)
		}
		pl.mu.Unlock()
	}
	cs := pl.cs()
	cs.hints = buildHints(pl, m)
	if p, ok := catalog.DB.Get(pl.key()); ok && p.D > 0 && p.T/p.D < 0.95 {
		cs.resume = p.T
	}
	pl.setStatus("Searching sources…")
	pl.mu.Lock()
	pl.searching = true
	pl.mu.Unlock()
	a.inv()
	go a.loadExtSubs(pl)

	var wg sync.WaitGroup
	feed := func(list []*sources.Src) { a.feed(pl, list) }
	for _, ad := range catalog.DB.AddonList() {
		ad := ad
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ad.Kind == "nuvio" {
				s, e := "", ""
				if pl.r.season > 0 {
					s, e = fmt.Sprint(pl.r.season), fmt.Sprint(pl.r.episode)
				}
				sources.ScrapeNuvio(ad.URL, pl.r.typ, pl.r.id, s, e, feed)
				return
			}
			feed(FetchStremio(ad, pl.r.typ, pl.stremioID()))
		}()
	}
	// 6s grace like the web, then report if nothing arrived
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(45 * time.Second):
	}
	sources.ResetEngine()
	pl.mu.Lock()
	pl.searching = false
	n := len(pl.streams)
	pl.mu.Unlock()
	if n == 0 {
		pl.setStatus("No playable sources found. Add a source in Settings.")
		a.inv()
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
		go a.probeTop(pl, top, 8, 3)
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
		go a.probeTop(pl, targets, 8, 3)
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
			start := cs.playbackAt.IsZero() && !cs.explicit && x.OK && sources.IsPrimeCandidate(x, cs.pref, len(pl.streams) > 0 && pl.streams[0] == x) && inPool(autoPool(pl), x)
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
		limit := 25 * time.Second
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
	pl.setStatus(reason + " — pick another source")
	a.inv()
}

func (a *App) matchesPref(x *sources.Src, pref int) bool {
	h := x.QualityPx()
	return h > 0 && (pref >= 2160 && h >= 2160 || pref < 2160 && h == pref)
}

// maybeUpgrade: the web's one-shot "perfect source" upgrade, only while the first window settles.
func (a *App) maybeUpgrade(pl *PlayerState) {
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

var bwTiers = [][2]float64{{2160, 25}, {1440, 12}, {1080, 6}, {720, 3}, {480, 1.2}}

// applyNetworkQuality measures real throughput on the first proxied sources and adjusts the target quality.
func (a *App) applyNetworkQuality(pl *PlayerState) {
	cs := pl.cs()
	time.Sleep(1500 * time.Millisecond)
	pl.mu.Lock()
	if cs.bwChecked || pl.closed || cs.explicit {
		pl.mu.Unlock()
		return
	}
	cs.bwChecked = true
	var cands []*sources.Src
	for _, x := range pl.streams {
		if strings.Contains(x.URL, "/p/") && len(cands) < 3 {
			cands = append(cands, x)
		}
	}
	pl.mu.Unlock()
	if len(cands) == 0 {
		return
	}
	res := make(chan float64, len(cands))
	for _, x := range cands {
		x := x
		go func() {
			start := time.Now()
			req, _ := http.NewRequest("GET", x.URL, nil)
			req.Header.Set("Range", "bytes=0-1048575")
			c := &http.Client{Timeout: 4500 * time.Millisecond}
			r, err := c.Do(req)
			if err != nil || (r.StatusCode != 200 && r.StatusCode != 206) {
				res <- 0
				return
			}
			defer r.Body.Close()
			n, _ := io.CopyN(io.Discard, r.Body, 524288)
			secs := time.Since(start).Seconds()
			if secs < 0.25 {
				secs = 0.25
			}
			if n > 16384 {
				res <- float64(n) * 8 / secs / 1e6
			} else {
				res <- 0
			}
		}()
	}
	var vals []float64
	for range cands {
		if v := <-res; v > 0 {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		return
	}
	sort.Float64s(vals)
	mbps := vals[len(vals)/2]
	wanted := 480
	for _, t := range bwTiers {
		if mbps >= t[1] {
			wanted = int(t[0])
			break
		}
	}
	capQ := 2160
	switch catalog.DB.Quality {
	case "2K":
		capQ = 1440
	case "1080p":
		capQ = 1080
	case "720p":
		capQ = 720
	case "480p":
		capQ = 480
	}
	if catalog.DB.Quality == "4K" {
		capQ = 2160
	}
	if wanted > capQ {
		wanted = capQ
	}
	pl.mu.Lock()
	if wanted == cs.pref || cs.explicit || pl.closed {
		pl.mu.Unlock()
		return
	}
	cs.pref = wanted
	pl.streams = sources.RankSources(cs.all, cs.pref, cs.hints, cs.failed)
	var target *sources.Src
	for _, x := range autoPool(pl) {
		if a.matchesPref(x, cs.pref) {
			target = x
			break
		}
	}
	if target == nil {
		if pool := autoPool(pl); len(pool) > 0 {
			target = pool[0]
		}
	}
	started := !cs.playbackAt.IsZero()
	curID := cs.curID
	if started && target != nil && target.ID != curID {
		cs.upgraded = true
	}
	pl.mu.Unlock()
	a.toast(fmt.Sprintf("Quality · %dp · %.1f Mbps", wanted, mbps))
	if started && target != nil && target.ID != curID {
		go a.loadSrc(pl, target, pl.pos)
	}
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
	go a.loadSrc(pl, x, pl.pos)
}

var seedRe2 = regexp.MustCompile(`👤\s*(\d+)`)

func FetchStremio(ad catalog.Addon, typ, vid string) []*sources.Src {
	base := strings.TrimSuffix(strings.TrimSpace(ad.URL), "/")
	base = strings.TrimSuffix(base, "/manifest.json")
	var r struct {
		Streams []struct {
			Name     string   `json:"name"`
			Title    string   `json:"title"`
			URL      string   `json:"url"`
			InfoHash string   `json:"infoHash"`
			FileIdx  *int     `json:"fileIdx"`
			Sources  []string `json:"sources"`
		} `json:"streams"`
	}
	if err := catalog.GetJSON(fmt.Sprintf("%s/stream/%s/%s.json", base, typ, vid), &r, 5*time.Minute); err != nil {
		return nil
	}
	var out []*sources.Src
	for _, s := range r.Streams {
		if s.URL == "" && s.InfoHash == "" {
			continue
		}
		x := &sources.Src{Name: util.FirstNonEmpty(s.Name, ad.Name), Title: util.FirstNonEmpty(s.Title, s.Name), Key: s.URL, Source: ad.Name, URL: s.URL}
		if s.InfoHash != "" {
			x.Torrent, x.InfoHash, x.FileIdx = true, strings.ToLower(s.InfoHash), s.FileIdx
			x.Key = "magnet:?xt=urn:btih:" + x.InfoHash
			x.Magnet = x.Key
			x.URL = ""
		}
		if m := sources.QRe.FindString(s.Name + " " + s.Title); m != "" {
			x.Quality = strings.ToUpper(m)
		}
		if m := seedRe2.FindStringSubmatch(s.Title); m != nil {
			x.Seeders = sources.Atoi(m[1])
		}
		x.Hls = proxy.M3uURLRe.MatchString(s.URL)
		out = append(out, x)
	}
	return out
}
