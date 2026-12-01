package ui

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"image"
	"movio/internal/catalog"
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
						return inset(gtx, 24, 0, 0, 8, func(gtx C) D { return a.label(gtx, 20, cInk, "Episodes", true, 1) })
					}),
					layout.Rigid(func(gtx C) D {
						return a.chips(gtx, "season", labs, cur, func(l string) {
							n := 0
							fmt.Sscanf(l, "Season %d", &n)
							a.mu.Lock()
							a.title.season = n
							a.mu.Unlock()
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
			return inset(gtx, 24, 0, 24, 8, func(gtx C) D {
				return c.Layout(gtx, func(gtx C) D {
					return wrap(gtx, cS1, dp(gtx, 14), func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						d := inset(gtx, 8, 8, 12, 8, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.cover(gtx, v.Thumb, dp(gtx, 128), dp(gtx, 72), dp(gtx, 10)) }),
								layout.Flexed(1, func(gtx C) D {
									return inset(gtx, 14, 0, 0, 0, func(gtx C) D {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cInk, fmt.Sprintf("%d. %s", v.Episode, title), true, 1) }),
											layout.Rigid(func(gtx C) D { return a.label(gtx, 13, cMut, v.Overview, false, 2) }))
									})
								}))
						})
						if hasPr && pr.D > 0 {
							w := int(float64(d.Size.X) * pr.T / pr.D)
							paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, d.Size.Y-dp(gtx, 3)), Max: image.Pt(w, d.Size.Y)}.Op())
						}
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
