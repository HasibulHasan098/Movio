package ui

import (
	"fmt"
	"gioui.org/widget"
	"image"
	"movio/internal/catalog"
	"movio/internal/mpv"
	"movio/internal/p2p"
	"movio/internal/sources"
	"movio/internal/track"
	"movio/internal/util"
	"movio/internal/winapi"
	"sort"
	"sync"
	"time"
)

type PlayerState struct {
	segs       []skipSeg // intro / recap / credits times of this episode
	segsFor    string
	devSeeked  bool
	fracAt     float64 // resume point as a fraction of the length, applied once the length is known
	prefStage   int  // 0 nothing prefetched, 1 next episodes searched, 2 refreshed near the end
	scrobPaused bool // the services were told the player is paused
	sentNow    bool // Trakt was told this title started playing
	skipID     string // button on offer: "skip", "nextep" or ""
	skipOffer  skipOffer
	skipUsed   map[string]bool // intro / recap buttons already used
	skipBtn    ovBtn
	sentWatched string // key of the title already reported as watched
	mu         sync.Mutex
	p          *mpv.Player
	child      uintptr
	r          route
	meta       catalog.Meta
	title      string
	streams    []*sources.Src
	core       *coreState
	sel        int
	status     string
	panel      string
	seek       widget.Float
	vol        widget.Float
	dur, pos   float64
	paused     bool
	lastSave   time.Time
	full       bool
	speedIdx   int
	closed     bool
	rect       image.Rectangle
	gen        int
	started    bool
	childShown bool
	wasVisible bool
	lastActive time.Time
	lastCur    image.Point
	lbtn       bool
	lastClick  time.Time
	pendingTog time.Time
	srcCat     string
	srcSort    int
	showAll    bool
	showDead   bool
	searching  bool
	lock       bool
	pip        bool
	ovShown    bool
	blackSet   bool
	inputOff   bool // mpv's own window (created after the first frame) has been told to ignore the mouse
	mpos       image.Point // mouse position and button from Gio pointer events (the video surface no longer takes the mouse)
	mdown      bool
	mpress     bool
	epSeason   int // season shown in the episodes panel (0 = the playing one)
	ovCache    map[int]string
	pipDown    image.Point
	pipHeld    bool
	pipMode    int // 0 none, 1 moving, 2 resizing
	pipCur     image.Point
	pipWin     image.Point
	pipSize    image.Point
	pipEdgeHT  int
	pipCursor  int
	ovBtns     []ovBtn
	ovDrag     string
	ovSeek     float64
	remain     bool
	sleepAt    time.Time
	sleepEOE   bool
	extSubs    []ExtSub
	subSize    int
	streamURL  string
	wantLang   string
	langPicked bool
	narrow     bool // only the remembered provider was searched; the rest is searched when needed
	moreRan    bool
	wantSrc    string    // provider to stay on (the one the previous episode played from)
	openedAt   time.Time
}

var speeds = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}

func (pl *PlayerState) setStatus(s string) {
	pl.mu.Lock()
	pl.status = s
	pl.mu.Unlock()
	util.Dbg("player: " + s)
}

func (a *App) openPlayer(r route) {
	wasPip := a.pl != nil && a.pl.pip
	a.closePlayer()
	pl := &PlayerState{r: r, speedIdx: 2, status: "Starting player…", wantSrc: a.nextWant, wantLang: a.nextLang, openedAt: time.Now()}
	if pl.wantSrc == "" { // a fresh title: start on the source picked by hand last time
		catalog.DB.Mu.Lock()
		pl.wantSrc, pl.wantLang = catalog.DB.LastSource, catalog.DB.LastLang
		best, n := "", 0 // the provider that played most often wins over the last hand pick
		for s, c := range catalog.DB.SourceHits {
			if c > n || (c == n && s == catalog.DB.LastSource) {
				best, n = s, c
			}
		}
		if best != "" && best != pl.wantSrc {
			pl.wantSrc, pl.wantLang = best, ""
		}
		catalog.DB.Mu.Unlock()
	}
	a.nextWant, a.nextLang = "", ""
	pl.pip = wasPip // moving to another episode keeps the small window small
	pl.vol.Value = 1
	a.pl = pl
	a.ensurePlayer(pl)
}

// ensurePlayer creates the video surface + libmpv (off the UI thread) once the window handle exists.
func (a *App) ensurePlayer(pl *PlayerState) {
	if pl.started || a.hwnd == 0 {
		return
	}
	pl.started = true
	hwnd := a.hwnd
	go func() {
		child := winapi.CreateVideoChild(hwnd)
		p, err := mpv.NewPlayer(child)
		if err != nil {
			pl.setStatus("Player error: " + err.Error())
			a.inv()
			return
		}
		pl.mu.Lock()
		if pl.closed {
			pl.mu.Unlock()
			p.Destroy()
			winapi.DestroyChild(child)
			return
		}
		pl.child, pl.p = child, p
		winapi.SetVideoInput(child, false) // the interface gets every mouse event; the video window takes none
		pl.childShown = true
		pl.mu.Unlock()
		util.Dbg("mpv ready")
		a.startPlayback(pl)
	}()
}

func (a *App) closePlayer() {
	pl := a.pl
	if pl == nil {
		return
	}
	a.pl = nil
	pl.mu.Lock()
	pl.closed = true
	pl.mu.Unlock()
	if pl.p != nil && pl.p.H != 0 {
		a.saveProgress(pl)
		if pl.dur > 60 {
			m, s, e, pct := pl.meta.Mini(), pl.r.season, pl.r.episode, pl.pos/pl.dur*100
			go track.ProgressStop(m, s, e, pct) // Trakt remembers where you stopped
		}
		pl.p.Destroy()
	}
	if pl.child != 0 {
		winapi.DestroyChild(pl.child)
	}
	winapi.PlaybackPower(false)
	if pl.full {
		winapi.SetFullscreen(a.hwnd, false)
	}
	go p2p.StopTorrents()
}

func (pl *PlayerState) key() string {
	if pl.r.season > 0 {
		return fmt.Sprintf("%s:%d:%d", pl.r.id, pl.r.season, pl.r.episode)
	}
	return pl.r.id
}

func (pl *PlayerState) stremioID() string {
	if pl.r.season > 0 {
		return fmt.Sprintf("%s:%d:%d", pl.r.id, pl.r.season, pl.r.episode)
	}
	return pl.r.id
}

func (a *App) saveProgress(pl *PlayerState) {
	if pl.p == nil || pl.p.H == 0 || pl.dur <= 0 {
		return
	}
	catalog.DB.SetProgress(pl.key(), catalog.Progress{Mini: pl.meta.Mini(), Season: pl.r.season, Episode: pl.r.episode, T: pl.pos, D: pl.dur})
	if pl.r.season > 0 {
		catalog.DB.SetProgress(pl.r.id, catalog.Progress{Mini: pl.meta.Mini(), Season: pl.r.season, Episode: pl.r.episode, T: pl.pos, D: pl.dur})
	}
	if pl.dur > 60 && pl.pos/pl.dur >= 0.9 && pl.sentWatched != pl.key() { // finished: tell Trakt / Simkl once
		pl.sentWatched = pl.key()
		track.MarkWatched(pl.meta.Mini(), pl.r.season, pl.r.episode)
	}
}

func (a *App) episodeList(pl *PlayerState) []catalog.Video {
	return a.episodesOf(pl, pl.r.season)
}

func (a *App) episodesOf(pl *PlayerState, season int) []catalog.Video {
	var eps []catalog.Video
	for _, v := range pl.meta.Videos {
		if v.Season == season && v.Season > 0 {
			eps = append(eps, v)
		}
	}
	sort.Slice(eps, func(i, j int) bool { return eps[i].Episode < eps[j].Episode })
	return eps
}

func (a *App) gotoEpisode(pl *PlayerState, season, ep int) {
	rt := pl.r
	rt.season, rt.episode = season, ep
	a.mu.Lock()
	a.cur = rt
	a.mu.Unlock()
	a.nextLang = a.lastLang
	a.nextWant = a.lastSource // stay connected to the provider that was playing
	a.openPlayer(rt)
}

func fmtTime(s float64) string {
	if s < 0 {
		s = 0
	}
	t := int(s)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}
