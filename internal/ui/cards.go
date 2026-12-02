package ui

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"movio/internal/catalog"
	"movio/internal/gfx"
)

func (a *App) card(gtx C, m catalog.Meta, key string, w int) D {
	return a.cardX(gtx, m, key, w, cardOpt{})
}

func (a *App) cardX(gtx C, m catalog.Meta, key string, w int, o cardOpt) D {
	pw := dp(gtx, w)
	ph := pw * 3 / 2
	c := a.clk(key)
	rm := a.clk(key + "-x")
	if o.remove != nil && rm.Clicked(gtx) {
		o.remove()
	}
	hov := c.Hovered()
	d := c.Layout(gtx, func(gtx C) D {
		// Netflix cards are just the picture; the name and details appear when you point at one
		d := a.cover(gtx, catalog.PosterURL(m.ID, m.Poster), pw, ph, dp(gtx, 4))
		if hov {
			vfade(gtx, image.Rect(0, ph*45/100, pw, ph), rgb(0, 0, 0), ph*45/100, ph, 0, 235)
			sub := m.YearStr()
			if o.sub != "" {
				sub = o.sub
			}
			st := op.Offset(image.Pt(dp(gtx, 10), 0)).Push(gtx.Ops)
			g := gtx
			g.Constraints = layout.Exact(image.Pt(pw-dp(gtx, 20), ph-dp(gtx, 10)))
			layout.S.Layout(g, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cInk, m.Name, true, 2) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 2, 0, 0, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									if m.Rating == "" {
										return D{}
									}
									return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.label(gtx, 12, cOk, m.Rating, true, 1) })
								}),
								layout.Rigid(func(gtx C) D { return a.label(gtx, 12, rgb(0xe5, 0xe5, 0xe5), sub, false, 1) }))
						})
					}))
			})
			st.Pop()
			// white outline like Netflix's focus ring
			paint.FillShape(gtx.Ops, alpha(rgb(255, 255, 255), 230), clip.Stroke{Path: clip.RRect{Rect: image.Rectangle{Max: image.Pt(pw, ph)}, NE: dp(gtx, 4), NW: dp(gtx, 4), SE: dp(gtx, 4), SW: dp(gtx, 4)}.Path(gtx.Ops), Width: float32(dp(gtx, 2))}.Op())
		}
		if o.pg > 0 {
			bw := int(float64(pw) * o.pg / 100)
			paint.FillShape(gtx.Ops, alpha(rgb(255, 255, 255), 70), clip.Rect{Min: image.Pt(0, ph-dp(gtx, 4)), Max: image.Pt(pw, ph)}.Op())
			paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, ph-dp(gtx, 4)), Max: image.Pt(bw, ph)}.Op())
		}
		return d
	})
	if o.remove != nil {
		st := op.Offset(image.Pt(pw-dp(gtx, 32), dp(gtx, 8))).Push(gtx.Ops)
		rm.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(dp(gtx, 24), dp(gtx, 24)))
			return wrap(gtx, alpha(rgb(0, 0, 0), 190), -1, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(dp(gtx, 24), dp(gtx, 24)))
				return layout.Center.Layout(gtx, func(gtx C) D { return a.icon(gtx, "", 12, cInk) })
			})
		})
		st.Pop()
	}
	if c.Clicked(gtx) {
		if o.watch != nil {
			a.go_(*o.watch)
		} else {
			a.go_(route{kind: "title", typ: m.Type, id: m.ID})
		}
	}
	return d
}

func (a *App) rowView(gtx C, id, title string, items []catalog.Meta, top bool) D {
	return a.rowGeneric(gtx, id, title, len(items), func(gtx C, i int) D {
		if top {
			return layout.Flex{Alignment: layout.End}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return a.label(gtx, 72, cS3, fmt.Sprint(i+1), true, 1)
				}),
				layout.Rigid(func(gtx C) D { return a.card(gtx, items[i], fmt.Sprintf("c-%s-%d", id, i), catalog.DB.CardWidth()) }))
		}
		return a.card(gtx, items[i], fmt.Sprintf("c-%s-%d", id, i), catalog.DB.CardWidth())
	})
}

// rowWide is a row of 16:9 thumbnails (Netflix style): Continue Watching shows a progress bar on each.
func (a *App) rowWide(gtx C, id, title string, items []catalog.Meta, opts func(i int) cardOpt) D {
	return a.rowGeneric(gtx, id, title, len(items), func(gtx C, i int) D {
		return a.wideCard(gtx, items[i], fmt.Sprintf("w-%s-%d", id, i), opts(i))
	})
}

func (a *App) wideCard(gtx C, m catalog.Meta, key string, o cardOpt) D {
	cw := catalog.DB.CardWidth()
	pw := dp(gtx, cw*3/2+40)
	ph := pw * 9 / 16
	c := a.clk(key)
	d := c.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				d := a.cover(gtx, catalog.ThumbURL(m.ID, m.Background), pw, ph, dp(gtx, 4))
				for k := 0; k < 4; k++ { // soft fade at the bottom
					paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 34), gfx.SqClip(gtx.Ops, image.Rect(0, ph*(k+2)/6, pw, ph), dp(gtx, 4)))
				}
				if o.pg > 0 {
					bw := int(float64(pw-dp(gtx, 24)) * o.pg / 100)
					st := op.Offset(image.Pt(dp(gtx, 12), ph-dp(gtx, 12))).Push(gtx.Ops)
					fillRR(gtx, alpha(rgb(255, 255, 255), 80), image.Pt(pw-dp(gtx, 24), dp(gtx, 4)), dp(gtx, 2))
					fillRR(gtx, cAcc, image.Pt(bw, dp(gtx, 4)), dp(gtx, 2))
					st.Pop()
				}
				return d
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = pw
				return inset(gtx, 2, 8, 0, 1, func(gtx C) D { return a.label(gtx, 14, cInk, m.Name, true, 1) })
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = pw
				sub := m.YearStr()
				if o.sub != "" {
					sub = o.sub
				}
				return inset(gtx, 2, 0, 0, 0, func(gtx C) D { return a.label(gtx, 12, cMut, sub, false, 1) })
			}))
	})
	if c.Clicked(gtx) {
		if o.watch != nil {
			a.go_(*o.watch)
		} else {
			a.go_(route{kind: "title", typ: m.Type, id: m.ID})
		}
	}
	return d
}

func (a *App) rowGeneric(gtx C, id, title string, n int, item func(gtx C, i int) D) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 48, 20, 48, 8, func(gtx C) D { return a.label(gtx, 21, cInk, title, true, 1) })
		}),
		layout.Rigid(func(gtx C) D {
			l := a.list("row-"+id, layout.Horizontal)
			prev, next := a.clk("rowl-"+id), a.clk("rowr-"+id)
			if prev.Clicked(gtx) {
				l.ScrollBy(-4)
			}
			if next.Clicked(gtx) {
				l.ScrollBy(4)
			}
			d := layout.Inset{Left: 48}.Layout(gtx, func(gtx C) D {
				return l.Layout(gtx, n, func(gtx C, i int) D {
					return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return item(gtx, i) })
				})
			})
			// scroll arrows, vertically centred on the posters
			bs := dp(gtx, 44)
			y := (d.Size.Y - bs) / 2
			arrow := func(c *Clk, ic string, x int) {
				st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
				g := gtx
				g.Constraints = layout.Exact(image.Pt(bs, bs))
				c.Layout(g, func(gtx C) D {
					fillRR(gtx, alpha(rgb(0, 0, 0), 230), image.Pt(bs, bs), bs/2)
					return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 20), cInk) })
				})
				st.Pop()
			}
			if l.Position.First > 0 || l.Position.Offset > 0 {
				arrow(prev, "arrowLeft", dp(gtx, 8))
			}
			if l.Position.BeforeEnd {
				arrow(next, "arrowRight", gtx.Constraints.Max.X-bs-dp(gtx, 8))
			}
			return d
		}),
	)
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// skeletonRow: breathing placeholder cards shown while a catalog row loads.
func (a *App) skeletonRow(gtx C, i int) D {
	cw := catalog.DB.CardWidth()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 24, 18, 0, 8, func(gtx C) D {
				sz := image.Pt(dp(gtx, 170+30*(i%2)), dp(gtx, 20))
				fillRR(gtx, a.pulse(), sz, dp(gtx, 10))
				return D{Size: sz}
			})
		}),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 24, 0, 0, 0, func(gtx C) D {
				var kids []layout.FlexChild
				for k := 0; k < 9; k++ {
					kids = append(kids, layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
							sz := image.Pt(dp(gtx, cw), dp(gtx, cw)*3/2)
							fillRR(gtx, a.pulse(), sz, dp(gtx, 14))
							return D{Size: sz}
						})
					}))
				}
				return layout.Flex{}.Layout(gtx, kids...)
			})
		}))
}
