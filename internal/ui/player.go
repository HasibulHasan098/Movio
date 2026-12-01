package ui

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"image"
	"movio/internal/catalog"
	"movio/internal/mpv"
	"movio/internal/p2p"
	"movio/internal/sources"
	"movio/internal/util"
	"movio/internal/winapi"
	"sort"
	"sync"
	"time"
)

type PlayerState struct {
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
	remain     bool
	sleepAt    time.Time
	sleepEOE   bool
	extSubs    []ExtSub
	subSize    int
	streamURL  string
}

var speeds = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}

func (pl *PlayerState) setStatus(s string) {
	pl.mu.Lock()
	pl.status = s
	pl.mu.Unlock()
	util.Dbg("player: " + s)
}

func (a *App) openPlayer(r route) {
	a.closePlayer()
	pl := &PlayerState{r: r, speedIdx: 2, status: "Starting player…"}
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
		pl.p.Destroy()
	}
	if pl.child != 0 {
		winapi.DestroyChild(pl.child)
	}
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
}

func (a *App) episodeList(pl *PlayerState) []catalog.Video {
	var eps []catalog.Video
	for _, v := range pl.meta.Videos {
		if v.Season == pl.r.season && v.Season > 0 {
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

func (a *App) layoutPlayer(gtx C) D {
	pl := a.pl
	paint.FillShape(gtx.Ops, rgb(0, 0, 0), clip.Rect{Max: gtx.Constraints.Max}.Op())
	if pl == nil {
		return D{Size: gtx.Constraints.Max}
	}
	a.ensurePlayer(pl)
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	pl.mu.Lock()
	panel, status, title := pl.panel, pl.status, pl.title
	streams := append([]*sources.Src(nil), pl.streams...)
	sel := pl.sel
	pl.mu.Unlock()

	// --- poll mpv state ---
	pl.mu.Lock()
	pp := pl.p
	pl.mu.Unlock()
	if pp != nil && pp.H != 0 {
		pl.dur = pl.p.Float("duration")
		pl.pos = pl.p.Float("time-pos")
		pl.paused = pl.p.Bool("pause")
		if !pl.seek.Dragging() && pl.dur > 0 {
			pl.seek.Value = float32(pl.pos / pl.dur)
		}
		if time.Since(pl.lastSave) > 10*time.Second && pl.dur > 0 {
			pl.lastSave = time.Now()
			go a.saveProgress(pl)
		}
		if pl.dur > 60 && pl.pos > pl.dur-8 && pl.r.season > 0 {
			// end of episode: roll into the next one
			if s, e, ok := a.nextAfter(pl); ok {
				a.saveProgress(pl)
				catalog.DB.SetProgress(pl.key(), catalog.Progress{Mini: pl.meta.Mini(), Season: pl.r.season, Episode: pl.r.episode, T: pl.dur, D: pl.dur})
				a.gotoEpisode(pl, s, e)
				return D{Size: gtx.Constraints.Max}
			}
		}
	}
	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(250 * time.Millisecond)})

	// --- keyboard ---
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameSpace}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow},
			key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameEscape},
			key.Filter{Name: "F"}, key.Filter{Name: "M"}, key.Filter{Name: "N"},
		)
		if !ok {
			break
		}
		if ke, isKey := ev.(key.Event); isKey && ke.State == key.Press && pl.p != nil && !pl.lock {
			pl.lastActive = time.Now()
			switch ke.Name {
			case key.NameSpace:
				pl.p.TogglePause()
			case key.NameLeftArrow:
				pl.p.Seek(-10)
			case key.NameRightArrow:
				pl.p.Seek(10)
			case key.NameUpArrow:
				pl.vol.Value = clampf(pl.vol.Value + 0.05)
				pl.p.Set("volume", fmt.Sprint(int(pl.vol.Value*100)))
			case key.NameDownArrow:
				pl.vol.Value = clampf(pl.vol.Value - 0.05)
				pl.p.Set("volume", fmt.Sprint(int(pl.vol.Value*100)))
			case "F":
				a.toggleFull(pl)
			case "M":
				pl.p.Cmd("cycle", "mute")
			case key.NameEscape:
				if pl.full {
					a.toggleFull(pl)
				} else {
					a.back()
					return D{Size: gtx.Constraints.Max}
				}
			}
		}
	}
	_ = event.Op

	// ---- activity + auto-hide (cursor is polled: the video surface swallows pointer events) ----
	now := time.Now()
	cur, inWin := winapi.CursorClient(a.hwnd)
	if pl.lastActive.IsZero() {
		pl.lastActive = now
	}
	if inWin && cur != pl.lastCur {
		pl.lastCur = cur
		pl.lastActive = now
	}
	loadingNow := status != "" || pl.core == nil || pl.core.frameAt.IsZero()
	overBars := inWin && (cur.Y >= H-dp(gtx, 128) || cur.Y <= dp(gtx, 52)) && cur.X >= 0 && cur.X <= W
	visible := pl.paused || panel != "" || loadingNow || pl.lock || pl.pip || overBars || now.Sub(pl.lastActive) < 3*time.Second

	topH, ctlH, panelW := dp(gtx, 52), dp(gtx, 128), 0
	if pl.pip || pl.lock {
		ctlH = dp(gtx, 56)
	}
	if panel != "" {
		panelW = dp(gtx, 420)
	}
	if pl.full {
		topH = 0 // fullscreen has no title bar, but the side panels still open
	}
	if pl.pip || pl.lock {
		topH, panelW = 0, 0
	}
	if !visible {
		topH, ctlH, panelW = 0, 0, 0
	}
	rect := image.Rect(0, topH, W-panelW, H-ctlH)
	if rect != pl.rect && pl.child != 0 {
		pl.rect = rect
		winapi.MoveChild(pl.child, rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy())
	}

	a.sleepTick(pl)
	if visible != pl.wasVisible {
		pl.wasVisible = visible
		util.Dbg(fmt.Sprintf("controls visible=%v", visible))
	}
	// click on the video: single = play/pause, double = fullscreen (child window eats Gio pointer events)
	down := winapi.LeftButtonDown()
	if down && !pl.lbtn && inWin && winapi.IsForeground(a.hwnd) && cur.In(rect) && !pl.lock && pl.p != nil {
		pl.lastActive = now
		winapi.FocusWindow(a.hwnd)
		if now.Sub(pl.lastClick) < 350*time.Millisecond {
			pl.pendingTog = time.Time{}
			a.toggleFull(pl)
		} else {
			pl.pendingTog = now.Add(300 * time.Millisecond)
		}
		pl.lastClick = now
	}
	pl.lbtn = down
	if !pl.pendingTog.IsZero() && now.After(pl.pendingTog) {
		pl.pendingTog = time.Time{}
		if pl.p != nil {
			pl.p.TogglePause()
		}
	}

	// While loading, hide the native video surface so our spinner/status is visible.
	loading := loadingNow
	if pl.child != 0 && pl.childShown == loading {
		pl.childShown = !loading
		winapi.SetChildVisible(pl.child, !loading)
	}
	if loading {
		st := op.Offset(rect.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(rect.Size())
		layout.Center.Layout(g, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.spinner(gtx, dp(gtx, 56), cAcc) }),
				layout.Rigid(func(gtx C) D {
					msg := status
					if msg == "" {
						msg = "Starting player…"
					}
					gtx.Constraints.Max.X = util.MinInt(gtx.Constraints.Max.X, dp(gtx, 560))
					return inset(gtx, 0, 16, 0, 0, func(gtx C) D { return a.label(gtx, 15, cMut, msg, false, 3) })
				}))
		})
		st.Pop()
	}

	// --- top bar ---
	if visible && topH > 0 && !pl.lock {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(W, topH))
		layout.Inset{Left: 12}.Layout(g, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Center.Layout(gtx, func(gtx C) D { return a.iconBtn(gtx, a.clk("pback"), "back", 20, cInk, 40) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Center.Layout(gtx, func(gtx C) D {
						return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.label(gtx, 17, cInk, title, true, 1) })
					})
				}),
				layout.Flexed(1, a.moveArea),
				layout.Rigid(func(gtx C) D { return a.winControls(gtx, topH) }),
			)
		})
		if a.clk("pback").Clicked(gtx) {
			a.back()
			return D{Size: gtx.Constraints.Max}
		}
	}

	// --- side panel ---
	if visible && panelW > 0 {
		st := op.Offset(image.Pt(W-panelW, topH)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(panelW, H-topH-ctlH))
		paint.FillShape(gtx.Ops, cS1, clip.Rect{Max: g.Constraints.Max}.Op())
		a.sidePanel(g, pl, panel, streams, sel)
		st.Pop()
	}

	// --- control bar ---
	if visible {
		st := op.Offset(image.Pt(0, H-ctlH)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(W, ctlH))
		paint.FillShape(gtx.Ops, cBg, clip.Rect{Max: g.Constraints.Max}.Op())
		a.controls(g, pl)
		st.Pop()
	}
	return D{Size: gtx.Constraints.Max}
}

func clampf(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (a *App) toggleFull(pl *PlayerState) {
	pl.full = !pl.full
	// Win32 window-size calls must not run inside the UI frame (they message the UI thread and deadlock).
	winapi.SetFullscreen(a.hwnd, pl.full)
}

func (a *App) nextAfter(pl *PlayerState) (int, int, bool) {
	eps := a.episodeList(pl)
	for i, v := range eps {
		if v.Episode == pl.r.episode && i+1 < len(eps) {
			return v.Season, eps[i+1].Episode, true
		}
	}
	// first episode of next season
	var seasons []int
	seen := map[int]bool{}
	for _, v := range pl.meta.Videos {
		if v.Season > pl.r.season && !seen[v.Season] {
			seen[v.Season] = true
			seasons = append(seasons, v.Season)
		}
	}
	sort.Ints(seasons)
	if len(seasons) > 0 {
		return seasons[0], 1, true
	}
	return 0, 0, false
}
