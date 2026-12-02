package catalog

// JustWatch's public GraphQL endpoint needs no key. It gives a daily "popular" ranking (what people actually look
// up and watch, per country) and a broad title search that covers films, series and anime. Both carry IMDb ids, so
// every result opens like any other title.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"movio/internal/util"
	"net/http"
	"strings"
	"sync"
	"time"
)

const jwURL = "https://apis.justwatch.com/graphql"

var (
	jwMu    sync.Mutex
	jwCache = map[string]struct {
		t     time.Time
		items []Meta
	}{}
)

type jwContent struct {
	Title       string `json:"title"`
	Year        int    `json:"originalReleaseYear"`
	Description string `json:"shortDescription"`
	PosterURL   string `json:"posterUrl"`
	Genres      []struct {
		Short string `json:"shortName"`
	} `json:"genres"`
	ExternalIDs struct {
		IMDb string `json:"imdbId"`
	} `json:"externalIds"`
	Scoring struct {
		IMDb float64 `json:"imdbScore"`
	} `json:"scoring"`
}

var jwGenreNames = map[string]string{
	"act": "Action", "ani": "Animation", "cmy": "Comedy", "crm": "Crime", "doc": "Documentary", "drm": "Drama",
	"fnt": "Fantasy", "hrr": "Horror", "msc": "Music", "rma": "Romance", "scf": "Sci-Fi", "trl": "Thriller",
	"war": "War", "wsn": "Western", "fml": "Family", "hst": "History", "rly": "Reality", "spt": "Sport", "mys": "Mystery",
}

func jwPost(query string) ([]Meta, error) {
	body, _ := json.Marshal(map[string]string{"query": query})
	req, _ := http.NewRequest("POST", jwURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", util.UserAgent)
	c := *util.HttpClient
	c.Timeout = 12 * time.Second
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var r struct {
		Data struct {
			Popular struct {
				Edges []struct {
					Node struct {
						Type    string    `json:"objectType"`
						Content jwContent `json:"content"`
					} `json:"node"`
				} `json:"edges"`
			} `json:"popularTitles"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	var out []Meta
	seen := map[string]bool{}
	for _, e := range r.Data.Popular.Edges {
		c := e.Node.Content
		id := c.ExternalIDs.IMDb
		if id == "" || !strings.HasPrefix(id, "tt") || seen[id] || c.PosterURL == "" {
			continue
		}
		seen[id] = true
		m := Meta{ID: id, Type: map[string]string{"MOVIE": "movie", "SHOW": "series"}[e.Node.Type], Name: c.Title, Description: c.Description}
		if m.Type == "" {
			continue
		}
		if c.Year > 0 {
			m.Year = fmt.Sprint(c.Year)
		}
		if c.Scoring.IMDb > 0 {
			m.Rating = fmt.Sprintf("%.1f", c.Scoring.IMDb)
		}
		for _, g := range c.Genres {
			if n := jwGenreNames[g.Short]; n != "" {
				m.Genres = append(m.Genres, n)
			}
		}
		p := strings.Replace(strings.Replace(c.PosterURL, "{profile}", "s332", 1), "{format}", "webp", 1)
		m.Poster = "https://images.justwatch.com" + p
		m.Background = BackdropURL(id, "")
		out = append(out, m)
	}
	return out, nil
}

// JWPopular is the daily popularity ranking of films ("MOVIE") or series ("SHOW"), newest ranking first.
func JWPopular(kind string, n int) ([]Meta, error) {
	key := fmt.Sprintf("pop|%s|%d", kind, n)
	jwMu.Lock()
	if e, ok := jwCache[key]; ok && time.Since(e.t) < 30*time.Minute {
		jwMu.Unlock()
		return append([]Meta(nil), e.items...), nil
	}
	jwMu.Unlock()
	q := fmt.Sprintf(`query { popularTitles(country: US, first: %d, filter: {objectTypes: [%s]}) { edges { node { objectType content(country: US, language: en) { title originalReleaseYear shortDescription posterUrl genres { shortName } externalIds { imdbId } scoring { imdbScore } } } } } }`, n, kind)
	items, err := jwPost(q)
	if err != nil || len(items) == 0 {
		return nil, fmt.Errorf("justwatch: no popular list (%v)", err)
	}
	jwMu.Lock()
	jwCache[key] = struct {
		t     time.Time
		items []Meta
	}{time.Now(), items}
	jwMu.Unlock()
	return append([]Meta(nil), items...), nil
}

// JWSearch finds films, series and anime matching the text (up to 60 results, best match first).
func JWSearch(text string) []Meta {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	key := "q|" + strings.ToLower(text)
	jwMu.Lock()
	if e, ok := jwCache[key]; ok && time.Since(e.t) < 30*time.Minute {
		jwMu.Unlock()
		return append([]Meta(nil), e.items...)
	}
	jwMu.Unlock()
	esc, _ := json.Marshal(text)
	q := fmt.Sprintf(`query { popularTitles(country: US, first: 60, filter: {searchQuery: %s}) { edges { node { objectType content(country: US, language: en) { title originalReleaseYear shortDescription posterUrl genres { shortName } externalIds { imdbId } scoring { imdbScore } } } } } }`, esc)
	items, err := jwPost(q)
	if err != nil {
		return nil
	}
	jwMu.Lock()
	jwCache[key] = struct {
		t     time.Time
		items []Meta
	}{time.Now(), items}
	jwMu.Unlock()
	return append([]Meta(nil), items...)
}
