package ui

import (
	"fmt"
	"movio/internal/catalog"
	"strings"
	"sync"

	"gioui.org/layout"
)

// enrichSearch fills in the details a search result lacks (rating, genres, runtime, description),
// four at a time and only for the first results, so a search never opens dozens of requests at once.
func (a *App) enrichSearch(key string, items []catalog.Meta) {
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	art := make([]bool, len(items))
	for i := 0; i < len(items) && i < 24; i++ {
		i, m := i, items[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			art[i] = catalog.HasPoster(m.ID, m.Poster)
			full, err := catalog.GetMeta(m.Type, m.ID)
			if err != nil || full.ID == "" {
				return
			}
			a.mu.Lock()
			if a.browse.key == key && i < len(a.browse.items) && a.browse.items[i].ID == m.ID {
				it := &a.browse.items[i]
				it.Description, it.Genres, it.Runtime, it.Rating, it.Cast = full.Description, full.Genres, full.Runtime, full.Rating, full.Cast
				it.Detailed = true
			}
			a.mu.Unlock()
			a.inv()
		}()
	}
	wg.Wait()
	// titles no poster service has art for go to the end of the checked results (order otherwise kept)
	a.mu.Lock()
	if a.browse.key == key && len(a.browse.items) == len(items) {
		n := len(items)
		if n > 24 {
			n = 24
		}
		var with, without []catalog.Meta
		for i := 0; i < n; i++ {
			if art[i] {
				with = append(with, a.browse.items[i])
			} else {
				without = append(without, a.browse.items[i])
			}
		}
		copy(a.browse.items, append(with, without...))
	}
	a.mu.Unlock()
	a.inv()
}

func typeName(t string) string {
	if t == "series" {
		return "Series"
	}
	return "Movie"
}

// searchRow is one search result with its details: poster, title, year, type, rating, runtime, genres, description.
func (a *App) searchRow(gtx C, m catalog.Meta, key string) D {
	c := a.clk(key)
	if c.Clicked(gtx) {
		a.go_(route{kind: "title", typ: m.Type, id: m.ID})
	}
	return inset(gtx, a.pad(gtx), 0, a.pad(gtx), 12, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			return wrap(gtx, cS1, dp(gtx, 20), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 12, 12, 18, 12, func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							d := a.cover(gtx, catalog.PosterURL(m.ID, m.Poster), dp(gtx, 84), dp(gtx, 126), dp(gtx, 14))
							if _, ok := a.imgOp(catalog.PosterURL(m.ID, m.Poster)); !ok && m.Name != "" { // no art: show the initial
								g := gtx
								g.Constraints = layout.Exact(d.Size)
								layout.Center.Layout(g, func(gtx C) D { return a.label(gtx, 30, cMut, strings.ToUpper(string([]rune(m.Name)[:1])), true, 1) })
							}
							return d
						}),
						layout.Flexed(1, func(gtx C) D {
							return inset(gtx, 16, 2, 0, 0, func(gtx C) D {
								var meta []string
								if y := m.YearStr(); y != "" {
									meta = append(meta, y)
								}
								meta = append(meta, typeName(m.Type))
								if m.Rating != "" {
									meta = append(meta, "IMDb "+m.Rating)
								}
								if m.Runtime != "" {
									meta = append(meta, m.Runtime)
								}
								kids := []layout.FlexChild{
									layout.Rigid(func(gtx C) D { return a.label(gtx, 18, cInk, m.Name, true, 1) }),
									layout.Rigid(func(gtx C) D {
										return inset(gtx, 0, 3, 0, 0, func(gtx C) D { return a.label(gtx, 13, cMut, strings.Join(meta, "  ·  "), false, 1) })
									}),
								}
								if len(m.Genres) > 0 {
									kids = append(kids, layout.Rigid(func(gtx C) D {
										return inset(gtx, 0, 6, 0, 0, func(gtx C) D { return a.label(gtx, 13, cGold, strings.Join(firstN(m.Genres, 4), " · "), false, 1) })
									}))
								}
								if m.Description != "" {
									kids = append(kids, layout.Rigid(func(gtx C) D {
										return inset(gtx, 0, 6, 0, 0, func(gtx C) D { return a.label(gtx, 14, cInk, m.Description, false, 3) })
									}))
								} else if !m.Detailed {
									kids = append(kids, layout.Rigid(func(gtx C) D {
										return inset(gtx, 0, 6, 0, 0, func(gtx C) D { return a.label(gtx, 13, cMut, "Loading details…", false, 1) })
									}))
								}
								if len(m.Cast) > 0 {
									kids = append(kids, layout.Rigid(func(gtx C) D {
										return inset(gtx, 0, 6, 0, 0, func(gtx C) D {
											return a.label(gtx, 13, cMut, fmt.Sprintf("With %s", strings.Join(firstN(m.Cast, 4), ", ")), false, 1)
										})
									}))
								}
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
							})
						}))
				})
			})
		})
	})
}
