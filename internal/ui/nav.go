package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"image"
	"movio/internal/catalog"
	"strings"
	"time"
)

func (a *App) nav(gtx C, r route) {
	h := dp(gtx, 60)
	w := gtx.Constraints.Max.X
	paint.FillShape(gtx.Ops, cBg, clip.Rect{Max: image.Pt(w, h)}.Op())
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	wide := w >= dp(gtx, 1000)
	badge := w >= dp(gtx, 1250)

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
	brand := func(gtx C) D {
		return inset(gtx, 16, 0, 0, 0, func(gtx C) D {
			return a.clk("brand").Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return logo(gtx, dp(gtx, 40)) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 8, 0, 8, 0, func(gtx C) D { return a.label(gtx, 22, cAcc, "Movio", true, 1) })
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
				col, bg := cMut, alpha(cS2, 0)
				if on {
					col, bg = cInk, cS2
				}
				return inset(gtx, 0, 0, 4, 0, func(gtx C) D { return a.capsule(gtx, a.clk("tab"+t.label), t.label, bg, col, 32) })
			}))
		}
		return layout.Flex{}.Layout(gtx, kids...)
	}
	right := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				if !badge {
					return D{}
				}
				return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
					return wrap(gtx, cS2, -1, func(gtx C) D {
						return inset(gtx, 12, 0, 12, 0, func(gtx C) D {
							gtx.Constraints.Min.Y = dp(gtx, 30)
							return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 12, cOk, "AD-FREE", true, 1) })
						})
					})
				})
			}),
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
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, brand) }),
		layout.Rigid(func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D { return inset(gtx, 14, 0, 0, 0, tabs) })
		}),
		layout.Flexed(1, a.moveArea),
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, right) }),
	)

	if a.clk("brand").Clicked(gtx) {
		a.go_(route{kind: "home"})
	}
	for _, t := range []struct{ label, k, typ string }{{"Home", "home", ""}, {"Movies", "browse", "movie"}, {"Series", "browse", "series"}, {"Anime", "browse", "anime"}, {"My List", "library", ""}} {
		if a.clk("tab" + t.label).Clicked(gtx) {
			a.go_(route{kind: t.k, typ: t.typ})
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
func (a *App) submitSearch(q string) {
	var all []catalog.Meta
	for _, t := range []string{"movie", "series"} {
		all = append(all, catalog.Search(t, q)...)
	}
	best, score := catalog.Meta{}, 0
	for _, m := range all {
		if sc := relevance(m.Name, strings.ToLower(q)); sc > score {
			best, score = m, sc
		}
	}
	a.searchAt = time.Time{}
	if score >= 800 && best.ID != "" {
		a.go_(route{kind: "title", typ: best.Type, id: best.ID})
		return
	}
	a.openSearch(q)
}

// openSearch shows results; typing again while already on results replaces them (no history spam).
func (a *App) openSearch(q string) {
	a.mu.Lock()
	cur := a.cur
	a.mu.Unlock()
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
