package ui

import (
	"fmt"
	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"image"
	"image/color"
	"movio/internal/catalog"
	"movio/internal/gfx"
	"movio/internal/track"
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
	soon := track.Upcoming()
	if len(soon) > 14 {
		soon = soon[:14]
	}
	recs := mini2meta(track.Recommended())
	// the rows that belong to this person come first, then the catalog rows
	var mine []func(gtx C) D
	if len(cont) > 0 {
		mine = append(mine, func(gtx C) D {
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
				id := p.Mini.ID
				o.remove = func() { catalog.DB.RemoveTitle(id); a.inv() }
				rt := route{kind: "watch", typ: p.Mini.Type, id: p.Mini.ID, season: p.Season, episode: p.Episode}
				o.watch = &rt
				if p.Season > 0 {
					o.sub = fmt.Sprintf("S%d · E%d", p.Season, p.Episode)
				}
				return o
			})
		})
	}
	a.mu.Lock()
	fy := append([]row(nil), a.home.fy...)
	a.mu.Unlock()
	for i, r := range fy { // rows built from the welcome questions
		i, r := i, r
		title := r.title
		if i == 0 {
			if n := strings.TrimSpace(catalog.DB.Me().Name); n != "" {
				title = "Picked for you, " + n
			}
		}
		mine = append(mine, func(gtx C) D {
			if i == 0 {
				return a.rowWide(gtx, "fy0", title, r.items, func(int) cardOpt { return cardOpt{} })
			}
			return a.rowView(gtx, fmt.Sprint("fy", i), title, r.items, false)
		})
	}
	if len(soon) > 0 {
		mine = append(mine, func(gtx C) D {
			var ms []catalog.Meta
			for _, s := range soon {
				ms = append(ms, s.Mini.Meta())
			}
			return a.rowWide(gtx, "soon", "Coming Up", ms, func(k int) cardOpt { return cardOpt{sub: soon[k].Label()} })
		})
	}
	if len(wl) > 0 {
		mine = append(mine, func(gtx C) D { return a.rowView(gtx, "wl", "My Watchlist", wl, false) })
	}
	if len(recs) > 0 {
		mine = append(mine, func(gtx C) D { return a.rowView(gtx, "recs", "Recommended for You", recs, false) })
	}
	n := 1 + len(mine) + len(rows)
	if len(rows) == 0 {
		n += 3 // skeleton rows while the first catalogs load
	}
	a.page.Axis = layout.Vertical
	return a.page.Layout(gtx, n, func(gtx C, i int) D {
		if i == 0 {
			return a.hero(gtx, heroes, idx)
		}
		i--
		if i < len(mine) {
			return mine[i](gtx)
		}
		i -= len(mine)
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
	if a.compact(gtx) {
		return a.heroPhone(gtx, heroes, idx)
	}
	return a.heroAt(gtx, heroes, idx, 0)
}

// vfade paints a smooth vertical fade (alpha a1 at y1 down to alpha a2 at y2) of colour c over the rectangle.
// ease is a smootherstep curve, so a fade has no visible start or end line.
func ease(t float32) float32 { return t * t * t * (t*(t*6-15) + 10) }

func vfade(gtx C, rect image.Rectangle, c color.NRGBA, y1, y2 int, a1, a2 uint8) {
	const n = 5
	for i := 0; i < n; i++ {
		t0, t1 := float32(i)/n, float32(i+1)/n
		ya, yb := y1+int(float32(y2-y1)*t0), y1+int(float32(y2-y1)*t1)
		al := func(t float32) uint8 { return uint8(float32(a1) + (float32(a2)-float32(a1))*ease(t)) }
		r := rect
		if i > 0 {
			r.Min.Y = ya
		}
		if i < n-1 {
			r.Max.Y = yb
		}
		if r.Dy() <= 0 {
			continue
		}
		st := clip.Rect(r).Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(0, float32(ya)), Stop2: f32.Pt(0, float32(yb)), Color1: alpha(c, al(t0)), Color2: alpha(c, al(t1))}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		st.Pop()
	}
}

func hfade(gtx C, rect image.Rectangle, c color.NRGBA, x1, x2 int, a1, a2 uint8) {
	st := clip.Rect(rect).Push(gtx.Ops)
	paint.LinearGradientOp{Stop1: f32.Pt(float32(x1), 0), Stop2: f32.Pt(float32(x2), 0), Color1: alpha(c, a1), Color2: alpha(c, a2)}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
}

// heroBackdrop is Netflix's billboard: the artwork runs edge to edge, a dark fade on the left keeps the text readable
// and the bottom melts into the page background.
func (a *App) heroBackdrop(gtx C, url string, w, h int) {
	a.cover(gtx, url, w, h, 0)
	heroFades(gtx, w, h)
}

func heroFades(gtx C, w, h int) {
	// same blend as the streaming site: the page colour, solid at the left edge, 40% at the middle, clear at the right;
	// and solid at the bottom, clear from the middle up
	hfade(gtx, image.Rect(0, 0, w/2, h), cBg, 0, w/2, 255, 90)
	hfade(gtx, image.Rect(w/2, 0, w, h), cBg, w/2, w, 90, 0)
	vfade(gtx, image.Rect(0, 0, w, h), cBg, h*12/100, h, 0, 255) // a long, soft melt into the page
}

func (a *App) heroAt(gtx C, heroes []catalog.Meta, idx int, top int) D {
	w := gtx.Constraints.Max.X
	h := a.size.Y * 70 / 100 // a taller billboard; the first row starts inside its fade
	compact := a.compact(gtx)
	if compact {
		h = a.size.Y * 62 / 100
	}
	if h < dp(gtx, 440) {
		h = dp(gtx, 440)
	}
	ov := dp(gtx, 120)
	off := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	defer off.Pop()
	total := D{Size: image.Pt(w, h+top)}
	if len(heroes) == 0 {
		fillRR(gtx, a.pulse(), image.Pt(w, h), 0)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		a.loadingBlock(g, "Loading your picks…")
		return total
	}
	m := heroes[idx%len(heroes)]
	if len(heroes) > 1 { // warm the next backdrop so rotation never flashes
		nx := heroes[(idx+1)%len(heroes)]
		nb, _ := a.banner(nx)
		a.imgOp(nb)
	}
	bd, logo := a.banner(m)
	a.heroBackdrop(gtx, bd, w, h)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	side := float32(48)
	titleSize := float32(52)
	descLines := 3
	if compact {
		side, titleSize, descLines = 20, 34, 2
	}
	layout.Inset{Left: unit.Dp(side), Bottom: unit.Dp(48) + unit.Dp(float32(ov)/gtx.Metric.PxPerDp), Right: unit.Dp(side)}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			if mx := dp(gtx, 560); gtx.Constraints.Max.X > mx {
				gtx.Constraints.Max.X = mx
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if logo != "" {
						if _, ok := a.imgOp(logo); ok {
							return inset(gtx, 0, 0, 0, 12, func(gtx C) D { return a.fit(gtx, logo, min(dp(gtx, 440), gtx.Constraints.Max.X), dp(gtx, 130)) })
						}
					}
					return inset(gtx, 0, 0, 0, 10, func(gtx C) D { return a.label(gtx, titleSize, cInk, m.Name, true, 2) })
				}),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 0, 12, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								if m.Rating == "" {
									return D{}
								}
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return a.ico(gtx, "star", dp(gtx, 18), rgb(0xf5, 0xb4, 0x0a)) }),
									layout.Rigid(func(gtx C) D {
										return inset(gtx, 6, 0, 14, 0, func(gtx C) D { return a.label(gtx, 16, cInk, m.Rating, true, 1) })
									}))
							}),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 12, 0, func(gtx C) D { return a.label(gtx, 15, rgb(0xe5, 0xe5, 0xe5), m.YearStr(), false, 1) })
							}),
							layout.Rigid(func(gtx C) D {
								var kids []layout.FlexChild
								for _, g := range firstN(m.Genres, 3) {
									g := g
									kids = append(kids, layout.Rigid(func(gtx C) D {
										return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.chipText(gtx, g, rgba(0, 0, 0, 120), cInk) })
									}))
								}
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
							}))
					})
				}),
				layout.Rigid(func(gtx C) D {
					if m.Description == "" {
						return D{}
					}
					return inset(gtx, 0, 0, 0, 18, func(gtx C) D { return a.label(gtx, 17, cInk, m.Description, false, descLines) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 0, 12, 0, func(gtx C) D { return a.nfButton(gtx, a.clk("heroplay"), "play", "Play", true) })
						}),
						layout.Rigid(func(gtx C) D { return a.nfButton(gtx, a.clk("herodet"), "info", "More Info", false) }))
				}),
			)
		})
	})
	// small poster picker at the right edge (not on a phone: the page is one column)
	if !compact {
		layout.Inset{Right: unit.Dp(48), Bottom: unit.Dp(54) + unit.Dp(float32(ov)/gtx.Metric.PxPerDp)}.Layout(g, func(gtx C) D {
			return layout.SE.Layout(gtx, func(gtx C) D {
				var kids []layout.FlexChild
				for i := range heroes {
					i := i
					kids = append(kids, layout.Rigid(func(gtx C) D {
						on := i == idx%len(heroes)
						return inset(gtx, 6, 0, 0, 0, func(gtx C) D {
							c := a.clk(fmt.Sprint("hp", i))
							tw, th := dp(gtx, 34), dp(gtx, 51)
							if on {
								tw, th = dp(gtx, 42), dp(gtx, 63)
							}
							d := c.Layout(gtx, func(gtx C) D {
								d := a.cover(gtx, catalog.PosterURL(heroes[i].ID, heroes[i].Poster), tw, th, dp(gtx, 3))
								if !on {
									paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 130), gfx.SqClip(gtx.Ops, image.Rectangle{Max: d.Size}, dp(gtx, 3)))
								}
								return d
							})
							a.tipAbove(gtx, c, heroes[i].Name, tw)
							return d
						})
					}))
				}
				return layout.Flex{Alignment: layout.End}.Layout(gtx, kids...)
			})
		})
	}
	if a.clk("heroplay").Clicked(gtx) {
		a.go_(route{kind: "watch", typ: m.Type, id: m.ID})
	}
	if a.clk("herodet").Clicked(gtx) {
		a.go_(route{kind: "title", typ: m.Type, id: m.ID})
	}
	total.Size.Y -= ov // the next row starts inside the fade at the bottom
	return total
}

// nfButton is Netflix's billboard button: solid white Play, translucent grey More Info, small rounded corners.
func (a *App) nfButton(gtx C, c *Clk, ic, label string, primary bool) D {
	bg, fg := rgba(0, 0, 0, 120), cInk // dark, see-through: the picture shows through
	if primary {
		bg, fg = rgb(255, 255, 255), rgb(0, 0, 0)
		if c.Hovered() {
			bg = rgb(0xd9, 0xd9, 0xd9)
		}
	} else if c.Hovered() {
		bg = rgba(0, 0, 0, 175)
	}
	return c.Layout(gtx, func(gtx C) D {
		h := dp(gtx, 46)
		gtx.Constraints.Min.Y = h
		return wrap(gtx, bg, h/2, func(gtx C) D { // radius = half the button height
			return layout.Inset{Left: unit.Dp(24), Right: unit.Dp(28)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = h
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 26), fg) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 10, 0, 0, 0, func(gtx C) D { return a.label(gtx, 18, fg, label, true, 1) })
						}))
				})
			})
		})
	})
}

func rgba(r, g, b, a uint8) color.NRGBA { return color.NRGBA{r, g, b, a} }

// banner gives the big picture and the title logo for a title: TMDB's gallery when it is known (sharper, textless
// pictures), else the catalog's own art.
func (a *App) banner(m catalog.Meta) (backdrop, logo string) {
	typ := m.Type
	if typ == "" {
		typ = "movie"
	}
	art := catalog.ArtFor(m.ID, typ, m.TMDB, a.inv)
	backdrop, logo = pickBanner(m, art)
	if p := bannerPickGet(m.ID); p != "" && strings.Contains(p, "image.tmdb.org") {
		backdrop = p // keep the picture already shown for this title
	} else if strings.Contains(backdrop, "image.tmdb.org") && m.ID != "" {
		bannerMu.Lock()
		bannerPick[m.ID] = backdrop
		bannerMu.Unlock()
	}
	return
}
