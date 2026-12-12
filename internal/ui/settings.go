package ui

import (
	"encoding/json"
	"fmt"
	"gioui.org/layout"
	"gioui.org/op"
	"image"
	"movio/internal/catalog"
	"movio/internal/sources"
	"movio/internal/track"
	"movio/internal/util"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) pageSettings(gtx C) D {
	a.page.Axis = layout.Vertical
	addons := catalog.DB.AddonList()
	st := &a.setting
	const gap = 16
	hair := func(gtx C) D {
		sz := image.Pt(gtx.Constraints.Max.X, 1)
		fillRR(gtx, alpha(cInk, 18), sz, 0)
		return D{Size: sz}
	}
	// tile: one rounded bento card with an icon, a title, a line of description and rows separated by hairlines
	tile := func(gtx C, ic, title, desc, status string, on bool, rows ...layout.Widget) D {
		return wrap(gtx, cS1, dp(gtx, 26), func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return inset(gtx, 24, 22, 24, 22, func(gtx C) D {
				kids := []layout.FlexChild{layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 0, 16, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								sz := dp(gtx, 42)
								fillRR(gtx, cS2, image.Pt(sz, sz), dp(gtx, 13))
								g := gtx
								g.Constraints = layout.Exact(image.Pt(sz, sz))
								layout.Center.Layout(g, func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 20), cInk) })
								return D{Size: image.Pt(sz, sz)}
							}),
							layout.Flexed(1, func(gtx C) D {
								return inset(gtx, 14, 0, 12, 0, func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return a.label(gtx, 22, cInk, title, true, 1) }),
										layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cMut, desc, false, 1) }))
								})
							}),
							layout.Rigid(func(gtx C) D { // what is set right now, readable without opening anything
								if status == "" {
									return D{}
								}
								dot := cMut
								if on {
									dot = rgb(0x6c, 0xd3, 0x8c)
								}
								return wrap(gtx, cS2, -1, func(gtx C) D {
									return inset(gtx, 14, 7, 14, 7, func(gtx C) D {
										return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(func(gtx C) D {
												d := dp(gtx, 8)
												fillRR(gtx, dot, image.Pt(d, d), d/2)
												return D{Size: image.Pt(d, d)}
											}),
											layout.Rigid(func(gtx C) D {
												return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.label(gtx, 13, cInk, status, true, 1) })
											}))
									})
								})
							}))
					})
				})}
				for _, r := range rows {
					r := r
					kids = append(kids,
						layout.Rigid(hair),
						layout.Rigid(func(gtx C) D { return inset(gtx, 0, 16, 0, 16, r) }))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
			})
		})
	}
	text := func(gtx C, t, sub string) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.label(gtx, 16, cInk, t, true, 1) }),
			layout.Rigid(func(gtx C) D {
				if sub == "" {
					return D{}
				}
				return inset(gtx, 0, 3, 0, 0, func(gtx C) D { return a.label(gtx, 13, cMut, sub, false, 4) })
			}))
	}
	side := func(gtx C, t, sub string, ctl layout.Widget) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return inset(gtx, 0, 0, 16, 0, func(gtx C) D { return text(gtx, t, sub) }) }),
			layout.Rigid(ctl))
	}
	below := func(gtx C, t, sub string, ctl layout.Widget) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return text(gtx, t, sub) }),
			layout.Rigid(func(gtx C) D { return inset(gtx, 0, 12, 0, 0, ctl) }))
	}
	segmented := func(gtx C, prefix string, labels []string, cur string, pick func(string)) D {
		return wrap(gtx, cS2, dp(gtx, 20), func(gtx C) D {
			return inset(gtx, 3, 3, 3, 3, func(gtx C) D {
				var kids []layout.FlexChild
				for _, l := range labels {
					l := l
					kids = append(kids, layout.Rigid(func(gtx C) D {
						bg, fg := cS2, cMut
						if strings.EqualFold(l, cur) {
							bg, fg = cInk, cBg
						}
						c := a.clk(prefix + l)
						if c.Clicked(gtx) {
							pick(l)
						}
						return a.capsule(gtx, c, l, bg, fg, 34)
					}))
				}
				return layout.Flex{}.Layout(gtx, kids...)
			})
		})
	}

	playback := func(gtx C) D {
		return tile(gtx, "qualityHd", "Playback", "Video quality and poster size", catalog.DB.Quality+" · "+strings.Title(catalog.DB.Size), true,
			func(gtx C) D {
				return below(gtx, "Video quality", "Movio starts the best source at this quality.", func(gtx C) D {
					return segmented(gtx, "q", []string{"Auto", "4K", "2K", "1080p", "720p", "480p"}, catalog.DB.Quality, func(l string) {
						catalog.DB.Set(func() { catalog.DB.Quality = l })
					})
				})
			},
			func(gtx C) D {
				return below(gtx, "Poster size", "", func(gtx C) D {
					return segmented(gtx, "size", []string{"Compact", "Balanced", "Flagship"}, catalog.DB.Size, func(l string) {
						catalog.DB.Set(func() { catalog.DB.Size = strings.ToLower(l) })
					})
				})
			})
	}
	syncTile := func(gtx C) D {
		n := 0
		for _, s := range []track.Service{track.Trakt, track.Simkl} {
			if track.Connected(s) {
				n++
			}
		}
		status := "Not connected"
		if n > 0 {
			status = fmt.Sprintf("%d connected", n)
		}
		return tile(gtx, "link", "Sync", "Trakt and Simkl", status, n > 0, a.syncRows(text, side)...)
	}
	sourcesTile := func(gtx C) D {
		rows := []layout.Widget{func(gtx C) D {
			return text(gtx, "Movio hosts no media", "Add Nuvio repos or Stremio addons you have the right to use.")
		}}
		for k, ad := range addons {
			k, ad := k, ad
			rows = append(rows, func(gtx C) D {
				c := a.clk(fmt.Sprint("rma", k))
				if c.Clicked(gtx) {
					catalog.DB.Set(func() {
						if k < len(catalog.DB.Addons) {
							catalog.DB.Addons = append(catalog.DB.Addons[:k], catalog.DB.Addons[k+1:]...)
							catalog.DB.SourcesCustomised = true
						}
					})
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						return inset(gtx, 0, 0, 12, 0, func(gtx C) D {
							return a.label(gtx, 15, cInk, ad.Name, true, 1)
						})
					}),
					layout.Rigid(func(gtx C) D { return a.capsule(gtx, c, "Remove", cS3, cInk, 30) }))
			})
		}
		rows = append(rows, func(gtx C) D {
			if a.clk("addsrc").Clicked(gtx) || submitted(gtx, &st.addon) {
				u := strings.TrimSpace(st.addon.Text())
				go a.addSource(u)
				st.addon.SetText("")
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.addon, "https://example.com/manifest.json", 38) }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("addsrc"), "Add source", cAcc, cInk, 38) })
				}))
		})
		return tile(gtx, "sources", "Sources", "Where titles come from", fmt.Sprintf("%d added", len(addons)), len(addons) > 0, append(rows, func(gtx C) D {
			c := a.clk("provmgr")
			if c.Clicked(gtx) {
				st.tab = "providers"
				a.page.Position = layout.Position{}
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return text(gtx, "Manage providers", "Turn on/off and reorder individual providers.") }),
				layout.Rigid(func(gtx C) D { return a.capsuleI(gtx, c, "arrow-right", "Open", cS3, cInk, 30) }))
		})...)
	}
	// small tiles for the data actions
	mini := func(gtx C, ic, title, desc string, btns layout.Widget) D {
		return wrap(gtx, cS1, dp(gtx, 26), func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return inset(gtx, 24, 22, 24, 22, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 26), cInk) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 14, 0, 0, func(gtx C) D { return a.label(gtx, 20, cInk, title, true, 1) })
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 4, 0, 14, func(gtx C) D { return a.label(gtx, 13, cMut, desc, false, 5) })
					}),
					layout.Rigid(btns))
			})
		})
	}
	dataTiles := func(gtx C) D {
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
				a.obReset()
			})
		}
		backup := func(gtx C) D {
			return mini(gtx, "refresh", "Backup", "Save or restore your lists and progress as a file in Downloads.", func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, a.clk("export"), "Export", cS3, cInk, 34) })
					}),
					layout.Rigid(func(gtx C) D { return a.capsule(gtx, a.clk("import"), "Import", cS3, cInk, 34) }))
			})
		}
		clear := func(gtx C) D {
			return mini(gtx, "close", "Clear local data", "Erase every profile, list and resume point on this PC.", func(gtx C) D {
				return a.capsule(gtx, a.clk("clear"), "Clear", rgb(0x7a, 0x1f, 0x24), cInk, 34)
			})
		}
		privacy := func(gtx C) D {
			return mini(gtx, "lock", "Privacy", "No ads, no tracking. Your data stays on this PC unless you connect Trakt or Simkl.", func(gtx C) D {
				return a.capsule(gtx, a.clk("privpolicy"), "Read the policy", cS3, cInk, 34)
			})
		}
		if a.clk("privpolicy").Clicked(gtx) {
			a.go_(route{kind: "legal", id: "privacy"})
		}
		if gtx.Constraints.Max.X < dp(gtx, 900) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return inset(gtx, 0, 0, 0, gap, backup) }),
				layout.Rigid(func(gtx C) D { return inset(gtx, 0, 0, 0, gap, clear) }),
				layout.Rigid(privacy))
		}
		return layout.Flex{}.Layout(gtx,
			layout.Flexed(1, backup),
			layout.Rigid(func(gtx C) D { return D{Size: image.Pt(dp(gtx, gap), 0)} }),
			layout.Flexed(1, clear),
			layout.Rigid(func(gtx C) D { return D{Size: image.Pt(dp(gtx, gap), 0)} }),
			layout.Flexed(1, privacy))
	}
	// ---- profiles: each one has its own name, taste, list and progress ----
	cur := catalog.DB.Me()
	catalog.DB.Mu.Lock()
	profs := append([]string(nil), catalog.DB.Profiles...)
	curID := catalog.DB.Profile
	catalog.DB.Mu.Unlock()
	if st.pnameFor != curID {
		st.pnameFor = curID
		st.pname.SetText(cur.Name)
	}
	if st.tab == "" {
		st.tab = "profiles"
	}
	shown := func(t catalog.Taste, id string) string {
		if n := strings.TrimSpace(t.Name); n != "" {
			return n
		}
		return id
	}
	avatar := func(gtx C, name string, sdp int, on bool) D {
		ini := "?"
		if r := []rune(strings.TrimSpace(name)); len(r) > 0 {
			ini = strings.ToUpper(string(r[0]))
		}
		bg := cS3
		if on {
			bg = cAcc
		}
		sz := dp(gtx, sdp)
		fillRR(gtx, bg, image.Pt(sz, sz), sz/2)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(sz, sz))
		layout.Center.Layout(g, func(gtx C) D { return a.label(gtx, float32(sdp*4/9), cInk, ini, true, 1) })
		return D{Size: image.Pt(sz, sz)}
	}
	summary := func(t catalog.Taste) string {
		if !t.Onboarded {
			return "Not set up yet"
		}
		var bits []string
		if len(t.Likes) > 0 {
			l := t.Likes
			if len(l) > 3 {
				l = l[:3]
			}
			bits = append(bits, strings.Join(l, ", "))
		}
		if len(t.Kinds) > 0 {
			bits = append(bits, strings.Join(t.Kinds, ", "))
		}
		if len(bits) == 0 {
			return "Anything goes"
		}
		return strings.Join(bits, " · ")
	}
	pills := func(gtx C, labels []string) D {
		maxW := gtx.Constraints.Max.X
		g8 := dp(gtx, 8)
		x, y, rowH := 0, 0, 0
		for _, l := range labels {
			m := op.Record(gtx.Ops)
			gg := gtx
			gg.Constraints.Min = image.Point{}
			d := wrap(gg, cS2, -1, func(gtx C) D {
				return inset(gtx, 14, 7, 14, 7, func(gtx C) D { return a.label(gtx, 14, cInk, l, true, 1) })
			})
			call := m.Stop()
			if x > 0 && x+d.Size.X > maxW {
				x, y, rowH = 0, y+rowH+g8, 0
			}
			s := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			s.Pop()
			x += d.Size.X + g8
			if d.Size.Y > rowH {
				rowH = d.Size.Y
			}
		}
		return D{Size: image.Pt(maxW, y+rowH)}
	}
	saveName := func() {
		n := strings.TrimSpace(st.pname.Text())
		if n == "" {
			a.toast("A name can't be empty")
			return
		}
		catalog.DB.Set(func() { catalog.DB.Pd().Name = n })
		a.toast("Saved. Hi, " + n + "!")
	}
	if a.clk("savename").Clicked(gtx) || submitted(gtx, &st.pname) {
		saveName()
	}
	if a.clk("retaste").Clicked(gtx) {
		a.obEdit()
	}
	if a.clk("resettaste").Clicked(gtx) {
		a.confirm("Clear this profile's taste and its Picked for you rows?", func() {
			catalog.DB.Set(func() {
				pd := catalog.DB.Pd()
				pd.Likes, pd.Kinds, pd.Langs = nil, nil, nil
			})
			a.mu.Lock()
			a.home.fy = nil
			a.mu.Unlock()
		})
	}
	if a.clk("addprof").Clicked(gtx) || submitted(gtx, &st.profile) {
		if n := strings.TrimSpace(st.profile.Text()); n != "" {
			st.profile.SetText("")
			a.addProfile(n)
		}
	}
	profileRow := func(p string) layout.Widget {
		return func(gtx C) D {
			t := catalog.DB.TasteOf(p)
			on := p == curID
			sw, del := a.clk("use"+p), a.clk("delp"+p)
			if sw.Clicked(gtx) {
				a.switchProfile(p)
			}
			if del.Clicked(gtx) {
				a.confirm("Delete \""+shown(t, p)+"\" and everything saved in it?", func() {
					catalog.DB.DeleteProfile(p)
					if on {
						a.obReset()
					}
				})
			}
			return inset(gtx, 0, 0, 0, 10, func(gtx C) D {
				return wrap(gtx, cS1, dp(gtx, 22), func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return inset(gtx, 18, 14, 18, 14, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return avatar(gtx, shown(t, p), 52, on) }),
							layout.Flexed(1, func(gtx C) D {
								return inset(gtx, 16, 0, 12, 0, func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return a.label(gtx, 18, cInk, shown(t, p), true, 1) }),
										layout.Rigid(func(gtx C) D { return inset(gtx, 0, 2, 0, 0, func(gtx C) D { return a.label(gtx, 13, cMut, summary(t), false, 1) }) }))
								})
							}),
							layout.Rigid(func(gtx C) D {
								if on {
									return wrap(gtx, cS2, -1, func(gtx C) D {
										return inset(gtx, 14, 7, 14, 7, func(gtx C) D { return a.label(gtx, 13, cInk, "Active", true, 1) })
									})
								}
								return a.capsule(gtx, sw, "Switch", cInk, cBg, 32)
							}),
							layout.Rigid(func(gtx C) D {
								if len(profs) <= 1 {
									return D{}
								}
								return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, del, "Delete", cS2, cMut, 32) })
							}))
					})
				})
			})
		}
	}
	addRow := func(gtx C) D {
		return inset(gtx, 0, 4, 0, 0, func(gtx C) D {
			return wrap(gtx, cS1, dp(gtx, 22), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 18, 16, 18, 16, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return text(gtx, "Add a profile", "Opens a short welcome so it gets its own recommendations.") }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 12, 0, 0, func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.profile, "Profile name", 40) }),
									layout.Rigid(func(gtx C) D {
										return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("addprof"), "Add profile", cAcc, cInk, 40) })
									}))
							})
						}))
				})
			})
		})
	}
	tasteTile := func(gtx C) D {
		var cl []string
		for _, c := range cur.Langs {
			cl = append(cl, countryLabel(c))
		}
		status := "Not set"
		if len(cur.Likes)+len(cur.Kinds)+len(cur.Langs) > 0 {
			status = "Personalized"
		}
		group := func(title string, l []string) layout.Widget {
			return func(gtx C) D {
				return below(gtx, title, "", func(gtx C) D {
					if len(l) == 0 {
						return a.label(gtx, 14, cMut, "Anything", false, 1)
					}
					return pills(gtx, l)
				})
			}
		}
		rows := []layout.Widget{
			func(gtx C) D {
				return below(gtx, "Name", "What Movio calls this profile.", func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.pname, "Your name", 38) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("savename"), "Save", cS3, cInk, 38) })
						}))
				})
			},
			group("Likes to watch", cur.Kinds),
			group("Favourite genres", cur.Likes),
			group("Favourite countries", cl),
			func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, a.clk("retaste"), "Update taste", cAcc, cInk, 36) })
					}),
					layout.Rigid(func(gtx C) D { return a.capsule(gtx, a.clk("resettaste"), "Clear", cS3, cInk, 36) }))
			},
		}
		return tile(gtx, "star", "Taste of "+shown(cur, curID), "Powers Picked for you on Home", status, len(cur.Likes) > 0, rows...)
	}

	// ---- one pane per section; the sidebar picks which is shown ----
	heading := func(t, sub string) layout.Widget {
		return func(gtx C) D {
			return inset(gtx, 0, 76, 0, 20, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 34, cInk, t, true, 1) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 15, cMut, sub, false, 1) })
					}))
			})
		}
	}
	one := func(w layout.Widget) layout.Widget {
		return func(gtx C) D { return inset(gtx, 0, 0, 0, gap, w) }
	}
	var items []layout.Widget
	switch st.tab {
	case "playback":
		items = []layout.Widget{heading("Playback", "How videos start."), one(playback)}
	case "sync":
		items = []layout.Widget{heading("Sync", "Keep Trakt and Simkl in step with Movio."), one(syncTile)}
	case "sources":
		items = []layout.Widget{heading("Sources", "Where titles come from."), one(sourcesTile), func(gtx C) D {
			if a.clk("provmgr").Clicked(gtx) {
				st.tab = "providers"
				a.page.Position = layout.Position{}
			}
			return D{}
		}}
	case "providers":
		items = []layout.Widget{heading("Providers", "Turn providers on or off, or drag them into the order you want."), a.providerManage}
	case "data":
		items = []layout.Widget{heading("Data and privacy", "Backups, clearing and what Movio keeps."), func(gtx C) D { return inset(gtx, 0, 0, 0, gap, dataTiles) }}
	default:
		items = []layout.Widget{heading("Profiles", "Who is watching? Each profile keeps its own list, progress and recommendations.")}
		for _, p := range profs {
			items = append(items, profileRow(p))
		}
		items = append(items, addRow, func(gtx C) D { return inset(gtx, 0, 22, 0, gap, tasteTile) })
	}

	tabs := []struct{ id, ic, label string }{
		{"profiles", "episodes", "Profiles"},
		{"playback", "qualityHd", "Playback"},
		{"sync", "link", "Sync"},
		{"sources", "sources", "Sources"},
		{"data", "lock", "Data and privacy"},
	}
	sidebar := func(gtx C) D {
		var kids []layout.FlexChild
		kids = append(kids, layout.Rigid(func(gtx C) D {
			return inset(gtx, 14, 76, 0, 18, func(gtx C) D { return a.label(gtx, 26, cInk, "Settings", true, 1) })
		}))
		for _, t := range tabs {
			t := t
			kids = append(kids, layout.Rigid(func(gtx C) D {
				c := a.clk("stab" + t.id)
				if c.Clicked(gtx) && st.tab != t.id {
					st.tab = t.id
					a.page.Position = layout.Position{}
					a.inv()
				}
				on := st.tab == t.id
				bg, fg := alpha(cInk, 0), cMut
				if on {
					bg, fg = cS2, cInk
				}
				return inset(gtx, 0, 0, 0, 4, func(gtx C) D {
					return c.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return wrap(gtx, bg, dp(gtx, 16), func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return inset(gtx, 14, 12, 14, 12, func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return a.ico(gtx, t.ic, dp(gtx, 20), fg) }),
									layout.Rigid(func(gtx C) D {
										return inset(gtx, 12, 0, 0, 0, func(gtx C) D { return a.label(gtx, 15, fg, t.label, on, 1) })
									}))
							})
						})
					})
				})
			}))
		}
		kids = append(kids, layout.Rigid(func(gtx C) D { // small print lives under the menu
			return inset(gtx, 14, 22, 0, 0, func(gtx C) D {
				c := a.clk("checkupd")
				if c.Clicked(gtx) {
					a.toast("Checking for updates…")
					go a.checkUpdateNow(true)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 13, cMut, "Movio "+util.Version, false, 1) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 8, 0, 0, func(gtx C) D { return a.capsuleI(gtx, c, "refresh", "Check for updates", cS3, cInk, 30) })
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 10, 0, 0, func(gtx C) D {
							var ls []layout.FlexChild
							for _, l := range []string{"privacy", "terms", "dmca"} {
								l := l
								ls = append(ls, layout.Rigid(func(gtx C) D {
									lc := a.clk("legal" + l)
									if lc.Clicked(gtx) {
										a.go_(route{kind: "legal", id: l})
									}
									return inset(gtx, 0, 0, 0, 6, func(gtx C) D { return a.capsule(gtx, lc, legalPages[l].title, cS2, cMut, 28) })
								}))
							}
							return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx, ls...)
						})
					}))
			})
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}

	paneW := func(gtx C) int { // the content column, never wider than a comfortable reading width
		w := gtx.Constraints.Max.X
		if mx := dp(gtx, 860); w > mx {
			w = mx
		}
		return w
	}
	narrow := gtx.Constraints.Max.X < dp(gtx, 760)
	list := func(gtx C) D {
		return a.page.Layout(gtx, len(items)+1, func(gtx C, i int) D {
			return layout.N.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Max.X = paneW(gtx)
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 8, 0, 24, 0, func(gtx C) D {
					if i < len(items) {
						return items[i](gtx)
					}
					return D{Size: image.Pt(0, dp(gtx, 40))}
				})
			})
		})
	}
	if narrow { // small window: the menu becomes a row of chips above the pane
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				var kids []layout.FlexChild
				for _, t := range tabs {
					t := t
					kids = append(kids, layout.Rigid(func(gtx C) D {
						c := a.clk("stab" + t.id)
						if c.Clicked(gtx) {
							st.tab = t.id
							a.page.Position = layout.Position{}
						}
						bg, fg := cS2, cMut
						if st.tab == t.id {
							bg, fg = cInk, cBg
						}
						return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return a.capsule(gtx, c, t.label, bg, fg, 32) })
					}))
				}
				return inset(gtx, 16, 64, 16, 0, func(gtx C) D { return layout.Flex{}.Layout(gtx, kids...) })
			}),
			layout.Flexed(1, list))
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 250)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return inset(gtx, 20, 0, 12, 0, sidebar)
		}),
		layout.Flexed(1, list))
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
	// strip sign-ins from every profile before writing the backup file
	type savedLink struct{ p string; t, s catalog.Link }
	var saved []savedLink
	for pname, pd := range catalog.DB.Data {
		saved = append(saved, savedLink{pname, pd.Trakt, pd.Simkl})
		pd.Trakt, pd.Simkl = catalog.Link{}, catalog.Link{}
	}
	b, _ := json.MarshalIndent(catalog.DB, "", "  ")
	for _, sv := range saved {
		catalog.DB.Data[sv.p].Trakt, catalog.DB.Data[sv.p].Simkl = sv.t, sv.s
	}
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
	// preserve current sign-ins; restore data from backup but keep whatever the person is logged into
	type savedLink struct{ p string; t, s catalog.Link }
	var curLinks []savedLink
	for pname, pd := range catalog.DB.Data {
		curLinks = append(curLinks, savedLink{pname, pd.Trakt, pd.Simkl})
	}
	err = json.Unmarshal(b, catalog.DB)
	for _, sv := range curLinks {
		if pd, ok := catalog.DB.Data[sv.p]; ok {
			pd.Trakt, pd.Simkl = sv.t, sv.s
		}
	}
	catalog.DB.Mu.Unlock()
	if err != nil {
		a.toast("Invalid backup file")
		return
	}
	catalog.DB.Set(func() {})
	a.toast("Restored")
}
