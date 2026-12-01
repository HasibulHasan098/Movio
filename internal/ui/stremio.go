package ui

import (
	"fmt"
	"movio/internal/catalog"
	"movio/internal/proxy"
	"movio/internal/sources"
	"movio/internal/util"
	"regexp"
	"strings"
	"time"
)

var seedRe2 = regexp.MustCompile(`👤\s*(\d+)`)

func FetchStremio(ad catalog.Addon, typ, vid string) []*sources.Src {
	base := strings.TrimSuffix(strings.TrimSpace(ad.URL), "/")
	base = strings.TrimSuffix(base, "/manifest.json")
	var r struct {
		Streams []struct {
			Name     string   `json:"name"`
			Title    string   `json:"title"`
			URL      string   `json:"url"`
			InfoHash string   `json:"infoHash"`
			FileIdx  *int     `json:"fileIdx"`
			Sources  []string `json:"sources"`
		} `json:"streams"`
	}
	if err := catalog.GetJSON(fmt.Sprintf("%s/stream/%s/%s.json", base, typ, vid), &r, 5*time.Minute); err != nil {
		return nil
	}
	var out []*sources.Src
	for _, s := range r.Streams {
		if s.URL == "" && s.InfoHash == "" {
			continue
		}
		x := &sources.Src{Name: util.FirstNonEmpty(s.Name, ad.Name), Title: util.FirstNonEmpty(s.Title, s.Name), Key: s.URL, Source: ad.Name, URL: s.URL}
		if s.InfoHash != "" {
			x.Torrent, x.InfoHash, x.FileIdx = true, strings.ToLower(s.InfoHash), s.FileIdx
			x.Key = "magnet:?xt=urn:btih:" + x.InfoHash
			x.Magnet = x.Key
			x.URL = ""
		}
		if m := sources.QRe.FindString(s.Name + " " + s.Title); m != "" {
			x.Quality = strings.ToUpper(m)
		}
		if m := seedRe2.FindStringSubmatch(s.Title); m != nil {
			x.Seeders = sources.Atoi(m[1])
		}
		x.Hls = proxy.M3uURLRe.MatchString(s.URL)
		out = append(out, x)
	}
	return out
}
