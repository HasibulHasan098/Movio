package catalog

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"sync"
	"time"
)

// Art is the banner picture and the title logo for a film or series, taken from TMDB's image gallery (the same
// pictures big streaming sites use). Both are empty until they are known; callers fall back to the catalog's own art.
type Art struct{ Backdrop, Small, Logo string }

// tmdbProxy is a public TMDB mirror that needs no key.
const tmdbProxy = "https://db.wecollege.net/3"

type artEntry struct {
	art  Art
	done bool
}

var (
	artMu sync.Mutex
	arts  = map[string]*artEntry{}
)

// ArtFor never blocks: it returns what is known now and fetches the rest in the background (redraw is called then).
func ArtFor(id, typ, tmdb string, redraw func()) Art {
	if len(id) < 3 || id[:2] != "tt" {
		return Art{}
	}
	artMu.Lock()
	e := arts[id]
	if e != nil {
		a := e.art
		artMu.Unlock()
		return a
	}
	e = &artEntry{}
	arts[id] = e
	artMu.Unlock()
	go func() {
		a := fetchArt(id, typ, tmdb)
		artMu.Lock()
		e.art, e.done = a, true
		artMu.Unlock()
		redraw()
	}()
	return Art{}
}

// ArtNow is ArtFor that waits for the answer (for background warm-ups).
func ArtNow(id, typ, tmdb string) Art {
	artMu.Lock()
	e := arts[id]
	if e != nil && e.done {
		a := e.art
		artMu.Unlock()
		return a
	}
	artMu.Unlock()
	a := fetchArt(id, typ, tmdb)
	artMu.Lock()
	arts[id] = &artEntry{art: a, done: true}
	artMu.Unlock()
	return a
}

func fetchArt(id, typ, known string) Art {
	tid := known
	if tid == "" {
		tid = TMDBIDOf(id, typ)
	}
	if tid == "" {
		return Art{}
	}
	return fetchArtTMDB(tid, typ)
}

func cinemetaTMDB(id, typ string) string {
	var r struct {
		Meta struct {
			MovieDB json.Number `json:"moviedb_id"`
			TMDB    json.Number `json:"tmdb_id"`
		} `json:"meta"`
	}
	if err := GetJSON(fmt.Sprintf("%s/meta/%s/%s.json", Cine, typ, url.PathEscape(id)), &r, 6*time.Hour); err != nil {
		return ""
	}
	tid := r.Meta.MovieDB.String()
	if tid == "" || tid == "0" {
		tid = r.Meta.TMDB.String()
	}
	if tid == "0" {
		tid = ""
	}
	return tid
}

func fetchArtTMDB(tid, typ string) Art {
	kind := "movie"
	if typ == "series" {
		kind = "tv"
	}
	var im struct {
		Backdrops []tmdbImg `json:"backdrops"`
		Logos     []tmdbImg `json:"logos"`
	}
	if err := GetJSON(fmt.Sprintf("%s/%s/%s/images?include_image_language=en,null", tmdbProxy, kind, tid), &im, 6*time.Hour); err != nil {
		return Art{}
	}
	var out Art
	// banner: a picture without text on it, wide enough to be sharp, best rated first
	bs := append([]tmdbImg(nil), im.Backdrops...)
	sort.SliceStable(bs, func(i, j int) bool {
		si, sj := bs[i].score(), bs[j].score()
		return si > sj
	})
	if len(bs) > 0 {
		out.Backdrop = "https://image.tmdb.org/t/p/original" + bs[0].Path
		out.Small = "https://image.tmdb.org/t/p/w780" + bs[0].Path
	}
	ls := append([]tmdbImg(nil), im.Logos...)
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].score() > ls[j].score() })
	for _, l := range ls {
		if l.Lang == "en" {
			out.Logo = "https://image.tmdb.org/t/p/w500" + l.Path
			break
		}
	}
	return out
}

type tmdbImg struct {
	Path  string  `json:"file_path"`
	Lang  string  `json:"iso_639_1"`
	W     int     `json:"width"`
	Votes float64 `json:"vote_average"`
}

func (t tmdbImg) score() float64 {
	s := t.Votes
	if t.Lang == "" && t.W >= 1920 { // textless and sharp
		s += 100
	} else if t.W >= 1920 {
		s += 20
	}
	return s
}
