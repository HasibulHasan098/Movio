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

// aboutPanel is the section under the hero: cast and crew on the left, key facts on the right.
func (a *App) aboutPanel(gtx C, m catalog.Meta) D {
	facts := [][2]string{}
	add := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			facts = append(facts, [2]string{k, v})
		}
	}
	add("Released", m.YearStr())
	add("Runtime", m.Runtime)
	add("Genres", strings.Join(m.Genres, ", "))
	if m.Rating != "" {
		add("IMDb rating", m.Rating+" / 10")
	}
	add("Type", map[string]string{"movie": "Movie", "series": "Series"}[m.Type])
	if len(m.Cast) == 0 && len(m.Director) == 0 && len(facts) == 0 {
		return D{}
	}
	return inset(gtx, 24, 22, 24, 6, func(gtx C) D {
		return wrap(gtx, cS1, dp(gtx, 28), func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return inset(gtx, 26, 22, 26, 14, func(gtx C) D {
				total := gtx.Constraints.Max.X
				leftW := total * 6 / 10
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(6, func(gtx C) D {
						return inset(gtx, 0, 0, 24, 0, func(gtx C) D {
							sec := func(title string, names []string) layout.FlexChild {
								return layout.Rigid(func(gtx C) D {
									if len(names) == 0 {
										return D{}
									}
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D {
											return inset(gtx, 0, 0, 0, 10, func(gtx C) D { return a.label(gtx, 17, cInk, title, true, 1) })
										}),
										layout.Rigid(func(gtx C) D { return a.flowChips(gtx, names, leftW-dp(gtx, 50)) }),
										layout.Rigid(func(gtx C) D { return D{Size: image.Pt(1, dp(gtx, 8))} }))
								})
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								sec("Cast", firstN(m.Cast, 14)),
								sec("Director", m.Director))
						})
					}),
					layout.Flexed(4, func(gtx C) D {
						var rows []layout.FlexChild
						rows = append(rows, layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 0, 0, 10, func(gtx C) D { return a.label(gtx, 17, cInk, "Details", true, 1) })
						}))
						for _, f := range facts {
							f := f
							rows = append(rows, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 0, 12, func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return a.label(gtx, 12, cMut, f[0], false, 1) }),
										layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cInk, f[1], false, 2) }))
								})
							}))
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					}))
			})
		})
	})
}
