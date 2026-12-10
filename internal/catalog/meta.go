// Package catalog fetches titles and images (Cinemeta, posters) and stores the user data (watchlist, progress, profiles).
package catalog

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // poster/backdrop CDN serves WebP
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"movio/internal/util"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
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
		if len(jcache) > 600 {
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
	sem      = make(chan struct{}, 8)
	bigSem   = make(chan struct{}, 3) // banners get their own lane so a page of posters never holds them up
)

// PosterURL is the picture for a poster card. TMDB's own poster (what Euthopiar shows) is sharper than metahub's
// "small" one (a 23 KB webp), so it wins whenever the catalog knows it; otherwise metahub's "medium" JPEG is used.
func PosterURL(id, fallback string) string {
	if strings.Contains(fallback, "image.tmdb.org/t/p/") {
		return fallback
	}
	if strings.HasPrefix(id, "tt") {
		u := "https://images.metahub.space/poster/medium/" + id + "/img"
		if fallback != "" {
			imu.Lock()
			posterFallback[u] = fallback
			imu.Unlock()
		}
		return u
	}
	return fallback
}

// PosterHD is the picture for the big poster cards: TMDB's w780 poster (what Euthopiar shows), or metahub's large JPEG
// when the catalog has no TMDB poster. Small uses (search rows, hero thumbnails) stay on PosterURL.
func PosterHD(id, fallback string) string {
	if strings.Contains(fallback, "image.tmdb.org/t/p/") {
		if i := strings.Index(fallback, "/t/p/w"); i >= 0 {
			if j := strings.Index(fallback[i+6:], "/"); j > 0 {
				return fallback[:i] + "/t/p/w780" + fallback[i+6+j:]
			}
		}
		return fallback
	}
	if strings.HasPrefix(id, "tt") {
		u := "https://images.metahub.space/poster/large/" + id + "/img"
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

func maxWFor(u string) int {
	if runtime.GOOS == "android" { // a phone screen shows a poster at about 410 px: smaller textures mean less memory, upload and GPU bandwidth per frame
		switch {
		case IsBigImage(u):
			return 1080
		case strings.Contains(u, "/logo/"):
			return 400
		case strings.Contains(u, "/background/"):
			return 640
		}
		return 480
	}
	switch {
	case IsBigImage(u):
		return 1920
	case strings.Contains(u, "image.tmdb.org/t/p/w500"):
		return 600
	case strings.Contains(u, "image.tmdb.org/t/p/w780"), strings.Contains(u, "/poster/large/"):
		return 720 // sharp on the biggest cards without holding a full 780 px bitmap for every poster in memory
	case strings.Contains(u, "/poster/medium/"):
		return 500
	case strings.Contains(u, "/background/"):
		return 640
	case strings.Contains(u, "/logo/"):
		return 520
	}
	return 300
}

// Prefetch saves a picture to the disk cache without keeping it in memory, so opening the title later is instant.
func Prefetch(u string) {
	if u == "" {
		return
	}
	if _, err := os.Stat(imgPath(u)); err == nil {
		return
	}
	loadImage(u, &imgEntry{loading: true}, maxWFor(u), func() {})
}

// Image returns a decoded image if cached, else starts a background load (redraw is called when ready).
func Image(u string, redraw func()) image.Image {
	maxW := maxWFor(u)
	big := IsBigImage(u)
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
	if big { // full-size backdrops are ~8 MB decoded: keep only the 10 most recent
		bigOrder = append(bigOrder, u)
		if len(bigOrder) > 10 {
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
	if img := imgDiskGet(u); img != nil { // seen before: no network, no big decode
		imu.Lock()
		e.img, e.loading = img, false
		imu.Unlock()
		redraw()
		return
	}
	lane := sem
	if IsBigImage(u) {
		lane = bigSem
	}
	lane <- struct{}{}
	defer func() { <-lane }()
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
	img = toRGBA(img) // converted here, off the UI thread: Gio would do it on the first frame that shows it
	imu.Lock()
	e.img, e.loading = img, false
	imu.Unlock()
	redraw()
	imgDiskPut(u, img)
}

// ---- disk copy of the finished pictures (already shrunk): a title seen once never downloads again ----

const imgCacheMax = 500 << 20

// cacheSalt keeps the phone's smaller pictures apart from any larger ones saved earlier.
var cacheSalt = func() string {
	if runtime.GOOS == "android" {
		return "|a1"
	}
	return ""
}()

func imgPath(u string) string {
	h := sha1.Sum([]byte(u + cacheSalt))
	return filepath.Join(util.DataDir(), "imgcache", hex.EncodeToString(h[:10])+".img")
}

func imgDiskGet(u string) image.Image {
	f, err := os.Open(imgPath(u))
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return toRGBA(img)
}

var pruneOnce sync.Once

func imgDiskPut(u string, img image.Image) {
	p := imgPath(u)
	os.MkdirAll(filepath.Dir(p), 0o755)
	var buf bytes.Buffer
	if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
		jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92})
	} else {
		png.Encode(&buf, img)
	}
	if buf.Len() == 0 {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, buf.Bytes(), 0o644) == nil {
		os.Rename(tmp, p)
	}
	pruneOnce.Do(func() { go pruneImgCache() })
}

// pruneImgCache keeps the picture folder under imgCacheMax, dropping the oldest files first (once per run).
func pruneImgCache() {
	dir := filepath.Dir(imgPath(""))
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fe struct {
		p  string
		t  time.Time
		sz int64
	}
	var fs []fe
	var total int64
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && !e.IsDir() {
			fs = append(fs, fe{filepath.Join(dir, e.Name()), fi.ModTime(), fi.Size()})
			total += fi.Size()
		}
	}
	if total <= imgCacheMax {
		return
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].t.Before(fs[j].t) })
	for _, f := range fs {
		if total <= imgCacheMax*8/10 {
			break
		}
		if os.Remove(f.p) == nil {
			total -= f.sz
		}
	}
}

// toRGBA turns any decoded picture (JPEGs come out as YCbCr) into the pixel layout the GPU upload wants.
func toRGBA(img image.Image) image.Image {
	if _, ok := img.(*image.RGBA); ok {
		return img
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Draw(dst, dst.Bounds(), img, b.Min, xdraw.Src)
	return dst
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
	return (strings.HasPrefix(u, Cine+"/") || strings.HasPrefix(u, tmdbProxy+"/")) && !strings.Contains(u, "search=") && !strings.Contains(u, "query=")
}

// diskGet returns the saved answer, and whether it is still fresh. Answers up to a day (a week for slow-changing ones) old are served even
// when stale (and refreshed in the background).
func diskGet(u string, ttl time.Duration) ([]byte, bool) {
	if !diskable(u) || ttl <= 0 {
		return nil, false
	}
	p := diskPath(u)
	fi, err := os.Stat(p)
	keep := 24 * time.Hour
	if ttl >= 6*time.Hour { // ids, galleries, episode lists hardly change: a week-old copy is still right
		keep = 7 * 24 * time.Hour
	}
	if err != nil || time.Since(fi.ModTime()) > keep {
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
