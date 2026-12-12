package ui

import (
	"fmt"
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"image/png"
	"movio/internal/catalog"
	"movio/internal/mpv"
	"movio/internal/p2p"
	"movio/internal/sources"
	"movio/internal/util"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (a *App) inv() {
	if a.w != nil {
		a.w.Invalidate()
	}
}

// runShot renders the current route off-screen to a PNG (used to verify the UI without a visible window).
func runShot(a *App, out string) {
	if os.Getenv("MOVIO_SHOTUPD") != "" { // dev: show the update card
		a.upd.stage, a.upd.tag = 1, "1.0.1"
	}
	W, H := 1280, 800
	if v, _ := strconv.Atoi(os.Getenv("MOVIO_SHOTW")); v > 0 {
		W = v
	}
	if v, _ := strconv.Atoi(os.Getenv("MOVIO_SHOTH")); v > 0 {
		H = v
	}
	wait, _ := strconv.Atoi(os.Getenv("MOVIO_SHOTWAIT"))
	if wait == 0 {
		wait = 12
	}
	w, err := headless.NewWindow(W, H)
	if err != nil {
		util.Dbg("headless: " + err.Error())
		os.Exit(1)
	}
	a.enter(a.cur)
	if a.cur.kind == "watch" && a.pl != nil {
		pl := a.pl
		pl.p = &mpv.Player{}
		pl.started = true
		pl.title = "Interstellar"
		pl.dur, pl.pos = 6000, 1800
		pl.status = ""
		pl.core = &coreState{failed: map[string]bool{}, pref: 1080, curID: "s1", frameAt: time.Now()}
		pl.panel = os.Getenv("MOVIO_PANEL")
		pl.streams = []*sources.Src{{Name: "DesiFlix", Title: "Interstellar (2014) · 1080p · BluRay · HEVC x265 · 2.9 GB", Quality: "1080P", Seeders: 0, ID: "s1", Source: "DesiFlix", URL: "http://x", Probed: true, OK: true, Health: "EXCELLENT", MS: 85, MatchAccepted: true}, {Name: "CTGMovies", Title: "Interstellar (2014) · 720p · WEB-DL · H.264 · 1.4 GB", Quality: "720P", ID: "s2", Source: "CTGMovies", URL: "http://x", Probed: true, OK: true, Health: "POOR", MS: 520, MatchAccepted: true}}
	}
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Constraints: layout.Exact(image.Pt(W, H)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source()}
		a.layoutApp(gtx)
		router.Frame(&ops)
		w.Frame(&ops)
	}
	click := func(x, y float32) {
		p := f32.Pt(x, y)
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
		frame()
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
		frame()
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame()
		frame()
	}
	end := time.Now().Add(time.Duration(wait) * time.Second)
	for time.Now().Before(end) {
		frame()
		time.Sleep(400 * time.Millisecond)
	}
	if sy, _ := strconv.Atoi(os.Getenv("MOVIO_SCROLL")); sy > 0 {
		a.page.Position.First = sy
		frame()
		frame()
	}
	for _, c := range strings.Split(os.Getenv("MOVIO_CLICK"), ";") {
		var x, y float32
		if n, _ := fmt.Sscanf(c, "%f,%f", &x, &y); n == 2 {
			click(x, y)
			fmt.Println("after click", x, y, "cur=", a.cur.kind, a.cur.typ, "modal=", a.modal.kind)
			time.Sleep(1500 * time.Millisecond)
			frame()
			frame()
		}
	}
	for _, c := range strings.Split(os.Getenv("MOVIO_RCLICK"), ";") { // right-click at x,y
		var x, y float32
		if n, _ := fmt.Sscanf(c, "%f,%f", &x, &y); n == 2 {
			p := f32.Pt(x, y)
			router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
			frame()
			router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: p})
			frame()
			router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
			frame()
			frame()
			fmt.Println("after rclick", x, y, "modal=", a.modal.kind)
		}
	}
	if k := os.Getenv("MOVIO_KEY"); k != "" { // a key press, e.g. "/" with MOVIO_KEYSHIFT=1
		mods := key.Modifiers(0)
		if os.Getenv("MOVIO_KEYSHIFT") != "" {
			mods = key.ModShift
		}
		frame()
		router.Queue(key.Event{Name: key.Name(k), Modifiers: mods, State: key.Press})
		frame()
		frame()
		fmt.Println("after key", k, "modal=", a.modal.kind, "cur=", a.cur.kind)
	}
	if t := os.Getenv("MOVIO_TYPE"); t != "" {
		router.Queue(key.EditEvent{Range: key.Range{Start: 0, End: 0}, Text: t})
		frame()
		frame()
		for i := 0; i < 8; i++ {
			time.Sleep(250 * time.Millisecond)
			frame()
		}
		fmt.Println("search text:", a.search.Text(), "cur:", a.cur.kind, a.cur.query, "q:", a.searchQ)
	}
	frame()
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	if err := w.Screenshot(img); err != nil {
		util.Dbg("shot: " + err.Error())
		os.Exit(1)
	}
	f, _ := os.Create(out)
	png.Encode(f, img)
	f.Close()
	os.Exit(0)
}

func (a *App) opt(o ...app.Option) {
	if a.w != nil {
		a.w.Option(o...)
	}
}

// srcTest runs the source pipeline headlessly and prints the ranking (debug aid: MOVIO_SRCTEST=movie:tt0816692).
func srcTest(arg string) {
	f := strings.Split(arg, ":")
	typ, id := f[0], f[1]
	s, e := "", ""
	if len(f) > 3 {
		s, e = f[2], f[3]
	}
	var mu sync.Mutex
	var all []*sources.Src
	var wg sync.WaitGroup
	start := time.Now()
	for _, ad := range catalog.DB.AddonList() {
		ad := ad
		if ad.Off || ad.Kind != "nuvio" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sources.ScrapeNuvio(ad.URL, typ, id, s, e, func(l []*sources.Src) {
				mu.Lock()
				all = append(all, l...)
				mu.Unlock()
				fmt.Printf("  +%d sources (%.1fs)\n", len(l), time.Since(start).Seconds())
			})
		}()
	}
	wg.Wait()
	m, _ := catalog.GetMeta(typ, id)
	pl := &PlayerState{r: route{typ: typ, id: id, season: sources.Atoi(s), episode: sources.Atoi(e)}}
	h := buildHints(pl, m)
	ranked := sources.RankSources(all, sources.HeightForPref(catalog.DB.Quality), h, map[string]bool{})
	fmt.Printf("TOTAL raw=%d ranked=%d in %.1fs\n", len(all), len(ranked), time.Since(start).Seconds())
	if os.Getenv("MOVIO_SRCALL") != "" { // list every ranked source without probing (MOVIO_SRCALL=1)
		for i, x := range ranked {
			fmt.Printf("all %3d %-14s %-6s | %s\n", i+1, x.Source, x.Quality, x.Label())
		}
		fmt.Println("--- raw, before ranking ---")
		for _, x := range all {
			fmt.Printf("raw %-14s %-6s | %s | %.150s\n", x.Source, x.Quality, x.Name, x.Key)
		}
	}
	for i, x := range ranked {
		if i >= 8 {
			break
		}
		sources.ProbeSrc(x)
		fmt.Printf("%2d %-14s %-6s match=%.2f ok=%v %s ms=%d | %s\n", i+1, x.Source, x.Quality, x.MatchScore, x.OK, x.Health, x.MS, x.Label())
	}
	os.Exit(0)
}

// torrentCacheTest streams a torrent with a small cache cap and prints the cache size (dev:
// MOVIO_TORRENTTEST=<infohash> MOVIO_CACHE_MB=64). Verifies the rolling cache and the cleanup.
func torrentCacheTest(hash string) {
	u, err := p2p.TorrentURL(&sources.Src{InfoHash: hash, Torrent: true}, 0, 0)
	if err != nil {
		fmt.Println("torrent error:", err)
		os.Exit(1)
	}
	fmt.Println("stream:", u, "cap MB:", p2p.CacheCap>>20)
	go func() {
		resp, err := http.Get(u)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		buf := make([]byte, 256<<10)
		for {
			if _, err := resp.Body.Read(buf); err != nil {
				return
			}
			time.Sleep(3 * time.Millisecond) // ~80 MB/s ceiling, mimics a player
		}
	}()
	for i := 0; i < 24; i++ {
		time.Sleep(5 * time.Second)
		st, done := p2p.TorrentStats()
		fmt.Printf("t=%3ds downloaded=%4d MB  on-disk=%4d MB  (%s)\n", (i+1)*5, done>>20, p2p.CacheBytesOnDisk()>>20, st)
	}
	p2p.StopTorrents()
	time.Sleep(3 * time.Second)
	_, err = os.Stat(p2p.CacheDir)
	fmt.Println("after stop: cache dir exists =", err == nil)
	p2p.CloseTorrentClient()
	_, err = os.Stat(p2p.CacheDir)
	fmt.Println("after exit cleanup: cache dir exists =", err == nil)
	os.Exit(0)
}
