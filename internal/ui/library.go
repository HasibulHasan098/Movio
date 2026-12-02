package ui

import (
	"fmt"
	"gioui.org/layout"
	"movio/internal/catalog"
)

func (a *App) pageLibrary(gtx C) D {
	d := catalog.DB.Watchlist()
	hist := catalog.DB.History(false)
	names := catalog.DB.PlaylistNames()

	a.page.Axis = layout.Vertical
	n := 5 + len(names)*2
	return a.page.Layout(gtx, n, func(gtx C, i int) D {
		strip := func(id string, ms []catalog.Meta, optf func(k int) cardOpt, empty string) D {
			if len(ms) == 0 {
				return inset(gtx, 48, 0, 0, 12, func(gtx C) D { return a.label(gtx, 15, cMut, empty, false, 1) })
			}
			cw := catalog.DB.CardWidth()
			l := a.list("lib-"+id, layout.Horizontal)
			return inset(gtx, 48, 0, 0, 10, func(gtx C) D {
				return l.Layout(gtx, len(ms), func(gtx C, k int) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.cardX(gtx, ms[k], fmt.Sprintf("lib-%s-%d", id, k), cw, optf(k)) })
				})
			})
		}
		switch i {
		case 0:
			return inset(gtx, 48, 80, 48, 0, func(gtx C) D {
				return layout.Flex{Alignment: layout.End}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 32, cInk, "My List", true, 1) }),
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
			if len(ms) > 0 { // wide thumbnails with a progress bar, like Netflix's Continue Watching
					l := a.list("lib-hist", layout.Horizontal)
					return inset(gtx, 48, 0, 0, 10, func(gtx C) D {
						return l.Layout(gtx, len(ms), func(gtx C, k int) D {
							p := hist[k]
							o := cardOpt{}
							if p.D > 0 {
								o.pg = p.T / p.D * 100
							}
							rt := route{kind: "watch", typ: p.Mini.Type, id: p.Mini.ID, season: p.Season, episode: p.Episode}
							o.watch = &rt
							if p.Season > 0 {
								o.sub = fmt.Sprintf("S%d · E%d", p.Season, p.Episode)
							}
							return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.wideCard(gtx, ms[k], fmt.Sprintf("lib-hist-%d", k), o) })
						})
					})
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
			return inset(gtx, 48, 20, 48, 8, func(gtx C) D {
				c := a.clk("delpl" + name)
				if c.Clicked(gtx) {
					a.confirm(fmt.Sprintf("Delete playlist “%s”?", name), func() { catalog.DB.DeletePlaylist(name) })
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 21, cInk, name, true, 1) }),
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
