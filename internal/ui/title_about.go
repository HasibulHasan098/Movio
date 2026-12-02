package ui

import (
	"gioui.org/layout"
	"image"
	"image/color"
	"movio/internal/catalog"
	"strings"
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
	facts := [][2]string{}
	add := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			facts = append(facts, [2]string{k, v})
		}
	}
	add("Genres", strings.Join(firstN(m.Genres, 4), ", "))
	add("Released", m.YearStr())
	add("Runtime", m.Runtime)
	if m.Rating != "" {
		add("IMDb", m.Rating+" / 10")
	}
	if len(people) == 0 && len(facts) == 0 {
		return D{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if len(facts) == 0 {
				return D{}
			}
			return inset(gtx, 48, 6, 48, 4, func(gtx C) D {
				var cols []layout.FlexChild
				for _, f := range facts {
					f := f
					cols = append(cols, layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 44, 0, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.label(gtx, 12, cMut, f[0], false, 1) }),
								layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cInk, f[1], true, 1) }))
						})
					}))
				}
				return layout.Flex{}.Layout(gtx, cols...)
			})
		}),
		layout.Rigid(func(gtx C) D {
			if len(people) == 0 {
				return D{}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.sectionTitle(gtx, "Main Characters") }),
				layout.Rigid(func(gtx C) D {
					l := a.list("cast-row", layout.Horizontal)
					return inset(gtx, 48, 0, 0, 12, func(gtx C) D {
						return l.Layout(gtx, len(people), func(gtx C, i int) D {
							return inset(gtx, 0, 0, 22, 0, func(gtx C) D { return a.personCard(gtx, people[i].name, people[i].role) })
						})
					})
				}))
		}))
}
