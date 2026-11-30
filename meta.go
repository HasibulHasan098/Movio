package main

import (
	"encoding/json"
	"fmt"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const cine = "https://v3-cinemeta.strem.io"

type Meta struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	Year        string   `json:"year"`
	ReleaseInfo string   `json:"releaseInfo"`
	Rating      string   `json:"imdbRating"`
	Poster      string   `json:"poster"`
	Background  string   `json:"background"`
	Description string   `json:"description"`
	Genres      []string `json:"genres"`
	Runtime     string   `json:"runtime"`
	Cast        []string `json:"cast"`
	Videos      []Video  `json:"videos"`
	Logo        string   `json:"logo"`
	Director    []string `json:"director"`
	IMDbID      string   `json:"imdb_id"`
	Trailers    []struct {
		Source string `json:"source"`
	} `json:"trailers"`
	TrailerStreams []struct {
		YtID string `json:"ytId"`
	} `json:"trailerStreams"`
}

func (m Meta) TrailerID() string {
	if len(m.Trailers) > 0 && m.Trailers[0].Source != "" {
		return m.Trailers[0].Source
	}
	if len(m.TrailerStreams) > 0 {
		return m.TrailerStreams[0].YtID
	}
	return ""
}

type Video struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Name     string `json:"name"`
	Season   int    `json:"season"`
	Episode  int    `json:"episode"`
	Thumb    string `json:"thumbnail"`
	Overview string `json:"overview"`
}

func (m Meta) YearStr() string {
	if m.Year != "" {
		return m.Year
	}
	return m.ReleaseInfo
}
func (m Meta) Mini() Mini {
	return Mini{ID: m.ID, Type: m.Type, Name: m.Name, Year: m.YearStr(), Rating: m.Rating}
}

type cached struct {
	t time.Time
	b []byte
}

var (
	jmu    sync.Mutex
	jcache = map[string]cached{}
)

func getJSON(u string, v any, ttl time.Duration) error {
	jmu.Lock()
	c, ok := jcache[u]
	jmu.Unlock()
	if ok && time.Since(c.t) < ttl {
		return json.Unmarshal(c.b, v)
	}
	c2 := *httpClient
	c2.Timeout = 15 * time.Second
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", userAgent)
	r, err := c2.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		return err
	}
	jmu.Lock()
	if len(jcache) > 150 {
		jcache = map[string]cached{}
	}
	jcache[u] = cached{time.Now(), b}
	jmu.Unlock()
	return json.Unmarshal(b, v)
}

type metasResp struct {
	Metas []Meta `json:"metas"`
}

func Catalog(typ, cat string, extra map[string]string) ([]Meta, error) {
	path := fmt.Sprintf("%s/catalog/%s/%s", cine, typ, cat)
	if len(extra) > 0 {
		var parts []string
		for k, v := range extra {
			parts = append(parts, k+"="+url.PathEscape(v))
		}
		sort.Strings(parts)
		path += "/" + strings.Join(parts, "&")
	}
	var r metasResp
	if err := getJSON(path+".json", &r, 10*time.Minute); err != nil {
		return nil, err
	}
	for i := range r.Metas {
		r.Metas[i].Type = typ
	}
	return r.Metas, nil
}

func Search(typ, q string) []Meta {
	m, _ := Catalog(typ, "top", map[string]string{"search": q})
	return m
}

func GetMeta(typ, id string) (Meta, error) {
	var r struct {
		Meta Meta `json:"meta"`
	}
	err := getJSON(fmt.Sprintf("%s/meta/%s/%s.json", cine, typ, url.PathEscape(id)), &r, 30*time.Minute)
	r.Meta.Type = typ
	return r.Meta, err
}

// ---- images: small posters, bounded in-memory cache ----
type imgEntry struct {
	img image.Image
}

var (
	imu    sync.Mutex
	icache = map[string]*imgEntry{}
	iorder []string
	sem    = make(chan struct{}, 6)
)

func PosterURL(id, fallback string) string {
	if strings.HasPrefix(id, "tt") {
		return "https://images.metahub.space/poster/small/" + id + "/img"
	}
	return fallback
}

func BackdropURL(id, fallback string) string {
	if strings.HasPrefix(id, "tt") {
		return "https://images.metahub.space/background/medium/" + id + "/img"
	}
	return fallback
}

// Image returns a decoded image if cached, else starts a background load (redraw is called when ready).
func Image(u string, redraw func()) image.Image {
	maxW := 300
	if strings.Contains(u, "/background/") {
		maxW = 1100
	}
	if u == "" {
		return nil
	}
	imu.Lock()
	if e := icache[u]; e != nil {
		img := e.img
		imu.Unlock()
		return img
	}
	e := &imgEntry{}
	icache[u] = e
	iorder = append(iorder, u)
	if len(iorder) > 260 {
		delete(icache, iorder[0])
		iorder = iorder[1:]
	}
	imu.Unlock()
	go func() {
		sem <- struct{}{}
		defer func() { <-sem }()
		c := *httpClient
		c.Timeout = 15 * time.Second
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("User-Agent", userAgent)
		r, err := c.Do(req)
		if err != nil {
			return
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return
		}
		if img, _, err := image.Decode(io.LimitReader(r.Body, 8<<20)); err == nil {
			img = shrink(img, maxW)
			imu.Lock()
			e.img = img
			imu.Unlock()
			redraw()
		}
	}()
	return nil
}

// shrink downsamples big images so decoded bitmaps stay small in RAM.
func shrink(img image.Image, maxW int) image.Image {
	b := img.Bounds()
	if b.Dx() <= maxW {
		return img
	}
	h := b.Dy() * maxW / b.Dx()
	dst := image.NewRGBA(image.Rect(0, 0, maxW, h))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}
