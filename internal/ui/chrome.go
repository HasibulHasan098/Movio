package ui

import (
	"gioui.org/f32"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"image/color"
	"math"
	"time"
)

func (a *App) perform(act system.Action) {
	if a.w != nil {
		a.w.Perform(act)
	}
}

// moveArea is an empty stretch of the top bar that drags the window.
func (a *App) moveArea(gtx C) D {
	if isAndroid {
		return D{Size: gtx.Constraints.Max}
	}
	sz := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	defer clip.Rect{Max: sz}.Push(gtx.Ops).Pop()
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
	return D{Size: sz}
}

// winControls draws minimize / maximize / close buttons for the borderless window.
func (a *App) winControls(gtx C, h int) D {
	if isAndroid {
		return D{}
	}
	btn := func(key, glyph string, hover color.NRGBA, act func()) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			c := a.clk(key)
			if c.Clicked(gtx) {
				act()
			}
			return c.Layout(gtx, func(gtx C) D {
				w := dp(gtx, 46)
				gtx.Constraints = layout.Exact(image.Pt(w, h))
				if c.Hovered() {
					paint.FillShape(gtx.Ops, hover, clip.Rect{Max: image.Pt(w, h)}.Op())
				}
				return layout.Center.Layout(gtx, func(gtx C) D { return a.icon(gtx, glyph, 11, cInk) })
			})
		})
	}
	max := ""
	if a.maximized {
		max = ""
	}
	return layout.Flex{}.Layout(gtx,
		btn("wmin", "", cS2, func() { a.perform(system.ActionMinimize) }),
		btn("wmax", max, cS2, func() {
			// a real maximize (WS_MAXIMIZE): snapping, Win+Up and the taskbar all know the window is maximized
			if a.maximized {
				a.perform(system.ActionUnmaximize)
			} else {
				a.perform(system.ActionMaximize)
			}
		}),
		btn("wclose", "", cAcc, func() { a.perform(system.ActionClose) }),
	)
}

// spinner draws a 12-bar activity indicator (clockwise fade) and keeps frames coming while visible.
func (a *App) spinner(gtx C, size int, col color.NRGBA) D {
	const n = 12
	t := float64(time.Now().UnixMilli()%900) / 900
	head := int(t * n)
	c := f32.Pt(float32(size)/2, float32(size)/2)
	bw, bl := float32(size)*0.09, float32(size)*0.24
	for i := 0; i < n; i++ {
		ph := float64((head-i+n)%n) / n
		al := uint8(255 - 215*ph)
		ang := float32(i) * 2 * math.Pi / n
		st := op.Affine(f32.Affine2D{}.Rotate(c, ang)).Push(gtx.Ops)
		r := image.Rect(int(c.X-bw/2), int(float32(size)*0.02), int(c.X+bw/2), int(float32(size)*0.02+bl))
		paint.FillShape(gtx.Ops, alpha(col, al), clip.UniformRRect(r, int(bw/2)).Op(gtx.Ops))
		st.Pop()
	}
	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(40 * time.Millisecond)})
	return D{Size: image.Pt(size, size)}
}

// pulse is the skeleton colour: a slow breathing between two surface tones.
func (a *App) pulse() color.NRGBA {
	a.needAnim = true
	k := (math.Sin(float64(time.Now().UnixMilli())/350) + 1) / 2
	lerp := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k) }
	return rgb(lerp(cS1.R, cS3.R), lerp(cS1.G, cS3.G), lerp(cS1.B, cS3.B))
}

// loadingBlock: centred spinner with a caption (used for page loads).
func (a *App) loadingBlock(gtx C, msg string) D {
	return layout.Center.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.spinner(gtx, dp(gtx, 44), cAcc) }),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 14, 0, 0, func(gtx C) D { return a.label(gtx, 15, cMut, msg, false, 1) })
			}))
	})
}
