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
	"movio/internal/track"
	"movio/internal/util"
	"strings"
	"time"
)

// phoneAction is a column button: a round icon over a small caption, the way phone apps lay out a title's actions.
func (a *App) phoneAction(key, ic, label string) layout.FlexChild {
	return layout.Flexed(1, func(gtx C) D {
		c := a.clk(key)
		return c.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := dp(gtx, 48)
					return wrap(gtx, mixc(rgba(255, 255, 255, 28), rgba(255, 255, 255, 60), c.Glow(gtx)), sz/2, func(gtx C) D {
						gtx.Constraints = layout.Exact(image.Pt(sz, sz))
						return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 24), cInk) })
					})
				}),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 6, 0, 0, func(gtx C) D { return a.labelMid(gtx, 11, cMut, label, false, 1) })
				}))
		})
	})
}

// titleHeroPhone is a title's top on a phone: the poster fills the width, the facts and the buttons sit at its foot.
func (a *App) titleHeroPhone(gtx C, m catalog.Meta, r route) D {
	w := gtx.Constraints.Max.X
	h := a.size.Y * 60 / 100
	if m.Type == "series" {
		h = a.size.Y * 52 / 100
	}
	if h < dp(gtx, 400) {
		h = dp(gtx, 400)
	}
	art := catalog.PosterURL(m.ID, m.Poster)
	_, logo := a.banner(m)
	if m.Poster == "" {
		art, _ = a.banner(m)
	}
	p := reveal(gtx, "title|"+m.ID, 900*time.Millisecond)
	a.cover(gtx, art, w, h, 0)
	vfade(gtx, image.Rect(0, 0, w, h), cBg, h*38/100, h, 0, 255)
	vfade(gtx, image.Rect(0, 0, w, dp(gtx, 90)), cBg, 0, dp(gtx, 90), 150, 0)

	last, has := catalog.DB.Latest(m.ID)
	label := "Play"
	if has && last.T > 10 && last.D > 0 {
		label = "Resume"
	}
	inList := catalog.DB.InList(m.ID)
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
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: 20, Right: 20, Bottom: 14}.Layout(g, func(gtx C) D {
		return layout.S.Layout(gtx, func(gtx C) D {
			wic, wl := "add", "My List"
			if inList {
				wic, wl = "check", "In List"
			}
			acts := []layout.FlexChild{a.phoneAction("tlist", wic, wl)}
			if yt != "" {
				acts = append(acts, a.phoneAction("ttrailer", "playCircle", "Trailer"))
			}
			acts = append(acts, a.phoneAction("tpl", "menu", "Playlist"), a.phoneAction("timdb", "link", "IMDb"))
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if m.Poster != "" && art != "" {
						return D{}
					}
					if logo != "" {
						if _, ok := a.imgOp(logo); ok {
							return inset(gtx, 0, 0, 0, 8, func(gtx C) D { return a.fit(gtx, logo, gtx.Constraints.Max.X*7/10, dp(gtx, 90)) })
						}
					}
					return inset(gtx, 0, 0, 0, 8, func(gtx C) D { return a.labelMid(gtx, 28, cInk, m.Name, true, 2) })
				}),
				layout.Rigid(func(gtx C) D {
					var parts []string
					if m.Rating != "" {
						parts = append(parts, "IMDb "+m.Rating)
					}
					parts = append(parts, util.FilterEmpty(m.YearStr(), m.Runtime)...)
					parts = append(parts, firstN(m.Genres, 3)...)
					return inset(gtx, 0, 0, 0, 14, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return a.labelMid(gtx, 13, rgb(0xe5, 0xe5, 0xe5), strings.Join(parts, "  ·  "), false, 2)
					})
				}),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 0, 16, func(gtx C) D {
						c := a.clk("tplay")
						return c.Layout(gtx, func(gtx C) D {
							hh := dp(gtx, 52)
							gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, hh)
							return wrap(gtx, rgb(255, 255, 255), hh/2, func(gtx C) D {
								gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, hh)
								return layout.Center.Layout(gtx, func(gtx C) D {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return a.ico(gtx, "play", dp(gtx, 26), rgb(0, 0, 0)) }),
										layout.Rigid(func(gtx C) D {
											return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.label(gtx, 17, rgb(0, 0, 0), strings.ToUpper(label), true, 1) })
										}))
								})
							})
						})
					})
				}),
				layout.Rigid(func(gtx C) D { return staged(gtx, p, 0, func(gtx C) D { return layout.Flex{}.Layout(gtx, acts...) }) }))
		})
	})
	return D{Size: image.Pt(w, h-dp(gtx, 10))}
}

// episodeRowPhone is one episode: a small still, its number and title, a line of the plot.
func (a *App) episodeRowPhone(gtx C, m catalog.Meta, v catalog.Video, title string, pr catalog.Progress, hasPr bool) D {
	c := a.clk(fmt.Sprintf("ep%d-%d", v.Season, v.Episode))
	if c.Clicked(gtx) {
		a.go_(route{kind: "watch", typ: m.Type, id: m.ID, season: v.Season, episode: v.Episode})
	}
	return inset(gtx, 16, 0, 16, 8, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			return wrap(gtx, mixc(cS1, cS2, c.Glow(gtx)), dp(gtx, 14), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 8, 8, 12, 8, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							fw, fh := dp(gtx, 128), dp(gtx, 72)
							var fd D
							if u := a.epThumb(m, v); u != "" {
								fd = a.cover(gtx, u, fw, fh, dp(gtx, 10))
							} else {
								fd = a.epTile(gtx, v.Episode, fw, fh, dp(gtx, 10))
							}
							if hasPr && pr.D > 0 {
								func() {
									defer gfx.SqClip(gtx.Ops, image.Rectangle{Max: fd.Size}, dp(gtx, 10)).Push(gtx.Ops).Pop()
									paint.FillShape(gtx.Ops, rgba(255, 255, 255, 70), clip.Rect{Min: image.Pt(0, fh-dp(gtx, 3)), Max: image.Pt(fw, fh)}.Op())
									paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, fh-dp(gtx, 3)), Max: image.Pt(int(float64(fw)*pr.T/pr.D), fh)}.Op())
								}()
							}
							return fd
						}),
						layout.Flexed(1, func(gtx C) D {
							return inset(gtx, 12, 0, 0, 0, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cInk, fmt.Sprintf("%d. %s", v.Episode, title), true, 2) }),
									layout.Rigid(func(gtx C) D {
										return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 12, cMut, v.Overview, false, 2) })
									}))
							})
						}))
				})
			})
		})
	})
}

var _ = op.Offset
