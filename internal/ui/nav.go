package ui

import (
	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"image"
	"strings"
	"time"
)

func (a *App) nav(gtx C, r route) {
	if a.compact(gtx) {
		a.navCompact(gtx, r)
		return
	}
	h := dp(gtx, 60)
	w := gtx.Constraints.Max.X
	a.navBg(gtx, r, h)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	wide := w >= dp(gtx, 1000)

	// Editor.Layout consumes its events, so read them first
	for {
		ev, ok := a.search.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			if q := strings.TrimSpace(a.search.Text()); q != "" {
				go a.submitSearch(q)
			}
		case widget.ChangeEvent:
			a.searchAt = time.Now().Add(450 * time.Millisecond)
			a.searchQ = strings.TrimSpace(a.search.Text())
		}
	}
	a.mu.Lock()
	canBack := len(a.stack) > 0
	a.mu.Unlock()
	backBtn := func(gtx C) D {
		if !canBack {
			return D{}
		}
		c := a.clk("navback")
		return inset(gtx, 12, 0, 0, 0, func(gtx C) D {
			s := dp(gtx, 38)
			d := c.Layout(gtx, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				fillRR(gtx, mixc(alpha(rgb(0, 0, 0), 110), alpha(rgb(255, 255, 255), 40), c.Glow(gtx)), image.Pt(s, s), s/2)
				return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, "arrowLeft", dp(gtx, 20), cInk) })
			})
			a.tipBelowLeft(gtx, c, "Back  (Esc)", d.Size.Y)
			return d
		})
	}
	brand := func(gtx C) D {
		return inset(gtx, 10, 0, 0, 0, func(gtx C) D {
			return a.clk("brand").Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return logo(gtx, dp(gtx, 40)) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 8, 0, 8, 0, func(gtx C) D { return a.label(gtx, 24, cAcc, "MOVIO", true, 1) })
					}))
			})
		})
	}
	tabs := func(gtx C) D {
		list := []struct{ k, label, typ string }{{"home", "Home", ""}, {"browse", "Movies", "movie"}, {"browse", "Series", "series"}, {"browse", "Anime", "anime"}, {"library", "My List", ""}}
		var kids []layout.FlexChild
		for _, t := range list {
			t := t
			on := r.kind == t.k && (t.k != "browse" || (r.typ == t.typ && r.query == ""))
			kids = append(kids, layout.Rigid(func(gtx C) D {
				col := rgb(0xe5, 0xe5, 0xe5)
				if on {
					col = cInk
				}
				c := a.clk("tab" + t.label)
				return c.Layout(gtx, func(gtx C) D {
					hov := c.Hovered()
					cc := col
					if !on && !hov {
						cc = alpha(col, 200)
					}
					return inset(gtx, 10, 0, 10, 0, func(gtx C) D { return a.label(gtx, 14, cc, t.label, on, 1) })
				})
			}))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
	}
	right := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				sw := dp(gtx, 250)
				if !wide {
					sw = dp(gtx, 190)
				}
				gtx.Constraints.Max.X, gtx.Constraints.Min.X = sw, sw
				clear := a.clk("searchclear")
				if clear.Clicked(gtx) {
					a.search.SetText("")
					a.searchQ = ""
					a.searchAt = time.Time{}
				}
				return wrap(gtx, cS1, dp(gtx, 17), func(gtx C) D {
					gtx.Constraints.Min.Y = dp(gtx, 34)
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							ic := a.clk("searchico")
							if ic.Clicked(gtx) {
								gtx.Execute(key.FocusCmd{Tag: &a.search})
							}
							return ic.Layout(gtx, func(gtx C) D {
								return layout.Center.Layout(gtx, func(gtx C) D {
									return inset(gtx, 12, 0, 6, 0, func(gtx C) D { return a.icon(gtx, "", 14, cMut) })
								})
							})
						}),
						layout.Flexed(1, func(gtx C) D {
							// the editor fills the whole slot so a click anywhere in the field focuses it
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							gtx.Constraints.Min.Y = dp(gtx, 34)
							return layout.Inset{Left: unit.Dp(8), Top: unit.Dp(7)}.Layout(gtx, func(gtx C) D {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return material_editor(a, &a.search, "Search titles…").Layout(gtx)
							})
						}),
						layout.Rigid(func(gtx C) D {
							if a.search.Text() == "" {
								return D{Size: image.Pt(dp(gtx, 10), 1)}
							}
							return a.iconBtn(gtx, clear, "close", 12, cMut, 30)
						}))
				})
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 4, 0, 6, 0, func(gtx C) D { return a.iconBtn(gtx, a.clk("settings"), "gear", 20, cMut, 36) })
			}),
			layout.Rigid(func(gtx C) D { return a.winControls(gtx, h) }),
		)
	}
	layout.Flex{Alignment: layout.Middle}.Layout(g,
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, backBtn) }),
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, brand) }),
		layout.Rigid(func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D { return inset(gtx, 14, 0, 0, 0, tabs) })
		}),
		layout.Flexed(1, a.moveArea),
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, right) }),
	)

	if a.clk("brand").Clicked(gtx) {
		a.goRoot(route{kind: "home"})
	}
	if a.clk("navback").Clicked(gtx) {
		a.goBack()
	}
	if a.focusSearch {
		a.focusSearch = false
		gtx.Execute(key.FocusCmd{Tag: &a.search})
	}
	for _, t := range []struct{ label, k, typ string }{{"Home", "home", ""}, {"Movies", "browse", "movie"}, {"Series", "browse", "series"}, {"Anime", "browse", "anime"}, {"My List", "library", ""}} {
		if a.clk("tab" + t.label).Clicked(gtx) {
			a.goRoot(route{kind: t.k, typ: t.typ})
		}
	}
	if a.clk("settings").Clicked(gtx) {
		a.go_(route{kind: "settings"})
	}
	if len(a.searchQ) > 2 && !a.searchAt.IsZero() {
		if time.Now().After(a.searchAt) {
			q := a.searchQ
			a.searchAt = time.Time{}
			a.openSearch(q)
		} else {
			gtx.Execute(op.InvalidateCmd{At: a.searchAt})
		}
	}
}

// submitSearch: Enter on an exact title opens it directly, otherwise show results.
// submitSearch always shows the list of results (it never jumps straight into one title).
func (a *App) submitSearch(q string) {
	a.searchAt = time.Time{}
	a.openSearch(q)
}

// openSearch shows results; typing again while already on results replaces them (no history spam).
func (a *App) openSearch(q string) {
	a.mu.Lock()
	cur := a.cur
	a.mu.Unlock()
	if cur.kind == "search" { // the phone's search page shows its own results
		go a.loadBrowse(route{kind: "browse", typ: "all", query: q})
		a.inv()
		return
	}
	r := route{kind: "browse", typ: "all", query: q}
	if cur.kind == "browse" && cur.query != "" {
		a.mu.Lock()
		a.cur = r
		a.mu.Unlock()
		a.enter(r)
		return
	}
	a.go_(r)
}

// navBg paints the top bar's backdrop: clear at the top of a page (the banner shows through), solid once it scrolls.
func (a *App) navBg(gtx C, r route, h int) {
	w := gtx.Constraints.Max.X
	// transparent while the page is at the top (the banner light shows through), solid once it scrolls
	na := uint8(255)
	if r.kind == "home" || r.kind == "title" || r.kind == "browse" && r.query == "" {
		sy := 100000
		if a.page.Position.First == 0 {
			sy = a.page.Position.Offset
		}
		if sy < dp(gtx, 80) {
			na = uint8(255 * sy / dp(gtx, 80))
		}
	}
	if na > 0 {
		paint.FillShape(gtx.Ops, alpha(cBg, na), clip.Rect{Max: image.Pt(w, h)}.Op())
	}
	if na < 255 { // Netflix's top bar: a black fade from the top edge while the page is at the top
		stk := clip.Rect(image.Rect(0, 0, w, h+dp(gtx, 30))).Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Stop2: f32.Pt(0, float32(h+dp(gtx, 30))), Color1: alpha(rgb(0, 0, 0), uint8(190*(255-int(na))/255)), Color2: alpha(rgb(0, 0, 0), 0)}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		stk.Pop()
	}
}
