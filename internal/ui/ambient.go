package ui

// Ambient light: a soft glow in the banner artwork's own colour spreads out around the banner card,
// so the page seems lit by the picture (like Apple TV and Netflix's TV banners).

import (
	"image"
	"image/color"
	"movio/internal/catalog"
	"sync"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

var (
	ambMu    sync.Mutex
	ambCache = map[string]color.NRGBA{}
)

// ambientColor averages the artwork into one lively colour (cached per image).
func (a *App) ambientColor(u string) (color.NRGBA, bool) {
	ambMu.Lock()
	if c, ok := ambCache[u]; ok {
		ambMu.Unlock()
		return c, true
	}
	ambMu.Unlock()
	img := catalog.Image(u, a.inv)
	if img == nil {
		return color.NRGBA{}, false
	}
	b := img.Bounds()
	var r, g, bl, n float64
	for y := 0; y < 14; y++ {
		for x := 0; x < 24; x++ {
			px := b.Min.X + (x*2+1)*b.Dx()/48
			py := b.Min.Y + (y*2+1)*b.Dy()/28
			cr, cg, cb, _ := img.At(px, py).RGBA()
			r += float64(cr >> 8)
			g += float64(cg >> 8)
			bl += float64(cb >> 8)
			n++
		}
	}
	r, g, bl = r/n, g/n, bl/n
	// push the colour away from grey so the glow reads as a tint, and keep it bright enough to show on black
	mean := (r + g + bl) / 3
	lift := func(v float64) uint8 {
		v = mean + (v-mean)*2.6
		if v < 40 {
			v = 40
		}
		if v > 255 {
			v = 255
		}
		return uint8(v)
	}
	c := color.NRGBA{lift(r), lift(g), lift(bl), 255}
	// dark artwork would give an invisible glow: scale up so the brightest channel is lively
	if mx := maxU8(c.R, maxU8(c.G, c.B)); mx < 170 {
		k := 170 / float64(mx)
		c = color.NRGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), 255}
	}
	ambMu.Lock()
	ambCache[u] = c
	ambMu.Unlock()
	return c, true
}

func maxU8(a, b uint8) uint8 {
	if a > b {
		return a
	}
	return b
}

var (
	ambCur, ambTgt color.NRGBA
	ambReady       bool
)

// ambientGlow picks the colour the page wash should fade to (the banner artwork's colour).
func (a *App) ambientGlow(gtx C, u string, w, h, rad int) {
	if col, ok := a.ambientColor(u); ok {
		ambTgt = col
		if !ambReady {
			ambCur, ambReady = col, true
		}
	}
}

// ambientWash paints the lighting behind the whole page: the artwork's colour glows from the top and
// from both sides and fades into the dark background, so the banner seems to light the screen.
func (a *App) ambientWash(gtx C) {
	if !ambReady {
		return
	}
	step := func(c, t uint8) uint8 { // ease toward the new colour when the banner changes
		d := int(t) - int(c)
		if d == 0 {
			return c
		}
		a.needAnim = true
		if d > 0 && d < 3 || d < 0 && d > -3 {
			return t
		}
		return uint8(int(c) + d/6)
	}
	ambCur = color.NRGBA{step(ambCur.R, ambTgt.R), step(ambCur.G, ambTgt.G), step(ambCur.B, ambTgt.B), 255}
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	c := ambCur
	grad := func(rect image.Rectangle, p1, p2 image.Point, a1, a2 uint8) {
		stack := clip.Rect(rect).Push(gtx.Ops)
		paint.LinearGradientOp{
			Stop1:  f32.Pt(float32(p1.X), float32(p1.Y)),
			Stop2:  f32.Pt(float32(p2.X), float32(p2.Y)),
			Color1: alpha(c, a1),
			Color2: alpha(c, a2),
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		stack.Pop()
	}
	// one tall, soft fall-off from the top; a second, fainter layer reaches further down
	grad(image.Rect(0, 0, W, H*7/10), image.Pt(0, 0), image.Pt(0, H*7/10), 105, 0)
	grad(image.Rect(0, 0, W, H*4/10), image.Pt(0, 0), image.Pt(0, H*4/10), 45, 0)
}
