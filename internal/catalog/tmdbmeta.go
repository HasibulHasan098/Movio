package catalog

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// TMDBIDOf finds a title's TMDB id: from the catalog when it knows it, else by looking the IMDb id up on TMDB
// (brand-new titles are often missing from the catalog's own data).
func TMDBIDOf(imdb, typ string) string {
	if id := cinemetaTMDB(imdb, typ); id != "" {
		return id
	}
	var r struct {
		Movies []struct {
			ID int `json:"id"`
		} `json:"movie_results"`
		TV []struct {
			ID int `json:"id"`
		} `json:"tv_results"`
	}
	if err := GetJSON(fmt.Sprintf("%s/find/%s?external_source=imdb_id", tmdbProxy, url.PathEscape(imdb)), &r, 24*time.Hour); err != nil {
		return ""
	}
	if typ == "series" && len(r.TV) > 0 {
		return fmt.Sprint(r.TV[0].ID)
	}
	if typ != "series" && len(r.Movies) > 0 {
		return fmt.Sprint(r.Movies[0].ID)
	}
	if len(r.TV) > 0 {
		return fmt.Sprint(r.TV[0].ID)
	}
	if len(r.Movies) > 0 {
		return fmt.Sprint(r.Movies[0].ID)
	}
	return ""
}

var reEpName = regexp.MustCompile(`(?i)^\s*(episode|ep\.?)\s*\d+\s*$`)

// EnrichMeta fills what the catalog is missing from TMDB: the picture, logo-less text fields, the cast and, for
// series, the episode names, descriptions and thumbnails (new shows often have only "Episode 1, 2, 3" in the catalog).
// It changes the slices of m, so pass a copy that nobody else is reading.
func EnrichMeta(m *Meta) {
	kind := "movie"
	if m.Type == "series" {
		kind = "tv"
	}
	tid := m.TMDB
	if tid == "" {
		tid = TMDBIDOf(m.ID, m.Type)
	}
	if tid == "" {
		return
	}
	m.TMDB = tid
	var d struct {
		Overview string  `json:"overview"`
		Poster   string  `json:"poster_path"`
		Backdrop string  `json:"backdrop_path"`
		Vote     float64 `json:"vote_average"`
		Runtime  int     `json:"runtime"`
		EpRun    []int   `json:"episode_run_time"`
		Genres   []struct {
			Name string `json:"name"`
		} `json:"genres"`
		Seasons []struct {
			N int `json:"season_number"`
		} `json:"seasons"`
		Credits struct {
			Cast []struct {
				Name string `json:"name"`
			} `json:"cast"`
		} `json:"credits"`
	}
	if err := GetJSON(fmt.Sprintf("%s/%s/%s?append_to_response=credits", tmdbProxy, kind, tid), &d, 6*time.Hour); err != nil {
		return
	}
	if m.Description == "" {
		m.Description = d.Overview
	}
	if m.Poster == "" && d.Poster != "" {
		m.Poster = "https://image.tmdb.org/t/p/w500" + d.Poster
	}
	if d.Backdrop != "" { // TMDB's picture beats the catalog's (which is often a dead link for new titles)
		m.Background = "https://image.tmdb.org/t/p/original" + d.Backdrop
	}
	if m.Rating == "" && d.Vote > 0 {
		m.Rating = fmt.Sprintf("%.1f", d.Vote)
	}
	if m.Runtime == "" {
		rt := d.Runtime
		if rt == 0 && len(d.EpRun) > 0 {
			rt = d.EpRun[0]
		}
		if rt > 0 {
			m.Runtime = fmt.Sprintf("%d min", rt)
		}
	}
	if len(m.Genres) == 0 {
		for _, g := range d.Genres {
			m.Genres = append(m.Genres, g.Name)
		}
	}
	if len(m.Cast) == 0 {
		for i, c := range d.Credits.Cast {
			if i == 12 {
				break
			}
			m.Cast = append(m.Cast, c.Name)
		}
	}
	if m.Type != "series" {
		return
	}
	seasons := map[int]bool{}
	for _, v := range m.Videos {
		if v.Season > 0 {
			seasons[v.Season] = true
		}
	}
	for _, s := range d.Seasons {
		if s.N > 0 {
			seasons[s.N] = true
		}
	}
	type epi struct {
		N        int    `json:"episode_number"`
		Name     string `json:"name"`
		Overview string `json:"overview"`
		Still    string `json:"still_path"`
		Air      string `json:"air_date"`
	}
	got := map[int][]epi{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for s := range seasons {
		s := s
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var r struct {
				Episodes []epi `json:"episodes"`
			}
			if GetJSON(fmt.Sprintf("%s/tv/%s/season/%d", tmdbProxy, tid, s), &r, 6*time.Hour) == nil {
				mu.Lock()
				got[s] = r.Episodes
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	idx := map[[2]int]int{}
	for i, v := range m.Videos {
		idx[[2]int{v.Season, v.Episode}] = i
	}
	for s, eps := range got {
		for _, e := range eps {
			still := ""
			if e.Still != "" {
				still = "https://image.tmdb.org/t/p/w300" + e.Still
			}
			if i, ok := idx[[2]int{s, e.N}]; ok {
				v := &m.Videos[i]
				if (v.Title == "" || reEpName.MatchString(v.Title)) && (v.Name == "" || reEpName.MatchString(v.Name)) && e.Name != "" {
					v.Title, v.Name = e.Name, e.Name
				}
				if v.Overview == "" {
					v.Overview = e.Overview
				}
				if still != "" {
					v.Thumb = still
				} else if t, err := time.Parse("2006-01-02", e.Air); err == nil && time.Since(t) < 60*24*time.Hour {
					v.Thumb = "" // a brand-new episode: the catalog's picture link is dead, the page shows the show's own picture
				}
				continue
			}
			m.Videos = append(m.Videos, Video{ID: fmt.Sprintf("%s:%d:%d", m.ID, s, e.N), Title: e.Name, Name: e.Name, Season: s, Episode: e.N, Thumb: still, Overview: e.Overview})
		}
	}
	_ = strings.TrimSpace
}
