package ui

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"image"
	"movio/internal/catalog"
	"movio/internal/gfx"
	"sort"
)

func (a *App) pageTitle(gtx C) D {
	a.mu.Lock()
	ts := a.title
	r := a.cur
	a.mu.Unlock()
	if ts.meta == nil {
		if ts.err != "" {
			return inset(gtx, 24, 80, 0, 0, func(gtx C) D { return a.label(gtx, 18, cMut, ts.err, false, 1) })
		}
		return layout.Inset{Top: unit.Dp(180)}.Layout(gtx, func(gtx C) D { return a.loadingBlock(gtx, "Loading…") })
	}
	m := *ts.meta
	var seasons []int
	seen := map[int]bool{}
	for _, v := range m.Videos {
		if v.Season >= 0 && m.Type == "series" && !seen[v.Season] {
			seen[v.Season] = true
			seasons = append(seasons, v.Season)
		}
	}
	sort.Slice(seasons, func(i, j int) bool {
		si, sj := seasons[i], seasons[j]
		if si == 0 {
			si = 99
		}
		if sj == 0 {
			sj = 99
		}
		return si < sj
	})
	var eps []catalog.Video
	for _, v := range m.Videos {
		if v.Season == ts.season && m.Type == "series" {
			eps = append(eps, v)
		}
	}
	sort.Slice(eps, func(i, j int) bool { return eps[i].Episode < eps[j].Episode })
	more := ts.more

	a.page.Axis = layout.Vertical
	isSeries := m.Type == "series"
	n := 5 + len(eps)
	if isSeries {
		n++ // About moves below the episodes
	}
	return a.page.Layout(gtx, n, func(gtx C, i int) D {
		switch {
		case i == 0:
			return a.titleHero(gtx, m, r)
		case i == 1:
			if isSeries {
				return D{}
			}
			return a.aboutPanel(gtx, m)
		case i == 2:
			if len(seasons) == 0 {
				return D{}
			}
			var labs []string
			for _, s := range seasons {
				if s == 0 {
					labs = append(labs, "Specials")
				} else {
					labs = append(labs, fmt.Sprintf("Season %d", s))
				}
			}
			cur := fmt.Sprintf("Season %d", ts.season)
			if ts.season == 0 {
				cur = "Specials"
			}
			return inset(gtx, 0, 18, 0, 0, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return inset(gtx, a.gut(gtx), 0, 0, 8, func(gtx C) D { return a.label(gtx, 21, cInk, "Episodes", true, 1) })
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 0, 0, func(gtx C) D {
							return a.chips(gtx, "season", labs, cur, func(l string) {
								n := 0
								fmt.Sscanf(l, "Season %d", &n)
								a.mu.Lock()
								a.title.season = n
								a.mu.Unlock()
							})
						})
					}))
			})
		case i < 3+len(eps):
			v := eps[i-3]
			c := a.clk(fmt.Sprintf("ep%d-%d", v.Season, v.Episode))
			if c.Clicked(gtx) {
				a.go_(route{kind: "watch", typ: m.Type, id: m.ID, season: v.Season, episode: v.Episode})
			}
			title := v.Title
			if title == "" {
				title = v.Name
			}
			if title == "" {
				title = fmt.Sprintf("Episode %d", v.Episode)
			}
			pr, hasPr := catalog.DB.Get(fmt.Sprintf("%s:%d:%d", m.ID, v.Season, v.Episode))
			if a.compact(gtx) {
				return a.episodeRowPhone(gtx, m, v, title, pr, hasPr)
			}
			return inset(gtx, a.gut(gtx), 0, a.gut(gtx), 8, func(gtx C) D {
				return c.Layout(gtx, func(gtx C) D {
					return wrap(gtx, mixc(cS1, cS2, c.Glow(gtx)), dp(gtx, 14), func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						d := inset(gtx, 10, 10, 16, 10, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									// a real 16:9 frame of the episode, with its progress along the bottom edge
									fw, fh := dp(gtx, 216), dp(gtx, 122)
									var fd D
									if u := a.epThumb(m, v); u != "" {
										fd = a.cover(gtx, u, fw, fh, dp(gtx, 12))
									} else {
										fd = a.epTile(gtx, v.Episode, fw, fh, dp(gtx, 12))
									}
									if hasPr && pr.D > 0 {
										func() {
											defer gfx.SqClip(gtx.Ops, image.Rectangle{Max: fd.Size}, dp(gtx, 12)).Push(gtx.Ops).Pop()
											paint.FillShape(gtx.Ops, rgba(255, 255, 255, 70), clip.Rect{Min: image.Pt(0, fh-dp(gtx, 4)), Max: image.Pt(fw, fh)}.Op())
											w := int(float64(fw) * pr.T / pr.D)
											paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, fh-dp(gtx, 4)), Max: image.Pt(w, fh)}.Op())
										}()
									}
									return fd
								}),
								layout.Flexed(1, func(gtx C) D {
									return inset(gtx, 18, 0, 0, 0, func(gtx C) D {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx C) D { return a.label(gtx, 17, cInk, fmt.Sprintf("%d. %s", v.Episode, title), true, 1) }),
											layout.Rigid(func(gtx C) D {
												return inset(gtx, 0, 6, 0, 0, func(gtx C) D { return a.label(gtx, 14, cMut, v.Overview, false, 3) })
											}))
									})
								}))
						})
						return d
					})
				})
			})
		case isSeries && i == 3+len(eps):
			return a.aboutPanel(gtx, m)
		case i == n-2:
			if len(more) == 0 {
				return D{}
			}
			return a.rowView(gtx, "more", "More like this", more, false)
		}
		return inset(gtx, 0, 0, 0, 40, func(gtx C) D { return D{} })
	})
}

// nextEpisode picks where to resume a series: last watched, else S1E1.
func (a *App) nextEpisode(m catalog.Meta) (int, int) {
	best, ok := catalog.DB.Latest(m.ID)
	if ok && best.Season > 0 {
		if best.D > 0 && best.T/best.D < 0.9 {
			return best.Season, best.Episode
		}
		var found bool
		for _, v := range m.Videos {
			if found && v.Season > 0 {
				return v.Season, v.Episode
			}
			if v.Season == best.Season && v.Episode == best.Episode {
				found = true
			}
		}
	}
	for _, v := range m.Videos {
		if v.Season > 0 {
			return v.Season, v.Episode
		}
	}
	return 1, 1
}

// epThumb is the picture of an episode; when nobody has one yet (a brand-new show) the show's own backdrop stands in.
func (a *App) epThumb(m catalog.Meta, v catalog.Video) string {
	if v.Thumb != "" {
		return v.Thumb
	}
	return "" // never repeat the show backdrop on every row; a numbered tile stands in
}

// epTile is the quiet placeholder for an episode that has no still.
func (a *App) epTile(gtx C, n, w, h, r int) D {
	sz := image.Pt(w, h)
	func() {
		defer gfx.SqClip(gtx.Ops, image.Rectangle{Max: sz}, r).Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, cS2)
	}()
	m := op.Offset(image.Pt(w/2-dp(gtx, 10), h/2-dp(gtx, 11))).Push(gtx.Ops)
	a.label(gtx, 18, cMut, fmt.Sprint(n), true, 1)
	m.Pop()
	return D{Size: sz}
}

// uniq drops repeats (same id or same poster) while keeping order.
func uniq(in []catalog.Meta) []catalog.Meta {
	seenID, seenP := map[string]bool{}, map[string]bool{}
	var out []catalog.Meta
	for _, x := range in {
		if seenID[x.ID] || (x.Poster != "" && seenP[x.Poster]) {
			continue
		}
		seenID[x.ID] = true
		if x.Poster != "" {
			seenP[x.Poster] = true
		}
		out = append(out, x)
	}
	return out
}
