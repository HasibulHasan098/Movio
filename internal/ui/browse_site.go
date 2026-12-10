package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"movio/internal/catalog"
)

// spaced writes a heading in capitals with wide letter spacing, like the streaming site's page titles.
func spaced(s string) string {
	var b strings.Builder
	for i, r := range strings.ToUpper(s) {
		if i > 0 {
			b.WriteString("  ")
		}
		b.WriteRune(r)
	}
	return b.String()
}

// siteHeader is the big centred page title over a dimmed backdrop picture.
func (a *App) siteHeader(gtx C, title string, pic *catalog.Meta) D {
	w := gtx.Constraints.Max.X
	h := dp(gtx, 250)
	big := float32(64)
	if a.compact(gtx) {
		h, big = dp(gtx, 190), 30
	}
	if pic != nil {
		typ := pic.Type
		if typ == "" {
			typ = "movie"
		}
		art := catalog.ArtFor(pic.ID, typ, pic.TMDB, a.inv)
		if art.Small != "" {
			a.cover(gtx, art.Small, w, h, 0)
		}
	}
	vfade(gtx, image.Rect(0, 0, w, h), cBg, 0, h, 205, 120)
	vfade(gtx, image.Rect(0, 0, w, h), cBg, h/2, h, 0, 255)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Center.Layout(g, func(gtx C) D {
		return inset(gtx, 0, 40, 0, 0, func(gtx C) D {
			if a.compact(gtx) {
				return a.labelMid(gtx, big, cInk, strings.ToUpper(title), true, 2)
			}
			return a.label(gtx, big, cInk, spaced(title), true, 1)
		})
	})
	return D{Size: image.Pt(w, h)}
}

// siteGrid lays a browse page out like the streaming site: the title, the genre pills and a grid of wide cards.
func (a *App) siteGrid(gtx C, title string, items []catalog.Meta, filters, note layout.Widget) D {
	w := gtx.Constraints.Max.X - 2*dp(gtx, a.gut(gtx))
	gap := dp(gtx, 16)
	cols := w / dp(gtx, 290)
	if cols < 2 {
		cols = 2
	}
	pw := (w - (cols-1)*gap) / cols
	rows := (len(items) + cols - 1) / cols
	var pic *catalog.Meta
	if len(items) > 0 {
		pic = &items[0]
	}
	a.page.Axis = layout.Vertical
	return a.page.Layout(gtx, 3+rows, func(gtx C, i int) D {
		switch i {
		case 0:
			return a.siteHeader(gtx, title, pic)
		case 1:
			return inset(gtx, 0, 4, 0, 6, filters)
		case 2:
			return note(gtx)
		}
		r := i - 3
		var kids []layout.FlexChild
		for c := 0; c < cols; c++ {
			k := r*cols + c
			if k >= len(items) {
				break
			}
			m, key := items[k], fmt.Sprintf("g-browse-%d", k)
			kids = append(kids, layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 0, 16, 16, func(gtx C) D { return a.wideCardW(gtx, m, key, cardOpt{}, pw) })
			}))
		}
		st := op.Offset(image.Pt(0, 0)).Push(gtx.Ops)
		d := inset(gtx, a.gut(gtx), 0, 0, 0, func(gtx C) D { return layout.Flex{}.Layout(gtx, kids...) })
		st.Pop()
		return d
	})
}
