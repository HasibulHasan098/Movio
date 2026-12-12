package sources

import (
	"encoding/json"
	"movio/internal/catalog"
	"movio/internal/util"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

// ScrapeNuvio runs every enabled provider of one repo and emits each provider's streams as it finishes.
func ScrapeNuvio(source, typ, imdb, s, e string, onBatch func([]*Src)) {
	NewProviderScope().ScrapeNuvioOnly(source, typ, imdb, s, e, "", onBatch)
}

// ScrapeNuvioOnly is ScrapeNuvio limited to the one provider shown as `only` (empty = all of them): when the source
// that worked last time is known, only it is asked first, so most films start without searching every server.
// A single-repo call gets its own scope; a search across repos should share one (see ProviderScope).
func ScrapeNuvioOnly(source, typ, imdb, s, e, only string, onBatch func([]*Src)) {
	NewProviderScope().ScrapeNuvioOnly(source, typ, imdb, s, e, only, onBatch)
}

// ProviderScope coordinates provider runs across repos for one search. The same provider id often exists in several
// repos; running every copy downloads and executes the script several times, which used to make searches slower and
// let a dead copy shadow a working one. Within a scope only the first copy of an id runs, and if it returns no
// streams the next repo's copy is tried instead of the id being written off.
type ProviderScope struct {
	mu     sync.Mutex
	claims map[string]*providerClaim
}

type providerClaim struct {
	done chan struct{}
	ok   bool // owner emitted at least one stream
}

// NewProviderScope returns an empty scope for one search.
func NewProviderScope() *ProviderScope {
	return &ProviderScope{claims: map[string]*providerClaim{}}
}

// acquire either becomes the owner of key or waits for the owner. A finished owner that found nothing is cleared so
// the waiting copy (from another repo) can take over.
func (ps *ProviderScope) acquire(key string, timeout time.Duration) (*providerClaim, bool) {
	deadline := time.Now().Add(timeout)
	for {
		ps.mu.Lock()
		c, exists := ps.claims[key]
		if !exists {
			c = &providerClaim{done: make(chan struct{})}
			ps.claims[key] = c
			ps.mu.Unlock()
			return c, true
		}
		ps.mu.Unlock()
		wait := time.Until(deadline)
		if wait <= 0 {
			return nil, false
		}
		select {
		case <-c.done:
			if c.ok {
				return nil, false
			}
			ps.mu.Lock()
			if ps.claims[key] == c {
				delete(ps.claims, key)
			}
			ps.mu.Unlock()
		case <-time.After(wait):
			return nil, false
		}
	}
}

func (ps *ProviderScope) finish(key string, c *providerClaim, ok bool) {
	c.ok = ok
	close(c.done)
	if !ok {
		ps.mu.Lock()
		if ps.claims[key] == c {
			delete(ps.claims, key)
		}
		ps.mu.Unlock()
	}
}

// ScrapeNuvioOnly scrapes one repo within the scope (see the package-level ScrapeNuvioOnly).
func (ps *ProviderScope) ScrapeNuvioOnly(source, typ, imdb, s, e, only string, onBatch func([]*Src)) {
	mf, err := fetchManifest(source)
	if err != nil {
		util.Dbg("nuvio manifest: " + err.Error())
		return
	}
	pt := "movie"
	if typ == "series" {
		pt = "tv"
	}
	var scs []nuvioScraper
	for _, sc := range mf.Scrapers {
		if sc.Enabled != nil && !*sc.Enabled {
			continue
		}
		okType := false
		for _, t := range sc.SupportedTypes {
			if t == pt || t == "anime" { // anime-capable providers also answer ordinary movie and series requests
				okType = true
			}
		}
		if okType && !isBlocked(sc.ID, sc.Name) && !catalog.DB.IsProviderDisabled(sc.ID) && (only == "" || providerLabel(sc.ID, util.FirstNonEmpty(sc.Name, sc.ID)) == only) {
			scs = append(scs, sc)
		}
	}
	if len(scs) == 0 {
		return
	}
	tmdb, err := tmdbIDFor(typ, imdb)
	if err != nil {
		util.Dbg("nuvio tmdb: " + err.Error())
		return
	}
	// The user's order from Settings comes first; providers not in it keep the built-in rank.
	// The rank is read once per provider: asking the store (and taking its lock) inside the sort comparison was
	// needless work on every search.
	order := make([]int, len(scs))
	for i, sc := range scs {
		r := catalog.DB.ProviderRank(sc.ID)
		if r < 0 {
			r = 1000 + scraperPriority(sc.ID, sc.Name)
		}
		order[i] = r
	}
	idx := make([]int, len(scs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return order[idx[a]] < order[idx[b]] })
	sorted := make([]nuvioScraper, len(scs))
	for i, k := range idx {
		sorted[i] = scs[k]
	}
	scs = sorted
	base := strings.TrimRight(mfPathRe.ReplaceAllString(source, ""), "/")
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	// Healthy providers start at once; ones that timed out or failed recently wait a moment and get less time, so
	// they never hold up the good ones. There is no anime-specific path: anime titles run through this same pipeline.
	for _, sc := range scs {
		sc := sc
		wg.Add(1)
		go func() {
			defer wg.Done()
			// One copy per provider id per search, shared across repos. If the first copy finds nothing, a later
			// repo's copy takes over instead of the id being skipped as a duplicate.
			key := strings.ToLower(sc.ID) + "|" + pt
			claim, owner := ps.acquire(key, 30*time.Second)
			if !owner {
				return
			}
			found := false
			defer func() { ps.finish(key, claim, found) }()
			degraded := providerDegraded(sc.ID)
			if degraded {
				time.Sleep(400 * time.Millisecond)
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			purl := providerURL(base, sc.Filename)
			if err := loadProvider(purl); err != nil {
				util.Dbg("provider " + sc.ID + ": " + err.Error())
				recordProvider(sc.ID, false)
				return
			}
			eng, _ := getEngine()
			limit := 15 * time.Second
			if degraded {
				limit = 9 * time.Second
			}
			out, err := eng.Run(purl, tmdb, pt, s, e, limit)
			if err != nil {
				util.Dbg("provider " + sc.ID + ": " + err.Error())
				recordProvider(sc.ID, false)
				return
			}
			var raws []map[string]any
			if json.Unmarshal([]byte(out), &raws) != nil {
				return
			}
			var list []*Src
			for _, rw := range raws {
				if asString(rw["url"]) == "" || isAdStream(asString(rw["url"])) || isBlocked(asString(rw["name"]), asString(rw["provider"]), asString(rw["source"]), asString(rw["title"])) {
					continue
				}
				list = append(list, normalizeStream(rw, sc, util.FirstNonEmpty(mf.Name, "Nuvio"), s, e))
			}
			if len(list) > 0 {
				found = true
				recordProvider(sc.ID, true)
				onBatch(list)
			}
		}()
	}
	wg.Wait()
	// Freeing the heap here used to run before the results reached the player, which added a visible pause to every
	// search. It now happens in the background after the batch is handed over.
	go debug.FreeOSMemory()
}

var mfPathRe = regexp.MustCompile(`/manifest\.json.*$`)

// ResetEngine runs when a search ends. It used to close the JS interpreter, so the next search (the next episode,
// another film, opening the sources panel) downloaded nothing but parsed every provider script again, which cost
// seconds. The warm engine is now kept for the session and rebuilt only once it is old.
func ResetEngine() {
	if engine == nil || time.Since(engineAt) < 30*time.Minute {
		go debug.FreeOSMemory()
		return
	}
	engineOnce = sync.Once{}
	if engine != nil {
		engine.loop.Stop()
	}
	engine = nil
	nmu.Lock()
	provCache = map[string]bool{}
	nmu.Unlock()
	go debug.FreeOSMemory()
}

// ---- provider health: a provider that keeps failing is tried later and given less time ----

type provStat struct {
	fails int
	at    time.Time
}

var (
	provMu   sync.Mutex
	provHeal = map[string]provStat{}
)

func recordProvider(id string, ok bool) {
	provMu.Lock()
	defer provMu.Unlock()
	if ok {
		delete(provHeal, id)
		return
	}
	st := provHeal[id]
	if time.Since(st.at) > 10*time.Minute {
		st.fails = 0
	}
	provHeal[id] = provStat{fails: st.fails + 1, at: time.Now()}
}

func providerDegraded(id string) bool {
	provMu.Lock()
	defer provMu.Unlock()
	st, ok := provHeal[id]
	return ok && st.fails >= 2 && time.Since(st.at) < 10*time.Minute
}

// isAdStream spots the "download the app" video that some MovieBox-based providers return in place of the film
// (one short file served from the aoneroom.com /other/ folder, repeated for every quality).
func isAdStream(u string) bool {
	l := strings.ToLower(u)
	return strings.Contains(l, "aoneroom.com/other/")
}
