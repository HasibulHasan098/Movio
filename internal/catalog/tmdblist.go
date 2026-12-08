package catalog

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// TMDB's own daily rankings (what the big streaming sites show as "trending" and "popular"), read through the keyless
// public mirror. Every title is resolved to its IMDb id, which the rest of the app works with.

var tmdbGenres = map[int]string{28: "Action", 12: "Adventure", 16: "Animation", 35: "Comedy", 80: "Crime", 99: "Documentary", 18: "Drama",
	10751: "Family", 14: "Fantasy", 36: "History", 27: "Horror", 10402: "Music", 9648: "Mystery", 10749: "Romance", 878: "Sci-Fi",
	10770: "TV Movie", 53: "Thriller", 10752: "War", 37: "Western", 10759: "Action", 10762: "Kids", 10763: "News", 10764: "Reality",
	10765: "Sci-Fi", 10766: "Soap", 10767: "Talk", 10768: "War"}

var (
	tlMu    sync.Mutex
	tlCache = map[string]struct {
		t     time.Time
		items []Meta
	}{}
	idMu    sync.Mutex
	imdbIDs = map[string]string{}
)

// TMDBList reads a TMDB list path ("trending/movie/day", "movie/popular", "trending/tv/day") and returns up to n
// titles that have an IMDb id and a poster, in TMDB's order.
func TMDBList(path string, n int) ([]Meta, error) {
	tlMu.Lock()
	if e, ok := tlCache[path]; ok && time.Since(e.t) < 30*time.Minute {
		tlMu.Unlock()
		return append([]Meta(nil), e.items...), nil
	}
	tlMu.Unlock()
	kind, typ := "movie", "movie"
	if strings.Contains(path, "/tv") {
		kind, typ = "tv", "series"
	}
	var r struct {
		Results []struct {
			ID           int     `json:"id"`
			Title        string  `json:"title"`
			Name         string  `json:"name"`
			Overview     string  `json:"overview"`
			Poster       string  `json:"poster_path"`
			Backdrop     string  `json:"backdrop_path"`
			Release      string  `json:"release_date"`
			FirstAir     string  `json:"first_air_date"`
			Vote         float64 `json:"vote_average"`
			GenreIDs     []int   `json:"genre_ids"`
			OrigLanguage string  `json:"original_language"`
		} `json:"results"`
	}
	if err := GetJSON(tmdbProxy+"/"+path, &r, 30*time.Minute); err != nil || len(r.Results) == 0 {
		return nil, fmt.Errorf("tmdb: no list (%v)", err)
	}
	cut := r.Results
	if len(cut) > n+8 {
		cut = cut[:n+8] // a few spare ones for titles without an IMDb id
	}
	out := make([]Meta, len(cut))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, it := range cut {
		i, it := i, it
		if it.Poster == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			imdb := tmdbToIMDb(kind, it.ID)
			if imdb == "" {
				return
			}
			name := it.Title
			date := it.Release
			if kind == "tv" {
				name, date = it.Name, it.FirstAir
			}
			m := Meta{ID: imdb, Type: typ, Name: name, Description: it.Overview, Poster: "https://image.tmdb.org/t/p/w500" + it.Poster, TMDB: fmt.Sprint(it.ID)}
			if len(date) >= 4 {
				m.Year = date[:4]
			}
			if it.Vote > 0 {
				m.Rating = fmt.Sprintf("%.1f", it.Vote)
			}
			if it.Backdrop != "" {
				m.Background = "https://image.tmdb.org/t/p/original" + it.Backdrop
			}
			for _, g := range it.GenreIDs {
				if s := tmdbGenres[g]; s != "" {
					m.Genres = append(m.Genres, s)
				}
			}
			out[i] = m
		}()
	}
	wg.Wait()
	var items []Meta
	for _, m := range out {
		if m.ID != "" {
			items = append(items, m)
			if len(items) == n {
				break
			}
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("tmdb: nothing resolved")
	}
	tlMu.Lock()
	tlCache[path] = struct {
		t     time.Time
		items []Meta
	}{time.Now(), items}
	tlMu.Unlock()
	return append([]Meta(nil), items...), nil
}

func tmdbToIMDb(kind string, id int) string {
	key := fmt.Sprintf("%s%d", kind, id)
	idMu.Lock()
	if v, ok := imdbIDs[key]; ok {
		idMu.Unlock()
		return v
	}
	idMu.Unlock()
	var r struct {
		IMDb string `json:"imdb_id"`
	}
	if err := GetJSON(fmt.Sprintf("%s/%s/%d/external_ids", tmdbProxy, kind, id), &r, 24*time.Hour); err != nil {
		return ""
	}
	if !strings.HasPrefix(r.IMDb, "tt") {
		r.IMDb = ""
	}
	idMu.Lock()
	imdbIDs[key] = r.IMDb
	idMu.Unlock()
	return r.IMDb
}

func tvOnlyGenre(id int) bool { return id == 10759 || (id >= 10762 && id <= 10768) }

// TMDBBrowse lists titles the way the browse pages show them: most popular first, optionally one genre and year,
// only titles already released. typ is "movie", "series", "anime" or "all"; pages are 20 titles each.
func TMDBBrowse(typ, genre, year string, pages int) ([]Meta, error) {
	return TMDBBrowseLang(typ, genre, year, "", pages)
}

// TMDBBrowseLang is TMDBBrowse limited to titles whose original language is lang (an ISO 639-1 code such as "ko" or
// "hi"); "" means any language. Anime is always Japanese, so lang is ignored there.
func TMDBBrowseLang(typ, genre, year, lang string, pages int) ([]Meta, error) {
	today := time.Now().Format("2006-01-02")
	build := func(kind string, extra string) []string {
		var ps []string
		if lang != "" && typ != "anime" {
			extra += "&with_original_language=" + lang
		}
		for p := 1; p <= pages; p++ {
			q :=fmt.Sprintf("discover/%s?sort_by=popularity.desc&include_adult=false&vote_count.gte=20&page=%d%s", kind, p, extra)
			if kind == "movie" {
				q += "&primary_release_date.lte=" + today
				if year != "" {
					q += "&primary_release_year=" + year
				}
			} else {
				q += "&first_air_date.lte=" + today
				if year != "" {
					q += "&first_air_date_year=" + year
				}
			}
			ps = append(ps, q)
		}
		return ps
	}
	genreID := func(kind string) string {
		g := strings.ToLower(genre)
		if g == "" {
			return ""
		}
		if kind == "tv" {
			switch g {
			case "action", "adventure":
				return "10759"
			case "sci-fi", "fantasy":
				return "10765"
			case "war":
				return "10768"
			}
		}
		for id, name := range tmdbGenres {
			// skip the TV-only duplicates (10759, 10762-10768); Family 10751, Romance 10749, War 10752 and Music 10402
			// are real movie genres even though their ids are large
			if strings.ToLower(name) == g && !tvOnlyGenre(id) {
				return fmt.Sprint(id)
			}
		}
		return ""
	}
	var paths []string
	add := func(kind, extra string) {
		if genre != "" {
			if id := genreID(kind); id != "" {
				extra += "&with_genres=" + id
			} else {
				return // this kind has no such genre
			}
		}
		paths = append(paths, build(kind, extra)...)
	}
	switch typ {
	case "movie":
		add("movie", "")
	case "series":
		add("tv", "")
	case "anime":
		genre = ""
		paths = append(paths, build("tv", "&with_genres=16&with_original_language=ja")...)
		paths = append(paths, build("movie", "&with_genres=16&with_original_language=ja")...)
	default:
		add("movie", "")
		add("tv", "")
	}
	lists := make([][]Meta, len(paths))
	var wg sync.WaitGroup
	for i, p := range paths {
		i, p := i, p
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, _ := TMDBList(p, 20)
			lists[i] = l
		}()
	}
	wg.Wait()
	var out []Meta
	seen := map[string]bool{}
	for k := 0; k < 20; k++ { // interleave so a mixed page alternates films and series
		for _, l := range lists {
			if k < len(l) && !seen[l[k].ID] {
				seen[l[k].ID] = true
				out = append(out, l[k])
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tmdb: nothing found")
	}
	return out, nil
}
