// Package catalog fetches titles and images (Cinemeta, posters) and stores the user data (watchlist, progress, profiles).
package catalog

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // poster/backdrop CDN serves WebP
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"movio/internal/util"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const Cine = "https://v3-cinemeta.strem.io"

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
	TMDB        string   `json:"-"` // TMDB id when the list it came from already knew it
	Detailed    bool     `json:"-"` // search result already filled in with full details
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

type flight struct {
	done chan struct{}
	b    []byte
	err  error
}

var flights = map[string]*flight{}

func GetJSON(u string, v any, ttl time.Duration) error {
	jmu.Lock()
	c, ok := jcache[u]
	jmu.Unlock()
	if ok && time.Since(c.t) < ttl {
		return json.Unmarshal(c.b, v)
	}
	if b, fresh := diskGet(u, ttl); b != nil { // saved copy from an earlier run: the home screen fills at once
		if !fresh {
			go refreshDisk(u, ttl)
		}
		if json.Unmarshal(b, v) == nil {
			jmu.Lock()
			jcache[u] = cached{time.Now(), b}
			jmu.Unlock()
			return nil
		}
	}
	jmu.Lock()
	if f, ok := flights[u]; ok { // the same request is already on its way: wait for it instead of sending another
		jmu.Unlock()
		<-f.done
		if f.err != nil {
			return f.err
		}
		return json.Unmarshal(f.b, v)
	}
	f := &flight{done: make(chan struct{})}
	flights[u] = f
	jmu.Unlock()
	f.b, f.err = fetchBytes(u)
	jmu.Lock()
	delete(flights, u)
	if f.err == nil {
		if len(jcache) > 150 {
			jcache = map[string]cached{}
		}
		jcache[u] = cached{time.Now(), f.b}
		diskPut(u, f.b)
	}
	jmu.Unlock()
	close(f.done)
	if f.err != nil {
		return f.err
	}
	return json.Unmarshal(f.b, v)
}

func fetchBytes(u string) ([]byte, error) {
	util.NetAcquire()
	defer util.NetRelease()
	c2 := *util.HttpClient
	c2.Timeout = 15 * time.Second
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", util.UserAgent)
	r, err := c2.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return io.ReadAll(io.LimitReader(r.Body, 16<<20))
}

type metasResp struct {
	Metas []Meta `json:"metas"`
}

func Catalog(typ, cat string, extra map[string]string) ([]Meta, error) {
	path := fmt.Sprintf("%s/catalog/%s/%s", Cine, typ, cat)
	if len(extra) > 0 {
		var parts []string
		for k, v := range extra {
			parts = append(parts, k+"="+url.PathEscape(v))
		}
		sort.Strings(parts)
		path += "/" + strings.Join(parts, "&")
	}
	var r metasResp
	if err := GetJSON(path+".json", &r, 10*time.Minute); err != nil {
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
	err := GetJSON(fmt.Sprintf("%s/meta/%s/%s.json", Cine, typ, url.PathEscape(id)), &r, 30*time.Minute)
	r.Meta.Type = typ
	return r.Meta, err
}

// ---- images: small posters, bounded in-memory cache ----
type imgEntry struct {
	img     image.Image
	loading bool
	fails   int
	failAt  time.Time
}

var (
	bigOrder []string
	imu      sync.Mutex
	icache   = map[string]*imgEntry{}
	iorder   []string
	sem      = make(chan struct{}, 6)
)

func PosterURL(id, fallback string) string {
	if strings.HasPrefix(id, "tt") {
		u := "https://images.metahub.space/poster/small/" + id + "/img"
		if fallback != "" {
			imu.Lock()
			posterFallback[u] = fallback
			imu.Unlock()
		}
		return u
	}
	return fallback
}

// posterFallback maps a metahub poster URL to the catalog's own poster, used when metahub has no art for the title.
var posterFallback = map[string]string{}

// ThumbURL is the small backdrop used for the hero picker thumbnails.
func ThumbURL(id, fallback string) string {
	if strings.HasPrefix(id, "tt") {
		return "https://images.metahub.space/background/small/" + id + "/img"
	}
	return fallback
}

func BackdropURL(id, fallback string) string {
	if strings.HasPrefix(id, "tt") {
		return "https://images.metahub.space/background/large/" + id + "/img" // full-quality 16:9 (the "medium" one is a 21 KB webp that looks soft when stretched)
	}
	return fallback
}

// IsBigImage says whether u is a full-size banner picture (kept only a few at a time).
func IsBigImage(u string) bool {
	return strings.Contains(u, "/background/large/") || strings.Contains(u, "image.tmdb.org/t/p/original")
}

// Image returns a decoded image if cached, else starts a background load (redraw is called when ready).
func Image(u string, redraw func()) image.Image {
	maxW := 300
	big := false
	switch {
	case IsBigImage(u):
		maxW, big = 1920, true
	case strings.Contains(u, "image.tmdb.org/t/p/w500"):
		maxW = 600
	case strings.Contains(u, "image.tmdb.org/t/p/w780"):
		maxW = 800
	case strings.Contains(u, "/background/"):
		maxW = 640
	case strings.Contains(u, "/logo/"):
		maxW = 520
	}
	if u == "" {
		return nil
	}
	imu.Lock()
	if e := icache[u]; e != nil {
		img := e.img
		// a failed download is retried (a few times, with a growing pause) instead of staying blank forever
		if img == nil && !e.loading && e.fails > 0 && e.fails < 5 && time.Since(e.failAt) > time.Duration(e.fails)*3*time.Second {
			e.loading = true
			imu.Unlock()
			go loadImage(u, e, maxW, redraw)
			return nil
		}
		imu.Unlock()
		return img
	}
	e := &imgEntry{loading: true}
	icache[u] = e
	iorder = append(iorder, u)
	if big { // full-size backdrops are ~8 MB decoded: keep only the 4 most recent
		bigOrder = append(bigOrder, u)
		if len(bigOrder) > 4 {
			delete(icache, bigOrder[0])
			bigOrder = bigOrder[1:]
		}
	}
	if len(iorder) > 260 {
		delete(icache, iorder[0])
		iorder = iorder[1:]
	}
	imu.Unlock()
	go loadImage(u, e, maxW, redraw)
	return nil
}

func loadImage(u string, e *imgEntry, maxW int, redraw func()) {
	fail := func(why string) {
		util.Dbg("image " + why + ": " + u)
		imu.Lock()
		e.loading, e.fails, e.failAt = false, e.fails+1, time.Now()
		imu.Unlock()
		time.AfterFunc(time.Duration(e.fails)*3*time.Second+200*time.Millisecond, redraw) // wake the UI to retry
	}
	sem <- struct{}{}
	defer func() { <-sem }()
	c := *util.HttpClient
	c.Timeout = 15 * time.Second
	get := func(x string) (*http.Response, error) {
		req, _ := http.NewRequest("GET", x, nil)
		req.Header.Set("User-Agent", util.UserAgent)
		return c.Do(req)
	}
	r, err := get(u)
	if err == nil && r.StatusCode == 404 {
		imu.Lock()
		fb := posterFallback[u]
		imu.Unlock()
		if fb == "" {
			fb = fallbackPoster(u) // other free poster sources (TVmaze, iTunes)
		}
		if fb != "" { // metahub has no art for this title: use the catalog's own poster
			r.Body.Close()
			r, err = get(fb)
		}
	}
	if err != nil {
		fail(err.Error())
		return
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		fail(fmt.Sprint("HTTP ", r.StatusCode))
		return
	}
	img, _, err := image.Decode(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		fail("decode " + err.Error())
		return
	}
	img = shrink(img, maxW)
	if strings.Contains(u, "/logo/") {
		img = whiten(img)
	}
	imu.Lock()
	e.img, e.loading = img, false
	imu.Unlock()
	redraw()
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

// whiten makes DARK title-logo art readable on dark backdrops: if the logo's alpha-weighted luminance is
// low it becomes a cream silhouette (alpha kept); light logos are left untouched.
func whiten(img image.Image) image.Image {
	b := img.Bounds()
	var sum, wsum float64
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			r, g, bl, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}
			lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / float64(a) // 0..1 (un-premultiplied)
			sum += lum * float64(a)
			wsum += float64(a)
		}
	}
	if wsum == 0 || sum/wsum > 0.40 {
		return img
	}
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			out.SetNRGBA(x, y, color.NRGBA{0xf2, 0xef, 0xe9, uint8(a >> 8)})
		}
	}
	return out
}

// ---- disk copy of catalog and title answers, so the app starts with content instead of an empty screen ----

func diskPath(u string) string {
	h := sha1.Sum([]byte(u))
	dir := filepath.Join(util.DataDir(), "cache")
	os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, hex.EncodeToString(h[:8])+".json")
}

func diskable(u string) bool {
	return strings.HasPrefix(u, Cine+"/") && !strings.Contains(u, "search=")
}

// diskGet returns the saved answer, and whether it is still fresh. Answers up to a day old are served even
// when stale (and refreshed in the background).
func diskGet(u string, ttl time.Duration) ([]byte, bool) {
	if !diskable(u) || ttl <= 0 {
		return nil, false
	}
	p := diskPath(u)
	fi, err := os.Stat(p)
	if err != nil || time.Since(fi.ModTime()) > 24*time.Hour {
		return nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return b, time.Since(fi.ModTime()) < ttl
}

func diskPut(u string, b []byte) {
	if diskable(u) {
		os.WriteFile(diskPath(u), b, 0o644)
	}
}

func refreshDisk(u string, ttl time.Duration) {
	if b, err := fetchBytes(u); err == nil {
		diskPut(u, b)
	}
}
