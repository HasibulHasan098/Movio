package ui

import (
	"encoding/json"
	"fmt"
	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"movio/internal/catalog"
	"movio/internal/sources"
	"movio/internal/util"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func affineScale(s float32) f32.Affine2D { return f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)) }

func material_editor(a *App, e *widget.Editor, hint string) material.EditorStyle {
	e.SingleLine = true
	e.Submit = true
	s := material.Editor(a.th, e, hint)
	s.TextSize = unit.Sp(14)
	s.Color = cInk
	s.HintColor = cMut
	s.SelectionColor = alpha(cAcc, 120)
	return s
}

// field draws a text-field capsule.
func (a *App) field(gtx C, e *widget.Editor, hint string, h int) D {
	return wrap(gtx, cS2, dp(gtx, h/2), func(gtx C) D {
		return inset(gtx, 16, 0, 16, 0, func(gtx C) D {
			gtx.Constraints.Min.Y = dp(gtx, h)
			return layout.W.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D { return material_editor(a, e, hint).Layout(gtx) })
			})
		})
	})
}

func (a *App) pageHeader(gtx C, title string) D {
	return inset(gtx, 24, 76, 24, 10, func(gtx C) D { return a.label(gtx, 26, cInk, title, true, 1) })
}

func (a *App) sectionTitle(gtx C, t string) D {
	return inset(gtx, 24, 18, 24, 8, func(gtx C) D { return a.label(gtx, 20, cInk, t, true, 1) })
}

func (a *App) chips(gtx C, prefix string, labels []string, cur string, onPick func(string)) D {
	var kids []layout.Widget
	for _, l := range labels {
		l := l
		kids = append(kids, func(gtx C) D {
			bg, fg := cS2, cInk
			if l == cur {
				bg, fg = cInk, cBg
			}
			c := a.clk(prefix + l)
			if c.Clicked(gtx) {
				onPick(l)
			}
			return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return a.capsule(gtx, c, l, bg, fg, 36) })
		})
	}
	return inset(gtx, 24, 0, 24, 10, func(gtx C) D {
		return a.list("chips-"+prefix, layout.Horizontal).Layout(gtx, len(kids), func(gtx C, i int) D { return kids[i](gtx) })
	})
}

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
	cw := dp(gtx, cwDp) + dp(gtx, 12)
	cols := w / cw
	if cols < 2 {
		cols = 2
	}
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
			kids = append(kids, layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 0, 12, 14, func(gtx C) D { return a.cardX(gtx, m, key, cwDp, o) })
			}))
		}
		return inset(gtx, 24, 0, 0, 0, func(gtx C) D { return layout.Flex{}.Layout(gtx, kids...) })
	})
}

func (a *App) pageBrowse(gtx C) D {
	a.mu.Lock()
	r := a.cur
	items := a.browse.items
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
	return a.grid(gtx, "browse", items, nil, head, typeChips, filters, note)
}

func submitted(gtx C, e *widget.Editor) bool {
	got := false
	for {
		ev, ok := e.Update(gtx)
		if !ok {
			break
		}
		if _, sub := ev.(widget.SubmitEvent); sub {
			got = true
		}
	}
	return got
}

func (a *App) pageLibrary(gtx C) D {
	d := catalog.DB.Watchlist()
	hist := catalog.DB.History(false)
	names := catalog.DB.PlaylistNames()

	a.page.Axis = layout.Vertical
	n := 5 + len(names)*2
	return a.page.Layout(gtx, n, func(gtx C, i int) D {
		strip := func(id string, ms []catalog.Meta, optf func(k int) cardOpt, empty string) D {
			if len(ms) == 0 {
				return inset(gtx, 24, 0, 0, 12, func(gtx C) D { return a.label(gtx, 15, cMut, empty, false, 1) })
			}
			cw := catalog.DB.CardWidth()
			l := a.list("lib-"+id, layout.Horizontal)
			return inset(gtx, 24, 0, 0, 10, func(gtx C) D {
				return l.Layout(gtx, len(ms), func(gtx C, k int) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.cardX(gtx, ms[k], fmt.Sprintf("lib-%s-%d", id, k), cw, optf(k)) })
				})
			})
		}
		switch i {
		case 0:
			return inset(gtx, 24, 76, 24, 0, func(gtx C) D {
				return layout.Flex{Alignment: layout.End}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 26, cInk, "Library", true, 1) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 10, 0, 0, 4, func(gtx C) D { return a.label(gtx, 14, cMut, "· profile: "+catalog.DB.Profile, false, 1) })
					}))
			})
		case 1:
			return a.sectionTitle(gtx, "Watchlist")
		case 2:
			return strip("wl", mini2meta(d), func(k int) cardOpt {
				id := d[k].ID
				return cardOpt{remove: func() {
					catalog.DB.Mu.Lock()
					pd := catalog.DB.Pd()
					for j, x := range pd.Watchlist {
						if x.ID == id {
							pd.Watchlist = append(pd.Watchlist[:j], pd.Watchlist[j+1:]...)
							break
						}
					}
					catalog.DB.Save()
					catalog.DB.Mu.Unlock()
				}}
			}, "Nothing here yet. Tap “+ Watchlist” on any title.")
		case 3:
			return a.sectionTitle(gtx, "History")
		case 4:
			var ms []catalog.Meta
			for _, p := range hist {
				ms = append(ms, p.Mini.Meta())
			}
			return strip("hist", ms, func(k int) cardOpt {
				p := hist[k]
				o := cardOpt{pg: p.T / p.D * 100}
				rt := route{kind: "watch", typ: p.Mini.Type, id: p.Mini.ID, season: p.Season, episode: p.Episode}
				o.watch = &rt
				if p.Season > 0 {
					o.sub = fmt.Sprintf("S%d · E%d", p.Season, p.Episode)
				}
				return o
			}, "Nothing watched yet.")
		}
		j := i - 5
		name := names[j/2]
		if j%2 == 0 {
			return inset(gtx, 24, 18, 24, 8, func(gtx C) D {
				c := a.clk("delpl" + name)
				if c.Clicked(gtx) {
					a.confirm(fmt.Sprintf("Delete playlist “%s”?", name), func() { catalog.DB.DeletePlaylist(name) })
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 20, cInk, name, true, 1) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 12, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, c, "delete", cS2, cMut, 28) })
					}))
			})
		}
		pl := catalog.DB.Playlist(name)
		return strip("pl"+name, mini2meta(pl), func(k int) cardOpt { return cardOpt{} }, "Empty playlist.")
	})
}

func mini2meta(l []catalog.Mini) []catalog.Meta {
	var o []catalog.Meta
	for _, m := range l {
		o = append(o, m.Meta())
	}
	return o
}

func (a *App) pageSettings(gtx C) D {
	a.page.Axis = layout.Vertical
	addons := catalog.DB.AddonList()
	st := &a.setting
	panel := func(gtx C, w layout.Widget) D {
		return layout.N.Layout(gtx, func(gtx C) D {
			if mx := dp(gtx, 960); gtx.Constraints.Max.X > mx {
				gtx.Constraints.Max.X = mx
			}
			return inset(gtx, 24, 0, 24, 14, func(gtx C) D {
				return wrap(gtx, cS1, dp(gtx, 24), func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return inset(gtx, 22, 20, 22, 20, w)
				})
			})
		})
	}
	column := func(gtx C, w layout.Widget) D {
		return layout.N.Layout(gtx, func(gtx C) D {
			if mx := dp(gtx, 960); gtx.Constraints.Max.X > mx {
				gtx.Constraints.Max.X = mx
			}
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return w(gtx)
		})
	}
	// section heading: round icon badge, title and a short description
	h3 := func(gtx C, ic, t, sub string) D {
		return inset(gtx, 0, 0, 0, 14, func(gtx C) D {
			return layout.Flex{Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := dp(gtx, 40)
					gtx.Constraints = layout.Exact(image.Pt(sz, sz))
					fillRR(gtx, cS3, image.Pt(sz, sz), sz/2)
					return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 20), cInk) })
				}),
				layout.Flexed(1, func(gtx C) D {
					return inset(gtx, 14, 0, 0, 0, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 2, 0, 0, func(gtx C) D { return a.label(gtx, 18, cInk, t, true, 1) })
							}),
							layout.Rigid(func(gtx C) D {
								if sub == "" {
									return D{}
								}
								return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 14, cMut, sub, false, 4) })
							}))
					})
				}))
		})
	}
	chipRow := func(gtx C, prefix string, labels []string, cur string, pick func(string)) D {
		var kids []layout.FlexChild
		for _, l := range labels {
			l := l
			kids = append(kids, layout.Rigid(func(gtx C) D {
				bg, fg := cS2, cInk
				if strings.EqualFold(l, cur) {
					bg, fg = cInk, cBg
				}
				c := a.clk(prefix + l)
				if c.Clicked(gtx) {
					pick(l)
				}
				return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return a.capsule(gtx, c, l, bg, fg, 36) })
			}))
		}
		return layout.Flex{}.Layout(gtx, kids...)
	}
	order := []int{0, 4, 3, 1, 2, 5, 6, 7} // playback first, then sources, accounts, data
	return a.page.Layout(gtx, 8, func(gtx C, i int) D {
		switch order[i] {
		case 0:
			return column(gtx, func(gtx C) D {
				return inset(gtx, 24, 76, 24, 16, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 28, cInk, "Settings", true, 1) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 4, 0, 0, func(gtx C) D {
								return a.label(gtx, 15, cMut, "Playback, sources, profiles and your data. Everything stays on this PC.", false, 1)
							})
						}))
				})
			})
		case 1: // sources
			return panel(gtx, func(gtx C) D {
				var kids []layout.FlexChild
				kids = append(kids, layout.Rigid(func(gtx C) D {
					return h3(gtx, "sources", "Sources", "Movio hosts no media. Add a Nuvio provider repo or Stremio addon manifest you have the right to use. Direct HTTP/HLS and P2P torrent streams play in the built-in player.")
				}))
				for k, ad := range addons {
					k, ad := k, ad
					kids = append(kids, layout.Rigid(func(gtx C) D {
						c := a.clk(fmt.Sprint("rma", k))
						if c.Clicked(gtx) {
							catalog.DB.Set(func() {
								if k < len(catalog.DB.Addons) {
									catalog.DB.Addons = append(catalog.DB.Addons[:k], catalog.DB.Addons[k+1:]...)
									catalog.DB.SourcesCustomised = true
								}
							})
						}
						return inset(gtx, 0, 4, 0, 4, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cInk, ad.Name, true, 1) }),
										layout.Rigid(func(gtx C) D { return a.label(gtx, 13, cMut, ad.URL, false, 1) }))
								}),
								layout.Rigid(func(gtx C) D { return a.capsule(gtx, c, "Remove", cS3, cInk, 30) }))
						})
					}))
				}
				kids = append(kids, layout.Rigid(func(gtx C) D {
					if a.clk("addsrc").Clicked(gtx) || submitted(gtx, &st.addon) {
						u := strings.TrimSpace(st.addon.Text())
						go a.addSource(u)
						st.addon.SetText("")
					}
					return inset(gtx, 0, 10, 0, 0, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.addon, "https://example.com/manifest.json", 38) }),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("addsrc"), "Add source", cAcc, cInk, 38) })
							}))
					})
				}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
			})
		case 2: // TMDB
			return panel(gtx, func(gtx C) D {
				if !st.tmdbInit {
					st.tmdbInit = true
					st.tmdb.SetText(catalog.DB.TMDB)
				}
				if a.clk("tmdbsave").Clicked(gtx) {
					k := strings.TrimSpace(st.tmdb.Text())
					catalog.DB.Set(func() { catalog.DB.TMDB = k })
					a.toast("Saved")
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return h3(gtx, "star", "TMDB (optional)", "Add your own free TMDB API key for real daily-trending rows. Stored only on this PC.")
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.tmdb, "TMDB API key", 38) }),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("tmdbsave"), "Save", cS3, cInk, 38) })
							}))
					}))
			})
		case 3: // card size
			return panel(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return h3(gtx, "aspect", "Card size", "How large posters appear in rows and grids.") }),
					layout.Rigid(func(gtx C) D {
						return chipRow(gtx, "size", []string{"Compact", "Balanced", "Flagship"}, catalog.DB.Size, func(l string) {
							catalog.DB.Set(func() { catalog.DB.Size = strings.ToLower(l) })
						})
					}))
			})
		case 4: // quality
			return panel(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return h3(gtx, "qualityHd", "Preferred playback quality", "Used to rank sources and pick the best one automatically.")
					}),
					layout.Rigid(func(gtx C) D {
						return chipRow(gtx, "q", []string{"Auto", "4K", "2K", "1080p", "720p", "480p"}, catalog.DB.Quality, func(l string) {
							catalog.DB.Set(func() { catalog.DB.Quality = l })
						})
					}))
			})
		case 5: // profiles
			return panel(gtx, func(gtx C) D {
				catalog.DB.Mu.Lock()
				profs := append([]string(nil), catalog.DB.Profiles...)
				cur := catalog.DB.Profile
				catalog.DB.Mu.Unlock()
				var kids []layout.FlexChild
				kids = append(kids, layout.Rigid(func(gtx C) D {
					return h3(gtx, "episodes", "Profiles", "Each profile keeps its own watchlist, playlists and progress.")
				}))
				for _, p := range profs {
					p := p
					kids = append(kids, layout.Rigid(func(gtx C) D {
						sw, del := a.clk("use"+p), a.clk("delp"+p)
						if sw.Clicked(gtx) {
							catalog.DB.SwitchProfile(p)
						}
						if del.Clicked(gtx) {
							a.confirm("Delete this profile and its data?", func() { catalog.DB.DeleteProfile(p) })
						}
						return inset(gtx, 0, 4, 0, 4, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx C) D {
									t := p
									if p == cur {
										t += "   · active"
									}
									return a.label(gtx, 15, cInk, t, p == cur, 1)
								}),
								layout.Rigid(func(gtx C) D {
									if p == cur {
										return D{}
									}
									return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return a.capsule(gtx, sw, "Switch", cS3, cInk, 30) })
								}),
								layout.Rigid(func(gtx C) D {
									if len(profs) <= 1 {
										return D{}
									}
									return a.capsule(gtx, del, "Delete", cS2, cMut, 30)
								}))
						})
					}))
				}
				kids = append(kids, layout.Rigid(func(gtx C) D {
					if a.clk("addprof").Clicked(gtx) || submitted(gtx, &st.profile) {
						if n := strings.TrimSpace(st.profile.Text()); n != "" {
							catalog.DB.AddProfile(n)
							st.profile.SetText("")
						}
					}
					return inset(gtx, 0, 8, 0, 0, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.profile, "New profile name", 38) }),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("addprof"), "Add", cS3, cInk, 38) })
							}))
					})
				}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
			})
		case 6: // backup + privacy
			return panel(gtx, func(gtx C) D {
				if a.clk("export").Clicked(gtx) {
					a.exportBackup()
				}
				if a.clk("import").Clicked(gtx) {
					a.importBackup()
				}
				if a.clk("clear").Clicked(gtx) {
					a.confirm("Delete all Movio data on this PC?", func() {
						catalog.DB.Set(func() {
							catalog.DB.Data = map[string]*catalog.ProfileData{}
							catalog.DB.Profiles = []string{"Main"}
							catalog.DB.Profile = "Main"
							catalog.DB.Setup = false
						})
					})
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return h3(gtx, "refresh", "Backup", "Export or restore your profiles (watchlist, playlists, progress) and settings. Files go to your Downloads folder as movio-backup.json.")
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, a.clk("export"), "Export", cS3, cInk, 32) })
							}),
							layout.Rigid(func(gtx C) D { return a.capsule(gtx, a.clk("import"), "Import", cS3, cInk, 32) }))
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 28, 0, 0, func(gtx C) D {
							return h3(gtx, "lock", "Privacy", "Movio is ad-free: no ads, no pop-ups, no analytics, no tracking. Your data never leaves this PC.")
						})
					}),
					layout.Rigid(func(gtx C) D {
						return layout.W.Layout(gtx, func(gtx C) D { return a.capsule(gtx, a.clk("clear"), "Clear all local data", cS3, cInk, 36) })
					}))
			})
		default: // about + legal links
			return column(gtx, func(gtx C) D {
				return inset(gtx, 24, 4, 24, 40, func(gtx C) D {
					var kids []layout.FlexChild
					kids = append(kids, layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 14, 0, func(gtx C) D {
							return a.label(gtx, 14, cMut, "Movio "+util.Version+" · made by Hasibul Hasan", false, 1)
						})
					}))
					for _, l := range []string{"privacy", "terms", "dmca"} {
						l := l
						kids = append(kids, layout.Rigid(func(gtx C) D {
							c := a.clk("legal" + l)
							if c.Clicked(gtx) {
								a.go_(route{kind: "legal", id: l})
							}
							return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return a.capsule(gtx, c, legalPages[l].title, cS2, cMut, 30) })
						}))
					}
					return layout.Flex{}.Layout(gtx, kids...)
				})
			})
		}
	})
}

func (a *App) addSource(u string) {
	if !strings.HasPrefix(u, "http") {
		a.toast("Enter a valid addon URL")
		return
	}
	for _, ad := range catalog.DB.AddonList() {
		if ad.URL == u {
			a.toast("Source already added")
			return
		}
	}
	// Nuvio provider repo?
	var nm sources.NuvioManifest
	if catalog.GetJSON(u, &nm, 0) == nil && len(nm.Scrapers) > 0 {
		name := util.FirstNonEmpty(nm.Name, "Nuvio repo")
		catalog.DB.Set(func() {
			catalog.DB.Addons = append(catalog.DB.Addons, catalog.Addon{Name: name, URL: u, Kind: "nuvio"})
			catalog.DB.SourcesCustomised = true
		})
		a.toast("Nuvio source added")
		return
	}
	mf := u
	if !strings.HasSuffix(mf, ".json") {
		mf = strings.TrimSuffix(mf, "/") + "/manifest.json"
	}
	var m struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Resources []any  `json:"resources"`
	}
	c := *util.HttpClient
	c.Timeout = 12 * time.Second
	r, err := c.Get(mf)
	if err == nil {
		defer r.Body.Close()
		err = json.NewDecoder(r.Body).Decode(&m)
	}
	if err != nil || m.ID == "" || len(m.Resources) == 0 {
		a.toast("Not a valid addon or Nuvio manifest")
		return
	}
	name := util.FirstNonEmpty(m.Name, m.ID)
	catalog.DB.Set(func() {
		catalog.DB.Addons = append(catalog.DB.Addons, catalog.Addon{Name: name, URL: u})
		catalog.DB.SourcesCustomised = true
	})
	a.toast("Source added")
}

func backupPath() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Downloads", "movio-backup.json")
}

func (a *App) exportBackup() {
	catalog.DB.Mu.Lock()
	b, _ := json.MarshalIndent(catalog.DB, "", "  ")
	catalog.DB.Mu.Unlock()
	if err := os.WriteFile(backupPath(), b, 0o644); err != nil {
		a.toast("Export failed: " + err.Error())
		return
	}
	a.toast("Saved to Downloads\\movio-backup.json")
}

func (a *App) importBackup() {
	b, err := os.ReadFile(backupPath())
	if err != nil {
		a.toast("Put movio-backup.json in your Downloads folder first")
		return
	}
	catalog.DB.Mu.Lock()
	err = json.Unmarshal(b, catalog.DB)
	catalog.DB.Mu.Unlock()
	if err != nil {
		a.toast("Invalid backup file")
		return
	}
	catalog.DB.Set(func() {})
	a.toast("Restored")
}

type legalPage struct {
	title, lede string
	sections    [][2]string
}

var legalPages = map[string]legalPage{
	"privacy": {"Privacy Policy", "Movio is a local-first media discovery app. Your library data stays on this device.", [][2]string{
		{"What is stored", "Your watchlist, playlists, playback progress, profiles and settings are saved in a file on this PC. Movio does not upload that data to a server."},
		{"Network requests", "When you open a title or start playback, Movio requests catalog metadata and stream information from the sources configured in Settings. Those providers may see your IP address and ordinary request metadata, and their own privacy policies apply."},
		{"No ads or analytics", "Movio does not include ad SDKs, trackers, or analytics. Metadata providers such as Stremio Cinemeta may log requests made on their behalf."},
		{"Your controls", "You can remove sources in Settings, switch or delete profiles, and clear all local data at any time."}}},
	"terms": {"Terms of Service", "By using Movio you agree to use it only as a media discovery and playback interface.", [][2]string{
		{"No hosted media", "Movio does not host, upload, or store movies, series, anime, or torrent files. Playback links are supplied by third-party sources you add."},
		{"Availability", "Sources can appear, change, expire, or disappear without notice. Movio cannot guarantee that a listed stream will work, that metadata is accurate, or that any provider will remain available."},
		{"Your responsibility", "You are responsible for complying with copyright law, local regulations, and the terms of any third-party source you use. Do not use Movio to access content you do not have the right to view."},
		{"Third-party services", "External providers and metadata services are independent of Movio. Their terms, privacy policies, and availability govern their services."}}},
	"dmca": {"DMCA & Copyright Notice", "Movio respects intellectual property rights and does not host or store media files.", [][2]string{
		{"Open internet sources", "Catalog metadata and stream links come from publicly available sources and from providers configured by the user. Movio only displays and organizes links; it does not copy or serve the media itself."},
		{"Submitting a notice", "If you believe a listed link points to content that infringes your rights, send a notice through the contact channel published by the operator of this Movio instance, including your contact details and identification of the copyrighted work."},
		{"Review and action", "We may remove or disable access to a link we control after reviewing a valid notice. Content hosted by a third party should also be reported directly to that host or provider."},
		{"Not legal advice", "This page is an informational notice, not legal advice."}}},
}

func (a *App) pageLegal(gtx C) D {
	a.mu.Lock()
	id := a.cur.id
	a.mu.Unlock()
	p, ok := legalPages[id]
	if !ok {
		return D{}
	}
	a.page.Axis = layout.Vertical
	return a.page.Layout(gtx, 2+len(p.sections), func(gtx C, i int) D {
		switch {
		case i == 0:
			return a.pageHeader(gtx, p.title)
		case i == 1:
			return inset(gtx, 24, 0, 24, 10, func(gtx C) D { return a.label(gtx, 16, cMut, p.lede, false, 4) })
		}
		s := p.sections[i-2]
		return inset(gtx, 24, 8, 24, 8, func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 820)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.label(gtx, 18, cInk, s[0], true, 1) }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 15, cMut, s[1], false, 8) })
				}))
		})
	})
}

func (a *App) fit(gtx C, url string, maxW, maxH int) D {
	o, ok := a.imgOp(url)
	if !ok {
		return D{Size: image.Pt(1, 1)}
	}
	is := o.Size()
	if is.X == 0 || is.Y == 0 {
		return D{}
	}
	sc := float32(maxW) / float32(is.X)
	if s2 := float32(maxH) / float32(is.Y); s2 < sc {
		sc = s2
	}
	w, h := int(float32(is.X)*sc), int(float32(is.Y)*sc)
	defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
	st := op.Affine(affineScale(sc)).Push(gtx.Ops)
	o.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
	return D{Size: image.Pt(w, h)}
}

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

func (a *App) titleHero(gtx C, m catalog.Meta, r route) D {
	w := gtx.Constraints.Max.X
	h := a.size.Y * 66 / 100
	if h < dp(gtx, 440) {
		h = dp(gtx, 440)
	}
	if m.Type == "series" { // keep the seasons and episodes in view
		h = a.size.Y * 46 / 100
		if h < dp(gtx, 360) {
			h = dp(gtx, 360)
		}
	}
	a.cover(gtx, catalog.BackdropURL(m.ID, m.Background), w, h, 0)
	paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 140), clip.Rect{Max: image.Pt(w, h)}.Op())
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: 24, Bottom: 24}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 980)
			last, has := catalog.DB.Latest(m.ID)
			label := "Play"
			if has && last.T > 10 && last.D > 0 {
				label = "Resume"
			}
			inList := catalog.DB.InList(m.ID)
			listLabel := "Watchlist"
			if inList {
				listLabel = "In Watchlist"
			}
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
				if catalog.DB.ToggleList(m.Mini()) {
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
			btn := func(k, ic, label string, primary bool) layout.FlexChild {
				return layout.Rigid(func(gtx C) D {
					bg, fg := alpha(cS3, 235), cInk
					if primary {
						bg, fg = cInk, cBg
					}
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.capsuleI(gtx, a.clk(k), ic, label, bg, fg, 44) })
				})
			}
			info := func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						if m.Logo != "" {
							if _, ok := a.imgOp(m.Logo); ok {
								return inset(gtx, 0, 0, 0, 4, func(gtx C) D { return a.fit(gtx, m.Logo, dp(gtx, 340), dp(gtx, 110)) })
							}
						}
						return a.label(gtx, 36, cInk, m.Name, true, 2)
					}),
					layout.Rigid(func(gtx C) D {
						var kids []layout.FlexChild
						if m.Rating != "" {
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D {
									return wrap(gtx, cGold, -1, func(gtx C) D {
										return inset(gtx, 11, 4, 12, 4, func(gtx C) D {
											return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
												layout.Rigid(func(gtx C) D { return a.ico(gtx, "star", dp(gtx, 14), rgb(0, 0, 0)) }),
												layout.Rigid(func(gtx C) D {
													return inset(gtx, 5, 0, 0, 0, func(gtx C) D { return a.label(gtx, 13, rgb(0, 0, 0), m.Rating, true, 1) })
												}))
										})
									})
								})
							}))
						}
						for _, t := range util.FilterEmpty(m.YearStr(), m.Runtime) {
							t := t
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.chipText(gtx, t, alpha(cS3, 215), cInk) })
							}))
						}
						for _, g := range firstN(m.Genres, 3) {
							g := g
							kids = append(kids, layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.chipText(gtx, g, alpha(cS3, 215), cInk) })
							}))
						}
						return inset(gtx, 0, 8, 0, 12, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...) })
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 0, 14, func(gtx C) D {
							gtx.Constraints.Max.X = dp(gtx, 640)
							return a.label(gtx, 15, rgb(0xee, 0xea, 0xe2), m.Description, false, 5)
						})
					}),
					layout.Rigid(func(gtx C) D {
						kids := []layout.FlexChild{btn("tplay", "play", label, true)}
						if yt != "" {
							kids = append(kids, btn("ttrailer", "playCircle", "Trailer", false))
						}
						wic := "add"
						if inList {
							wic = "check"
						}
						kids = append(kids, btn("tlist", wic, listLabel, false), btn("tpl", "menu", "Playlist", false), btn("timdb", "link", "IMDb", false))
						return layout.Flex{}.Layout(gtx, kids...)
					}),
				)
			}
			return layout.Flex{Alignment: layout.End}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					pw, ph := dp(gtx, 168), dp(gtx, 252)
					return inset(gtx, 0, 0, 30, 0, func(gtx C) D { return a.cover(gtx, catalog.PosterURL(m.ID, m.Poster), pw, ph, dp(gtx, 22)) })
				}),
				layout.Rigid(info))
		})
	})
	return D{Size: image.Pt(w, h)}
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
