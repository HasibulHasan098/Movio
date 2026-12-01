package ui

import (
	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
)

func affineScale(s float32) f32.Affine2D { return f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)) }

func material_editor(a *App, e *widget.Editor, hint string) material.EditorStyle {
	e.SingleLine = true
	e.Submit = true
	s := material.Editor(a.th, e, hint)
	s.TextSize = unit.Sp(14)
	s.Color = cInk
	s.HintColor = cMut
	s.SelectionColor = alpha(cAcc, 120)
	return s
}

// field draws a text-field capsule.
func (a *App) field(gtx C, e *widget.Editor, hint string, h int) D {
	return wrap(gtx, cS2, dp(gtx, h/2), func(gtx C) D {
		return inset(gtx, 16, 0, 16, 0, func(gtx C) D {
			gtx.Constraints.Min.Y = dp(gtx, h)
			return layout.W.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D { return material_editor(a, e, hint).Layout(gtx) })
			})
		})
	})
}

func (a *App) pageHeader(gtx C, title string) D {
	return inset(gtx, 24, 76, 24, 12, func(gtx C) D { return a.label(gtx, 32, cInk, title, true, 1) })
}

func (a *App) sectionTitle(gtx C, t string) D {
	return inset(gtx, 24, 22, 24, 10, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { // short accent bar before every section heading
				fillRR(gtx, cAcc, image.Pt(dp(gtx, 4), dp(gtx, 20)), dp(gtx, 2))
				return D{Size: image.Pt(dp(gtx, 14), dp(gtx, 20))}
			}),
			layout.Rigid(func(gtx C) D { return a.label(gtx, 21, cInk, t, true, 1) }))
	})
}

func (a *App) chips(gtx C, prefix string, labels []string, cur string, onPick func(string)) D {
	var kids []layout.Widget
	for _, l := range labels {
		l := l
		kids = append(kids, func(gtx C) D {
			bg, fg := cS2, cInk
			if l == cur {
				bg, fg = cInk, cBg
			}
			c := a.clk(prefix + l)
			if c.Clicked(gtx) {
				onPick(l)
			}
			return inset(gtx, 0, 0, 6, 0, func(gtx C) D { return a.capsule(gtx, c, l, bg, fg, 36) })
		})
	}
	return inset(gtx, 24, 0, 24, 10, func(gtx C) D {
		return a.list("chips-"+prefix, layout.Horizontal).Layout(gtx, len(kids), func(gtx C, i int) D { return kids[i](gtx) })
	})
}

func submitted(gtx C, e *widget.Editor) bool {
	got := false
	for {
		ev, ok := e.Update(gtx)
		if !ok {
			break
		}
		if _, sub := ev.(widget.SubmitEvent); sub {
			got = true
		}
	}
	return got
}
