package ui

import (
	"fmt"
	"gioui.org/layout"
	"image"
	"image/color"
	"movio/internal/catalog"
	"movio/internal/util"
	"strings"
	"time"
)

// chipText is a small rounded label.
func (a *App) chipText(gtx C, s string, bg, fg color.NRGBA) D {
	return wrap(gtx, bg, -1, func(gtx C) D {
		return inset(gtx, 14, 6, 14, 6, func(gtx C) D { return a.label(gtx, 13, fg, s, false, 1) })
	})
}

// flowChips lays chips out left to right and wraps to new lines within maxW.
func (a *App) flowChips(gtx C, names []string, maxW int) D {
	var rows [][]string
	var cur []string
	w := 0
	for _, n := range names {
		cw := dp(gtx, len([]rune(n))*8+34) // estimated chip width incl. gap
		if w+cw > maxW && len(cur) > 0 {
			rows = append(rows, cur)
			cur, w = nil, 0
		}
		cur = append(cur, n)
		w += cw
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	var kids []layout.FlexChild
	for _, r := range rows {
		r := r
		kids = append(kids, layout.Rigid(func(gtx C) D {
			var row []layout.FlexChild
			for _, n := range r {
				n := n
				row = append(row, layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 8, 8, func(gtx C) D { return a.chipText(gtx, n, cS2, cInk) })
				}))
			}
			return layout.Flex{}.Layout(gtx, row...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// photoFor returns the picture of a person once it has been looked up (the lookup runs in the background).
func (a *App) photoFor(name string) string {
	a.photoMu.Lock()
	v, ok := a.photos[name]
	if !ok {
		if a.photos == nil {
			a.photos = map[string]string{}
		}
		a.photos[name] = ""
		a.photoMu.Unlock()
		go func() {
			u := catalog.PersonPhoto(name)
			a.photoMu.Lock()
			a.photos[name] = u
			a.photoMu.Unlock()
			a.inv()
		}()
		return ""
	}
	a.photoMu.Unlock()
	return v
}

// personCard is a round photo with the name (and role) underneath, like Netflix's cast row.
func (a *App) personCard(gtx C, name, role string) D {
	sz := dp(gtx, 112)
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if u := a.photoFor(name); u != "" {
				return a.cover(gtx, u, sz, sz, sz/2)
			}
			fillRR(gtx, cS2, image.Pt(sz, sz), sz/2)
			g := gtx
			g.Constraints = layout.Exact(image.Pt(sz, sz))
			layout.Center.Layout(g, func(gtx C) D {
				return a.label(gtx, 34, cMut, strings.ToUpper(string([]rune(name)[:1])), true, 1)
			})
			return D{Size: image.Pt(sz, sz)}
		}),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 124)
			gtx.Constraints.Min.X = dp(gtx, 124)
			return inset(gtx, 0, 10, 0, 0, func(gtx C) D {
				return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 11, cInk, strings.ToUpper(name), true, 1) })
			})
		}),
		layout.Rigid(func(gtx C) D {
			if role == "" {
				return D{}
			}
			gtx.Constraints.Max.X = dp(gtx, 124)
			gtx.Constraints.Min.X = dp(gtx, 124)
			return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 11, cMut, strings.ToUpper(role), false, 1) })
		}))
}

// aboutPanel is the section under the billboard, Netflix style: a row of cast photos, then the key facts in plain
// columns (no big box, so no wasted space).
func (a *App) aboutPanel(gtx C, m catalog.Meta) D {
	type person struct{ name, role string }
	var people []person
	for _, d := range firstN(m.Director, 2) {
		people = append(people, person{d, "Director"})
	}
	for _, c := range firstN(m.Cast, 14) {
		people = append(people, person{c, ""})
	}
	if len(people) == 0 && m.Description == "" && m.Rating == "" && len(m.Genres) == 0 {
		return D{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return a.bento(gtx, m) }),
		layout.Rigid(func(gtx C) D {
			if len(people) == 0 {
				return D{}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.sectionTitle(gtx, "Main Characters") }),
				layout.Rigid(func(gtx C) D {
					l := a.list("cast-row", layout.Horizontal)
					return inset(gtx, a.gut(gtx), 0, 0, 12, func(gtx C) D {
						return l.Layout(gtx, len(people), func(gtx C, i int) D {
							return inset(gtx, 0, 0, 22, 0, func(gtx C) D { return a.personCard(gtx, people[i].name, people[i].role) })
						})
					})
				}))
		}))
}

// bento is the block of cards under the billboard: the story, the score and the key facts, each its own tile.
func (a *App) bento(gtx C, m catalog.Meta) D {
	p := reveal(gtx, "bento|"+m.ID, 1000*time.Millisecond)
	tile := func(gtx C, h int, idx int, body func(C) D) D {
		return staged(gtx, p, idx+1, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = dp(gtx, h), dp(gtx, h)
			return wrap(gtx, cS1, dp(gtx, 24), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = dp(gtx, h), dp(gtx, h)
				return inset(gtx, 24, 20, 24, 18, body)
			})
		})
	}
	cap := func(gtx C, t string) D { return a.label(gtx, 12, cMut, strings.ToUpper(t), true, 1) }
	story := func(gtx C) D {
		d := m.Description
		if strings.TrimSpace(d) == "" {
			d = "No description yet."
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return cap(gtx, "Story") }),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 10, 0, 0, func(gtx C) D { return a.label(gtx, 15, rgb(0xe4, 0xe0, 0xd8), d, false, 6) })
			}))
	}
	score := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return cap(gtx, "Rating") }),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 10, 0, 0, func(gtx C) D {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.ico(gtx, "star", dp(gtx, 30), cGold) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 10, 0, 0, 0, func(gtx C) D { return a.label(gtx, 46, cInk, util.FirstNonEmpty(m.Rating, "–"), true, 1) })
						}))
				})
			}),
			layout.Rigid(func(gtx C) D {
				if m.Rating == "" {
					return D{}
				}
				return a.label(gtx, 13, cMut, "out of 10  ·  IMDb", false, 1)
			}))
	}
	genres := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return cap(gtx, "Genres") }),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 12, 0, 0, func(gtx C) D { return a.flowChips(gtx, firstN(m.Genres, 5), gtx.Constraints.Max.X) })
			}))
	}
	fact := func(label, value string) func(C) D {
		return func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return cap(gtx, label) }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 10, 0, 0, func(gtx C) D { return a.label(gtx, 19, cInk, value, true, 2) })
				}))
		}
	}
	type small struct{ k, v string }
	var smalls []small
	if y := m.YearStr(); y != "" {
		smalls = append(smalls, small{"Released", y})
	}
	if m.Runtime != "" {
		smalls = append(smalls, small{"Runtime", m.Runtime})
	}
	if len(m.Director) > 0 {
		smalls = append(smalls, small{"Directed by", strings.Join(firstN(m.Director, 2), ", ")})
	}
	if m.Type == "series" {
		seen := map[int]bool{}
		for _, v := range m.Videos {
			if v.Season > 0 {
				seen[v.Season] = true
			}
		}
		if len(seen) > 0 {
			smalls = append(smalls, small{"Seasons", fmt.Sprint(len(seen))})
		}
	}
	gap := func(gtx C) D { return D{Size: image.Pt(dp(gtx, 14), dp(gtx, 14))} }
	if a.compact(gtx) { // one column: the story, then the numbers two to a row, then the genres
		type cell struct {
			h    int
			body func(C) D
		}
		var cells []cell
		if m.Rating != "" {
			cells = append(cells, cell{104, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return cap(gtx, "Rating") }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 8, 0, 0, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.ico(gtx, "star", dp(gtx, 24), cGold) }),
								layout.Rigid(func(gtx C) D {
									return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.label(gtx, 30, cInk, m.Rating, true, 1) })
								}))
						})
					}))
			}})
		}
		for _, sm := range smalls {
			sm := sm
			cells = append(cells, cell{104, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return cap(gtx, sm.k) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 8, 0, 0, func(gtx C) D { return a.label(gtx, 18, cInk, sm.v, true, 2) })
					}))
			}})
		}
		return inset(gtx, a.gut(gtx), 8, a.gut(gtx), 6, func(gtx C) D {
			rows := []layout.FlexChild{layout.Rigid(func(gtx C) D { return tile(gtx, 176, 0, story) })}
			for i := 0; i < len(cells); i += 2 {
				i := i
				rows = append(rows, layout.Rigid(gap), layout.Rigid(func(gtx C) D {
					kids := []layout.FlexChild{layout.Flexed(1, func(gtx C) D { return tile(gtx, cells[i].h, 1+i, cells[i].body) })}
					kids = append(kids, layout.Rigid(gap))
					if i+1 < len(cells) {
						kids = append(kids, layout.Flexed(1, func(gtx C) D { return tile(gtx, cells[i+1].h, 2+i, cells[i+1].body) }))
					} else {
						kids = append(kids, layout.Flexed(1, func(gtx C) D { return D{} }))
					}
					return layout.Flex{}.Layout(gtx, kids...)
				}))
			}
			if len(m.Genres) > 0 {
				rows = append(rows, layout.Rigid(gap), layout.Rigid(func(gtx C) D { return tile(gtx, 112, 6, genres) }))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
	return inset(gtx, a.gut(gtx), 8, a.gut(gtx), 6, func(gtx C) D {
		var rows []layout.FlexChild
		rows = append(rows, layout.Rigid(func(gtx C) D {
			if m.Rating == "" { // no score yet: the story takes the whole row
				return tile(gtx, 170, 0, story)
			}
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(2, func(gtx C) D { return tile(gtx, 170, 0, story) }),
				layout.Rigid(gap),
				layout.Flexed(1, func(gtx C) D { return tile(gtx, 170, 1, score) }))
		}))
		if len(m.Genres) > 0 || len(smalls) > 0 {
			rows = append(rows, layout.Rigid(gap), layout.Rigid(func(gtx C) D {
				var kids []layout.FlexChild
				if len(m.Genres) > 0 {
					kids = append(kids, layout.Flexed(2, func(gtx C) D { return tile(gtx, 112, 2, genres) }))
				}
				for i, sm := range smalls {
					i, sm := i, sm
					kids = append(kids, layout.Rigid(gap), layout.Flexed(1, func(gtx C) D { return tile(gtx, 112, 3+i, fact(sm.k, sm.v)) }))
				}
				return layout.Flex{}.Layout(gtx, kids...)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}
