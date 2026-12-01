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
			if t == pt {
				okType = true
			}
		}
		if okType && !isBlocked(sc.ID, sc.Name) {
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
	for _, sc := range scs {
		sc := sc
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			purl := base + "/" + strings.TrimPrefix(sc.Filename, "/")
			if err := loadProvider(purl); err != nil {
				util.Dbg("provider " + sc.ID + ": " + err.Error())
				return
			}
			eng, _ := getEngine()
			out, err := eng.Run(purl, tmdb, pt, s, e, 12*time.Second)
			if err != nil {
				util.Dbg("provider " + sc.ID + ": " + err.Error())
				return
			}
			var raws []map[string]any
			if json.Unmarshal([]byte(out), &raws) != nil {
				return
			}
			var list []*Src
			for _, rw := range raws {
				if asString(rw["url"]) == "" || isBlocked(asString(rw["name"]), asString(rw["provider"]), asString(rw["source"]), asString(rw["title"])) {
					continue
				}
				list = append(list, normalizeStream(rw, sc, util.FirstNonEmpty(mf.Name, "Nuvio"), s, e))
			}
			if len(list) > 0 {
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
