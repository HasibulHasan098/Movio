package main

// Sources panel — same structure as the web player: category chips, sort, ranked rows with
// resolution pill, health, badges, "Recommended" / "Now playing", show-all and unavailable toggles.

import (
	"fmt"
	"image"
	"image/color"
	"regexp"
	"sort"
	"strings"

	"gioui.org/layout"
)

var emojiRe = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{1F1E6}-\x{1F1FF}\x{2190}-\x{2BFF}\x{FE0F}\x{200D}]`)

func plain(s string) string {
	s = emojiRe.ReplaceAllString(s, "")
	return strings.TrimSpace(regexp.MustCompile(`\s{2,}`).ReplaceAllString(s, " "))
}

func (s *Src) displayName() string {
	return firstNonEmpty(plain(firstNonEmpty(s.Source, firstNonEmpty(s.Name, s.Repo))), "Source")
}

func qualityLabel(h int) string {
	switch {
	case h >= 2160:
		return "4K"
	case h >= 1440:
		return "1440p"
	case h >= 1080:
		return "1080p"
	case h >= 720:
		return "720p"
	case h >= 480:
		return "480p"
	}
	return ""
}

func sizeText(gb float64) string {
	switch {
	case gb >= 10:
		return fmt.Sprintf("%.0f GB", gb)
	case gb >= 1:
		return fmt.Sprintf("%.1f GB", gb)
	case gb > 0:
		return fmt.Sprintf("%d MB", int(gb*1024))
	}
	return ""
}

func healthInfo(s *Src) (string, color.NRGBA) {
	switch s.Health {
	case "EXCELLENT":
		return "Excellent", rgb(0x4c, 0xaf, 0x50)
	case "AVERAGE":
		return "Average", rgb(0xff, 0xc1, 0x07)
	case "POOR":
		return "Poor", rgb(0xff, 0x98, 0x00)
	case "UNWATCHABLE":
		return "Unavailable", rgb(0xf4, 0x43, 0x36)
	}
	return "Checking…", cMut
}

var (
	reHDR10p = regexp.MustCompile(`(?i)hdr10\+`)
	reHDR10  = regexp.MustCompile(`(?i)hdr10`)
	reHDR    = regexp.MustCompile(`(?i)\bhdr\b`)
	reHEVC   = regexp.MustCompile(`(?i)x265|hevc`)
	reAVC    = regexp.MustCompile(`(?i)h264|avc|x264`)
	reAtmos  = regexp.MustCompile(`(?i)atmos`)
	re51     = regexp.MustCompile(`(?i)\b5\.1\b`)
	re71     = regexp.MustCompile(`(?i)\b7\.1\b`)
	reMulti  = regexp.MustCompile(`(?i)multi`)
)

func (s *Src) badges() []string {
	t := s.Title + " " + s.Name
	var b []string
	switch {
	case reHDR10p.MatchString(t):
		b = append(b, "HDR10+")
	case reHDR10.MatchString(t):
		b = append(b, "HDR10")
	case reHDR.MatchString(t):
		b = append(b, "HDR")
	}
	switch {
	case reHEVC.MatchString(t):
		b = append(b, "HEVC")
	case reAVC.MatchString(t):
		b = append(b, "H.264")
	}
	switch {
	case reAtmos.MatchString(t):
		b = append(b, "ATMOS")
	case re51.MatchString(t):
		b = append(b, "5.1")
	case re71.MatchString(t):
		b = append(b, "7.1")
	case reMulti.MatchString(t):
		b = append(b, "MULTI")
	}
	if sz := sizeText(parseSizeGB(s.Name, s.Title)); sz != "" {
		b = append(b, sz)
	}
	if s.isTorrent() && s.Seeders > 0 {
		b = append(b, fmt.Sprintf("%d seeders", s.Seeders))
	}
	return b
}

func (a *App) smallBadge(gtx C, text string, fg color.NRGBA) D {
	return inset(gtx, 0, 0, 5, 0, func(gtx C) D {
		return wrap(gtx, cS3, -1, func(gtx C) D {
			return inset(gtx, 9, 2, 9, 2, func(gtx C) D { return a.label(gtx, 11, fg, text, true, 1) })
		})
	})
}

func (a *App) sourceRow(gtx C, pl *PlayerState, i int, s *Src, idx int, active bool, recommended bool) D {
	c := a.clk(fmt.Sprint("srcrow", i))
	if c.Clicked(gtx) {
		a.switchStream(pl, idx)
	}
	bg := cS2
	if active {
		bg = cS3
	}
	h := s.quality()
	tag := ""
	switch {
	case active:
		tag = "NOW PLAYING"
	case recommended:
		tag = "RECOMMENDED"
	}
	hl, hc := healthInfo(s)
	return inset(gtx, 12, 0, 12, 8, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			return wrap(gtx, bg, dp(gtx, 18), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 14, 12, 14, 12, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									if q := qualityLabel(h); q != "" {
										return inset(gtx, 0, 0, 8, 0, func(gtx C) D {
											return wrap(gtx, cAcc, -1, func(gtx C) D {
												return inset(gtx, 9, 2, 9, 2, func(gtx C) D { return a.label(gtx, 12, cInk, q, true, 1) })
											})
										})
									}
									return D{}
								}),
								layout.Flexed(1, func(gtx C) D { return a.label(gtx, 15, cInk, s.displayName(), true, 1) }),
								layout.Rigid(func(gtx C) D {
									if tag == "" {
										return D{}
									}
									fg := cOk
									if active {
										fg = cInk
									}
									return inset(gtx, 6, 0, 0, 0, func(gtx C) D { return a.smallBadge(gtx, tag, fg) })
								}),
								layout.Rigid(func(gtx C) D {
									if !active {
										return D{}
									}
									return a.icon(gtx, "", 16, cOk)
								}))
						}),
						layout.Rigid(func(gtx C) D {
							d := plain(s.Title)
							if d == "" {
								return D{}
							}
							return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 12, cMut, d, false, 2) })
						}),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 8, 0, 0, func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D {
										sz := dp(gtx, 9)
										fillRR(gtx, hc, image.Pt(sz, sz), sz/2)
										return D{Size: image.Pt(sz+dp(gtx, 6), sz)}
									}),
									layout.Rigid(func(gtx C) D {
										t := hl
										if s.MS > 0 && s.Probed {
											t += fmt.Sprintf(" · %dms", s.MS)
										}
										return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.label(gtx, 12, hc, t, false, 1) })
									}),
									layout.Rigid(func(gtx C) D {
										kind := "Direct"
										if s.isTorrent() {
											kind = "P2P"
										} else if s.Hls {
											kind = "HLS"
										}
										return a.label(gtx, 12, cMut, kind, false, 1)
									}))
							})
						}),
						layout.Rigid(func(gtx C) D {
							bs := s.badges()
							if len(bs) == 0 {
								return D{}
							}
							var kids []layout.FlexChild
							for _, b := range bs {
								b := b
								kids = append(kids, layout.Rigid(func(gtx C) D { return a.smallBadge(gtx, b, cMut) }))
							}
							return inset(gtx, 0, 8, 0, 0, func(gtx C) D { return layout.Flex{}.Layout(gtx, kids...) })
						}))
				})
			})
		})
	})
}

func sourceCategory(s *Src, cat string) bool {
	switch cat {
	case "All":
		return true
	case "P2P":
		return s.isTorrent()
	case "4K":
		return s.quality() >= 2160
	case "1080p":
		return s.quality() == 1080
	case "720p":
		return s.quality() == 720
	}
	return true
}

var sortNames = []string{"Best match", "Size", "Seeders", "Latency"}

func (a *App) sourcesPanel(gtx C, pl *PlayerState, streams []*Src, sel int) {
	cs := pl.cs()
	pl.mu.Lock()
	cat, sortI, showAll, showDead := pl.srcCat, pl.srcSort, pl.showAll, pl.showDead
	searching := pl.searching
	curID := cs.curID
	failed := map[string]bool{}
	for k, v := range cs.failed {
		failed[k] = v
	}
	pl.mu.Unlock()
	if cat == "" {
		cat = "All"
	}
	var usable, dead []*Src
	for _, s := range streams {
		if s.Health == "UNWATCHABLE" || failed[s.ID] {
			dead = append(dead, s)
		} else {
			usable = append(usable, s)
		}
	}
	filter := func(l []*Src) []*Src {
		var o []*Src
		for _, s := range l {
			if sourceCategory(s, cat) {
				o = append(o, s)
			}
		}
		switch sortI {
		case 1:
			sort.SliceStable(o, func(i, j int) bool { return parseSizeGB(o[i].Name, o[i].Title) > parseSizeGB(o[j].Name, o[j].Title) })
		case 2:
			sort.SliceStable(o, func(i, j int) bool { return o[i].Seeders > o[j].Seeders })
		case 3:
			sort.SliceStable(o, func(i, j int) bool {
				a, b := o[i].MS, o[j].MS
				if !o[i].Probed {
					a = 1 << 30
				}
				if !o[j].Probed {
					b = 1 << 30
				}
				return a < b
			})
		}
		return o
	}
	list := filter(usable)
	vis := list
	if !showAll && len(vis) > 8 {
		vis = vis[:8]
	}
	indexOf := func(s *Src) int {
		for i, x := range streams {
			if x == s {
				return i
			}
		}
		return 0
	}
	count := func(c string) int {
		n := 0
		for _, s := range streams {
			if sourceCategory(s, c) {
				n++
			}
		}
		return n
	}
	var deadShown []*Src
	if showDead {
		deadShown = filter(dead)
	}
	// rows: header, chips, sort line, sources..., more, dead toggle, dead rows, searching
	n := 3 + len(vis) + 2 + len(deadShown) + 1
	a.list("pnl-src", layout.Vertical).Layout(gtx, n, func(gtx C, i int) D {
		switch {
		case i == 0:
			return a.panelTitle(gtx, "Sources")
		case i == 1:
			cats := []string{"All", "P2P", "4K", "1080p", "720p"}
			return a.list("srcchips", layout.Horizontal).Layout(gtx, len(cats), func(gtx C, k int) D {
				c := cats[k]
				cl := a.clk("srccat" + c)
				if cl.Clicked(gtx) {
					pl.mu.Lock()
					pl.srcCat = c
					pl.mu.Unlock()
				}
				bg, fg := cS2, cInk
				if c == cat {
					bg, fg = cInk, cBg
				}
				return inset(gtx, map[bool]int{true: 12, false: 0}[k == 0], 0, 6, 8, func(gtx C) D {
					return a.capsuleCount(gtx, cl, c, fmt.Sprint(count(c)), bg, fg, 30)
				})
			})
		case i == 2:
			return inset(gtx, 14, 0, 12, 8, func(gtx C) D {
				sc := a.clk("srcsort")
				if sc.Clicked(gtx) {
					pl.mu.Lock()
					pl.srcSort = (pl.srcSort + 1) % len(sortNames)
					pl.mu.Unlock()
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						return a.label(gtx, 14, cMut, fmt.Sprintf("%d source%s", len(list), map[bool]string{true: "", false: "s"}[len(list) == 1]), true, 1)
					}),
					layout.Rigid(func(gtx C) D {
						return a.capsuleI(gtx, sc, "tuning", "Sort: "+sortNames[sortI], cS2, cInk, 28)
					}))
			})
		case i < 3+len(vis):
			s := vis[i-3]
			return a.sourceRow(gtx, pl, i, s, indexOf(s), s.ID == curID, s == streams[0])
		case i == 3+len(vis):
			if showAll || len(list) <= 8 {
				return D{}
			}
			return a.moreRow(gtx, "srcall", "Check all sources", fmt.Sprintf("Show %d more ranked sources", len(list)-8), func() {
				pl.mu.Lock()
				pl.showAll = true
				pl.mu.Unlock()
			})
		case i == 3+len(vis)+1:
			if len(dead) == 0 {
				return D{}
			}
			t := "Show"
			if showDead {
				t = "Hide"
			}
			return a.moreRow(gtx, "srcdead", fmt.Sprintf("%s %d unavailable source%s", t, len(dead), map[bool]string{true: "", false: "s"}[len(dead) == 1]), "Sources that failed or can't be reached", func() {
				pl.mu.Lock()
				pl.showDead = !pl.showDead
				pl.mu.Unlock()
			})
		case i < 3+len(vis)+2+len(deadShown):
			s := deadShown[i-3-len(vis)-2]
			return a.sourceRow(gtx, pl, i, s, indexOf(s), false, false)
		}
		if !searching {
			return D{}
		}
		return inset(gtx, 16, 10, 16, 16, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.spinner(gtx, dp(gtx, 18), cAcc) }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 10, 0, 0, 0, func(gtx C) D {
						return a.label(gtx, 13, cMut, fmt.Sprintf("Finding more sources · %d found", len(streams)), false, 1)
					})
				}))
		})
	})
}

func (a *App) moreRow(gtx C, key, title, sub string, f func()) D {
	c := a.clk(key)
	if c.Clicked(gtx) {
		f()
	}
	return inset(gtx, 12, 0, 12, 8, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			return wrap(gtx, cS1, dp(gtx, 16), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 14, 10, 14, 10, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cInk, title, true, 1) }),
						layout.Rigid(func(gtx C) D { return a.label(gtx, 12, cMut, sub, false, 1) }))
				})
			})
		})
	})
}
