package sources

import (
	"encoding/json"
	"movio/internal/util"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

// ScrapeNuvio runs every enabled provider of one repo and emits each provider's streams as it finishes.
func ScrapeNuvio(source, typ, imdb, s, e string, onBatch func([]*Src)) {
	ScrapeNuvioOnly(source, typ, imdb, s, e, "", onBatch)
}

// ScrapeNuvioOnly is ScrapeNuvio limited to the one provider shown as `only` (empty = all of them): when the source
// that worked last time is known, only it is asked first, so most films start without searching every server.
func ScrapeNuvioOnly(source, typ, imdb, s, e, only string, onBatch func([]*Src)) {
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
		if okType && !isBlocked(sc.ID, sc.Name) && (only == "" || providerLabel(sc.ID, util.FirstNonEmpty(sc.Name, sc.ID)) == only) {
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
	base := strings.TrimRight(regexp.MustCompile(`/manifest\.json.*$`).ReplaceAllString(source, ""), "/")
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	// Healthy providers start at once; ones that timed out or failed recently (or anime specialists asked about
	// a film) wait a moment and get less time, so they never hold up the good ones.
	for _, sc := range scs {
		sc := sc
		wg.Add(1)
		go func() {
			defer wg.Done()
			degraded := providerDegraded(sc.ID)
			if degraded || (pt == "movie" && animeSpecialist(sc.ID, sc.Name)) {
				time.Sleep(400 * time.Millisecond)
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			purl := base + "/" + strings.TrimPrefix(sc.Filename, "/")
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
				recordProvider(sc.ID, true)
				onBatch(list)
			}
		}()
	}
	wg.Wait()
	debug.FreeOSMemory()
}

// resetEngine frees the JS interpreter (and all loaded provider scripts) once a search is finished.
func ResetEngine() {
	engineOnce = sync.Once{}
	if engine != nil {
		engine.loop.Stop()
	}
	engine = nil
	nmu.Lock()
	provCache = map[string]bool{}
	nmu.Unlock()
	debug.FreeOSMemory()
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

func animeSpecialist(id, name string) bool {
	t := strings.ToLower(id + " " + name)
	return strings.Contains(t, "anime") || strings.Contains(t, "kai") || strings.Contains(t, "pahe") || strings.Contains(t, "zoro")
}

// isAdStream spots the "download the app" video that some MovieBox-based providers return in place of the film
// (one short file served from the aoneroom.com /other/ folder, repeated for every quality).
func isAdStream(u string) bool {
	l := strings.ToLower(u)
	return strings.Contains(l, "aoneroom.com/other/")
}
