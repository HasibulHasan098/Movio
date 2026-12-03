package ui

import (
	"errors"
	"movio/internal/catalog"
	"sort"
	"strings"
	"sync"
	"time"
)

func (a *App) loadHome() {
	a.mu.Lock()
	if a.home.loaded {
		a.mu.Unlock()
		return
	}
	a.home.loaded = true
	a.mu.Unlock()
	type job struct {
		title, typ, cat, genre string
		top                    bool
	}
	jobs := []job{
		{"Top 10 Today", "movie", "top", "", true},
		{"Trending Movies", "movie", "top", "", false},
		{"Trending Series", "series", "top", "", false},
		{"Anime & Animation", "series", "top", "Animation", false},
	}
	for _, g := range []string{"Action", "Comedy", "Horror", "Sci-Fi", "Thriller", "Romance", "Documentary", "Fantasy"} {
		jobs = append(jobs, job{g + " Movies", "movie", "top", g, false})
	}
	jobs = append(jobs, job{"Drama Series", "series", "top", "Drama", false}, job{"Crime Series", "series", "top", "Crime", false}, job{"Comedy Series", "series", "top", "Comedy", false})
	// rows load four at a time and are shown in their own order as soon as they arrive
	results := make([][]catalog.Meta, len(jobs))
	done := make([]bool, len(jobs))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	publish := func() {
		var rows []row
		for i, j := range jobs {
			if done[i] && len(results[i]) > 0 {
				rows = append(rows, row{j.title, uniq(results[i]), j.top})
			}
		}
		if len(rows) > 1 && rows[0].top { // Trending Movies never repeats a Top 10 title
			in := map[string]bool{}
			for _, m := range rows[0].items {
				in[m.ID] = true
			}
			var f []catalog.Meta
			for _, m := range rows[1].items {
				if !in[m.ID] {
					f = append(f, m)
				}
			}
			rows[1].items = f
		}
		a.home.rows = rows
		if len(a.home.heroes) == 0 && done[1] && done[2] { // TMDB billboard not in (offline): borrow from the rows
			var hs []catalog.Meta
			for _, r := range rows {
				if r.title == "Trending Movies" || r.title == "Trending Series" {
					for k := 0; k < len(r.items) && k < 4; k++ {
						if r.items[k].Background != "" {
							hs = append(hs, r.items[k])
						}
					}
				}
			}
			a.home.heroes = uniq(hs)
			a.home.heroAt = time.Now()
		}
	}
	go a.loadHeroes()
	for i, j := range jobs {
		i, j := i, j
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			extra := map[string]string{}
			if j.genre != "" {
				extra["genre"] = j.genre
			}
			items, err := trendingFromJustWatch(j.title)
			if err != nil || len(items) == 0 {
				items, err = catalog.Catalog(j.typ, j.cat, extra)
			}
			if j.top { // a Top 10 only lists released titles that have a poster, like the Android app's daily trending
				items = topTen(items)
			}
			a.mu.Lock()
			if err == nil {
				results[i] = items
			}
			done[i] = true
			publish()
			a.mu.Unlock()
			a.inv()
		}()
	}
	wg.Wait()
}

// loadHeroes fills the Home billboard from TMDB's weekly trending lists (keyless mirror): films and series alternate,
// each with a real backdrop, nothing repeated.
func (a *App) loadHeroes() {
	mv, _ := catalog.TMDBList("trending/movie/week", 20)
	tv, _ := catalog.TMDBList("trending/tv/week", 20)
	var hs []catalog.Meta
	seenBg := map[string]bool{}
	ok := func(m catalog.Meta) bool {
		return m.Background != "" && m.Poster != "" && !seenBg[m.Background]
	}
	for k := 0; k < 20 && len(hs) < 8; k++ {
		for _, l := range [][]catalog.Meta{mv, tv} {
			if k < len(l) && ok(l[k]) && len(hs) < 8 {
				seenBg[l[k].Background] = true
				hs = append(hs, l[k])
			}
		}
	}
	hs = uniq(hs)
	if len(hs) < 3 {
		return
	}
	a.mu.Lock()
	a.home.heroes = hs
	a.home.heroAt = time.Now()
	a.mu.Unlock()
	a.inv()
}

func (a *App) loadBrowse(r route) {
	key := r.typ + "|" + r.genre + "|" + r.query + "|" + r.year
	a.mu.Lock()
	if a.browse.key == key && len(a.browse.items) > 0 {
		a.mu.Unlock()
		return
	}
	a.browse.key, a.browse.loading, a.browse.items = key, true, nil
	a.mu.Unlock()
	var items []catalog.Meta
	seen := map[string]bool{}
	add := func(l []catalog.Meta) {
		for _, m := range l {
			if !seen[m.ID] {
				seen[m.ID] = true
				items = append(items, m)
			}
		}
	}
	if r.query == "" { // TMDB's popularity order (what the streaming sites show); 3 pages of 20
		typ := r.typ
		if typ == "" {
			typ = "all"
		}
		if l, err := catalog.TMDBBrowse(typ, r.genre, r.year, 3); err == nil && len(l) >= 12 {
			a.mu.Lock()
			if a.browse.key == key {
				a.browse.items = l
				a.browse.loading = false
			}
			a.mu.Unlock()
			a.inv()
			return
		}
	}
	types := []string{"movie", "series"}
	if r.typ == "movie" || r.typ == "series" {
		types = []string{r.typ}
	}
	genre := r.genre
	if r.typ == "anime" {
		types = []string{"series", "movie"}
		genre = "Animation"
	}
	for _, t := range types {
		extra := map[string]string{}
		if r.query != "" {
			extra["search"] = r.query
		} else if genre != "" {
			extra["genre"] = genre
		}
		if l, err := catalog.Catalog(t, "top", extra); err == nil {
			add(l)
		}
		if r.query == "" {
			for _, skip := range []string{"50", "100"} {
				e2 := map[string]string{"skip": skip}
				if genre != "" {
					e2["genre"] = genre
				}
				if l, err := catalog.Catalog(t, "top", e2); err == nil {
					add(l)
				}
			}
		}
	}
	if r.query != "" { // JustWatch's search adds many more films, series and anime than the catalog's 20 per type
		for _, m := range catalog.JWSearch(r.query) {
			switch r.typ {
			case "movie", "series":
				if m.Type != r.typ {
					continue
				}
			case "anime":
				isAnime := false
				for _, g := range m.Genres {
					if g == "Animation" {
						isAnime = true
					}
				}
				if !isAnime {
					continue
				}
			}
			add([]catalog.Meta{m})
		}
	}
	if r.year != "" {
		var f []catalog.Meta
		for _, m := range items {
			if strings.HasPrefix(m.YearStr(), r.year) {
				f = append(f, m)
			}
		}
		items = f
	}
	if r.query != "" {
		q := strings.ToLower(r.query)
		sort.SliceStable(items, func(i, j int) bool {
			return searchScore(items[i], q) > searchScore(items[j], q)
		})
	}
	if r.query != "" && len(items) > 80 {
		items = items[:80]
	}
	a.mu.Lock()
	if a.browse.key != key { // a newer search has started: drop this answer
		a.mu.Unlock()
		return
	}
	a.browse.items = items
	a.browse.loading = false
	a.mu.Unlock()
	a.inv()
	if r.query != "" {
		a.enrichSearch(key, items)
	}
}

// searchScore ranks a result: titles that start with the query come first, and among those the ones that have
// artwork (the ones people actually mean) beat obscure entries with none.
func searchScore(m catalog.Meta, q string) int {
	r := relevance(m.Name, q)
	if r == 1000 {
		r = 800
	}
	if m.Poster != "" {
		r += 100
	}
	return r
}

func relevance(name, q string) int {
	n := strings.ToLower(name)
	switch {
	case n == q:
		return 1000
	case strings.HasPrefix(n, q):
		return 800
	case strings.Contains(n, q):
		return 600
	}
	return 0
}

// titleDone remembers a finished title page (details, episodes, "more like this") so opening it again is instant.
type titleDone struct {
	meta *catalog.Meta
	more []catalog.Meta
	t    time.Time
}

var (
	tdMu    sync.Mutex
	tdCache = map[string]titleDone{}
)

func startSeason(m catalog.Meta) int {
	if lp, ok := catalog.DB.Latest(m.ID); ok && lp.Season > 0 {
		return lp.Season
	}
	for _, v := range m.Videos {
		if v.Season > 0 {
			return v.Season
		}
	}
	return 1
}

func (a *App) loadTitle(r route) {
	a.mu.Lock()
	if a.title.id == r.id && a.title.meta != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	key := r.typ + "|" + r.id
	tdMu.Lock()
	d, hit := tdCache[key]
	tdMu.Unlock()
	if hit && time.Since(d.t) < 30*time.Minute && d.meta != nil {
		a.mu.Lock()
		a.title = titleState{id: r.id, meta: d.meta, more: d.more, season: startSeason(*d.meta)}
		a.mu.Unlock()
		a.inv()
		return
	}
	a.mu.Lock()
	a.title = titleState{id: r.id, loading: true}
	a.mu.Unlock()
	m, err := catalog.GetMeta(r.typ, r.id)
	a.mu.Lock()
	a.title.loading = false
	if err != nil || m.Name == "" {
		a.title.err = "Couldn't load this title."
	} else {
		a.title.meta = &m
		a.title.season = startSeason(m)
	}
	a.mu.Unlock()
	a.inv()
	if err != nil || m.Name == "" {
		return
	}
	// what the catalog lacks (new shows have no episode names or pictures) and the related titles load side by side
	var more []catalog.Meta
	done := make(chan struct{})
	go func() {
		defer close(done)
		if len(m.Genres) == 0 {
			return
		}
		if l, e := catalog.Catalog(r.typ, "top", map[string]string{"genre": m.Genres[0]}); e == nil {
			var f []catalog.Meta
			for _, x := range l {
				if x.ID != m.ID {
					f = append(f, x)
				}
			}
			more = uniq(f)
			a.mu.Lock()
			if a.title.id == r.id {
				a.title.more = more
			}
			a.mu.Unlock()
			a.inv()
		}
	}()
	m2 := m
	m2.Videos = append([]catalog.Video(nil), m.Videos...)
	catalog.EnrichMeta(&m2)
	a.mu.Lock()
	if a.title.id == r.id {
		a.title.meta = &m2
	}
	a.mu.Unlock()
	a.inv()
	<-done
	tdMu.Lock()
	if len(tdCache) > 60 {
		tdCache = map[string]titleDone{}
	}
	tdCache[key] = titleDone{meta: &m2, more: more, t: time.Now()}
	tdMu.Unlock()
}

// topTen keeps the first ten titles that are already released and have a poster.
func topTen(items []catalog.Meta) []catalog.Meta {
	var out []catalog.Meta
	yr := time.Now().Year()
	for _, m := range items {
		if m.Poster == "" {
			continue
		}
		if y := m.YearStr(); len(y) >= 4 {
			if n := atoi4(y[:4]); n > yr {
				continue
			}
		}
		out = append(out, m)
		if len(out) == 10 {
			break
		}
	}
	return out
}

func atoi4(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// trendingFromJustWatch gives the Home rows their keyless daily ranking (what people really watch today).
// Top 10 Today is the first ten films, Trending Movies the next ones, Trending Series the series ranking.
func trendingFromJustWatch(title string) ([]catalog.Meta, error) {
	// TMDB first: its daily lists are what the big streaming sites show
	var tp string
	switch title {
	case "Top 10 Today":
		tp = "movie/popular"
	case "Trending Movies":
		tp = "trending/movie/day"
	case "Trending Series":
		tp = "trending/tv/day"
	}
	if tp != "" {
		if l, err := catalog.TMDBList(tp, 20); err == nil && len(l) >= 6 {
			return l, nil
		}
	}
	switch title {
	case "Top 10 Today":
		l, err := catalog.JWPopular("MOVIE", 40)
		return l, err
	case "Trending Movies":
		l, err := catalog.JWPopular("MOVIE", 40)
		if len(l) > 10 {
			l = l[10:]
		}
		return l, err
	case "Trending Series":
		return catalog.JWPopular("SHOW", 30)
	}
	return nil, errNoTrending
}

var errNoTrending = errors.New("no ranking for this row")
