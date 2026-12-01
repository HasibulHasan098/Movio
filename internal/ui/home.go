package ui

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"image"
	"movio/internal/catalog"
	"movio/internal/gfx"
	"movio/internal/util"
	"strings"
	"time"
)

func (a *App) pageHome(gtx C) D {
	a.mu.Lock()
	rows := append([]row(nil), a.home.rows...)
	heroes := append([]catalog.Meta(nil), a.home.heroes...)
	idx := a.home.heroIdx
	if len(heroes) > 1 && time.Since(a.home.heroAt) > 8*time.Second {
		a.home.heroIdx = (a.home.heroIdx + 1) % len(heroes)
		a.home.heroAt = time.Now()
		idx = a.home.heroIdx
	}
	a.mu.Unlock()
	if len(heroes) > 1 {
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(time.Second)})
	}
	for i := range heroes {
		if a.clk(fmt.Sprint("hp", i)).Clicked(gtx) {
			a.mu.Lock()
			a.home.heroIdx, a.home.heroAt = i, time.Now()
			a.mu.Unlock()
			idx = i
		}
	}
	cont := catalog.DB.Continue()
	wl := mini2meta(catalog.DB.Watchlist())
	n := 1 + len(rows)
	if len(rows) == 0 {
		n += 3 // skeleton rows while the first catalogs load
	}
	if len(wl) > 0 {
		n++
	}
	if len(cont) > 0 {
		n++
	}
	a.page.Axis = layout.Vertical
	return a.page.Layout(gtx, n, func(gtx C, i int) D {
		if i == 0 {
			return a.hero(gtx, heroes, idx)
		}
		i--
		if len(cont) > 0 {
			if i == 0 {
				var ms []catalog.Meta
				for _, p := range cont {
					ms = append(ms, catalog.Meta{ID: p.Mini.ID, Type: p.Mini.Type, Name: p.Mini.Name, Year: p.Mini.Year, Rating: p.Mini.Rating})
				}
				return a.rowWide(gtx, "cont", "Continue Watching", ms, func(k int) cardOpt {
						p := cont[k]
						o := cardOpt{}
						if p.D > 0 {
							o.pg = p.T / p.D * 100
						}
						rt := route{kind: "watch", typ: p.Mini.Type, id: p.Mini.ID, season: p.Season, episode: p.Episode}
						o.watch = &rt
						if p.Season > 0 {
							o.sub = fmt.Sprintf("S%d · E%d", p.Season, p.Episode)
						}
						return o
					})
			}
			i--
		}
		if len(wl) > 0 {
			if i == 0 {
				return a.rowView(gtx, "wl", "My Watchlist", wl, false)
			}
			i--
		}
		if len(rows) == 0 {
			return a.skeletonRow(gtx, i)
		}
		// rows alternate between wide thumbnails, posters and the numbered Top 10, so the page is easy to scan
			items := rows[i].items
			if len(items) > 14 {
				items = items[:14]
			}
			if !rows[i].top && i%3 == 0 {
				return a.rowWide(gtx, fmt.Sprint("w", i), rows[i].title, items, func(int) cardOpt { return cardOpt{} })
			}
			return a.rowView(gtx, fmt.Sprint(i), rows[i].title, items, rows[i].top)
	})
}

func (a *App) hero(gtx C, heroes []catalog.Meta, idx int) D {
	return a.heroAt(gtx, heroes, idx, dp(gtx, 66)) // the top bar floats over the page, so the card starts below it
}

func (a *App) heroAt(gtx C, heroes []catalog.Meta, idx int, top int) D {
	// a floating rounded card with margins around it (Netflix TV style): art fills the card, the title sits bottom-left,
	// the rating badge bottom-right, the poster picker below the title
	mx := dp(gtx, 24)
	w := gtx.Constraints.Max.X - 2*mx
	h := a.size.Y * 56 / 100
	if h < dp(gtx, 360) {
		h = dp(gtx, 360)
	}
	rad := dp(gtx, 22)
	off := op.Offset(image.Pt(mx, top)).Push(gtx.Ops)
	defer off.Pop()
	total := D{Size: image.Pt(gtx.Constraints.Max.X, h+top+dp(gtx, 40))}
	if len(heroes) == 0 {
		fillRR(gtx, a.pulse(), image.Pt(w, h), rad)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		a.loadingBlock(g, "Loading your picks…")
		return total
	}
	m := heroes[idx%len(heroes)]
	if len(heroes) > 1 { // warm the next backdrop so rotation never flashes
		nx := heroes[(idx+1)%len(heroes)]
		a.imgOp(catalog.BackdropURL(nx.ID, nx.Background))
	}
	a.ambientGlow(gtx, catalog.BackdropURL(m.ID, m.Background), w, h, rad)
	a.cover(gtx, catalog.BackdropURL(m.ID, m.Background), w, h, rad)
	// darken the lower-left so the title reads on any art
	for k := 0; k < 20; k++ {
		paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 9), gfx.SqClip(gtx.Ops, image.Rect(0, h*(k+4)/26, w, h), rad))
	}
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	typ := map[string]string{"movie": "MOVIE", "series": "SERIES"}[m.Type]
	layout.Inset{Left: unit.Dp(28), Bottom: unit.Dp(26), Right: unit.Dp(28)}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.End}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							if typ == "" {
								return D{}
							}
							if m.Logo != "" { // title art already says what it is
								if _, ok := a.imgOp(m.Logo); ok {
									return D{}
								}
							}
							return inset(gtx, 0, 0, 0, 10, func(gtx C) D { return a.label(gtx, 12, cMut, typ, true, 1) })
						}),
						layout.Rigid(func(gtx C) D {
							if m.Logo != "" {
								if _, ok := a.imgOp(m.Logo); ok {
									return inset(gtx, 0, 0, 0, 10, func(gtx C) D { return a.fit(gtx, m.Logo, dp(gtx, 400), dp(gtx, 110)) })
								}
							}
							gtx.Constraints.Max.X = dp(gtx, 620)
							return inset(gtx, 0, 0, 0, 8, func(gtx C) D { return a.label(gtx, 38, cInk, m.Name, true, 1) })
						}),
						layout.Rigid(func(gtx C) D {
							meta := strings.Join(util.FilterEmpty(map[string]string{"movie": "Movie", "series": "Show"}[m.Type], strings.Join(firstN(m.Genres, 2), " · "), m.YearStr(), m.Runtime), "  •  ")
							return inset(gtx, 0, 0, 0, 14, func(gtx C) D { return a.label(gtx, 14, rgb(0xee, 0xea, 0xe0), meta, true, 1) })
						}),
						layout.Rigid(func(gtx C) D {
							return layout.Flex{}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
										return a.capsuleI(gtx, a.clk("heroplay"), "play", "Play", cInk, cBg, 42)
									})
								}),
								layout.Rigid(func(gtx C) D { return a.capsuleI(gtx, a.clk("herodet"), "info", "Details", alpha(cS3, 215), cInk, 42) }))
						}),
					)
				}),
				layout.Rigid(func(gtx C) D {
					if m.Rating == "" {
						return D{}
					}
					return wrap(gtx, alpha(rgb(0x18, 0x18, 0x18), 200), -1, func(gtx C) D {
						return inset(gtx, 12, 7, 12, 7, func(gtx C) D {
							return a.label(gtx, 13, cInk, "IMDb "+m.Rating, true, 1)
						})
					})
				}))
		})
	})
	// poster picker (the box art tells you which title it is; hover shows the name)
	layout.Inset{Right: unit.Dp(28), Top: unit.Dp(18)}.Layout(g, func(gtx C) D {
		return layout.NE.Layout(gtx, func(gtx C) D {
			var kids []layout.FlexChild
			for i := range heroes {
				i := i
				kids = append(kids, layout.Rigid(func(gtx C) D {
					on := i == idx%len(heroes)
					return inset(gtx, 6, 0, 0, 0, func(gtx C) D {
						c := a.clk(fmt.Sprint("hp", i))
						tw, th := dp(gtx, 36), dp(gtx, 54)
						if on {
							tw, th = dp(gtx, 44), dp(gtx, 66)
						}
						d := c.Layout(gtx, func(gtx C) D {
							d := a.cover(gtx, catalog.PosterURL(heroes[i].ID, heroes[i].Poster), tw, th, dp(gtx, 8))
							if !on {
								paint.FillShape(gtx.Ops, alpha(cBg, 130), gfx.SqClip(gtx.Ops, image.Rectangle{Max: d.Size}, dp(gtx, 8)))
							}
							return d
						})
						a.tipBelow(gtx, c, heroes[i].Name, tw, th)
						return d
					})
				}))
			}
			return layout.Flex{Alignment: layout.Start}.Layout(gtx, kids...)
		})
	})
	if a.clk("heroplay").Clicked(gtx) {
		a.go_(route{kind: "watch", typ: m.Type, id: m.ID})
	}
	if a.clk("herodet").Clicked(gtx) {
		a.go_(route{kind: "title", typ: m.Type, id: m.ID})
	}
	return total
}
