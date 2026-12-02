// frame puts a raw screenshot into a rounded "app window" on a flat backdrop, for the README.
// Usage:  go run ./tools/frame in.png out.png
package main

import (
	"image"
	"image/color"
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
	const pad, rad = 72, 18
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w+2*pad, h+2*pad))
	texture(out)
	shadow(out, pad, pad, w, h, rad)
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

// texture paints the backdrop: a deep charcoal with a soft red glow in one corner, a fine dot grid and film grain.
func texture(img *image.NRGBA) {
	b := img.Bounds()
	W, H := float64(b.Dx()), float64(b.Dy())
	rng := uint32(2463534242)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			fx, fy := float64(x)/W, float64(y)/H
			v := 22 + 10*(1-fy) - 6*math.Abs(fx-0.5) // lighter at the top, darker at the sides
			r, g, bl := v, v, v+1
			d := math.Hypot(fx-0.08, fy-0.05) // warm glow top-left
			if d < 0.6 {
				k := (0.6 - d) / 0.6
				r += 26 * k * k
				g += 4 * k * k
			}
			d = math.Hypot(fx-0.95, fy-0.98) // cool glow bottom-right
			if d < 0.55 {
				k := (0.55 - d) / 0.55
				bl += 14 * k * k
			}
			if x%24 == 0 && y%24 == 0 { // dot grid
				r, g, bl = r+16, g+16, bl+16
			}
			rng ^= rng << 13
			rng ^= rng >> 17
			rng ^= rng << 5
			n := float64(rng%7) - 3 // grain
			img.SetNRGBA(x, y, color.NRGBA{clamp(r + n), clamp(g + n), clamp(bl + n), 255})
		}
	}
}

func clamp(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// shadow darkens the area around the window so it floats above the texture.
func shadow(img *image.NRGBA, ox, oy, w, h, r int) {
	const blur = 38
	for y := oy - blur; y < oy+h+blur+24; y++ {
		for x := ox - blur; x < ox+w+blur; x++ {
			if !(image.Point{x, y}.In(img.Bounds())) {
				continue
			}
			// distance outside the (offset) window rectangle
			dx := math.Max(math.Max(float64(ox-x), float64(x-(ox+w))), 0)
			dy := math.Max(math.Max(float64(oy+18-y), float64(y-(oy+18+h))), 0)
			d := math.Hypot(dx, dy)
			if d >= blur {
				continue
			}
			t := 1 - d/blur
			c := img.NRGBAAt(x, y)
			a := 0.55 * t * t
			img.SetNRGBA(x, y, color.NRGBA{uint8(float64(c.R) * (1 - a)), uint8(float64(c.G) * (1 - a)), uint8(float64(c.B) * (1 - a)), 255})
		}
	}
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
