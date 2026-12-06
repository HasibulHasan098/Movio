package track

import (
	"net/url"
	"sync"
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
func fetchWatched(s Service, full bool) ([]wItem, error) {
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
	if err := call(Simkl, "GET", "/sync/all-items/movies/completed"+dateFrom(s, full, "?"), nil, &mv); err != nil {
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
	if err := call(Simkl, "GET", "/sync/all-items/shows?extended=full&episode_watched_at=yes&include_all_episodes=yes"+dateFrom(s, full, "&"), nil, &sh); err != nil {
		return out, err
	}
	for _, x := range sh.Shows {
		addShow(x.Show, x.At, x.eps)
	}
	return out, nil
}

// PullUpNext asks Trakt for its own Continue Watching list (GET /sync/progress/up_next?intent=continue): for each show
// the furthest episode you finished and the one to watch next. That is what the Trakt site and apps show, so the show
// row here is moved to the next episode when it is further along than what this PC has.
func PullUpNext(want func(Service) bool) (n int, err error) {
	if !Connected(Trakt) || !want(Trakt) {
		return 0, nil
	}
	var list []struct {
		Show     entry `json:"show"`
		Progress struct {
			At   string `json:"last_watched_at"`
			Next *struct {
				Season int `json:"season"`
				Number int `json:"number"`
			} `json:"next_episode"`
			Last *struct {
				Season int `json:"season"`
				Number int `json:"number"`
			} `json:"last_episode"`
		} `json:"progress"`
	}
	if err = call(Trakt, "GET", "/sync/progress/up_next?intent=continue&limit=40", nil, &list); err != nil {
		return 0, err
	}
	catalog.DB.Mu.Lock()
	defer catalog.DB.Mu.Unlock()
	pg := catalog.DB.Pd().Progress
	for _, x := range list {
		m, ok := x.Show.mini("series")
		if !ok || x.Progress.Next == nil || x.Progress.Next.Season < 1 {
			continue
		}
		s, e := x.Progress.Next.Season, x.Progress.Next.Number
		cur, have := pg[m.ID]
		if have && cur.D > 0 && cur.T/cur.D < 0.95 && !higherEp(s, e, wItem{S: cur.Season, E: cur.Episode}) {
			continue // a resume point here is at or past it: keep it
		}
		if have && cur.Season == s && cur.Episode == e {
			continue
		}
		at := parseTime(x.Progress.At)
		// a sliver of progress (0.11%) so the show is listed under Continue Watching at the episode that is next
		p := catalog.Progress{Mini: m, Season: s, Episode: e, T: 11, D: 10000, Frac: true, At: at}
		pg[m.ID] = p
		if _, ok := pg[fmt.Sprintf("%s:%d:%d", m.ID, s, e)]; !ok {
			pg[fmt.Sprintf("%s:%d:%d", m.ID, s, e)] = p
		}
		n++
	}
	if n > 0 {
		catalog.DB.Save()
	}
	return n, nil
}

// sameSpot says whether a saved row already sits within a point of the given percentage.
func sameSpot(p catalog.Progress, pct float64) bool {
	if p.D <= 0 {
		return false
	}
	cur := p.T / p.D * 100
	return cur-pct < 1 && pct-cur < 1
}

// higherEp says whether season s episode e is further along than cur.
func higherEp(s, e int, cur wItem) bool {
	return s > cur.S || (s == cur.S && e > cur.E)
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
		if it.S > 0 && higherEp(it.S, it.E, newest[it.Mini.ID]) {
			newest[it.Mini.ID] = it // furthest episode wins, not the latest timestamp (bulk-marked plays share dates)
		}
	}
	for id, it := range newest { // the show row points at the furthest episode, so "continue" picks up after it
		if p, ok := pg[id]; !ok || p.At < it.At || higherEp(it.S, it.E, wItem{S: p.Season, E: p.Episode}) {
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
func PushLocal(want func(Service) bool) (sent, pulled int, err error) {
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
		fresh := pending(local, synced, tag, keys)
		if !want(s) && !fresh {
			continue // nothing changed on the service and nothing new here: no request at all
		}
		// with something new to send the whole history is needed to avoid sending a play twice; otherwise only
		// what changed since the last round is asked for
		items, ferr := fetchWatched(s, fresh)
		if ferr != nil && err == nil {
			err = ferr // shown to the person: a failed pull must not look like "everything is up to date"
		}
		if ferr == nil {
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

// ProgressStop is called when the player closes: Trakt keeps the resume point, Simkl keeps it or marks it watched.
func ProgressStop(m catalog.Mini, season, episode int, pct float64) { Scrobble("stop", m, season, episode, pct) }

// SyncAll is the whole round trip: My List both ways, then watched history both ways. It returns how many titles
// and episodes were new on this PC.
func SyncAll(force bool) (list, watched int, err error) {
	roundMu.Lock()
	defer roundMu.Unlock()
	// A service is only asked for its lists when its "last activity" stamp moved since the last round (the services
	// ask apps to work this way: downloading whole libraries on a timer gets an app key suspended).
	stamps := map[Service]string{}
	changed := map[Service]bool{}
	for _, s := range []Service{Trakt, Simkl} {
		if Connected(s) {
			stamps[s] = activities(s)
			changed[s] = force || stamps[s] == "" || stamps[s] != savedStamp(s)
		}
	}
	round.since = map[Service]string{}
	for s := range changed {
		if !force {
			round.since[s] = savedStamp(s)
		}
	}
	want := func(s Service) bool { return changed[s] }
	list, err = PullList(want)
	if changed[Trakt] || changed[Simkl] {
		PushList() // single changes are sent the moment they happen; this is the catch-up
	}
	var perr error
	_, watched, perr = PushLocal(want)
	if n, e := PullPlayback(want); n > 0 || e != nil {
		watched += n
		if perr == nil {
			perr = e
		}
	}
	if n, e := PullUpNext(want); n > 0 || e != nil {
		watched += n
		if perr == nil {
			perr = e
		}
	}
	if err == nil {
		err = perr
	}
	if err == nil {
		for s, v := range stamps {
			saveStamp(s, v) // read before anything was fetched, so a change made meanwhile is still picked up next round
		}
	}
	catalog.DB.Mu.Lock()
	catalog.DB.LastSync = time.Now().Unix()
	catalog.DB.Save()
	catalog.DB.Mu.Unlock()
	return
}

// activities is the service's tiny "something changed" stamp (empty when it cannot be read).
func activities(s Service) string {
	var r struct {
		All string `json:"all"`
	}
	path := "/sync/last_activities"
	if s == Simkl {
		path = "/sync/activities"
	}
	if call(s, "GET", path, nil, &r) != nil {
		return ""
	}
	return r.All
}

func savedStamp(s Service) string {
	catalog.DB.Mu.Lock()
	defer catalog.DB.Mu.Unlock()
	return catalog.DB.Acts[s.Name()]
}

func saveStamp(s Service, v string) {
	if v == "" {
		return
	}
	catalog.DB.Set(func() {
		if catalog.DB.Acts == nil {
			catalog.DB.Acts = map[string]string{}
		}
		catalog.DB.Acts[s.Name()] = v
	})
}

// pending says whether something watched here was not sent to this service yet.
func pending(local []catalog.Progress, synced map[string]int64, tag string, keys map[string]string) bool {
	for _, p := range local {
		k := p.Mini.ID
		if p.Season > 0 {
			k = fmt.Sprintf("%s:%d:%d", p.Mini.ID, p.Season, p.Episode)
		}
		r := p.T / p.D
		switch {
		case r >= 0.9:
			if synced[tag+k] == 0 {
				return true
			}
		case r >= 0.03:
			pk := fmt.Sprintf("p%d|%s", p.At, keys[fmt.Sprintf("%s:%d:%d", p.Mini.ID, p.Season, p.Episode)])
			if synced[tag+pk] == 0 {
				return true
			}
		}
	}
	return false
}

var (
	roundMu sync.Mutex // one sync round at a time
	round   struct{ since map[Service]string }
)

// dateFrom asks Simkl only for what changed since the last round (continuous sync). full asks for everything.
func dateFrom(s Service, full bool, sep string) string {
	if s != Simkl || full || round.since[s] == "" {
		return ""
	}
	return sep + "date_from=" + url.QueryEscape(round.since[s])
}

// playbackEntry is a saved resume point as Trakt and Simkl both report it (GET /sync/playback).
type playbackEntry struct {
	Progress float64 `json:"progress"`
	Paused   string  `json:"paused_at"`
	Type     string  `json:"type"`
	Movie    *entry  `json:"movie"`
	Show     *entry  `json:"show"`
	Anime    *entry  `json:"anime"`
	Episode  struct {
		Season  int `json:"season"`
		Number  int `json:"number"`
		Runtime int `json:"runtime"` // minutes, Trakt with extended=full
	} `json:"episode"`
}

// PullPlayback brings in what was paused part-way on the services (their "Continue Watching"): a title you were
// watching in another app shows up here with its resume point. Anything this PC has a newer row for is left alone.
// It returns how many rows were new or newer.
func PullPlayback(want func(Service) bool) (n int, err error) {
	type pb struct {
		w    wItem
		pct  float64
		runM int
	}
	var all []pb
	for _, s := range []Service{Trakt, Simkl} {
		if !Connected(s) || !want(s) {
			continue
		}
		var list []playbackEntry
		path := "/sync/playback"
		if s == Trakt {
			path = "/sync/playback?extended=full"
		}
		if e := call(s, "GET", path, nil, &list); e != nil {
			if err == nil {
				err = e
			}
			continue
		}
		for _, x := range list {
			if x.Progress < 1 || x.Progress >= 95 {
				continue
			}
			at := parseTime(x.Paused)
			switch {
			case x.Type == "movie" && x.Movie != nil:
				if m, ok := x.Movie.mini("movie"); ok {
					all = append(all, pb{wItem{m, 0, 0, at}, x.Progress, 0})
				}
			case x.Type == "episode":
				e := x.Show
				if e == nil {
					e = x.Anime
				}
				if e == nil || x.Episode.Season < 1 {
					continue
				}
				if m, ok := e.mini("series"); ok {
					all = append(all, pb{wItem{m, x.Episode.Season, x.Episode.Number, at}, x.Progress, x.Episode.Runtime})
				}
			}
		}
	}
	if len(all) == 0 {
		return 0, err
	}
	catalog.DB.Mu.Lock()
	defer catalog.DB.Mu.Unlock()
	pg := catalog.DB.Pd().Progress
	for _, x := range all {
		k := x.w.key()
		if old, ok := pg[k]; ok && old.At >= x.w.At {
			continue // this PC knows the title and its row is as new or newer
		} else if ok && sameSpot(old, x.pct) {
			continue // same resume point: our own push bumped the service's pause time, adopting it would loop forever
		}
		p := catalog.Progress{Mini: x.w.Mini, Season: x.w.S, Episode: x.w.E, At: x.w.At}
		if x.runM > 0 {
			p.D = float64(x.runM) * 60
			p.T = p.D * x.pct / 100
		} else {
			p.T, p.D, p.Frac = x.pct*100, 10000, true // no runtime known: keep the fraction, the player applies it to the real length
		}
		pg[k] = p
		if x.w.S > 0 { // the show row is what "Continue Watching" lists
			if cur, ok := pg[x.w.Mini.ID]; !ok || cur.At < x.w.At || higherEp(x.w.S, x.w.E, wItem{S: cur.Season, E: cur.Episode}) {
				pg[x.w.Mini.ID] = p
			}
		}
		n++
	}
	if n > 0 {
		catalog.DB.Save()
	}
	return n, err
}
