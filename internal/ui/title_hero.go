package ui

import (
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"movio/internal/catalog"
	"movio/internal/util"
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
	// Netflix billboard: the artwork runs edge to edge and melts into the page
	mx, top := 0, 0
	w := gtx.Constraints.Max.X
	h := a.size.Y * 66 / 100
	if h < dp(gtx, 440) {
		h = dp(gtx, 440)
	}
	if m.Type == "series" { // keep the seasons and episodes in view
		h = a.size.Y * 42 / 100
		if h < dp(gtx, 360) {
			h = dp(gtx, 360)
		}
	}
	off := op.Offset(image.Pt(mx, top)).Push(gtx.Ops)
	defer off.Pop()
	a.heroBackdrop(gtx, catalog.BackdropURL(m.ID, m.Background), w, h)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: 48, Bottom: 44}.Layout(g, func(gtx C) D {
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
				if catalog.DB.ToggleList(m.Mini()) {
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
			btn := func(k, ic, label string, primary bool) layout.FlexChild {
				return layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.nfButton(gtx, a.clk(k), ic, label, primary) })
				})
			}
			info := func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						if m.Logo != "" {
							if _, ok := a.imgOp(m.Logo); ok {
								return inset(gtx, 0, 0, 0, 4, func(gtx C) D { return a.fit(gtx, m.Logo, dp(gtx, 340), dp(gtx, 110)) })
							}
						}
						return a.label(gtx, 36, cInk, m.Name, true, 2)
					}),
					layout.Rigid(func(gtx C) D {
						var kids []layout.FlexChild
						if m.Rating != "" {
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D {
									return wrap(gtx, cGold, -1, func(gtx C) D {
										return inset(gtx, 11, 4, 12, 4, func(gtx C) D {
											return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
												layout.Rigid(func(gtx C) D { return a.ico(gtx, "star", dp(gtx, 14), rgb(0, 0, 0)) }),
												layout.Rigid(func(gtx C) D {
													return inset(gtx, 5, 0, 0, 0, func(gtx C) D { return a.label(gtx, 13, rgb(0, 0, 0), m.Rating, true, 1) })
												}))
										})
									})
								})
							}))
						}
						for _, t := range util.FilterEmpty(m.YearStr(), m.Runtime) {
							t := t
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.chipText(gtx, t, alpha(cS3, 215), cInk) })
							}))
						}
						for _, g := range firstN(m.Genres, 3) {
							g := g
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.chipText(gtx, g, alpha(cS3, 215), cInk) })
							}))
						}
						return inset(gtx, 0, 8, 0, 12, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...) })
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 0, 14, func(gtx C) D {
							gtx.Constraints.Max.X = dp(gtx, 640)
							return a.label(gtx, 15, rgb(0xee, 0xea, 0xe2), m.Description, false, 5)
						})
					}),
					layout.Rigid(func(gtx C) D {
						kids := []layout.FlexChild{btn("tplay", "play", label, true)}
						if yt != "" {
							kids = append(kids, btn("ttrailer", "playCircle", "Trailer", false))
						}
						wic := "add"
						if inList {
							wic = "check"
						}
						kids = append(kids, btn("tlist", wic, listLabel, false), btn("tpl", "menu", "Playlist", false), btn("timdb", "link", "IMDb", false))
						return layout.Flex{}.Layout(gtx, kids...)
					}),
				)
			}
			return layout.Flex{Alignment: layout.End}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					pw, ph := dp(gtx, 168), dp(gtx, 252)
					return inset(gtx, 0, 0, 30, 0, func(gtx C) D { return a.cover(gtx, catalog.PosterURL(m.ID, m.Poster), pw, ph, dp(gtx, 22)) })
				}),
				layout.Rigid(info))
		})
	})
	return D{Size: image.Pt(gtx.Constraints.Max.X, h)}
}
