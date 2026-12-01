package ui

import (
	"fmt"
	"io"
	"movio/internal/catalog"
	"movio/internal/sources"
	"net/http"
	"sort"
	"strings"
	"time"
)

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
