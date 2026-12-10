// banner renders the README banner (docs/banner.png) with Gio's headless renderer.
// Run from the repo root:  go run ./tools/banner
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

var (
	bg   = color.NRGBA{0x12, 0x12, 0x12, 255}
	s1   = color.NRGBA{0x1b, 0x1b, 0x1a, 255}
	s2   = color.NRGBA{0x24, 0x24, 0x23, 255}
	ink  = color.NRGBA{0xf2, 0xef, 0xe9, 255}
	mut  = color.NRGBA{0x9a, 0x96, 0x8d, 255}
	acc  = color.NRGBA{0xe5, 0x09, 0x14, 255}
	sqE  = 2 / math.Pow(2, 1.5)
)

// squircle clip (PLAINspoken: radius = half height, superellipse 1.5)
func sq(ops *op.Ops, r image.Rectangle, rad int) clip.Op {
	if m := min(r.Dx(), r.Dy()) / 2; rad > m {
		rad = m
	}
	x0, y0, x1, y1, rr := float32(r.Min.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Max.Y), float32(rad)
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(x0+rr, y0))
	p.LineTo(f32.Pt(x1-rr, y0))
	corner := func(cx, cy float32, f func(s, c float32) (float32, float32)) {
		for i := 1; i <= 24; i++ {
			t := float64(i) / 24 * math.Pi / 2
			dx, dy := f(float32(math.Pow(math.Sin(t), sqE)), float32(math.Pow(math.Cos(t), sqE)))
			p.LineTo(f32.Pt(cx+dx*rr, cy+dy*rr))
		}
	}
	corner(x1-rr, y0+rr, func(s, c float32) (float32, float32) { return s, -c })
	p.LineTo(f32.Pt(x1, y1-rr))
	corner(x1-rr, y1-rr, func(s, c float32) (float32, float32) { return c, s })
	p.LineTo(f32.Pt(x0+rr, y1))
	corner(x0+rr, y1-rr, func(s, c float32) (float32, float32) { return -s, c })
	p.LineTo(f32.Pt(x0, y0+rr))
	corner(x0+rr, y0+rr, func(s, c float32) (float32, float32) { return -c, -s })
	p.Close()
	return clip.Outline{Path: p.End()}.Op()
}

func main() {
	const W, H, scale = 1280, 400, 2
	th := material.NewTheme()
	var coll []font.FontFace
	for _, f := range []struct {
		path string
		face font.Font
	}{{`C:\Windows\Fonts\segoeui.ttf`, font.Font{Typeface: "Segoe UI"}}, {`C:\Windows\Fonts\segoeuib.ttf`, font.Font{Typeface: "Segoe UI", Weight: font.Bold}}} {
		if b, err := os.ReadFile(f.path); err == nil {
			if face, err := opentype.Parse(b); err == nil {
				coll = append(coll, font.FontFace{Font: f.face, Face: face})
			}
		}
	}
	th.Face = "Segoe UI"
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(coll))

	logoBytes, err := os.ReadFile("assets/logo.png")
	if err != nil {
		panic(err)
	}
	logoImg, _ := png.Decode(bytes.NewReader(logoBytes))
	logoOp := paint.NewImageOp(logoImg)

	w, err := headless.NewWindow(W*scale, H*scale)
	if err != nil {
		panic(err)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(W*scale, H*scale)), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	paint.Fill(gtx.Ops, bg)
	dp := func(v int) int { return v * scale }

	// flat panel (no gradients, no shadows)
	panel := image.Rect(dp(28), dp(28), dp(W-28), dp(H-28))
	paint.FillShape(gtx.Ops, s1, sq(gtx.Ops, panel, dp(44)))

	label := func(gtx layout.Context, sz float32, col color.NRGBA, s string, bold bool) layout.Dimensions {
		l := material.Label(th, unit.Sp(sz), s)
		l.Color = col
		if bold {
			l.Font.Weight = font.Bold
		}
		return l.Layout(gtx)
	}
	chip := func(gtx layout.Context, s string) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Left: unit.Dp(18), Right: unit.Dp(18), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, 15, ink, s, true)
		})
		c := m.Stop()
		st := sq(gtx.Ops, image.Rectangle{Max: d.Size}, d.Size.Y/2).Push(gtx.Ops)
		paint.Fill(gtx.Ops, s2)
		c.Add(gtx.Ops)
		st.Pop()
		return layout.Dimensions{Size: image.Pt(d.Size.X+dp(10), d.Size.Y)}
	}

	// logo
	ls := dp(230)
	st := op.Offset(image.Pt(dp(92), (H*scale-ls)/2)).Push(gtx.Ops)
	sc := float32(ls) / float32(logoOp.Size().X)
	a := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
	logoOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	a.Pop()
	st.Pop()

	// text block
	st = op.Offset(image.Pt(dp(360), dp(96))).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(dp(860), dp(220)))
	layout.Flex{Axis: layout.Vertical}.Layout(g,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return label(gtx, 84, acc, "Movio", true) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(22)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return label(gtx, 24, ink, "Ad-free movies, series and anime. A light, native app for Windows and Android.", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return chip(gtx, "Windows + Android TV") }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return chip(gtx, "mpv + ExoPlayer") }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return chip(gtx, "Nuvio + Stremio sources") }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return chip(gtx, "Low memory") }))
		}),
	)
	st.Pop()
	_ = mut

	if err := w.Frame(&ops); err != nil {
		panic(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, W*scale, H*scale))
	if err := w.Screenshot(img); err != nil {
		panic(err)
	}
	os.MkdirAll("docs", 0o755)
	f, _ := os.Create("docs/banner.png")
	png.Encode(f, img)
	f.Close()
}
