package ui

// Mini player: the video keeps playing in a small card at the bottom-right while you browse the rest of the app.
// Click the picture (or the expand button) to go back to the full player, or close it with the cross.

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"movio/internal/winapi"
)

// miniPlayer sends the full player to the corner and returns to the page you came from.
func (a *App) miniPlayer() {
	pl := a.pl
	if pl == nil {
		return
	}
	pl.mini = true
	pl.rect = image.Rectangle{}
	pl.mu.Lock()
	pl.panel = ""
	pl.mu.Unlock()
	if pl.full {
		a.toggleFull(pl)
	}
	a.mu.Lock()
	if n := len(a.stack); n > 0 {
		a.cur = a.stack[n-1]
		a.stack = a.stack[:n-1]
	} else {
		a.cur = route{kind: "home"}
	}
	r := a.cur
	a.mu.Unlock()
	a.enter(r)
}

// expandMini brings the corner card back as the full player (the video is not restarted).
func (a *App) expandMini() {
	pl := a.pl
	if pl == nil {
		return
	}
	pl.mini = false
	pl.rect = image.Rectangle{}
	a.go_(pl.r)
}

func (a *App) layoutMini(gtx C) {
	pl := a.pl
	if pl == nil {
		return
	}
	a.ensurePlayer(pl)
	if pl.ovShown && pl.p != nil {
		pl.p.Cmd("osd-overlay", "1", "none", "")
		pl.ovShown = false
	}
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	mw := dp(gtx, 380)
	vh := mw * 9 / 16
	sh := dp(gtx, 46)
	margin := dp(gtx, 24)
	x0, y0 := W-mw-margin, H-vh-sh-margin
	pl.mu.Lock()
	pp := pl.p
	status := pl.status
	pl.mu.Unlock()
	if pp != nil && pp.H != 0 {
		pl.dur = pp.Float("duration")
		pl.pos = pp.Float("time-pos")
		pl.paused = pp.Bool("pause")
		if time.Since(pl.lastSave) > 10*time.Second && pl.dur > 0 {
			pl.lastSave = time.Now()
			go a.saveProgress(pl)
		}
	}
	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(400 * time.Millisecond)})

	// card
	st := op.Offset(image.Pt(x0, y0)).Push(gtx.Ops)
	fillRR(gtx, rgb(0x0a, 0x0a, 0x0a), image.Pt(mw, vh+sh), dp(gtx, 8))
	// progress line between the picture and the strip
	if pl.dur > 0 {
		bw := int(float64(mw) * pl.pos / pl.dur)
		paint.FillShape(gtx.Ops, alpha(rgb(255, 255, 255), 60), clip.Rect{Min: image.Pt(0, vh), Max: image.Pt(mw, vh+dp(gtx, 3))}.Op())
		paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, vh), Max: image.Pt(bw, vh+dp(gtx, 3))}.Op())
	}
	loading := status != "" || pl.core == nil || pl.core.frameAt.IsZero()
	if loading {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(mw, vh))
		layout.Center.Layout(g, func(gtx C) D { return a.spinner(gtx, dp(gtx, 36), cAcc) })
	}
	// strip: title, play/pause, expand, close
	sg := gtx
	sg.Constraints = layout.Exact(image.Pt(mw, sh))
	so := op.Offset(image.Pt(0, vh+dp(gtx, 3))).Push(gtx.Ops)
	title := pl.title
	if title == "" {
		title = pl.r.id
	}
	play := "pause"
	if pl.paused {
		play = "play"
	}
	layout.Inset{Left: 14, Right: 6}.Layout(sg, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 14, cInk, title, true, 1) })
			}),
			layout.Rigid(func(gtx C) D {
				c := a.clk("mini-play")
				if c.Clicked(gtx) && pl.p != nil {
					pl.p.TogglePause()
				}
				return a.iconBtn(gtx, c, play, 20, cInk, 40)
			}),
			layout.Rigid(func(gtx C) D {
				c := a.clk("mini-expand")
				if c.Clicked(gtx) {
					a.expandMini()
				}
				return a.iconBtn(gtx, c, "fullscreen", 18, cInk, 40)
			}),
			layout.Rigid(func(gtx C) D {
				c := a.clk("mini-close")
				if c.Clicked(gtx) {
					a.closePlayer()
				}
				return a.iconBtn(gtx, c, "close", 18, cInk, 40)
			}))
	})
	so.Pop()
	st.Pop()

	// the video surface sits exactly over the picture area
	if a.pl == nil {
		return
	}
	rect := image.Rect(x0, y0, x0+mw, y0+vh)
	if pl.child != 0 {
		if rect != pl.rect {
			pl.rect = rect
			winapi.MoveChild(pl.child, rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy())
		}
		if pl.childShown == loading {
			pl.childShown = !loading
			winapi.SetChildVisible(pl.child, !loading)
		}
	}
	// a click on the picture opens the full player (the video window swallows Gio's pointer events)
	cur, inWin := winapi.CursorClient(a.hwnd)
	down, pressed := winapi.LeftButtonPoll()
	if (pressed || (down && !pl.lbtn)) && inWin && winapi.IsForeground(a.hwnd) && cur.In(rect) && !loading {
		pl.lbtn = down
		a.expandMini()
		return
	}
	pl.lbtn = down
}
