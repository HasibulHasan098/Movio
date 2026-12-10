package ui

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"movio/internal/util"
	"time"
)

func (a *App) layoutApp(gtx C) D {
	a.size = gtx.Constraints.Max
	if util.DbgOn {
		rc := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
		event.Op(gtx.Ops, a)
		rc.Pop()
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: a, Kinds: pointer.Press | pointer.Release | pointer.Move})
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok {
				util.Dbg(fmt.Sprintf("ptr %v %v", pe.Kind, pe.Position))
			}
		}
	}
	a.mu.Lock()
	r := a.cur
	a.mu.Unlock()

	if isAndroid {
		}
	if !(isAndroid && r.kind == "watch") {
		paint.FillShape(gtx.Ops, cBg, clip.Rect{Max: gtx.Constraints.Max}.Op())
	}
	if r.kind == "watch" {
		return a.layoutPlayer(gtx)
	}
	a.searchOpen = r.kind == "search" // the phone's search page owns the keyboard
	if wasSearch && !a.searchOpen {
		gtx.Execute(key.SoftKeyboardCmd{Show: false})
	}
	wasSearch = a.searchOpen
	if a.obActive() { // first run: the full-screen welcome questions replace the whole app until they are answered
		og := gtx
		og.Constraints.Max.Y -= a.insetTop
		og.Constraints.Min.Y = 0
		oo := op.Offset(image.Pt(0, a.insetTop)).Push(gtx.Ops)
		a.layoutOnboarding(og)
		oo.Pop()
		a.toastLayout(gtx)
		return D{Size: gtx.Constraints.Max}
	}
	if !a.ob.loadedFY {
		a.ob.loadedFY = true
		a.loadForYou()
	}
	if a.pl != nil {
		a.closePlayer()
	}
	var body layout.Widget
	switch r.kind {
	case "browse":
		body = func(gtx C) D { return a.pageBrowse(gtx) }
	case "title":
		body = func(gtx C) D { return a.pageTitle(gtx) }
	case "library":
		body = func(gtx C) D { return a.pageLibrary(gtx) }
	case "settings":
		body = func(gtx C) D { return a.pageSettings(gtx) }
	case "search":
		body = func(gtx C) D { return a.pageSearch(gtx) }
	case "legal":
		body = func(gtx C) D { return a.pageLegal(gtx) }
	default:
		body = func(gtx C) D { return a.pageHome(gtx) }
	}
	// colour wash from the banner (home, title and browse pages), then the content, then the nav on top
	{ // every page eases in: a short fade and a small rise
		k := fmt.Sprint(r.kind, "|", r.typ, "|", r.id, "|", r.genre, "|", r.query, "|", r.year)
		if k != uiAnim.pageKey {
			uiAnim.pageKey, uiAnim.pageAt = k, nowMs()
		}
		p := ease(clamp01(float32(nowMs()-uiAnim.pageAt) / 260))
		if p < 1 {
			keepAnimating(gtx)
		}
		o := op.Offset(image.Pt(0, int((1-p)*float32(dp(gtx, 14))))).Push(gtx.Ops)
		f := paint.PushOpacity(gtx.Ops, p)
		body(gtx)
		f.Pop()
		o.Pop()
	}
	a.nav(gtx, r)
	a.handleKeys(gtx, r)
	a.toastLayout(gtx)
	a.layoutUpdate(gtx)
	a.layoutModal(gtx)
	a.layoutTrailer(gtx)
	if a.trailer.open {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameSpace})
			if !ok {
				break
			}
			if ke, is := ev.(key.Event); is && ke.State == key.Press {
				if ke.Name == key.NameSpace {
					if tp := a.trailer.p; tp != nil && a.trailer.playing {
						tp.TogglePause()
					}
				} else {
					a.closeTrailer()
				}
			}
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: "K", Required: key.ModCtrl})
		if !ok {
			break
		}
		if ke, is := ev.(key.Event); is && ke.State == key.Press {
			gtx.Execute(key.FocusCmd{Tag: &a.search})
		}
	}
	if a.needAnim {
		a.needAnim = false
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(60 * time.Millisecond)})
	}
	return D{Size: gtx.Constraints.Max}
}

func (a *App) toastLayout(gtx C) {
	a.mu.Lock()
	msg, until := a.toastMsg, a.toastAt
	a.mu.Unlock()
	if msg == "" || nowMs() > until {
		return
	}
	op.Offset(image.Pt(0, gtx.Constraints.Max.Y-dp(gtx, 70))).Add(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	layout.Center.Layout(g, func(gtx C) D {
		return wrap(gtx, cInk, -1, func(gtx C) D {
			return inset(gtx, 18, 8, 18, 8, func(gtx C) D { return a.label(gtx, 15, cBg, msg, true, 1) })
		})
	})
}

var wasSearch bool
