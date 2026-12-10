package ui

import (
	"fmt"
	"image"
	"gioui.org/layout"
	"movio/internal/catalog"
	"movio/internal/track"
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
				return inset(gtx, a.gut(gtx), 0, 0, 12, func(gtx C) D { return a.label(gtx, 15, cMut, empty, false, 1) })
			}
			cw := catalog.DB.CardWidth()
			return inset(gtx, a.gut(gtx), 0, a.gut(gtx), 10, func(gtx C) D {
				return fillGrid(gtx, dp(gtx, cw+10), len(ms), func(gtx C, k, w int) D {
					return a.cardX(gtx, ms[k], fmt.Sprintf("lib-%s-%d", id, k), cw, optf(k))
				})
			})
		}
		switch i {
		case 0:
			return inset(gtx, a.gut(gtx), map[bool]int{true: 72, false: 80}[a.compact(gtx)], a.gut(gtx), 0, func(gtx C) D {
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
					if m, ok := catalog.DB.RemoveFromList(id); ok {
						track.ListChanged(m, false) // the connected services drop it too
					}
				}}
			}, "Nothing here yet. Tap “+ Watchlist” on any title.")
		case 3:
			return a.sectionTitle(gtx, "History")
		case 4:
			var ms []catalog.Meta
			for _, p := range hist {
				ms = append(ms, p.Mini.Meta())
			}
			if len(ms) > 0 { // wide thumbnails with a progress bar, wrapped into a grid whose cards fill each line
				return inset(gtx, a.gut(gtx), 0, a.gut(gtx), 10, func(gtx C) D {
					return fillGrid(gtx, dp(gtx, catalog.DB.CardWidth()*3/2+40+10), len(ms), func(gtx C, k, w int) D {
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
						return a.wideCardW(gtx, ms[k], fmt.Sprintf("lib-hist-%d", k), o, w)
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
			return inset(gtx, a.gut(gtx), 20, a.gut(gtx), 8, func(gtx C) D {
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

// fillGrid lays n items out in lines of as many columns as fit (each at least minCell pixels wide), sharing the
// line's width equally, so the right edge is never left empty and nothing runs off the window. item gets the width
// of its card (the cell minus a 10 dp gap).
func fillGrid(gtx C, minCell, n int, item func(gtx C, k, w int) D) D {
	cols := max(1, gtx.Constraints.Max.X/max(1, minCell))
	cell := gtx.Constraints.Max.X / cols
	gap := dp(gtx, 10)
	var rows []layout.FlexChild
	for r := 0; r*cols < n; r++ {
		r := r
		rows = append(rows, layout.Rigid(func(gtx C) D {
			var cells []layout.FlexChild
			for k := r * cols; k < (r+1)*cols && k < n; k++ {
				k := k
				cells = append(cells, layout.Rigid(func(gtx C) D {
					g := gtx
					g.Constraints.Min = image.Point{}
					g.Constraints.Max.X = cell
					d := inset(g, 0, 0, 0, 12, func(gtx C) D { return item(gtx, k, cell-gap) })
					return D{Size: image.Pt(cell, d.Size.Y)}
				}))
			}
			return layout.Flex{}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
