package sources

import (
	"encoding/json"
	"errors"
	"fmt"
	"movio/internal/catalog"
	"movio/internal/proxy"
	"movio/internal/util"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var hashRe = regexp.MustCompile(`(?i)^([a-z0-9]{32}|[a-f0-9]{40}|[a-f0-9]{64})$`)

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return fmt.Sprint(x)
	}
	return fmt.Sprint(v)
}

func asNum(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		var f float64
		if _, err := fmt.Sscan(x, &f); err == nil {
			return f, true
		}
	}
	return 0, false
}

var resRe = regexp.MustCompile(`(?i)\b(4k|2160p?|1440p?|2k|1080p?|720p?|480p?|360p?)\b`)

// normalizeStream mirrors the adapter's normalizeStream (proxy HTTP streams, build magnets for torrents).
func normalizeStream(raw map[string]any, sc nuvioScraper, repo string, s, e string) *Src {
	rawURL := asString(raw["url"])
	hdr, _ := raw["headers"].(map[string]any)
	headers := proxy.SafeHeaders(hdr)
	hash := asString(firstAny(raw["infoHash"], raw["hash"]))
	x := &Src{Name: util.FirstNonEmpty(asString(firstAny(raw["name"], raw["provider"])), util.FirstNonEmpty(sc.Name, sc.ID)), Source: providerLabel(sc.ID, util.FirstNonEmpty(sc.Name, sc.ID)), Repo: repo, Key: rawURL, Headers: headers}
	title := asString(firstAny(raw["title"], raw["name"]))
	var detail []string
	for _, k := range []string{"title", "quality", "size"} {
		if v := asString(raw[k]); v != "" {
			detail = append(detail, v)
		}
	}
	x.Title = strings.Join(detail, " • ")
	if x.Title == "" {
		x.Title = util.FirstNonEmpty(sc.Name, sc.ID) + " stream"
	}
	x.Filename = asString(raw["filename"])
	x.Description = asString(raw["description"])
	_ = title
	if strings.HasPrefix(strings.ToLower(rawURL), "magnet:") || hashRe.MatchString(hash) {
		x.Torrent = true
		if strings.HasPrefix(strings.ToLower(rawURL), "magnet:") {
			x.Magnet = rawURL
			if m := regexp.MustCompile(`(?i)btih:([a-z0-9]+)`).FindStringSubmatch(rawURL); m != nil {
				x.InfoHash = strings.ToLower(m[1])
			}
		} else {
			x.InfoHash = strings.ToLower(hash)
			x.Magnet = "magnet:?xt=urn:btih:" + x.InfoHash
		}
		if idx, ok := asNum(firstAny(raw["fileIdx"], raw["index"])); ok && idx >= 0 {
			i := int(idx)
			x.FileIdx = &i
		}
	} else {
		x.URL = proxy.StoreProxy(rawURL, headers)
	}
	resText := asString(raw["title"]) + " " + asString(raw["quality"]) + " " + asString(raw["resolution"])
	x.Quality = util.FirstNonEmpty(asString(firstAny(raw["resolutionLabel"], raw["resolution"], raw["quality"])), func() string {
		if m := resRe.FindStringSubmatch(resText); m != nil {
			return strings.ToUpper(m[1])
		}
		return ""
	}())
	if n, ok := asNum(firstAny(raw["seeders"], raw["seeds"])); ok {
		x.Seeders = int(n)
	}
	typ := strings.ToLower(asString(firstAny(raw["type"], raw["format"])))
	x.Hls = proxy.M3uURLRe.MatchString(rawURL) || strings.Contains(typ, "hls") || strings.Contains(typ, "mpegurl")
	if subs, ok := raw["subtitles"].([]any); ok {
		for _, sv := range subs {
			if sm, ok := sv.(map[string]any); ok && asString(sm["url"]) != "" {
				lang := util.FirstNonEmpty(asString(firstAny(sm["language"], sm["lang"], sm["name"])), "Unknown")
				x.Subs = append(x.Subs, SubTrack{URL: proxy.StoreProxy(asString(sm["url"]), proxy.SafeHeaders(hdr)), Lang: lang})
			}
		}
	}
	return x
}

func firstAny(vs ...any) any {
	for _, v := range vs {
		if asString(v) != "" {
			return v
		}
	}
	return nil
}

type SubTrack struct{ URL, Lang string }

func tmdbIDFor(typ, imdb string) (string, error) {
	var r struct {
		Meta struct {
			MovieDB json.Number `json:"moviedb_id"`
			TMDB    json.Number `json:"tmdb_id"`
		} `json:"meta"`
	}
	if err := catalog.GetJSON(fmt.Sprintf("%s/meta/%s/%s.json", catalog.Cine, typ, url.PathEscape(imdb)), &r, 30*time.Minute); err != nil {
		return "", err
	}
	id := util.FirstNonEmpty(r.Meta.MovieDB.String(), r.Meta.TMDB.String())
	if id == "" || id == "0" {
		return "", errors.New("No TMDB ID for this title")
	}
	return id, nil
}

// providerLabel is the name shown for a provider. Freekz is the one that really talks to MovieBox's own API, so it
// is shown as MovieBox (the separate "MovieBox" provider, which only returns an ad, stays blocked).
func providerLabel(id, name string) string {
	if strings.EqualFold(id, "freekz") {
		return "MovieBox"
	}
	return name
}
