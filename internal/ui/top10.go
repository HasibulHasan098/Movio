package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"movio/assets"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
)

var top10Ops = map[string]paint.ImageOp{}

// top10Img draws one of the outlined pictures (1…10 or "title") scaled to height h.
func top10Img(gtx C, name string, h int) D {
	o, ok := top10Ops[name]
	if !ok {
		b, err := assets.Top10.ReadFile("top10/" + name + ".png")
		if err != nil {
			return D{}
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return D{}
		}
		o = paint.NewImageOp(img)
		top10Ops[name] = o
	}
	sz := o.Size()
	sc := float32(h) / float32(sz.Y)
	st := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
	o.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
	return D{Size: image.Pt(int(float32(sz.X)*sc), h)}
}

// topHeading is the outlined "TOP10 · CONTENT TODAY" title of the Top 10 row.
func (a *App) topHeading(gtx C) D {
	return layout.Flex{Alignment: layout.End}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return top10Img(gtx, "title", dp(gtx, 38)) }),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 14, 0, 0, 2, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.label(gtx, 11, cMut, "CONTENT", true, 1) }),
					layout.Rigid(func(gtx C) D { return a.label(gtx, 11, cMut, "TODAY", true, 1) }))
			})
		}))
}

// topCard puts a big outlined rank number at the lower left of a poster, overlapping it like the web Top 10 rows.
func (a *App) topCard(gtx C, i int, hovered bool, card func(gtx C) D) D {
	numH := dp(gtx, 150)
	m := op.Record(gtx.Ops)
	cd := card(gtx)
	call := m.Stop()
	// the layout always uses the plain numeral's width: the filled one differs by a few pixels, and a card that
	// moves under the pointer makes the hover flicker (worst at the end of the row, where the scroll range shifts)
	nm := op.Record(gtx.Ops)
	nd := top10Img(gtx, fmt.Sprint(i+1), numH)
	ncall := nm.Stop()
	if hovered { // the outline fills in white under the pointer
		hm := op.Record(gtx.Ops)
		hd := top10Img(gtx, fmt.Sprint(i+1)+"f", numH)
		hcall := hm.Stop()
		if hd.Size.X > 0 {
			ncall = func() op.CallOp {
				m := op.Record(gtx.Ops)
				st := op.Offset(image.Pt((nd.Size.X-hd.Size.X)/2, 0)).Push(gtx.Ops)
				hcall.Add(gtx.Ops)
				st.Pop()
				return m.Stop()
			}()
		}
	}
	overlap := nd.Size.X * 38 / 100
	x := nd.Size.X - overlap
	y := cd.Size.Y - nd.Size.Y - dp(gtx, 46) // numeral's foot level with the poster's foot
	if y < 0 {
		y = 0
	}
	st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	ncall.Add(gtx.Ops)
	st.Pop()
	st = op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	return D{Size: image.Pt(x+cd.Size.X+dp(gtx, 6), cd.Size.Y)}
}

// sectionTitle is a row heading in the streaming site's style: a thin bar, then the name in capitals (first word
// bright, the rest softer).
func (a *App) rowTitle(gtx C, title string) D {
	t := strings.ToUpper(title)
	first, rest := t, ""
	if i := strings.Index(t, " "); i > 0 {
		first, rest = t[:i], t[i:]
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			sz := image.Pt(dp(gtx, 3), dp(gtx, 20))
			fillRR(gtx, rgb(0x8a, 0x8a, 0x8a), sz, 0)
			return D{Size: sz}
		}),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 10, 0, 0, 0, func(gtx C) D { return a.label(gtx, 17, cInk, first, true, 1) })
		}),
		layout.Rigid(func(gtx C) D { return a.label(gtx, 17, rgb(0xb4, 0xb4, 0xb4), rest, false, 1) }))
}

// siteButton is the big light "PLAY" pill of the streaming site's title page.
func (a *App) siteButton(gtx C, c *Clk, ic, label string) D {
	bg := mixc(rgb(0xe5, 0xe5, 0xe5), rgb(255, 255, 255), c.Glow(gtx))
	return c.Layout(gtx, func(gtx C) D {
		h := dp(gtx, 48)
		gtx.Constraints.Min.Y = h
		return wrap(gtx, bg, h/2, func(gtx C) D {
			return layout.Inset{Left: 26, Right: 32}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = h
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 24), rgb(0, 0, 0)) }),
						layout.Rigid(func(gtx C) D { return inset(gtx, 10, 0, 0, 0, func(gtx C) D { return a.label(gtx, 14, rgb(0, 0, 0), label, true, 1) }) }))
				})
			})
		})
	})
}

// roundBtn is a small round icon button (watchlist, trailer, ...) with its name as a tooltip.
func (a *App) roundBtn(key, ic, tip string) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		c := a.clk(key)
		sz := dp(gtx, 48)
		bg := mixc(rgba(0, 0, 0, 120), rgba(0, 0, 0, 185), c.Glow(gtx))
		d := c.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(sz, sz))
			return wrap(gtx, bg, sz/2, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(sz, sz))
				return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 22), cInk) })
			})
		})
		a.tipAbove(gtx, c, tip, d.Size.X)
		return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return d })
	})
}
