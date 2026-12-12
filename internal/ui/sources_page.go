package ui

import (
	"fmt"
	"image"
	"movio/internal/catalog"
	"movio/internal/sources"
	"sort"
	"strings"
	"sync"

	"gioui.org/layout"
)

// srcViews keeps which plugin is open and the providers of each plugin, so a tap does not fetch the manifest again.
var srcViews = struct {
	mu       sync.Mutex
	expanded map[string]bool
	provs    map[string][]sources.ProviderInfo
	busy     map[string]bool
	prioBusy bool
}{expanded: map[string]bool{}, provs: map[string][]sources.ProviderInfo{}, busy: map[string]bool{}}

// srcLoadAllProviders fills the provider list of every plugin (also the plugins that are switched off), so the
// Priority tab lists every provider — including MovieBox, which is the freekz script — right after a restart.
func (a *App) srcLoadAllProviders() {
	srcViews.mu.Lock()
	if srcViews.prioBusy {
		srcViews.mu.Unlock()
		return
	}
	srcViews.prioBusy = true
	srcViews.mu.Unlock()
	go func() {
		sources.LoadAllProviders()
		for _, ad := range catalog.DB.AddonList() {
			if ad.Kind != "nuvio" {
				continue
			}
			list := sources.ProvidersForRepo(ad.URL)
			srcViews.mu.Lock()
			srcViews.provs[ad.URL] = list
			srcViews.mu.Unlock()
		}
		srcViews.mu.Lock()
		srcViews.prioBusy = false
		srcViews.mu.Unlock()
		a.inv()
	}()
}

func srcOpen(url string) bool {
	srcViews.mu.Lock()
	defer srcViews.mu.Unlock()
	return srcViews.expanded[url]
}

// srcToggle opens or closes one plugin and loads its providers the first time it is opened.
func (a *App) srcToggle(url string) {
	srcViews.mu.Lock()
	open := !srcViews.expanded[url]
	srcViews.expanded[url] = open
	_, have := srcViews.provs[url]
	busy := srcViews.busy[url]
	if open && !have && !busy {
		srcViews.busy[url] = true
	}
	srcViews.mu.Unlock()
	a.inv() // open or close at once; the providers fill in when their manifest arrives
	if open && !have && !busy {
		go func() {
			list := sources.ProvidersForRepo(url)
			srcViews.mu.Lock()
			srcViews.provs[url] = list
			srcViews.busy[url] = false
			srcViews.mu.Unlock()
			a.inv()
		}()
	}
}

func srcProviders(url string) ([]sources.ProviderInfo, bool) {
	srcViews.mu.Lock()
	defer srcViews.mu.Unlock()
	return srcViews.provs[url], srcViews.busy[url]
}

// enablePlugin turns one plugin on. When another plugin is already on, it warns that more than one can be slow,
// but leaves the other plugins as they are.
func (a *App) enablePlugin(url string) {
	other := false
	for _, o := range catalog.DB.AddonList() {
		if o.Kind == "nuvio" && o.URL != url && !o.Off {
			other = true
			break
		}
	}
	set := func() {
		catalog.DB.Set(func() {
			for i := range catalog.DB.Addons {
				if catalog.DB.Addons[i].URL == url {
					catalog.DB.Addons[i].Off = false
				}
			}
			catalog.DB.SourcesCustomised = true
		})
		a.inv()
	}
	if other {
		a.confirmLabels("More than one plugin can make the app slow. Enable this plugin anyway?", "Enable", "Close", set)
		return
	}
	set()
}

func (a *App) disablePlugin(url string) {
	catalog.DB.Set(func() {
		for i := range catalog.DB.Addons {
			if catalog.DB.Addons[i].URL == url {
				catalog.DB.Addons[i].Off = true
			}
		}
		catalog.DB.SourcesCustomised = true
	})
	a.inv()
}

// sourcesPage is the Sources screen: Plugins, Addons and Priority, the same three parts as on Android.
func (a *App) sourcesPage(gtx C) D {
	st := &a.setting
	addons := catalog.DB.AddonList()
	var plugins, extras []catalog.Addon
	for _, ad := range addons {
		if ad.Kind == "nuvio" {
			plugins = append(plugins, ad)
		} else {
			extras = append(extras, ad)
		}
	}

	chip := func(gtx C, label string, n, tab int) D {
		c := a.clk(fmt.Sprintf("srctab%d", tab))
		if c.Clicked(gtx) && st.srcTab != tab {
			st.srcTab = tab
			a.inv()
		}
		bg, fg := cS2, cMut
		if st.srcTab == tab {
			bg, fg = cInk, cBg
		}
		text := label
		if n >= 0 {
			text = fmt.Sprintf("%s (%d)", label, n)
		}
		return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, c, text, bg, fg, 34) })
	}
	note := func(gtx C, s string) D {
		return inset(gtx, 0, 2, 0, 10, func(gtx C) D { return a.label(gtx, 13, cMut, s, false, 4) })
	}
	desc := func(gtx C, s string) D {
		return inset(gtx, 2, 6, 2, 10, func(gtx C) D { return a.label(gtx, 13, cMut, s, false, 4) })
	}

	tabs := func(gtx C) D {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return chip(gtx, "Plugins", len(plugins), 0) }),
			layout.Rigid(func(gtx C) D { return chip(gtx, "Addons", len(extras), 1) }),
			layout.Rigid(func(gtx C) D { return chip(gtx, "Priority", -1, 2) }),
		)
	}

	card := func(gtx C, w layout.Widget) D {
		return wrap(gtx, cS1, dp(gtx, 16), func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return inset(gtx, 14, 8, 8, 8, w)
		})
	}

	switchWidget := func(gtx C, key string, on bool, change func()) D {
		c := a.clk(key)
		if c.Clicked(gtx) {
			change()
		}
		return a.toggle(gtx, c, on)
	}

	pluginRow := func(gtx C, ad catalog.Addon) D {
		open := srcOpen(ad.URL)
		builtIn := catalog.IsBuiltInRepo(ad.URL)
		name := strings.TrimSpace(ad.Name)
		if name == "" {
			name = ad.URL
		}
		openClick := a.clk("srcopen" + ad.URL)
		kids := []layout.FlexChild{
			layout.Flexed(1, func(gtx C) D {
				return openClick.Layout(gtx, func(gtx C) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
						kind := "Added by you"
						if builtIn {
							kind = "Built-in"
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cInk, name, !ad.Off, 1) }),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 2, 0, 0, func(gtx C) D { return a.label(gtx, 12, cMut, kind, false, 1) })
							}))
					})
				})
			}),
			layout.Rigid(func(gtx C) D {
				if builtIn {
					return D{}
				}
				c := a.clk("srcdel" + ad.URL)
				if c.Clicked(gtx) {
					catalog.DB.Set(func() {
						for i := range catalog.DB.Addons {
							if catalog.DB.Addons[i].URL == ad.URL {
								catalog.DB.Addons = append(catalog.DB.Addons[:i], catalog.DB.Addons[i+1:]...)
								break
							}
						}
						catalog.DB.SourcesCustomised = true
					})
					a.inv()
				}
				return inset(gtx, 0, 0, 2, 0, func(gtx C) D { return a.iconBtn(gtx, c, "close", 18, cMut, 34) })
			}),
			layout.Rigid(func(gtx C) D {
				glyph := "▾"
				if open {
					glyph = "▴"
				}
				return inset(gtx, 4, 0, 4, 0, func(gtx C) D { return a.label(gtx, 14, cMut, glyph, false, 1) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 4, 0, 0, 0, func(gtx C) D {
					return switchWidget(gtx, "srcoff"+ad.URL, !ad.Off, func() {
						if ad.Off {
							a.enablePlugin(ad.URL)
						} else {
							a.disablePlugin(ad.URL)
						}
					})
				})
			}),
		}
		if openClick.Clicked(gtx) {
			a.srcToggle(ad.URL)
		}
		return inset(gtx, 0, 0, 0, 6, func(gtx C) D {
			return card(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
			})
		})
	}

	providerRow := func(gtx C, p sources.ProviderInfo) D {
		off := catalog.DB.IsProviderDisabled(p.ID)
		fg := cInk
		if off {
			fg = cMut
		}
		return inset(gtx, 24, 0, 8, 2, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 14, fg, p.Name, !off, 1) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 1, 0, 0, func(gtx C) D { return a.label(gtx, 11, cMut, p.ID, false, 1) })
						}))
				}),
				layout.Rigid(func(gtx C) D {
					return switchWidget(gtx, "srcoffp"+p.ID, !off, func() {
						catalog.DB.SetProviderDisabled(p.ID, !off)
						a.inv()
					})
				}))
		})
	}

	pluginsPanel := func(gtx C) D {
		kids := []layout.FlexChild{layout.Rigid(func(gtx C) D {
			return desc(gtx, "You can turn on more than one plugin, but the app can be slow. Tap a plugin to see its providers and switch single ones on or off. Only the providers that are on are searched when a video starts.")
		})}
		for _, ad := range plugins {
			ad := ad
			kids = append(kids, layout.Rigid(func(gtx C) D { return pluginRow(gtx, ad) }))
			if srcOpen(ad.URL) {
				list, busy := srcProviders(ad.URL)
				if busy {
					kids = append(kids, layout.Rigid(func(gtx C) D {
						return inset(gtx, 24, 4, 0, 8, func(gtx C) D { return a.label(gtx, 13, cMut, "Loading providers…", false, 1) })
					}))
				} else if len(list) == 0 {
					kids = append(kids, layout.Rigid(func(gtx C) D {
						return inset(gtx, 24, 4, 0, 8, func(gtx C) D { return a.label(gtx, 13, cMut, "No providers found.", false, 1) })
					}))
				} else {
					for _, p := range list {
						p := p
						kids = append(kids, layout.Rigid(func(gtx C) D { return providerRow(gtx, p) }))
					}
				}
			}
		}
		kids = append(kids,
			layout.Rigid(func(gtx C) D { return inset(gtx, 0, 8, 0, 8, func(gtx C) D { return note(gtx, "") }) }),
			layout.Rigid(func(gtx C) D {
				if a.clk("srcadd").Clicked(gtx) || submitted(gtx, &st.addon) {
					u := strings.TrimSpace(st.addon.Text())
					st.addon.SetText("")
					go a.addPlugin(u)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.addon, "Paste manifest URL here", 44) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("srcadd"), "Add", cAcc, cInk, 44) })
					}))
			}),
			layout.Rigid(func(gtx C) D {
				c := a.clk("srcreset")
				if c.Clicked(gtx) {
					catalog.DB.Set(func() {
						catalog.DB.Addons = catalog.DefaultSources()
						catalog.DB.SourcesCustomised = true
					})
					a.inv()
				}
				return inset(gtx, 0, 4, 0, 0, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D { return a.label(gtx, 14, cInk, "Reset to defaults", true, 1) }),
						layout.Rigid(func(gtx C) D { return a.ico(gtx, "refresh", dp(gtx, 18), cMut) }))
				})
			}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}

	addonsPanel := func(gtx C) D {
		kids := []layout.FlexChild{layout.Rigid(func(gtx C) D {
			return desc(gtx, "Stremio-compatible addons. Their streams join the provider results.")
		})}
		for _, ad := range extras {
			ad := ad
			kids = append(kids, layout.Rigid(func(gtx C) D {
				c := a.clk("srcdela" + ad.URL)
				if c.Clicked(gtx) {
					catalog.DB.Set(func() {
						for i := range catalog.DB.Addons {
							if catalog.DB.Addons[i].URL == ad.URL {
								catalog.DB.Addons = append(catalog.DB.Addons[:i], catalog.DB.Addons[i+1:]...)
								break
							}
						}
						catalog.DB.SourcesCustomised = true
					})
					a.inv()
				}
				return inset(gtx, 0, 0, 0, 6, func(gtx C) D {
					return card(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D {
								return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cInk, ad.Name, true, 1) }),
										layout.Rigid(func(gtx C) D {
											return inset(gtx, 0, 2, 0, 0, func(gtx C) D {
												return a.label(gtx, 12, cMut, strings.TrimPrefix(ad.URL, "https://"), false, 1)
											})
										}))
								})
							}),
							layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, c, "close", 18, cMut, 34) }))
					})
				})
			}))
		}
		if len(extras) == 0 {
			kids = append(kids, layout.Rigid(func(gtx C) D { return note(gtx, "No addons added yet.") }))
		}
		kids = append(kids,
			layout.Rigid(func(gtx C) D { return inset(gtx, 0, 8, 0, 8, func(gtx C) D { return note(gtx, "") }) }),
			layout.Rigid(func(gtx C) D {
				if a.clk("srcadda").Clicked(gtx) || submitted(gtx, &st.srcAddon) {
					u := strings.TrimSpace(st.srcAddon.Text())
					st.srcAddon.SetText("")
					go a.addAddonSource(u)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return a.field(gtx, &st.srcAddon, "Addon link", 44) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("srcadda"), "Add", cAcc, cInk, 44) })
					}))
			}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}

	priorityPanel := func(gtx C) D {
		known := sources.KnownProviders()
		if len(known) == 0 {
			a.srcLoadAllProviders()
			return note(gtx, "Loading providers…")
		}
		catalog.DB.Mu.Lock()
		order := append([]string(nil), catalog.DB.ProviderOrder...)
		catalog.DB.Mu.Unlock()
		type row struct {
			id, name string
			rank     int
		}
		seen := map[string]bool{}
		var rows []row
		for i, id := range order {
			id = strings.ToLower(id)
			if name, ok := known[id]; ok {
				rows = append(rows, row{id, name, i})
				seen[id] = true
			}
		}
		var rest []row
		for id, name := range known {
			if !seen[id] {
				rest = append(rest, row{id, name, sources.BuiltinRank(id)})
			}
		}
		sort.Slice(rest, func(i, j int) bool {
			if rest[i].rank != rest[j].rank {
				return rest[i].rank < rest[j].rank
			}
			return rest[i].name < rest[j].name
		})
		rows = append(rows, rest...)
		move := func(i, dir int) {
			j := i + dir
			if j < 0 || j >= len(rows) {
				return
			}
			ids := make([]string, len(rows))
			for k, r := range rows {
				ids[k] = r.id
			}
			ids[i], ids[j] = ids[j], ids[i]
			catalog.DB.Set(func() { catalog.DB.ProviderOrder = ids })
			a.inv()
		}
		kids := []layout.FlexChild{layout.Rigid(func(gtx C) D {
			return desc(gtx, "Use the arrows to set which provider runs first. #1 is tried first.")
		})}
		for i, p := range rows {
			i, p := i, p
			kids = append(kids, layout.Rigid(func(gtx C) D {
				arrow := func(key, glyph string, dir int, off bool) layout.Widget {
					return func(gtx C) D {
						sz := dp(gtx, 40)
						if off {
							return D{Size: image.Pt(sz, sz)}
						}
						c := a.clk(key)
						if c.Clicked(gtx) {
							move(i, dir)
						}
						return c.Layout(gtx, func(gtx C) D {
							g := gtx
							g.Constraints = layout.Exact(image.Pt(sz, sz))
							return layout.Center.Layout(g, func(gtx C) D { return a.label(gtx, 14, cMut, glyph, false, 1) })
						})
					}
				}
				up := arrow("prdup"+p.id, "▲", -1, i == 0)
				down := arrow("prddn"+p.id, "▼", 1, i == len(rows)-1)
				return inset(gtx, 0, 0, 0, 2, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							sz := dp(gtx, 28)
							fillRR(gtx, cAcc, image.Pt(sz, sz), dp(gtx, 8))
							g := gtx
							g.Constraints = layout.Exact(image.Pt(sz, sz))
							layout.Center.Layout(g, func(gtx C) D { return a.label(gtx, 11, cInk, fmt.Sprintf("%d", i+1), true, 1) })
							return D{Size: image.Pt(sz+dp(gtx, 10), sz)}
						}),
						layout.Flexed(1, func(gtx C) D { return a.label(gtx, 15, cInk, p.name, true, 1) }),
						layout.Rigid(up),
						layout.Rigid(down))
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}

	panel := func(gtx C) D {
		switch st.srcTab {
		case 1:
			return addonsPanel(gtx)
		case 2:
			return priorityPanel(gtx)
		default:
			return pluginsPanel(gtx)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return inset(gtx, 0, 0, 0, 14, tabs) }),
		layout.Rigid(panel))
}
