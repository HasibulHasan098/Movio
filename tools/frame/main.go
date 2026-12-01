// frame puts a raw screenshot into a rounded "app window" on a flat backdrop, for the README.
// Usage:  go run ./tools/frame in.png out.png
package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
)

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	src, err := png.Decode(f)
	f.Close()
	if err != nil {
		panic(err)
	}
	const pad, rad = 56, 18
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w+2*pad, h+2*pad))
	draw.Draw(out, out.Bounds(), &image.Uniform{color.NRGBA{0x1d, 0x1d, 0x1b, 255}}, image.Point{}, draw.Src)
	// window outline (1px lighter edge) then the screenshot with antialiased rounded corners
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := cover(x, y, w, h, rad)
			if a <= 0 {
				continue
			}
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			bgc := out.NRGBAAt(x+pad, y+pad)
			out.SetNRGBA(x+pad, y+pad, mix(bgc, c, a))
		}
	}
	o, _ := os.Create(os.Args[2])
	defer o.Close()
	png.Encode(o, out)
}

// cover returns 0..1 coverage of pixel (x,y) inside a w*h rounded rectangle.
func cover(x, y, w, h, r int) float64 {
	fx, fy := float64(x)+0.5, float64(y)+0.5
	cx := math.Min(math.Max(fx, float64(r)), float64(w-r))
	cy := math.Min(math.Max(fy, float64(r)), float64(h-r))
	d := math.Hypot(fx-cx, fy-cy)
	v := float64(r) - d + 0.5
	return math.Max(0, math.Min(1, v))
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}
