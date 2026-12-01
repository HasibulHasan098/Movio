package ui

import (
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"image/color"
	"movio/internal/gfx"
)

// ico draws a web icon at size px.
func (a *App) ico(gtx C, name string, size int, col color.NRGBA) D {
	gfx.LoadIcons()
	def := gfx.IconSet[name]
	if def == nil {
		return D{Size: image.Pt(size, size)}
	}
	k := float32(size) / def.VB
	for _, it := range def.Items {
		var p clip.Path
		p.Begin(gtx.Ops)
		for _, s := range it.Segs {
			switch s.Op {
			case 'M':
				p.MoveTo(s.P[0].Mul(k))
			case 'L':
				p.LineTo(s.P[0].Mul(k))
			case 'C':
				p.CubeTo(s.P[0].Mul(k), s.P[1].Mul(k), s.P[2].Mul(k))
			case 'Z':
				p.Close()
			}
		}
		spec := p.End()
		if it.Fill {
			paint.FillShape(gtx.Ops, col, clip.Outline{Path: spec}.Op())
		} else if it.SW > 0 {
			paint.FillShape(gtx.Ops, col, clip.Stroke{Path: spec, Width: it.SW * k}.Op())
		}
	}
	return D{Size: image.Pt(size, size)}
}
