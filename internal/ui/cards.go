package ui

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"strings"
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
	glow := c.Glow(gtx)
	if glow >= 1 {
		a.warm(m)
	}
	d := c.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				d := a.cover(gtx, catalog.PosterHD(m.ID, m.Poster), pw, ph, dp(gtx, 16))
				if glow > 0 { // a light veil marks the card under the pointer (same corners as the picture)
					paint.FillShape(gtx.Ops, alpha(rgb(255, 255, 255), uint8(26*glow)), gfx.SqClip(gtx.Ops, image.Rectangle{Max: image.Pt(pw, ph)}, dp(gtx, 16)))
				}
				if o.pg > 0 {
					bw := int(float64(pw) * o.pg / 100)
					paint.FillShape(gtx.Ops, alpha(rgb(255, 255, 255), 70), clip.Rect{Min: image.Pt(0, ph-dp(gtx, 4)), Max: image.Pt(pw, ph)}.Op())
					paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, ph-dp(gtx, 4)), Max: image.Pt(bw, ph)}.Op())
				}
				return d
			}),
			layout.Rigid(func(gtx C) D { return a.cardCaption(gtx, m, pw, o) }))
	})
	if o.remove != nil {
		st := op.Offset(image.Pt(pw-dp(gtx, 32), dp(gtx, 8))).Push(gtx.Ops)
		rm.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(dp(gtx, 24), dp(gtx, 24)))
			return wrap(gtx, alpha(rgb(0, 0, 0), 190), -1, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(dp(gtx, 24), dp(gtx, 24)))
				return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, "close", dp(gtx, 14), cInk) })
			})
		})
		st.Pop()
	}
	a.rightClick(gtx, key, d.Size, func() { a.openCtx(m, o) })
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
	return a.rowGen(gtx, id, title, top, len(items), func(gtx C, i int) D {
		if top {
			return a.topCard(gtx, i, a.clk(fmt.Sprintf("c-%s-%d", id, i)).Hovered(), func(gtx C) D { return a.card(gtx, items[i], fmt.Sprintf("c-%s-%d", id, i), catalog.DB.CardWidth()) })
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
	return a.wideCardW(gtx, m, key, o, dp(gtx, catalog.DB.CardWidth()*3/2+40))
}

// wideCardW is a wide card of pw pixels: the title's backdrop with its logo at the lower left.
func (a *App) wideCardW(gtx C, m catalog.Meta, key string, o cardOpt, pw int) D {
	ph := pw * 9 / 16
	r := dp(gtx, 22)
	typ := m.Type
	if typ == "" {
		typ = "movie"
	}
	art := catalog.ArtFor(m.ID, typ, m.TMDB, a.inv)
	src := art.Small
	if src == "" && strings.Contains(m.Background, "image.tmdb.org/t/p/original") {
		src = strings.Replace(m.Background, "/t/p/original", "/t/p/w780", 1)
	}
	if src == "" {
		src = catalog.ThumbURL(m.ID, m.Background)
	}
	c := a.clk(key)
	rm := a.clk(key + "-x")
	if o.remove != nil && rm.Clicked(gtx) {
		o.remove()
	}
	glow := c.Glow(gtx)
	if glow >= 1 {
		a.warm(m)
	}
	d := c.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				d := a.cover(gtx, src, pw, ph, r)
				fs := gfx.SqClip(gtx.Ops, image.Rectangle{Max: image.Pt(pw, ph)}, r).Push(gtx.Ops) // the fade follows the rounded corners
				vfade(gtx, image.Rect(0, 0, pw, ph), rgb(0, 0, 0), ph*45/100, ph, 0, 215)
				fs.Pop()
				if glow > 0 {
					paint.FillShape(gtx.Ops, alpha(rgb(255, 255, 255), uint8(22*glow)), gfx.SqClip(gtx.Ops, image.Rectangle{Max: image.Pt(pw, ph)}, r))
				}
				// the title's own logo at the lower left (its name when there is none), the kind at the upper left
				g := gtx
				g.Constraints = layout.Exact(image.Pt(pw, ph))
				layout.SW.Layout(g, func(gtx C) D {
					return inset(gtx, 16, 0, 16, 16, func(gtx C) D {
						gtx.Constraints.Max.X = pw * 55 / 100
						if art.Logo != "" {
							if _, ok := a.imgOp(art.Logo); ok {
								return a.fit(gtx, art.Logo, pw*45/100, dp(gtx, 54))
							}
						}
						return a.label(gtx, 15, cInk, m.Name, true, 2)
					})
				})
				tag := "Movie"
				if m.Type == "series" {
					tag = "Series"
				}
				if o.sub != "" {
					tag = "Series | " + strings.ReplaceAll(o.sub, " · ", " ")
				}
				st := op.Offset(image.Pt(dp(gtx, 16), dp(gtx, 14))).Push(gtx.Ops)
				a.label(gtx, 11, alpha(cInk, 190), tag, true, 1)
				st.Pop()
				return d
			}),
			layout.Rigid(func(gtx C) D {
				if o.watch == nil { // Continue Watching: a thin bar under the card shows how far you are
					return D{}
				}
				bh := dp(gtx, 5)
				st := op.Offset(image.Pt(0, dp(gtx, 10))).Push(gtx.Ops)
				fillRR(gtx, cS2, image.Pt(pw, bh), bh/2)
				if o.pg > 0 {
					fillRR(gtx, cAcc, image.Pt(int(float64(pw)*o.pg/100), bh), bh/2)
				}
				st.Pop()
				return D{Size: image.Pt(pw, bh+dp(gtx, 10))}
			}))
	})
	if o.remove != nil {
		bs := dp(gtx, 30)
		st := op.Offset(image.Pt(pw-bs-dp(gtx, 12), dp(gtx, 12))).Push(gtx.Ops)
		rm.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(bs, bs))
			return wrap(gtx, alpha(rgb(0, 0, 0), 150), -1, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(bs, bs))
				return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, "close", dp(gtx, 16), cInk) })
			})
		})
		st.Pop()
	}
	a.rightClick(gtx, key, d.Size, func() { a.openCtx(m, o) })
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
	return a.rowGen(gtx, id, title, false, n, item)
}

func (a *App) rowGen(gtx C, id, title string, top bool, n int, item func(gtx C, i int) D) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if top {
				return inset(gtx, a.gut(gtx), 24, a.gut(gtx), 10, func(gtx C) D { return a.topHeading(gtx) })
			}
			return inset(gtx, a.gut(gtx), 22, a.gut(gtx), 10, func(gtx C) D { return a.rowTitle(gtx, title) })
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
			d := layout.Inset{Left: a.gutDp(gtx)}.Layout(gtx, func(gtx C) D {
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
			if isAndroid { // a finger scrolls the row; no arrow buttons
				return d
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
			return inset(gtx, a.pad(gtx), 18, 0, 8, func(gtx C) D {
				sz := image.Pt(dp(gtx, 170+30*(i%2)), dp(gtx, 20))
				fillRR(gtx, a.pulse(), sz, dp(gtx, 10))
				return D{Size: sz}
			})
		}),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, a.pad(gtx), 0, 0, 0, func(gtx C) D {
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

// cardCaption is the line of text under a poster: the title, then the rating, year and kind, like the streaming site.
func (a *App) cardCaption(gtx C, m catalog.Meta, pw int, o cardOpt) D {
	gtx.Constraints.Max.X = pw
	gtx.Constraints.Min.X = 0
	kind := "Movie"
	if m.Type == "series" {
		kind = "Series"
	}
	sub := []string{m.YearStr(), kind}
	if o.sub != "" {
		sub = []string{o.sub}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 2, 10, 0, 0, func(gtx C) D { return a.label(gtx, 13, cInk, m.Name, true, 1) })
		}),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 2, 3, 0, 0, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						if m.Rating == "" || o.sub != "" {
							return D{}
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.ico(gtx, "star", dp(gtx, 12), rgb(0xf5, 0xb4, 0x0a)) }),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 3, 0, 6, 0, func(gtx C) D { return a.label(gtx, 11, cMut, m.Rating+"  ·", false, 1) })
							}))
					}),
					layout.Rigid(func(gtx C) D {
						t := ""
						for i, p := range sub {
							if p == "" {
								continue
							}
							if t != "" {
								t += "  ·  "
							}
							t += p
							_ = i
						}
						return a.label(gtx, 11, cMut, t, false, 1)
					}))
			})
		}))
}
