package ui

import (
	"fmt"
	"gioui.org/layout"
	"movio/internal/catalog"
	"strings"
)

var genres = []string{"All", "Action", "Adventure", "Animation", "Comedy", "Crime", "Documentary", "Drama", "Family", "Fantasy", "History", "Horror", "Mystery", "Romance", "Sci-Fi", "Thriller", "War", "Western"}

type cardOpt struct {
	pg     float64 // progress 0..100
	sub    string
	remove func()
	watch  *route // click goes straight to the player
}

func (a *App) grid(gtx C, id string, items []catalog.Meta, opts func(i int) cardOpt, extra ...layout.Widget) D {
	cwDp := catalog.DB.CardWidth()
	w := gtx.Constraints.Max.X - dp(gtx, 48)
	gap := dp(gtx, 12)
	cols := (w + gap) / (dp(gtx, cwDp) + gap)
	if cols < 2 {
		cols = 2
	}
	// stretch the cards so every row fills the page width exactly (no gap on the right)
	cardPx := (w - (cols-1)*gap) / cols
	cardDp := cwDp * cardPx / dp(gtx, cwDp)
	rows := (len(items) + cols - 1) / cols
	a.page.Axis = layout.Vertical
	return a.page.Layout(gtx, len(extra)+rows, func(gtx C, i int) D {
		if i < len(extra) {
			return extra[i](gtx)
		}
		r := i - len(extra)
		var kids []layout.FlexChild
		for c := 0; c < cols; c++ {
			k := r*cols + c
			if k >= len(items) {
				break
			}
			m, key := items[k], fmt.Sprintf("g-%s-%d", id, k)
			var o cardOpt
			if opts != nil {
				o = opts(k)
			}
			last := c == cols-1
			kids = append(kids, layout.Rigid(func(gtx C) D {
				r := 12
				if last {
					r = 0
				}
				return inset(gtx, 0, 0, r, 14, func(gtx C) D { return a.cardX(gtx, m, key, cardDp, o) })
			}))
		}
		return inset(gtx, 24, 0, 0, 0, func(gtx C) D { return layout.Flex{}.Layout(gtx, kids...) })
	})
}

func (a *App) pageBrowse(gtx C) D {
	a.mu.Lock()
	r := a.cur
	items := append([]catalog.Meta(nil), a.browse.items...)
	loading := a.browse.loading
	a.mu.Unlock()
	title := map[string]string{"movie": "Movies", "series": "Series", "anime": "Anime", "all": "Browse"}[r.typ]
	if r.query != "" {
		title = "Results for “" + r.query + "”"
	}
	apply := func(rr route) {
		a.mu.Lock()
		a.cur = rr
		a.mu.Unlock()
		go a.loadBrowse(rr)
	}
	head := func(gtx C) D { return a.pageHeader(gtx, title) }
	typeChips := func(gtx C) D {
		cur := map[string]string{"all": "All", "movie": "Movies", "series": "Series", "anime": "Anime", "": "All"}[r.typ]
		return a.chips(gtx, "btype", []string{"All", "Movies", "Series", "Anime"}, cur, func(l string) {
			rr := r
			rr.typ = map[string]string{"All": "all", "Movies": "movie", "Series": "series", "Anime": "anime"}[l]
			apply(rr)
		})
	}
	filters := func(gtx C) D {
		cur := r.genre
		if cur == "" {
			cur = "All"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				if r.query != "" || r.typ == "anime" {
					return D{}
				}
				return a.chips(gtx, "genre", genres, cur, func(g string) {
					if g == "All" {
						g = ""
					}
					rr := r
					rr.genre = g
					apply(rr)
				})
			}),
			layout.Rigid(func(gtx C) D {
				if a.clk("yearapply").Clicked(gtx) || submitted(gtx, &a.browse.year) {
					rr := r
					rr.year = strings.TrimSpace(a.browse.year.Text())
					apply(rr)
				}
				return inset(gtx, 24, 0, 24, 12, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							gtx.Constraints.Max.X = dp(gtx, 120)
							gtx.Constraints.Min.X = dp(gtx, 120)
							return a.field(gtx, &a.browse.year, "Year", 32)
						}),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("yearapply"), "Apply", cS3, cInk, 32) })
						}))
				})
			}))
	}
	note := func(gtx C) D {
		if loading {
			return inset(gtx, 0, 60, 0, 0, func(gtx C) D {
				g := gtx
				g.Constraints.Min.Y = 0
				return a.loadingBlock(g, "Loading…")
			})
		}
		if len(items) == 0 {
			return inset(gtx, 24, 0, 0, 0, func(gtx C) D { return a.label(gtx, 16, cMut, "Nothing found. Try different filters.", false, 1) })
		}
		return D{}
	}
	if r.query != "" { // search: one detailed row per result
		a.page.Axis = layout.Vertical
		return a.page.Layout(gtx, 3+len(items), func(gtx C, i int) D {
			switch {
			case i == 0:
				return head(gtx)
			case i == 1:
				return typeChips(gtx)
			case i == 2:
				if !loading && len(items) > 0 {
					return inset(gtx, 24, 0, 24, 12, func(gtx C) D {
						return a.label(gtx, 14, cMut, fmt.Sprintf("%d results", len(items)), false, 1)
					})
				}
				return note(gtx)
			}
			return a.searchRow(gtx, items[i-3], fmt.Sprintf("sr-%d", i-3))
		})
	}
	if !loading && len(items) > 0 { // Netflix style: a featured banner for the first title, the rest as a grid
		feat := func(gtx C) D { return a.heroAt(gtx, items[:1], 0, dp(gtx, 4)) }
		return a.grid(gtx, "browse", items[1:], nil, head, filters, feat)
	}
	return a.grid(gtx, "browse", items, nil, head, filters, note)
}
