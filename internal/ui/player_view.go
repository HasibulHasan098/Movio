package ui

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"movio/internal/catalog"
	"movio/internal/sources"
	"movio/internal/track"
	"movio/internal/util"
	"movio/internal/winapi"
	"os"
	"sort"
	"strconv"
	"time"
)

func (a *App) layoutPlayer(gtx C) D {
	pl := a.pl
	if !isAndroid { // on a phone the film plays behind the window: nothing opaque goes under the controls
		paint.FillShape(gtx.Ops, rgb(0, 0, 0), clip.Rect{Max: gtx.Constraints.Max}.Op())
	}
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
		if pl.p.Closed() { // phone: the person backed out of the video screen
			a.goBack()
			return D{Size: gtx.Constraints.Max}
		}
		pl.dur = pl.p.Float("duration")
		pl.pos = pl.p.Float("time-pos")
		pl.paused = pl.p.Bool("pause")
		a.loadSegs(pl)
		if pl.fracAt > 0 && pl.dur > 60 { // a resume point pulled from Trakt / Simkl is a percentage
			pl.p.SeekTo(pl.fracAt * pl.dur)
			pl.fracAt = 0
		}
		if !pl.sentNow && pl.dur > 60 && pl.pos > 5 {
			pl.sentNow = true
			go track.NowWatching(pl.meta.Mini(), pl.r.season, pl.r.episode, pl.pos/pl.dur*100)
		}
		if devSeek > 0 && !pl.devSeeked && pl.dur > 0 {
			pl.devSeeked = true
			pl.p.SeekTo(devSeek)
			pl.p.Set("pause", "yes")
		}
		if !pl.seek.Dragging() && pl.dur > 0 {
			pl.seek.Value = float32(pl.pos / pl.dur)
		}
		if !pl.paused {
			a.playingAt.Store(time.Now().Unix())
			a.prefetchTick(pl)
		}
		if pl.sentNow && pl.paused != pl.scrobPaused && pl.dur > 60 { // pause / resume: the only moments the services want to hear about
			pl.scrobPaused = pl.paused
			act := "start"
			if pl.paused {
				act = "pause"
			}
			go track.Scrobble(act, pl.meta.Mini(), pl.r.season, pl.r.episode, pl.pos/pl.dur*100)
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
	every := 70 * time.Millisecond
	if pl.ovDrag != "" || pl.pipHeld || pl.lbtn {
		every = 12 * time.Millisecond // follow a drag or a click without lag
	} else if pl.pip && !pl.paused {
		every = 120 * time.Millisecond // the small window needs little: it only has to notice the pointer
	}
	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(every)})

	// --- keyboard ---
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameSpace}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow},
			key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameEscape},
			key.Filter{Name: "F"}, key.Filter{Name: "M"}, key.Filter{Name: "N"}, key.Filter{Name: "S"},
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
			case "S", "N": // skip the intro / go to the next episode, whichever is on offer
				if o := a.skipNow(pl); o.id != "" && (ke.Name == "S" || o.id == "nextep") {
					a.skipDo(pl, o)
					return D{Size: gtx.Constraints.Max}
				}
			case key.NameEscape:
				if pl.pip {
					a.togglePip(pl)
				} else if pl.full {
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
	pipHover := pl.pip && inWin && cur.X >= 0 && cur.Y >= 0 && cur.X < W && cur.Y < H && winapi.CursorOver(a.hwnd)
	visible := pl.paused || panel != "" || loadingNow || pl.lock || pipHover || (!pl.pip && overBars) || now.Sub(pl.lastActive) < 3*time.Second
	if pl.pip { // the small window shows its controls only while the pointer is over it (not paused, not after leaving)
		visible = pipHover || pl.pipHeld || pl.ovDrag != ""
	}

	topH, ctlH, panelW := dp(gtx, 52), 0, 0
	if pl.lock {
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
	ovShow := visible && !pl.lock && !loadingNow
	a.playerOverlay(pl, rect, float64(dp(gtx, 1)), ovShow, cur, inWin, panel)
	if !loadingNow && !pl.lock {
		a.skipOverlay(pl, rect, float64(dp(gtx, 1)), cur, inWin)
	}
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
	if devBlackVideo && !pl.blackSet && pp != nil && pp.H != 0 { // dev aid for screenshots: keep the controls, hide the film
		pl.blackSet = true
		pp.Set("brightness", "-100")
		pp.Set("contrast", "-100")
	}
	if !loadingNow && !pl.inputOff && pl.child != 0 {
		pl.inputOff = true
		child := pl.child
		go winapi.SetVideoInput(child, false) // mpv has created its window by now: make it ignore the mouse too
	}
	// Mouse input arrives as ordinary Gio pointer events (nothing is polled, so no click is ever missed)
	areaStack := clip.Rect(rect).Push(gtx.Ops)
	event.Op(gtx.Ops, pl)
	if !visible && !pl.pip && !loadingNow && pl.p != nil {
		pointer.CursorNone.Add(gtx.Ops) // the controls auto-hid: hide the mouse pointer too, so it does not sit on the film
	}
	areaStack.Pop()
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: pl, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Cancel})
		if !ok {
			break
		}
		if pe, isPtr := ev.(pointer.Event); isPtr {
			pl.mpos = image.Pt(int(pe.Position.X), int(pe.Position.Y))
			switch pe.Kind {
			case pointer.Press:
				pl.mdown, pl.mpress = true, true
			case pointer.Release, pointer.Cancel:
				pl.mdown = false
			}
		}
	}
	down, press := pl.mdown, pl.mpress
	pl.mpress = false
	if press {
		cur = pl.mpos
		inWin = true
	}
	if pl.ovDrag != "" {
		if down {
			a.ovDrag(pl, rect, cur)
			pl.lastActive = now
		} else {
			a.ovRelease(pl)
		}
	}
	over := winapi.IsForeground(a.hwnd) || winapi.CursorOver(a.hwnd) // the small window sits on top of other apps and is clicked without being active
	if pl.pip {
		// The window frame (move area and resize edges, with the system's cursors) is handled by Windows itself; here
		// only a plain click on the picture is handled: one pauses, a double click goes back to the full player.
		if press && inWin && over && !a.ovOnButton(pl, rect, cur) && pipEdge(cur, W, H, dp(gtx, 10)) == 0 {
			pl.pipDown, pl.pipHeld = winapi.CursorScreen(), true
		}
		if pl.pipHeld {
			press = false
			if !down {
				pl.pipHeld = false
				d := winapi.CursorScreen().Sub(pl.pipDown)
				if absInt(d.X)+absInt(d.Y) < dp(gtx, 6) {
					if now.Sub(pl.lastClick) < 450*time.Millisecond {
						a.togglePip(pl)
					} else if pl.p != nil {
						pl.p.TogglePause()
					}
					pl.lastClick = now
				}
			}
		}
	}
	if pl.pip {
		// Windows moves the window when it is dragged here (the picture, but not the control rows)
		for _, r := range []image.Rectangle{
			image.Rect(0, dp(gtx, 44), W, H-dp(gtx, 96)),
			image.Rect(0, 0, W-dp(gtx, 120), dp(gtx, 44)),
		} {
			st := clip.Rect(r).Push(gtx.Ops)
			system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
			st.Pop()
		}
	}
	if press && inWin && over && cur.In(rect) && !pl.lock && pl.p != nil && (ovShow || pl.skipID != "") && a.ovPress(pl, rect, cur) {
		pl.lastActive = now
		winapi.FocusWindow(a.hwnd)
	} else if press && inWin && over && cur.In(rect) && !pl.lock && pl.p != nil {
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
					if pl.pip { // the small window shows no text or source choice
						return D{}
					}
					return inset(gtx, 0, 16, 0, 0, func(gtx C) D { return a.label(gtx, 15, cMut, msg, false, 3) })
				}))
		})
		// While a source is still opening or buffering (a torrent can take a while) the film is hidden and so are the
		// on-picture controls, so the choice of source must stay reachable here.
		if !pl.pip && rect.Dx() >= 520 {
			layout.S.Layout(g, func(gtx C) D {
				return inset(gtx, 0, 0, 0, 40, func(gtx C) D {
					srcB, epB := a.clk("loadsrc"), a.clk("loadeps")
					if srcB.Clicked(gtx) {
						a.togglePanel(pl, "sources")
					}
					if epB.Clicked(gtx) {
						a.togglePanel(pl, "episodes")
					}
					kids := []layout.FlexChild{
						layout.Rigid(func(gtx C) D {
							bg, fg := cS2, cInk
							if panel == "sources" {
								bg, fg = cInk, cBg
							}
							return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.capsuleI(gtx, srcB, "sources", "Choose another source", bg, fg, 44) })
						}),
					}
					if pl.r.season > 0 || pl.r.typ == "series" {
						kids = append(kids, layout.Rigid(func(gtx C) D { return a.capsuleI(gtx, epB, "episodes", "Episodes", cS2, cInk, 44) }))
					}
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Center.Layout(gtx, func(gtx C) D { return layout.Flex{}.Layout(gtx, kids...) })
				})
			})
		}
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
						return inset(gtx, 8, 0, 0, 0, func(gtx C) D {
							return a.label(gtx, 20, cInk, title, true, 1)
						})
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
		paint.FillShape(gtx.Ops, rgb(0x14, 0x14, 0x14), clip.Rect{Max: g.Constraints.Max}.Op())
		a.sidePanel(g, pl, panel, streams, sel)
		st.Pop()
	}

	// --- control bar (only in the small window and when locked: the full player draws its controls over the picture) ---
	if visible && (pl.pip || pl.lock) {
		st := op.Offset(image.Pt(0, H-ctlH)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(W, ctlH))
		paint.FillShape(gtx.Ops, rgb(0, 0, 0), clip.Rect{Max: g.Constraints.Max}.Op())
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
	return nextEpisode(pl.meta.Videos, pl.r.season, pl.r.episode)
}

// nextEpisode is the episode after season/episode (the first of the next season at a season's end).
func nextEpisode(videos []catalog.Video, season, episode int) (int, int, bool) {
	var eps []catalog.Video
	for _, v := range videos {
		if v.Season == season && v.Season > 0 {
			eps = append(eps, v)
		}
	}
	sort.Slice(eps, func(i, j int) bool { return eps[i].Episode < eps[j].Episode })
	for i, v := range eps {
		if v.Episode == episode && i+1 < len(eps) {
			return v.Season, eps[i+1].Episode, true
		}
	}
	// first episode of next season
	var seasons []int
	seen := map[int]bool{}
	for _, v := range videos {
		if v.Season > season && !seen[v.Season] {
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

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// pipEdge returns the window-frame hit code (10..17) when the point is on an edge or corner of the small window.
func pipEdge(p image.Point, W, H, e int) int {
	l, r, t, b := p.X < e, p.X >= W-e, p.Y < e, p.Y >= H-e
	switch {
	case t && l:
		return 13
	case t && r:
		return 14
	case b && l:
		return 16
	case b && r:
		return 17
	case l:
		return 10
	case r:
		return 11
	case t:
		return 12
	case b:
		return 15
	}
	return 0
}

// devBlackVideo (MOVIO_BLACKVIDEO=1) turns the picture black so screenshots of the player show no film frame.
var devBlackVideo = os.Getenv("MOVIO_BLACKVIDEO") != ""

// devSeek (MOVIO_SEEK=seconds) jumps there once the film plays: a dev aid for checking the skip button.
var devSeek, _ = strconv.ParseFloat(os.Getenv("MOVIO_SEEK"), 64)
