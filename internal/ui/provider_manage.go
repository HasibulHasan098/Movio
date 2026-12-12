package ui

import (
	"fmt"
	"gioui.org/layout"
	"image"
	"movio/internal/catalog"
	"movio/internal/sources"
	"sort"
	"strings"
)

// providerManage renders the provider management page: each known provider as a row with an on/off toggle
// and up/down arrows to reorder its priority. Changes are saved immediately.
func (a *App) providerManage(gtx C) D {
	type prov struct {
		id   string
		name string
		rank int
	}

	known := sources.KnownProviders()
	if len(known) == 0 {
		return a.label(gtx, 15, cMut, "No providers loaded yet. Open a title first so the cache fills.", false, 3)
	}

	catalog.DB.Mu.Lock()
	order := append([]string(nil), catalog.DB.ProviderOrder...)
	disabled := map[string]bool{}
	for k, v := range catalog.DB.ProviderDisabled {
		disabled[k] = v
	}
	catalog.DB.Mu.Unlock()

	seen := map[string]bool{}
	var rows []prov
	for i, id := range order {
		id = strings.ToLower(id)
		if name, ok := known[id]; ok {
			rows = append(rows, prov{id, name, i})
			seen[id] = true
		}
	}
	var rest []prov
	for id, name := range known {
		if !seen[id] {
			rest = append(rest, prov{id, name, sources.BuiltinRank(id)})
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

	return a.list("provmgr", layout.Vertical).Layout(gtx, len(rows), func(gtx C, i int) D {
		p := rows[i]
		off := disabled[p.id]
		return inset(gtx, 12, 0, 12, 6, func(gtx C) D {
			return wrap(gtx, cS1, dp(gtx, 16), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 14, 10, 10, 10, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							sz := dp(gtx, 28)
							bg := cAcc
							if off {
								bg = cS3
							}
							fillRR(gtx, bg, image.Pt(sz, sz), dp(gtx, 8))
							g := gtx
							g.Constraints = layout.Exact(image.Pt(sz, sz))
							lbl := fmt.Sprintf("%d", i+1)
							if off {
								lbl = "–"
							}
							layout.Center.Layout(g, func(gtx C) D { return a.label(gtx, 11, cInk, lbl, true, 1) })
							return D{Size: image.Pt(sz+dp(gtx, 8), sz)}
						}),
						layout.Flexed(1, func(gtx C) D {
							fg := cInk
							if off {
								fg = cMut
							}
							return a.label(gtx, 15, fg, p.name, !off, 1)
						}),
						layout.Rigid(func(gtx C) D {
							cu := a.clk("pup" + p.id)
							if cu.Clicked(gtx) {
								move(i, -1)
							}
							return inset(gtx, 0, 0, 2, 0, func(gtx C) D { return a.ico(gtx, "arrow-up", dp(gtx, 20), cMut) })
						}),
						layout.Rigid(func(gtx C) D {
							cd := a.clk("pdn" + p.id)
							if cd.Clicked(gtx) {
								move(i, 1)
							}
							return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.ico(gtx, "arrow-down", dp(gtx, 20), cMut) })
						}),
						layout.Rigid(func(gtx C) D {
							ct := a.clk("ptog" + p.id)
							if ct.Clicked(gtx) {
								catalog.DB.SetProviderDisabled(p.id, !off)
								a.inv()
							}
							return a.toggle(gtx, ct, !off)
						}))
				})
			})
		})
	})
}
