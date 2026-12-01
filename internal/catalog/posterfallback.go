package catalog

// Posters for titles the main poster service has no art for. Other free services are asked in turn:
// IMDb, TVmaze (series, looked up by IMDb id) and the iTunes store (films, matched by title and year).

import (
	"encoding/json"
	"fmt"
	"movio/internal/util"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	fbMu     sync.Mutex
	fbCache  = map[string]string{}
	reMetaID = regexp.MustCompile(`/poster/[a-z]+/(tt\d+)/img`)
)

// FallbackPoster returns a poster image URL for an IMDb id from the secondary services, or "".
func fallbackPoster(posterURL string) string {
	m := reMetaID.FindStringSubmatch(posterURL)
	if m == nil {
		return ""
	}
	id := m[1]
	fbMu.Lock()
	if v, ok := fbCache[id]; ok {
		fbMu.Unlock()
		return v
	}
	fbMu.Unlock()
	res := lookupPoster(id)
	fbMu.Lock()
	fbCache[id] = res
	fbMu.Unlock()
	return res
}

func lookupPoster(id string) string {
	// IMDb's own search suggestions carry the poster of almost every title (queried by IMDb id)
	var sg struct {
		D []struct {
			ID string `json:"id"`
			I  struct {
				URL string `json:"imageUrl"`
			} `json:"i"`
		} `json:"d"`
	}
	if err := GetJSON("https://v2.sg.media-imdb.com/suggestion/t/"+id+".json", &sg, 24*time.Hour); err == nil {
		for _, d := range sg.D {
			if d.ID == id && d.I.URL != "" {
				return strings.Replace(d.I.URL, "._V1_.", "._V1_UX400_.", 1)
			}
		}
	}
	// series: TVmaze knows most shows by IMDb id
	var tv struct {
		Image struct {
			Medium   string `json:"medium"`
			Original string `json:"original"`
		} `json:"image"`
	}
	if err := GetJSON("https://api.tvmaze.com/lookup/shows?imdb="+id, &tv, 24*time.Hour); err == nil {
		if u := firstStr(tv.Image.Original, tv.Image.Medium); u != "" {
			return strings.Replace(u, "http://", "https://", 1)
		}
	}
	// films: find the title from the catalog, then match it in the iTunes store
	meta, err := GetMeta("movie", id)
	if err != nil || meta.Name == "" {
		if meta, err = GetMeta("series", id); err != nil || meta.Name == "" {
			return ""
		}
	}
	var it struct {
		Results []struct {
			Name    string `json:"trackName"`
			Art     string `json:"artworkUrl100"`
			Release string `json:"releaseDate"`
		} `json:"results"`
	}
	q := "https://itunes.apple.com/search?media=movie&entity=movie&limit=8&term=" + url.QueryEscape(meta.Name)
	if err := GetJSON(q, &it, 24*time.Hour); err != nil {
		return ""
	}
	yr := fmt.Sprint(meta.Year)
	if len(yr) > 4 {
		yr = yr[:4]
	}
	for _, r := range it.Results {
		if strings.EqualFold(strings.TrimSpace(r.Name), strings.TrimSpace(meta.Name)) && r.Art != "" && (yr == "" || strings.HasPrefix(r.Release, yr)) {
			return strings.Replace(r.Art, "100x100bb", "600x900bb", 1)
		}
	}
	return ""
}

func firstStr(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

var _ = json.Marshal

// HasPoster reports whether any poster source has art for the title (so search can list art-less entries last).
func HasPoster(id, catalogPoster string) bool {
	if catalogPoster != "" {
		return true
	}
	if !strings.HasPrefix(id, "tt") {
		return false
	}
	c := *util.HttpClient
	c.Timeout = 8 * time.Second
	req, _ := http.NewRequest("HEAD", "https://images.metahub.space/poster/small/"+id+"/img", nil)
	req.Header.Set("User-Agent", util.UserAgent)
	if r, err := c.Do(req); err == nil {
		r.Body.Close()
		if r.StatusCode == 200 {
			return true
		}
	}
	return fallbackPoster("/poster/small/"+id+"/img") != ""
}
