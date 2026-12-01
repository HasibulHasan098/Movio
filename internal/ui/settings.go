package ui

import (
	"encoding/json"
	"fmt"
	"gioui.org/layout"
	"image"
	"movio/internal/catalog"
	"movio/internal/sources"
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
						layout.Rigid(func(gtx C) D { return a.label(gtx, 32, cInk, "Settings", true, 1) }),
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
