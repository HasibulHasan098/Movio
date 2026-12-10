package ui

import (
	"fmt"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"image/color"
	"movio/internal/catalog"
	"movio/internal/util"
	"runtime"
	"strings"
	"time"
)

// isAndroid: the window is the whole screen, there are no window buttons, and the keyboard is on screen.
const isAndroid = runtime.GOOS == "android"

// compact is the phone layout: a slim top bar, bottom navigation, one column. Android always uses it; a narrow
// desktop window does too.
func (a *App) compact(gtx C) bool { return isAndroid || gtx.Constraints.Max.X < dp(gtx, 720) }

func (a *App) bottomBarH(gtx C) int {
	if a.compact(gtx) && !a.searchOpen { // the keyboard needs the room while searching
		return dp(gtx, 64)
	}
	return 0
}

// navCompact is the phone top bar: back, logo, search and settings. Search opens into a full-width field.
func (a *App) navCompact(gtx C, r route) {
	h := dp(gtx, 56)
	w := gtx.Constraints.Max.X
	a.navBg(gtx, r, h+a.insetTop)
	off := op.Offset(image.Pt(0, a.insetTop)).Push(gtx.Ops) // below the status bar
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))

	for {
		ev, ok := a.search.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			if q := strings.TrimSpace(a.search.Text()); q != "" {
				go a.submitSearch(q)
			}
		case widget.ChangeEvent:
			a.searchAt = time.Now().Add(450 * time.Millisecond)
			a.searchQ = strings.TrimSpace(a.search.Text())
		}
	}
	a.mu.Lock()
	canBack := len(a.stack) > 0
	a.mu.Unlock()
	round := func(gtx C, c *Clk, ic string, size int) D {
		s := dp(gtx, 44)
		return c.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(s, s))
			return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, ic, dp(gtx, size), cInk) })
		})
	}
	if r.kind == "search" {
		layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 4, 0, 0, 0, func(gtx C) D { return round(gtx, a.clk("searchclose"), "arrowLeft", 22) })
			}),
			layout.Flexed(1, func(gtx C) D {
				return inset(gtx, 4, 0, 8, 0, func(gtx C) D {
					return wrap(gtx, cS1, dp(gtx, 22), func(gtx C) D {
						gtx.Constraints.Min.Y = dp(gtx, 44)
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Center.Layout(gtx, func(gtx C) D {
							return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, func(gtx C) D {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return material_editor(a, &a.search, "Search titles…").Layout(gtx)
							})
						})
					})
				})
			}))
	} else {
		layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Rigid(func(gtx C) D {
				if !canBack {
					return D{}
				}
				return inset(gtx, 4, 0, 0, 0, func(gtx C) D { return round(gtx, a.clk("navback"), "arrowLeft", 22) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 12, 0, 0, 0, func(gtx C) D {
					return a.clk("brand").Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return logo(gtx, dp(gtx, 34)) }),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.label(gtx, 22, cAcc, "MOVIO", true, 1) })
							}))
					})
				})
			}),
			layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 1)} }),
			layout.Rigid(func(gtx C) D { return round(gtx, a.clk("searchopen"), "search", 24) }),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return round(gtx, a.clk("settings"), "gear", 24) })
			}))
	}

	if a.clk("brand").Clicked(gtx) {
		a.goRoot(route{kind: "home"})
	}
	if a.clk("navback").Clicked(gtx) {
		a.goBack()
	}
	if a.clk("searchopen").Clicked(gtx) {
		a.search.SetText("")
		a.searchQ, a.searchAt = "", time.Time{}
		a.focusSearch = true
		a.go_(route{kind: "search"})
	}
	if a.clk("searchclose").Clicked(gtx) {
		gtx.Execute(key.SoftKeyboardCmd{Show: false})
		a.back()
	}
	if a.focusSearch {
		a.focusSearch = false
		gtx.Execute(key.FocusCmd{Tag: &a.search})
		gtx.Execute(key.SoftKeyboardCmd{Show: true})
	}
	if a.clk("settings").Clicked(gtx) {
		a.go_(route{kind: "settings"})
	}
	if len(a.searchQ) > 2 && !a.searchAt.IsZero() {
		if time.Now().After(a.searchAt) {
			q := a.searchQ
			a.searchAt = time.Time{}
			a.openSearch(q)
		} else {
			gtx.Execute(op.InvalidateCmd{At: a.searchAt})
		}
	}
	off.Pop()
	if !a.searchOpen {
		a.bottomBar(gtx, r)
	}
}

// bottomBar is the phone's main navigation, within thumb reach.
func (a *App) bottomBar(gtx C, r route) {
	bh := dp(gtx, 64)
	w, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	list := []struct{ k, label, typ, ic string }{
		{"home", "Home", "", "home"}, {"browse", "Movies", "movie", "movie"}, {"browse", "Series", "series", "tv"},
		{"browse", "Anime", "anime", "sparkle"}, {"library", "My List", "", "bookmark"},
	}
	defer op.Offset(image.Pt(0, H-bh)).Push(gtx.Ops).Pop()
	fillRR(gtx, cS1, image.Pt(w, bh), 0)
	fillRR(gtx, alpha(cInk, 16), image.Pt(w, 1), 0)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, bh))
	var kids []layout.FlexChild
	for _, t := range list {
		t := t
		on := r.kind == t.k && (t.k != "browse" || (r.typ == t.typ && r.query == ""))
		kids = append(kids, layout.Flexed(1, func(gtx C) D {
			c := a.clk("btab" + t.label)
			if c.Clicked(gtx) {
				a.searchOpen = false
				a.goRoot(route{kind: t.k, typ: t.typ})
			}
			col := cMut
			if on {
				col = cInk
			}
			return c.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min = gtx.Constraints.Max
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							ic := col
							if on {
								ic = cAcc
							}
							return a.ico(gtx, t.ic, dp(gtx, 24), ic)
						}),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 3, 0, 0, func(gtx C) D { return a.label(gtx, 11, col, t.label, on, 1) })
						}))
				})
			})
		}))
	}
	layout.Flex{}.Layout(g, kids...)
}

// gut is the page's side margin in dp: slim on a phone.
func (a *App) gut(gtx C) int {
	if a.compact(gtx) {
		return 16
	}
	return 48
}

func (a *App) gutDp(gtx C) unit.Dp { return unit.Dp(a.gut(gtx)) }

var (
	heroDrag  gesture.Drag
	heroStart float32
	heroLast  float32
)

// labelMid is a label whose lines are centred.
func (a *App) labelMid(gtx C, sz float32, col color.NRGBA, s string, bold bool, lines int) D {
	s = cleanText(s)
	a.ensureFonts(s)
	l := material.Label(a.th, unit.Sp(sz), s)
	l.Color = col
	l.Alignment = text.Middle
	if bold {
		l.Font.Weight = font.Bold
	}
	l.MaxLines = lines
	l.Truncator = "…"
	return l.Layout(gtx)
}

// heroPhone is the phone's billboard: a tall poster that fills the top of the screen, the buttons at its foot and
// dots to say how many there are. Swipe sideways to change title.
func (a *App) heroPhone(gtx C, heroes []catalog.Meta, idx int) D {
	w := gtx.Constraints.Max.X
	h := a.size.Y * 74 / 100
	if h < dp(gtx, 460) {
		h = dp(gtx, 460)
	}
	ov := dp(gtx, 36)
	total := D{Size: image.Pt(w, h-ov)}
	if len(heroes) == 0 {
		fillRR(gtx, a.pulse(), image.Pt(w, h), 0)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		a.loadingBlock(g, "Loading your picks…")
		return total
	}
	n := len(heroes)
	m := heroes[idx%n]
	if n > 1 {
		nx := heroes[(idx+1)%n]
		a.imgOp(catalog.PosterHD(nx.ID, nx.Poster))
	}
	art := catalog.PosterHD(m.ID, m.Poster)
	hasPoster := m.Poster != ""
	if !hasPoster {
		art, _ = a.banner(m)
	}
	a.cover(gtx, art, w, h, 0)
	vfade(gtx, image.Rect(0, 0, w, h), cBg, h*40/100, h, 0, 255)
	vfade(gtx, image.Rect(0, 0, w, dp(gtx, 110)), cBg, 0, dp(gtx, 110), 255, 0) // keeps the top bar readable

	// swipe to change title
	{
		st := clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops)
		heroDrag.Add(gtx.Ops)
		st.Pop()
		for {
			ev, ok := heroDrag.Update(gtx.Metric, gtx.Source, gesture.Horizontal)
			if !ok {
				break
			}
			switch ev.Kind {
			case pointer.Press:
				heroStart, heroLast = ev.Position.X, ev.Position.X
			case pointer.Drag:
				heroLast = ev.Position.X
			case pointer.Release, pointer.Cancel:
				if dx := heroLast - heroStart; n > 1 && (dx > float32(dp(gtx, 60)) || dx < -float32(dp(gtx, 60))) {
					ni := (idx + 1) % n
					if dx > 0 {
						ni = (idx + n - 1) % n
					}
					a.mu.Lock()
					a.home.heroIdx, a.home.heroAt = ni, time.Now()
					a.mu.Unlock()
					a.inv()
				}
			}
		}
	}

	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Bottom: unit.Dp(18) + unit.Dp(float32(ov)/gtx.Metric.PxPerDp)}.Layout(g, func(gtx C) D {
		return layout.S.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if hasPoster {
						return D{}
					}
					return inset(gtx, 0, 0, 0, 8, func(gtx C) D { return a.labelMid(gtx, 30, cInk, m.Name, true, 2) })
				}),
				layout.Rigid(func(gtx C) D {
					parts := append(util.FilterEmpty(m.YearStr()), firstN(m.Genres, 3)...)
					if m.Rating != "" {
						parts = append([]string{"IMDb " + m.Rating}, parts...)
					}
					return inset(gtx, 0, 0, 0, 14, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return a.labelMid(gtx, 14, rgb(0xe5, 0xe5, 0xe5), strings.Join(parts, "  ·  "), false, 2)
					})
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D {
							c := a.clk("heroplay")
							return c.Layout(gtx, func(gtx C) D {
								hh := dp(gtx, 52)
								gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, hh)
								return wrap(gtx, rgb(255, 255, 255), hh/2, func(gtx C) D {
									gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, hh)
									return layout.Center.Layout(gtx, func(gtx C) D {
										return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(func(gtx C) D { return a.ico(gtx, "play", dp(gtx, 26), rgb(0, 0, 0)) }),
											layout.Rigid(func(gtx C) D {
												return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.label(gtx, 17, rgb(0, 0, 0), "Play", true, 1) })
											}))
									})
								})
							})
						}),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 12, 0, 0, 0, func(gtx C) D {
								c := a.clk("herodet")
								return c.Layout(gtx, func(gtx C) D {
									hh := dp(gtx, 52)
									return wrap(gtx, rgba(60, 60, 60, 210), hh/2, func(gtx C) D {
										gtx.Constraints = layout.Exact(image.Pt(hh, hh))
										return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, "info", dp(gtx, 26), cInk) })
									})
								})
							})
						}))
				}),
				layout.Rigid(func(gtx C) D {
					if n < 2 {
						return D{}
					}
					return inset(gtx, 0, 16, 0, 0, func(gtx C) D {
						var kids []layout.FlexChild
						for i := 0; i < n; i++ {
							on := i == idx%n
							kids = append(kids, layout.Rigid(func(gtx C) D {
								wd, col := dp(gtx, 6), alpha(cInk, 90)
								if on {
									wd, col = dp(gtx, 18), cInk
								}
								fillRR(gtx, col, image.Pt(wd, dp(gtx, 6)), dp(gtx, 3))
								return D{Size: image.Pt(wd+dp(gtx, 6), dp(gtx, 6))}
							}))
						}
						return layout.Flex{}.Layout(gtx, kids...)
					})
				}))
		})
	})
	if a.clk("heroplay").Clicked(gtx) {
		a.go_(route{kind: "watch", typ: m.Type, id: m.ID})
	}
	if a.clk("herodet").Clicked(gtx) {
		a.go_(route{kind: "title", typ: m.Type, id: m.ID})
	}
	return total
}

// pad is the smaller side margin some pages use: 16 dp on a phone, 24 dp on a desktop.
func (a *App) pad(gtx C) int {
	if a.compact(gtx) {
		return 16
	}
	return 24
}

// pageSearch is the phone's own search screen: the field is in the top bar, results fill the page, and with nothing
// typed yet it offers the kinds of title to browse.
func (a *App) pageSearch(gtx C) D {
	a.mu.Lock()
	items := append([]catalog.Meta(nil), a.browse.items...)
	loading := a.browse.loading
	key := a.browse.key
	a.mu.Unlock()
	q := strings.TrimSpace(a.search.Text())
	has := len(q) > 2 && strings.HasSuffix(key, "|"+q+"|") // the list on screen belongs to what is typed
	a.page.Axis = layout.Vertical
	top := func(gtx C) D { return D{Size: image.Pt(1, dp(gtx, 64))} }
	if !has {
		if len(q) > 2 { // typed, results on their way
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(top),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 60, 0, 0, func(gtx C) D { g := gtx; g.Constraints.Min.Y = 0; return a.loadingBlock(g, "Searching…") })
				}))
		}
		pick := func(typ, genre string) { a.go_(route{kind: "browse", typ: typ, genre: genre}) }
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(top),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, a.gut(gtx), 12, a.gut(gtx), 4, func(gtx C) D { return a.label(gtx, 22, cInk, "Search", true, 1) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, a.gut(gtx), 0, a.gut(gtx), 14, func(gtx C) D {
					return a.label(gtx, 14, cMut, "Movies, series and anime by name.", false, 2)
				})
			}),
			layout.Rigid(func(gtx C) D { return a.sectionTitle(gtx, "Browse by type") }),
			layout.Rigid(func(gtx C) D {
				return a.chips(gtx, "sp-type", []string{"Movies", "Series", "Anime"}, "", func(l string) {
					pick(map[string]string{"Movies": "movie", "Series": "series", "Anime": "anime"}[l], "")
				})
			}),
			layout.Rigid(func(gtx C) D { return a.sectionTitle(gtx, "Browse by genre") }),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, a.gut(gtx), 0, a.gut(gtx), 0, func(gtx C) D {
					var rows []layout.FlexChild
					list := genres[1:]
					for i := 0; i < len(list); i += 3 {
						i := i
						rows = append(rows, layout.Rigid(func(gtx C) D {
							var kids []layout.FlexChild
							for j := i; j < i+3 && j < len(list); j++ {
								g := list[j]
								kids = append(kids, layout.Rigid(func(gtx C) D {
									c := a.clk("sp-g" + g)
									if c.Clicked(gtx) {
										pick("all", g)
									}
									return inset(gtx, 0, 0, 8, 8, func(gtx C) D { return a.capsule(gtx, c, g, cS2, cInk, 40) })
								}))
							}
							return layout.Flex{}.Layout(gtx, kids...)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			}))
	}
	return a.page.Layout(gtx, 2+len(items), func(gtx C, i int) D {
		switch {
		case i == 0:
			return top(gtx)
		case i == 1:
			if loading {
				return inset(gtx, 0, 40, 0, 0, func(gtx C) D { g := gtx; g.Constraints.Min.Y = 0; return a.loadingBlock(g, "Searching…") })
			}
			if len(items) == 0 {
				return inset(gtx, a.pad(gtx), 8, 0, 0, func(gtx C) D { return a.label(gtx, 16, cMut, "No titles found for “"+q+"”.", false, 2) })
			}
			return inset(gtx, a.pad(gtx), 4, a.pad(gtx), 12, func(gtx C) D { return a.label(gtx, 14, cMut, fmt.Sprintf("%d results", len(items)), false, 1) })
		}
		return a.searchRow(gtx, items[i-2], fmt.Sprintf("sr-%d", i-2))
	})
}
