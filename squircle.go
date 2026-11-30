package main

// PLAINspoken curvature: radius = half height, corners follow a superellipse with CSS exponent 1.5
// (|x|^n + |y|^n = 1 with n = 2^1.5), i.e. continuous curvature instead of a circular arc.

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
)

const sqSteps = 22

var sqExp = 2 / math.Pow(2, 1.5) // 2/n

// sqClip returns a clip shape for a rectangle with superellipse-rounded corners.
func sqClip(ops *op.Ops, r image.Rectangle, rad int) clip.Op {
	if rad <= 0 {
		return clip.Rect(r).Op()
	}
	maxR := minInt(r.Dx(), r.Dy()) / 2
	if rad > maxR {
		rad = maxR
	}
	x0, y0, x1, y1 := float32(r.Min.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Max.Y)
	rr := float32(rad)
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(x0+rr, y0))
	p.LineTo(f32.Pt(x1-rr, y0))
	corner := func(cx, cy float32, f func(s, c float64) (float32, float32)) {
		for i := 1; i <= sqSteps; i++ {
			t := float64(i) / sqSteps * math.Pi / 2
			s, c := math.Pow(math.Sin(t), sqExp), math.Pow(math.Cos(t), sqExp)
			dx, dy := f(s, c)
			p.LineTo(f32.Pt(cx+dx*rr, cy+dy*rr))
		}
	}
	// top-right
	corner(x1-rr, y0+rr, func(s, c float64) (float32, float32) { return float32(s), -float32(c) })
	p.LineTo(f32.Pt(x1, y1-rr))
	// bottom-right
	corner(x1-rr, y1-rr, func(s, c float64) (float32, float32) { return float32(c), float32(s) })
	p.LineTo(f32.Pt(x0+rr, y1))
	// bottom-left
	corner(x0+rr, y1-rr, func(s, c float64) (float32, float32) { return -float32(s), float32(c) })
	p.LineTo(f32.Pt(x0, y0+rr))
	// top-left
	corner(x0+rr, y0+rr, func(s, c float64) (float32, float32) { return -float32(c), -float32(s) })
	p.Close()
	return clip.Outline{Path: p.End()}.Op()
}
