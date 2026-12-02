package catalog

// Photos of cast and crew. The catalog only lists names, so a photo is looked up on IMDb's search suggestions
// (free, no key): the first person whose name matches and who has a picture.

import (
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	phMu    sync.Mutex
	phCache = map[string]string{}
)

// PersonPhoto returns a picture URL for a person's name, or "" when there is none. It blocks on the network the
// first time (callers run it off the UI thread); answers are cached.
func PersonPhoto(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	key := strings.ToLower(name)
	phMu.Lock()
	if v, ok := phCache[key]; ok {
		phMu.Unlock()
		return v
	}
	phMu.Unlock()
	var r struct {
		D []struct {
			ID string `json:"id"`
			L  string `json:"l"`
			I  struct {
				URL string `json:"imageUrl"`
			} `json:"i"`
		} `json:"d"`
	}
	res := ""
	first := string([]rune(key)[:1])
	if first >= "a" && first <= "z" || first >= "0" && first <= "9" {
		if err := GetJSON("https://v2.sg.media-imdb.com/suggestion/"+first+"/"+url.PathEscape(name)+".json", &r, 24*time.Hour); err == nil {
			for _, d := range r.D {
				if strings.HasPrefix(d.ID, "nm") && d.I.URL != "" && strings.EqualFold(strings.TrimSpace(d.L), name) {
					res = d.I.URL
					break
				}
			}
		}
	}
	if res != "" {
		res = strings.Replace(res, "._V1_.", "._V1_UX300_.", 1)
	}
	phMu.Lock()
	phCache[key] = res
	phMu.Unlock()
	return res
}
