package ui

import (
	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"movio/internal/catalog"
	"movio/internal/track"
	"movio/internal/util"
	"strings"
	"time"
)

func (a *App) fit(gtx C, url string, maxW, maxH int) D {
	o, ok := a.imgOp(url)
	if !ok {
		return D{Size: image.Pt(1, 1)}
	}
	is := o.Size()
	if is.X == 0 || is.Y == 0 {
		return D{}
	}
	sc := float32(maxW) / float32(is.X)
	if s2 := float32(maxH) / float32(is.Y); s2 < sc {
		sc = s2
	}
	w, h := int(float32(is.X)*sc), int(float32(is.Y)*sc)
	defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
	st := op.Affine(affineScale(sc)).Push(gtx.Ops)
	o.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
	return D{Size: image.Pt(w, h)}
}

func (a *App) titleHero(gtx C, m catalog.Meta, r route) D {
	if a.compact(gtx) {
		return a.titleHeroPhone(gtx, m, r)
	}
	// Netflix billboard: the artwork runs edge to edge and melts into the page
	mx, top := 0, 0
	w := gtx.Constraints.Max.X
	h := a.size.Y * 58 / 100
	if h < dp(gtx, 380) {
		h = dp(gtx, 380)
	}
	if m.Type == "series" { // keep the seasons and episodes in view
		h = a.size.Y * 44 / 100
		if h < dp(gtx, 320) {
			h = dp(gtx, 320)
		}
	}
	off := op.Offset(image.Pt(mx, top)).Push(gtx.Ops)
	defer off.Pop()
	bd, logo := a.banner(m)
	p := reveal(gtx, "title|"+m.ID, 1100*time.Millisecond)
	func() { // the artwork settles in: a slow zoom out while it fades up
		defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
		z := 1 + 0.06*(1-p)
		tr := f32.Affine2D{}.Scale(f32.Pt(float32(w)/2, float32(h)/2), f32.Pt(z, z))
		st := op.Affine(tr).Push(gtx.Ops)
		a.cover(gtx, bd, w, h, 0)
		st.Pop()
	}()
	heroFades(gtx, w, h)
	st := func(i int, w func(C) D) layout.FlexChild {
		return layout.Rigid(func(gtx C) D { return staged(gtx, p, i, w) })
	}
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: a.gutDp(gtx), Bottom: 44}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 980)
			last, has := catalog.DB.Latest(m.ID)
			label := "Play"
			if has && last.T > 10 && last.D > 0 {
				label = "Resume"
			}
			inList := catalog.DB.InList(m.ID)
			listLabel := "Watchlist"
			if inList {
				listLabel = "In Watchlist"
			}
			yt := m.TrailerID()
			if a.clk("tplay").Clicked(gtx) {
				rt := route{kind: "watch", typ: m.Type, id: m.ID}
				if m.Type == "series" {
					rt.season, rt.episode = a.nextEpisode(m)
				}
				a.go_(rt)
			}
			if a.clk("ttrailer").Clicked(gtx) && yt != "" {
				a.openTrailer(yt, m.Name)
			}
			if a.clk("tlist").Clicked(gtx) {
				added := catalog.DB.ToggleList(m.Mini())
				track.ListChanged(m.Mini(), added)
				if added {
					a.toast("Added to watchlist")
				} else {
					a.toast("Removed from watchlist")
				}
			}
			if a.clk("tpl").Clicked(gtx) {
				a.openModal("playlist", m)
			}
			if a.clk("timdb").Clicked(gtx) {
				id := m.IMDbID
				if id == "" {
					id = m.ID
				}
				util.OpenURL("https://www.imdb.com/title/" + id + "/")
			}
			info := func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					st(0, func(gtx C) D {
						if logo != "" {
							if _, ok := a.imgOp(logo); ok {
								return inset(gtx, 0, 0, 0, 4, func(gtx C) D { return a.fit(gtx, logo, dp(gtx, 460), dp(gtx, 150)) })
							}
						}
						return a.label(gtx, 36, cInk, m.Name, true, 2)
					}),
					st(1, func(gtx C) D {
						var kids []layout.FlexChild
						if m.Rating != "" {
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 14, 0, func(gtx C) D {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx C) D {
											sz := dp(gtx, 30)
											fillRR(gtx, cGold, image.Pt(sz, sz), sz/2)
											g := gtx
											g.Constraints = layout.Exact(image.Pt(sz, sz))
											layout.Center.Layout(g, func(gtx C) D { return a.ico(gtx, "star", dp(gtx, 16), rgb(0, 0, 0)) })
											return D{Size: image.Pt(sz, sz)}
										}),
										layout.Rigid(func(gtx C) D {
											return inset(gtx, 10, 0, 0, 0, func(gtx C) D { return a.label(gtx, 18, cInk, m.Rating, true, 1) })
										}))
								})
							}))
						}
						for _, t := range util.FilterEmpty(m.YearStr(), m.Runtime) {
							t := t
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 14, 0, func(gtx C) D { return a.label(gtx, 14, cMut, t, true, 1) })
							}))
						}
						for _, g := range firstN(m.Genres, 4) {
							g := g
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D {
									return wrap(gtx, rgba(0, 0, 0, 120), -1, func(gtx C) D {
										return inset(gtx, 12, 5, 12, 5, func(gtx C) D { return a.label(gtx, 11, cInk, strings.ToUpper(g), true, 1) })
									})
								})
							}))
						}
						return inset(gtx, 0, 8, 0, 12, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...) })
					}),
					st(2, func(gtx C) D {
						return inset(gtx, 0, 0, 0, 14, func(gtx C) D {
							gtx.Constraints.Max.X = dp(gtx, 640)
							return a.label(gtx, 15, rgb(0xee, 0xea, 0xe2), m.Description, false, 3)
						})
					}),
					st(3, func(gtx C) D {
						wic := "add"
						if inList {
							wic = "check"
						}
						kids := []layout.FlexChild{layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 0, 12, 0, func(gtx C) D { return a.siteButton(gtx, a.clk("tplay"), "play", strings.ToUpper(label)) })
						})}
						kids = append(kids, a.roundBtn("tlist", wic, listLabel))
						if yt != "" {
							kids = append(kids, a.roundBtn("ttrailer", "playCircle", "Trailer"))
						}
						kids = append(kids, a.roundBtn("tpl", "menu", "Playlist"), a.roundBtn("timdb", "link", "IMDb"))
						return layout.Flex{}.Layout(gtx, kids...)
					}),
				)
			}
			return info(gtx)
		})
	})
	return D{Size: image.Pt(gtx.Constraints.Max.X, h)}
}
