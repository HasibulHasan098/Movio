package ui

// Ambient light: a soft glow in the banner artwork's own colour spreads out around the banner card,
// so the page seems lit by the picture (like Apple TV and Netflix's TV banners).

import (
	"image"
	"image/color"
	"movio/internal/catalog"
	"sync"

	"gioui.org/op"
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
		v = mean + (v-mean)*1.6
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

// ambientGlow paints the glow around a card of size (w,h) whose top-left corner is the current origin.
func (a *App) ambientGlow(gtx C, u string, w, h, rad int) {
	col, ok := a.ambientColor(u)
	if !ok {
		return
	}
	const steps = 14
	reach := dp(gtx, 34)
	for k := steps; k >= 1; k-- {
		e := reach * k / steps
		al := uint8(3 + (steps-k)/5)
		st := op.Offset(image.Pt(-e, -e)).Push(gtx.Ops)
		fillRR(gtx, alpha(col, al), image.Pt(w+2*e, h+2*e), rad+e)
		st.Pop()
	}
}
