package ui

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"movio/internal/catalog"
	"movio/internal/sources"
	"movio/internal/util"
	"movio/internal/winapi"
	"sort"
	"time"
)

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
	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(80 * time.Millisecond)})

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

	topH, ctlH, panelW := dp(gtx, 52), 0, 0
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
	ovShow := visible && !pl.pip && !pl.lock && !loadingNow
	a.playerOverlay(pl, rect, float64(dp(gtx, 1)), ovShow, cur, inWin, panel)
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
	down, pressed := winapi.LeftButtonPoll()
	press := pressed || (down && !pl.lbtn) // a click shorter than one frame still counts
	if pl.ovDrag != "" {
		if down {
			a.ovDrag(pl, rect, cur)
			pl.lastActive = now
		} else {
			a.ovRelease(pl)
		}
	}
	if press && inWin && winapi.IsForeground(a.hwnd) && cur.In(rect) && !pl.lock && pl.p != nil && ovShow && a.ovPress(pl, rect, cur) {
		pl.lastActive = now
		winapi.FocusWindow(a.hwnd)
	} else if press && inWin && winapi.IsForeground(a.hwnd) && cur.In(rect) && !pl.lock && pl.p != nil {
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
						return inset(gtx, 8, 0, 0, 0, func(gtx C) D {
							ep := ""
							if pl.r.season > 0 {
								ep = fmt.Sprintf("S%d:E%d", pl.r.season, pl.r.episode)
							}
							return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.label(gtx, 20, cInk, title, true, 1) }),
								layout.Rigid(func(gtx C) D {
									if ep == "" {
										return D{}
									}
									return inset(gtx, 12, 0, 0, 0, func(gtx C) D { return a.label(gtx, 14, cMut, ep, false, 1) })
								}))
						})
					})
				}),
				layout.Flexed(1, a.moveArea),
				layout.Rigid(func(gtx C) D {
					c := a.clk("pminimize")
					if c.Clicked(gtx) {
						a.miniPlayer()
					}
					return layout.Center.Layout(gtx, func(gtx C) D { return a.iconBtn(gtx, c, "fullscreenExit", 20, cInk, 40) })
				}),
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
