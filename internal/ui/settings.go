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
	maxW := func(gtx C) C {
		if mx := dp(gtx, 920); gtx.Constraints.Max.X > mx {
			gtx.Constraints.Max.X = mx
		}
		return gtx
	}
	column := func(gtx C, w layout.Widget) D {
		return layout.N.Layout(gtx, func(gtx C) D {
			gtx = maxW(gtx)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return w(gtx)
		})
	}
	// group: an uppercase caption over one rounded card; the rows inside are separated by hairlines
	group := func(gtx C, ic, title string, rows ...layout.Widget) D {
		return column(gtx, func(gtx C) D {
			return inset(gtx, 24, 14, 24, 8, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 4, 0, 0, 10, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 18), cMut) }),
								layout.Rigid(func(gtx C) D {
									return inset(gtx, 10, 0, 0, 0, func(gtx C) D { return a.label(gtx, 13, cMut, strings.ToUpper(title), true, 1) })
								}))
						})
					}),
					layout.Rigid(func(gtx C) D {
						return wrap(gtx, cS1, dp(gtx, 20), func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							var kids []layout.FlexChild
							for i, r := range rows {
								i, r := i, r
								kids = append(kids, layout.Rigid(func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D {
											if i == 0 {
												return D{}
											}
											sz := image.Pt(gtx.Constraints.Max.X-dp(gtx, 44), 1)
											return inset(gtx, 22, 0, 22, 0, func(gtx C) D {
												fillRR(gtx, alpha(cInk, 18), sz, 0)
												return D{Size: sz}
											})
										}),
										layout.Rigid(func(gtx C) D { return inset(gtx, 22, 16, 22, 16, r) }))
								}))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
						})
					}))
			})
		})
	}
	// text block: a bold title and a muted explanation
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
	// row with the control on the right
	side := func(gtx C, t, sub string, ctl layout.Widget) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return inset(gtx, 0, 0, 16, 0, func(gtx C) D { return text(gtx, t, sub) }) }),
			layout.Rigid(ctl))
	}
	// row with the control under the text
	below := func(gtx C, t, sub string, ctl layout.Widget) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return text(gtx, t, sub) }),
			layout.Rigid(func(gtx C) D { return inset(gtx, 0, 12, 0, 0, ctl) }))
	}
	// segmented control: one dark pill, the chosen option lit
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
	order := []int{0, 1, 2, 3, 4, 5}
	return a.page.Layout(gtx, len(order), func(gtx C, i int) D {
		switch order[i] {
		case 0:
			return column(gtx, func(gtx C) D {
				return inset(gtx, 24, 76, 24, 6, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 32, cInk, "Settings", true, 1) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 4, 0, 0, func(gtx C) D {
								return a.label(gtx, 15, cMut, "Playback, sources, profiles and your data. Everything stays on this PC.", false, 1)
							})
						}))
				})
			})
		case 1: // playback and look
			return group(gtx, "qualityHd", "Playback & look",
				func(gtx C) D {
					return below(gtx, "Preferred quality", "Used to rank sources and pick the best one automatically. You can still change the quality while watching.", func(gtx C) D {
						return segmented(gtx, "q", []string{"Auto", "4K", "2K", "1080p", "720p", "480p"}, catalog.DB.Quality, func(l string) {
							catalog.DB.Set(func() { catalog.DB.Quality = l })
						})
					})
				},
				func(gtx C) D {
					return below(gtx, "Card size", "How large posters appear in rows and grids.", func(gtx C) D {
						return segmented(gtx, "size", []string{"Compact", "Balanced", "Flagship"}, catalog.DB.Size, func(l string) {
							catalog.DB.Set(func() { catalog.DB.Size = strings.ToLower(l) })
						})
					})
				})
		case 2: // sources
			rows := []layout.Widget{func(gtx C) D {
				return text(gtx, "Where titles come from", "Movio hosts no media. Add a Nuvio provider repo or a Stremio addon you have the right to use. Direct HTTP/HLS and torrent streams play in the built-in player.")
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
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cInk, ad.Name, true, 1) }),
									layout.Rigid(func(gtx C) D { return a.label(gtx, 12, cMut, ad.URL, false, 1) }))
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
			return group(gtx, "sources", "Sources", rows...)
		case 3: // profiles
			catalog.DB.Mu.Lock()
			profs := append([]string(nil), catalog.DB.Profiles...)
			cur := catalog.DB.Profile
			catalog.DB.Mu.Unlock()
			rows := []layout.Widget{func(gtx C) D {
				return text(gtx, "Who is watching", "Each profile keeps its own watchlist, playlists and progress.")
			}}
			for _, p := range profs {
				p := p
				rows = append(rows, func(gtx C) D {
					sw, del := a.clk("use"+p), a.clk("delp"+p)
					if sw.Clicked(gtx) {
						catalog.DB.SwitchProfile(p)
					}
					if del.Clicked(gtx) {
						a.confirm("Delete this profile and its data?", func() { catalog.DB.DeleteProfile(p) })
					}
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
			}
			rows = append(rows, func(gtx C) D {
				if a.clk("addprof").Clicked(gtx) || submitted(gtx, &st.profile) {
					if n := strings.TrimSpace(st.profile.Text()); n != "" {
						catalog.DB.AddProfile(n)
						st.profile.SetText("")
					}
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.profile, "New profile name", 38) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("addprof"), "Add", cS3, cInk, 38) })
					}))
			})
			return group(gtx, "episodes", "Profiles", rows...)
		case 4: // data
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
			return group(gtx, "refresh", "Data & privacy",
				func(gtx C) D {
					return side(gtx, "Backup", "Export or restore profiles, watchlist, playlists, progress and settings (movio-backup.json in Downloads).", func(gtx C) D {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, a.clk("export"), "Export", cS3, cInk, 34) })
							}),
							layout.Rigid(func(gtx C) D { return a.capsule(gtx, a.clk("import"), "Import", cS3, cInk, 34) }))
					})
				},
				func(gtx C) D {
					return side(gtx, "Clear local data", "Removes every profile, list and resume point from this PC. This cannot be undone.", func(gtx C) D {
						return a.capsule(gtx, a.clk("clear"), "Clear", rgb(0x7a, 0x1f, 0x24), cInk, 34)
					})
				},
				func(gtx C) D {
					return text(gtx, "Privacy", "Movio is ad-free: no ads, no pop-ups, no analytics, no tracking. Your data never leaves this PC.")
				})
		default: // about + legal links
			return column(gtx, func(gtx C) D {
				return inset(gtx, 28, 18, 24, 40, func(gtx C) D {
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
