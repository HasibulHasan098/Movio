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
				return a.rowView(gtx, "cont", "Continue Watching", ms, false)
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
		return a.rowView(gtx, fmt.Sprint(i), rows[i].title, rows[i].items, rows[i].top)
	})
}

func (a *App) hero(gtx C, heroes []catalog.Meta, idx int) D {
	w := gtx.Constraints.Max.X
	h := a.size.Y * 62 / 100
	if h < dp(gtx, 380) {
		h = dp(gtx, 380)
	}
	if len(heroes) == 0 {
		fillRR(gtx, a.pulse(), image.Pt(w, h), 0)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		a.loadingBlock(g, "Loading your picks…")
		return D{Size: image.Pt(w, h+dp(gtx, 10))}
	}
	m := heroes[idx%len(heroes)]
	if len(heroes) > 1 { // warm the next backdrop so rotation never flashes
		nx := heroes[(idx+1)%len(heroes)]
		a.imgOp(catalog.BackdropURL(nx.ID, nx.Background))
	}
	a.cover(gtx, catalog.BackdropURL(m.ID, m.Background), w, h, 0)
	paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 125), clip.Rect{Max: image.Pt(w, h)}.Op())
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: 24, Bottom: 116}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 560)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if m.Logo != "" {
						if _, ok := a.imgOp(m.Logo); ok {
							return inset(gtx, 0, 0, 0, 4, func(gtx C) D { return a.fit(gtx, m.Logo, dp(gtx, 420), dp(gtx, 120)) })
						}
					}
					return a.label(gtx, 40, cInk, m.Name, true, 2)
				}),
				layout.Rigid(func(gtx C) D {
					meta := strings.Join(util.FilterEmpty(m.YearStr(), map[string]string{"movie": "Movie", "series": "Series"}[m.Type], strings.Join(firstN(m.Genres, 3), " · ")), "  ·  ")
					return inset(gtx, 0, 6, 0, 6, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								if m.Rating == "" {
									return D{}
								}
								return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
									return wrap(gtx, cGold, -1, func(gtx C) D {
										return inset(gtx, 8, 1, 8, 1, func(gtx C) D { return a.label(gtx, 13, rgb(0, 0, 0), "IMDb "+m.Rating, true, 1) })
									})
								})
							}),
							layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cMut, meta, false, 1) }))
					})
				}),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 0, 14, func(gtx C) D { return a.label(gtx, 15, rgb(0xdd, 0xd9, 0xd0), m.Description, false, 3) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
								return a.capsuleI(gtx, a.clk("heroplay"), "play", "Play", cInk, cBg, 44)
							})
						}),
						layout.Rigid(func(gtx C) D { return a.capsuleI(gtx, a.clk("herodet"), "info", "Details", alpha(cS3, 230), cInk, 44) }))
				}),
			)
		})
	})
	// poster picker (like Netflix: the box art tells you which title it is; hover shows the name)
	layout.Inset{Left: 24, Bottom: 14}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			var kids []layout.FlexChild
			for i := range heroes {
				i := i
				kids = append(kids, layout.Rigid(func(gtx C) D {
					on := i == idx%len(heroes)
					return inset(gtx, 0, 0, 8, 0, func(gtx C) D {
						c := a.clk(fmt.Sprint("hp", i))
						tw, th := dp(gtx, 46), dp(gtx, 69)
						if on {
							tw, th = dp(gtx, 56), dp(gtx, 84)
						}
						d := c.Layout(gtx, func(gtx C) D {
							d := a.cover(gtx, catalog.PosterURL(heroes[i].ID, heroes[i].Poster), tw, th, dp(gtx, 9))
							if !on {
								paint.FillShape(gtx.Ops, alpha(cBg, 130), gfx.SqClip(gtx.Ops, image.Rectangle{Max: d.Size}, dp(gtx, 9)))
							}
							return d
						})
						a.tip(gtx, c, heroes[i].Name, tw)
						return d
					})
				}))
			}
			return layout.Flex{Alignment: layout.End}.Layout(gtx, kids...)
		})
	})
	if a.clk("heroplay").Clicked(gtx) {
		a.go_(route{kind: "watch", typ: m.Type, id: m.ID})
	}
	if a.clk("herodet").Clicked(gtx) {
		a.go_(route{kind: "title", typ: m.Type, id: m.ID})
	}
	return D{Size: image.Pt(w, h+dp(gtx, 6))}
}
