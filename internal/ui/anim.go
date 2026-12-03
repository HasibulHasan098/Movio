package ui

import (
	"gioui.org/op"
	"gioui.org/op/paint"
	"image"
	"image/color"
	"time"
)

// Small, shared animation helpers: everything on screen eases in instead of popping.
var uiAnim = struct {
	pageKey string
	pageAt  int64
	reveal  map[string]int64
	fade    map[string]int64
}{reveal: map[string]int64{}, fade: map[string]int64{}}

func clamp01(x float32) float32 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func keepAnimating(gtx C) { gtx.Execute(op.InvalidateCmd{}) }

// reveal returns an eased 0..1 that starts the first time a key is asked for and lasts dur.
func reveal(gtx C, key string, dur time.Duration) float32 {
	now := nowMs()
	st, ok := uiAnim.reveal[key]
	if !ok {
		if len(uiAnim.reveal) > 200 {
			uiAnim.reveal = map[string]int64{}
		}
		st = now
		uiAnim.reveal[key] = st
	}
	p := clamp01(float32(now-st) / float32(dur.Milliseconds()))
	if p < 1 {
		keepAnimating(gtx)
	}
	return ease(p)
}

// imgFade is the opacity of a picture that has just arrived: it fades in over 320 ms the first time it is drawn.
func imgFade(gtx C, url string) float32 {
	now := nowMs()
	st, ok := uiAnim.fade[url]
	if !ok {
		if len(uiAnim.fade) > 1500 {
			uiAnim.fade = map[string]int64{}
		}
		st = now
		uiAnim.fade[url] = st
	}
	p := clamp01(float32(now-st) / 320)
	if p < 1 {
		keepAnimating(gtx)
	}
	return ease(p)
}

// staged fades a block up into place; i is its position in the sequence (each one starts a little after the last).
func staged(gtx C, p float32, i int, w func(C) D) D {
	q := clamp01((p - float32(i)*0.13) / 0.55)
	if q >= 1 {
		return w(gtx)
	}
	o := op.Offset(image.Pt(0, int((1-q)*float32(dp(gtx, 22))))).Push(gtx.Ops)
	f := paint.PushOpacity(gtx.Ops, q)
	d := w(gtx)
	f.Pop()
	o.Pop()
	return d
}

func mixc(a, b color.NRGBA, t float32) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

// Glow is a hover amount that eases between 0 and 1 (about 150 ms) instead of switching.
func (c *Clk) Glow(gtx C) float32 {
	now := time.Now()
	dt := float32(now.Sub(c.at).Seconds())
	if c.at.IsZero() || dt > 0.1 {
		dt = 0.016
	}
	c.at = now
	var tgt float32
	if c.Hovered() {
		tgt = 1
	}
	step := dt / 0.15
	if c.h < tgt {
		c.h = min(tgt, c.h+step)
	} else {
		c.h = max(tgt, c.h-step)
	}
	if c.h != tgt {
		keepAnimating(gtx)
	}
	return c.h
}
