package ui

import (
	"bytes"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"image"
	"image/color"
	"image/png"
	"movio/assets"
	"movio/internal/gfx"
	"movio/internal/sources"
)

func dp(gtx C, v int) int { return gtx.Dp(unit.Dp(v)) }

func fillRR(gtx C, col color.NRGBA, sz image.Point, r int) {
	defer gfx.SqClip(gtx.Ops, image.Rectangle{Max: sz}, r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
}

// wrap draws bg behind w. r<0 means capsule (half height).
func wrap(gtx C, bg color.NRGBA, r int, w layout.Widget) D {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	rr := r
	if r < 0 { // explicit half-height radius with the 1.5 superellipse curvature (SqClip), never a 50% shortcut
		rr = d.Size.Y / 2
	}
	fillRR(gtx, bg, d.Size, rr)
	call.Add(gtx.Ops)
	return d
}

func (a *App) label(gtx C, sz float32, col color.NRGBA, s string, bold bool, lines int) D {
	if lines == 1 && hasEmoji(s) {
		return a.emojiLabel(gtx, sz, col, s, bold)
	}
	return a.labelText(gtx, sz, col, s, bold, lines)
}

func (a *App) labelText(gtx C, sz float32, col color.NRGBA, s string, bold bool, lines int) D {
	s = cleanText(s)
	a.ensureFonts(s)
	l := material.Label(a.th, unit.Sp(sz), s)
	l.Color = col
	if bold {
		l.Font.Weight = font.Bold
	}
	l.MaxLines = lines
	l.Truncator = "…"
	return l.Layout(gtx)
}

func (a *App) icon(gtx C, glyph string, sz float32, col color.NRGBA) D {
	name := glyph
	if n, ok := gfx.GlyphIcon[glyph]; ok {
		name = n
	}
	if gfx.HasIcon(name) {
		return a.ico(gtx, name, int(float32(gtx.Metric.PxPerSp)*sz*1.05), col)
	}
	l := material.Label(a.th, unit.Sp(sz), glyph)
	l.Font = iconFace
	l.Color = col
	return l.Layout(gtx)
}

func inset(gtx C, l, t, r, b int, w layout.Widget) D {
	return layout.Inset{Left: unit.Dp(l), Top: unit.Dp(t), Right: unit.Dp(r), Bottom: unit.Dp(b)}.Layout(gtx, w)
}

// capsule is a 32dp (or custom) tall pill button.
func (a *App) capsule(gtx C, c *Clk, label string, bg, fg color.NRGBA, h int) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = dp(gtx, h)
		return wrap(gtx, bg, -1, func(gtx C) D {
			return layout.Inset{Left: unit.Dp(float32(h) * 0.5), Right: unit.Dp(float32(h) * 0.5)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 15, fg, label, true, 1) })
			})
		})
	})
}

func (a *App) iconBtn(gtx C, c *Clk, glyph string, sz float32, col color.NRGBA, box int) D {
	return c.Layout(gtx, func(gtx C) D {
		s := dp(gtx, box)
		gtx.Constraints = layout.Exact(image.Pt(s, s))
		return layout.Center.Layout(gtx, func(gtx C) D { return a.icon(gtx, glyph, sz, col) })
	})
}

// capsuleI is a capsule button with an inline icon + label (PLAINspoken: icons paired with text).
func (a *App) capsuleI(gtx C, c *Clk, ic, label string, bg, fg color.NRGBA, h int) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = dp(gtx, h)
		return wrap(gtx, bg, -1, func(gtx C) D {
			return layout.Inset{Left: unit.Dp(float32(h) * 0.42), Right: unit.Dp(float32(h) * 0.5)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.ico(gtx, ic, dp(gtx, h*5/9), fg) }),
						layout.Rigid(func(gtx C) D {
							if label == "" {
								return D{}
							}
							return inset(gtx, 7, 0, 0, 0, func(gtx C) D { return a.label(gtx, 15, fg, label, true, 1) })
						}))
				})
			})
		})
	})
}

// capsuleCount is a filter chip with a trailing count.
func (a *App) capsuleCount(gtx C, c *Clk, label, count string, bg, fg color.NRGBA, h int) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = dp(gtx, h)
		return wrap(gtx, bg, -1, func(gtx C) D {
			return layout.Inset{Left: unit.Dp(float32(h) * 0.5), Right: unit.Dp(float32(h) * 0.5)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 14, fg, label, true, 1) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 6, 0, 0, 0, func(gtx C) D { return a.label(gtx, 12, alpha(fg, 170), count, false, 1) })
						}))
				})
			})
		})
	})
}

// tip draws a small hover label above the pointer's widget (call right after the widget).
func (a *App) tip(gtx C, c *Clk, text string, w int) {
	if !c.Hovered() {
		return
	}
	st := op.Offset(image.Pt(w/2-dp(gtx, 4*len(text)/2+12), -dp(gtx, 34))).Push(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	wrap(g, cInk, -1, func(gtx C) D {
		return inset(gtx, 10, 4, 10, 4, func(gtx C) D { return a.label(gtx, 12, cBg, text, true, 1) })
	})
	st.Pop()
}

// tipBelow shows the hover name under the control with its right edge aligned to the control, so it never
// runs past the card or the window edge (used by the banner's poster picker at the top-right).
func (a *App) tipBelow(gtx C, c *Clk, text string, w, h int) {
	if !c.Hovered() {
		return
	}
	g := gtx
	g.Constraints.Min = image.Point{}
	g.Constraints.Max.X = dp(gtx, 260)
	m := op.Record(gtx.Ops)
	d := wrap(g, cInk, -1, func(gtx C) D {
		return inset(gtx, 10, 4, 10, 4, func(gtx C) D { return a.label(gtx, 12, cBg, text, true, 1) })
	})
	call := m.Stop()
	st := op.Offset(image.Pt(w-d.Size.X, h+dp(gtx, 6))).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
}

// tipBelowLeft shows the hover name under the control with its left edge aligned to the control: for controls
// at the top-left, where a tip above would leave the window.
func (a *App) tipBelowLeft(gtx C, c *Clk, text string, h int) {
	if !c.Hovered() {
		return
	}
	g := gtx
	g.Constraints.Min = image.Point{}
	g.Constraints.Max.X = dp(gtx, 260)
	m := op.Record(gtx.Ops)
	wrap(g, cInk, -1, func(gtx C) D {
		return inset(gtx, 10, 4, 10, 4, func(gtx C) D { return a.label(gtx, 12, cBg, text, true, 1) })
	})
	call := m.Stop()
	st := op.Offset(image.Pt(0, h+dp(gtx, 6))).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
}

// tipAbove shows a name above a control (centred).
func (a *App) tipAbove(gtx C, c *Clk, text string, w int) { a.tip(gtx, c, text, w) }

// cover draws an image scaled to cover w×h (pixels) with rounded corners.
func (a *App) cover(gtx C, url string, w, h, r int) D {
	sz := image.Pt(w, h)
	defer gfx.SqClip(gtx.Ops, image.Rectangle{Max: sz}, r).Push(gtx.Ops).Pop()
	o, ok := a.imgOp(url)
	fade := float32(1)
	if ok {
		fade = imgFade(gtx, url)
	}
	if !ok || fade < 1 { // the placeholder only shows (and only animates) until the picture is there
		paint.Fill(gtx.Ops, a.pulse())
	}
	if ok {
		is := o.Size()
		if is.X > 0 && is.Y > 0 {
			sx, sy := float32(w)/float32(is.X), float32(h)/float32(is.Y)
			s := sx
			if sy > s {
				s = sy
			}
			ox := (float32(is.X)*s - float32(w)) / 2
			oy := (float32(is.Y)*s - float32(h)) * 0.35
			tr := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(-ox, -oy))
			st := op.Affine(tr).Push(gtx.Ops)
			if fade < 1 {
				fd := paint.PushOpacity(gtx.Ops, fade) // the picture fades in over the placeholder
				o.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				fd.Pop()
			} else {
				o.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
			}
			st.Pop()
		}
	}
	return D{Size: sz}
}

var logoPNG = assets.LogoPNG

var logoOp paint.ImageOp

var logoOK bool

// logo draws the Movio fox mark at s×s px.
func logo(gtx C, s int) D {
	if !logoOK {
		if img, err := png.Decode(bytes.NewReader(logoPNG)); err == nil {
			logoOp = paint.NewImageOp(img)
			logoOK = true
		}
	}
	if logoOK {
		sc := float32(s) / float32(logoOp.Size().X)
		st := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
		logoOp.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		st.Pop()
	}
	return D{Size: image.Pt(s, s)}
}

// cleanText drops emoji/pictographs the UI font can't draw (same as the web player's plain()).
func cleanText(s string) string {
	for _, r := range s {
		if r >= 0x2190 || r == 0xFE0F || r == 0x200D {
			return sources.Plain(s)
		}
	}
	return s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
