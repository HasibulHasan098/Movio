package track

import (
	"fmt"
	"movio/internal/catalog"
	"sort"
	"strings"
	"time"
)

// A watched film or episode as a service reports it.
type wItem struct {
	Mini catalog.Mini
	S, E int // 0,0 for a film
	At   int64
}

func (w wItem) key() string {
	if w.S > 0 {
		return fmt.Sprintf("%s:%d:%d", w.Mini.ID, w.S, w.E)
	}
	return w.Mini.ID
}

func parseTime(s string) int64 {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Unix()
	}
	return time.Now().Unix()
}

// fetchWatched lists everything the account has marked as watched.
func fetchWatched(s Service) ([]wItem, error) {
	var out []wItem
	type eps struct {
		Seasons []struct {
			Number   int `json:"number"`
			Episodes []struct {
				Number int    `json:"number"`
				At     string `json:"last_watched_at"`
				WAt    string `json:"watched_at"`
			} `json:"episodes"`
		} `json:"seasons"`
	}
	addShow := func(e entry, last string, x eps) {
		m, ok := e.mini("series")
		if !ok {
			return
		}
		for _, se := range x.Seasons {
			for _, ep := range se.Episodes {
				if se.Number > 0 {
					out = append(out, wItem{m, se.Number, ep.Number, parseTime(firstNonEmpty(ep.At, ep.WAt, last))})
				}
			}
		}
	}
	if s == Trakt {
		var mv []struct {
			At    string `json:"last_watched_at"`
			Movie entry  `json:"movie"`
		}
		if err := call(Trakt, "GET", "/sync/watched/movies", nil, &mv); err != nil {
			return nil, err
		}
		for _, x := range mv {
			if m, ok := x.Movie.mini("movie"); ok {
				out = append(out, wItem{m, 0, 0, parseTime(x.At)})
			}
		}
		var sh []struct {
			At   string `json:"last_watched_at"`
			Show entry  `json:"show"`
			eps
		}
		if err := call(Trakt, "GET", "/sync/watched/shows", nil, &sh); err != nil {
			return out, err
		}
		for _, x := range sh {
			addShow(x.Show, x.At, x.eps)
		}
		return out, nil
	}
	var mv struct {
		Movies []struct {
			At    string `json:"last_watched_at"`
			Movie entry  `json:"movie"`
		} `json:"movies"`
	}
	if err := call(Simkl, "GET", "/sync/all-items/movies/completed", nil, &mv); err != nil {
		return nil, err
	}
	for _, x := range mv.Movies {
		if m, ok := x.Movie.mini("movie"); ok {
			out = append(out, wItem{m, 0, 0, parseTime(x.At)})
		}
	}
	var sh struct {
		Shows []struct {
			At   string `json:"last_watched_at"`
			Show entry  `json:"show"`
			eps
		} `json:"shows"`
	}
	if err := call(Simkl, "GET", "/sync/all-items/shows/?episode_watched_at=yes", nil, &sh); err != nil {
		return out, err
	}
	for _, x := range sh.Shows {
		addShow(x.Show, x.At, x.eps)
	}
	return out, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// applyWatched records what the services say was watched, unless this PC already knows the title. Returns how many
// entries were new.
func applyWatched(items []wItem) int {
	catalog.DB.Mu.Lock()
	defer catalog.DB.Mu.Unlock()
	pg := catalog.DB.Pd().Progress
	n := 0
	newest := map[string]wItem{}
	for _, it := range items {
		if _, ok := pg[it.key()]; !ok {
			pg[it.key()] = catalog.Progress{Mini: it.Mini, Season: it.S, Episode: it.E, T: 1, D: 1, At: it.At}
			n++
		}
		if it.S > 0 && it.At >= newest[it.Mini.ID].At {
			newest[it.Mini.ID] = it
		}
	}
	for id, it := range newest { // the show row points at the latest episode, so "continue" picks up after it
		if p, ok := pg[id]; !ok || p.At < it.At {
			pg[id] = catalog.Progress{Mini: it.Mini, Season: it.S, Episode: it.E, T: 1, D: 1, At: it.At}
		}
	}
	if n > 0 {
		catalog.DB.Save()
	}
	return n
}

// PushLocal sends what was watched on this PC (also before signing in) to the services: finished films and
// episodes into the history, titles still in progress as "watching". Nothing the account already has is sent again.
func PushLocal() (sent, pulled int) {
	catalog.DB.Mu.Lock()
	var local []catalog.Progress
	keys := map[string]string{}
	for k, p := range catalog.DB.Pd().Progress {
		if p.Mini.ID == "" || !strings.HasPrefix(p.Mini.ID, "tt") || p.D <= 0 {
			continue
		}
		if strings.Count(k, ":") == 0 && p.Season > 0 {
			continue // the show row duplicates the episode rows
		}
		local = append(local, p)
		keys[fmt.Sprintf("%s:%d:%d", p.Mini.ID, p.Season, p.Episode)] = k
	}
	synced := map[string]int64{}
	for k, v := range catalog.DB.Synced {
		synced[k] = v
	}
	catalog.DB.Mu.Unlock()
	sort.Slice(local, func(i, j int) bool { return local[i].At > local[j].At })

	for _, s := range []Service{Trakt, Simkl} {
		if !Connected(s) {
			continue
		}
		tag := "T|"
		if s == Simkl {
			tag = "S|"
		}
		onService := map[string]bool{}
		if items, err := fetchWatched(s); err == nil {
			for _, it := range items {
				onService[it.key()] = true
			}
			pulled += applyWatched(items)
		} else {
			continue // do not push blind: it could duplicate plays
		}
		var movies []any
		shows := map[string]map[string]any{}
		seasons := map[string]map[int][]any{}
		var done []string
		for _, p := range local {
			k := p.Mini.ID
			if p.Season > 0 {
				k = fmt.Sprintf("%s:%d:%d", p.Mini.ID, p.Season, p.Episode)
			}
			if p.T/p.D < 0.9 || onService[k] || synced[tag+k] != 0 {
				continue
			}
			at := time.Unix(p.At, 0).UTC().Format(time.RFC3339)
			if p.Season == 0 && p.Mini.Type != "series" {
				it := ids(p.Mini)
				it["watched_at"] = at
				movies = append(movies, it)
			} else {
				if shows[p.Mini.ID] == nil {
					shows[p.Mini.ID] = ids(p.Mini)
					seasons[p.Mini.ID] = map[int][]any{}
				}
				seasons[p.Mini.ID][p.Season] = append(seasons[p.Mini.ID][p.Season], map[string]any{"number": p.Episode, "watched_at": at})
			}
			done = append(done, tag+k)
		}
		var showList []any
		for id, sh := range shows {
			var ss []any
			for n, es := range seasons[id] {
				ss = append(ss, map[string]any{"number": n, "episodes": es})
			}
			sh["seasons"] = ss
			showList = append(showList, sh)
		}
		if len(movies)+len(showList) > 0 {
			// big libraries go up in slices so one request never gets huge
			for len(movies) > 0 || len(showList) > 0 {
				body := map[string]any{}
				if len(movies) > 0 {
					c := min(len(movies), 200)
					body["movies"], movies = movies[:c], movies[c:]
				}
				if len(showList) > 0 {
					c := min(len(showList), 40)
					body["shows"], showList = showList[:c], showList[c:]
				}
				if err := call(s, "POST", "/sync/history", body, nil); err != nil {
					done = nil
					break
				}
			}
			sent += len(done)
		}
		// titles still being watched
		var watching []any
		for _, p := range local {
			r := p.T / p.D
			k := fmt.Sprintf("p%d|%s", p.At, keys[fmt.Sprintf("%s:%d:%d", p.Mini.ID, p.Season, p.Episode)])
			if r < 0.03 || r >= 0.9 || synced[tag+k] != 0 || len(watching) >= 25 {
				continue
			}
			if s == Trakt {
				ProgressStop(p.Mini, p.Season, p.Episode, r*100)
			} else if p.Mini.Type == "series" || p.Season > 0 {
				it := ids(p.Mini)
				it["to"] = "watching"
				watching = append(watching, it)
			}
			done = append(done, tag+k)
		}
		if s == Simkl && len(watching) > 0 {
			call(Simkl, "POST", "/sync/add-to-list", map[string]any{"shows": watching}, nil)
		}
		catalog.DB.Mu.Lock()
		if catalog.DB.Synced == nil {
			catalog.DB.Synced = map[string]int64{}
		}
		for _, k := range done {
			catalog.DB.Synced[k] = time.Now().Unix()
		}
		catalog.DB.Save()
		catalog.DB.Mu.Unlock()
	}
	return
}

// ProgressStop saves where you stopped (Trakt shows it as "continue watching" on its other apps).
func ProgressStop(m catalog.Mini, season, episode int, pct float64) {
	if !Connected(Trakt) || !strings.HasPrefix(m.ID, "tt") || pct < 3 || pct >= 90 {
		return
	}
	body := map[string]any{"progress": pct}
	if m.Type == "series" || season > 0 {
		body["show"] = ids(m)
		body["episode"] = map[string]any{"season": season, "number": episode}
	} else {
		body["movie"] = ids(m)
	}
	call(Trakt, "POST", "/scrobble/pause", body, nil)
}

// SyncAll is the whole round trip: My List both ways, then watched history both ways. It returns how many titles
// and episodes were new on this PC.
func SyncAll() (list, watched int, err error) {
	list, err = PullList()
	PushList()
	_, watched = PushLocal()
	catalog.DB.Mu.Lock()
	catalog.DB.LastSync = time.Now().Unix()
	catalog.DB.Save()
	catalog.DB.Mu.Unlock()
	return
}
