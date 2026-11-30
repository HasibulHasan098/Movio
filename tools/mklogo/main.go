package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

func render(path string, n int) *image.RGBA {
	f, _ := os.Open(path)
	defer f.Close()
	ic, err := oksvg.ReadIconStream(f, oksvg.WarnErrorMode)
	if err != nil {
		panic(err)
	}
	ic.SetTarget(0, 0, float64(n), float64(n))
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	ic.Draw(rasterx.NewDasher(n, n, rasterx.NewScannerGV(n, n, img, img.Bounds())), 1)
	return img
}

// bbox finds the opaque content so the icon fills its square.
func bbox(img *image.RGBA) image.Rectangle {
	b := img.Bounds()
	r := image.Rectangle{Min: b.Max, Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).A > 8 {
				if x < r.Min.X {
					r.Min.X = x
				}
				if y < r.Min.Y {
					r.Min.Y = y
				}
				if x+1 > r.Max.X {
					r.Max.X = x + 1
				}
				if y+1 > r.Max.Y {
					r.Max.Y = y + 1
				}
			}
		}
	}
	return r
}

// renderTight renders the icon scaled so its content fills n×n.
func renderTight(path string, n int) *image.RGBA {
	big := render(path, 1024)
	r := bbox(big)
	side := r.Dx()
	if r.Dy() > side {
		side = r.Dy()
	}
	pad := side / 40
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	half := side/2 + pad
	src := image.Rect(cx-half, cy-half, cx+half, cy+half)
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			// box-filter downsample
			sx0 := src.Min.X + x*src.Dx()/n
			sx1 := src.Min.X + (x+1)*src.Dx()/n
			sy0 := src.Min.Y + y*src.Dy()/n
			sy1 := src.Min.Y + (y+1)*src.Dy()/n
			var rr, gg, bb, aa, cnt uint32
			for yy := sy0; yy < sy1; yy++ {
				for xx := sx0; xx < sx1; xx++ {
					if !(image.Pt(xx, yy).In(big.Bounds())) {
						cnt++
						continue
					}
					c := big.RGBAAt(xx, yy)
					rr += uint32(c.R)
					gg += uint32(c.G)
					bb += uint32(c.B)
					aa += uint32(c.A)
					cnt++
				}
			}
			if cnt > 0 {
				out.SetRGBA(x, y, color.RGBA{uint8(rr / cnt), uint8(gg / cnt), uint8(bb / cnt), uint8(aa / cnt)})
			}
		}
	}
	fmt.Println("viewBox", src.Min.X, src.Min.Y, src.Dx(), src.Dy())
	return out
}

func main() {
	src := os.Args[1]
	// 256px PNG for the in-app logo
	var b bytes.Buffer
	png.Encode(&b, renderTight(src, 256))
	os.WriteFile("assets/logo.png", b.Bytes(), 0o644)
	// multi-size ICO (PNG-compressed entries)
	sizes := []int{16, 32, 48, 64, 128, 256}
	var imgs [][]byte
	for _, s := range sizes {
		var pb bytes.Buffer
		png.Encode(&pb, renderTight(src, s))
		imgs = append(imgs, pb.Bytes())
	}
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	off := 6 + 16*len(sizes)
	for i, s := range sizes {
		w := byte(s)
		if s == 256 {
			w = 0
		}
		ico.Write([]byte{w, w, 0, 0, 1, 0, 32, 0})
		binary.Write(&ico, binary.LittleEndian, uint32(len(imgs[i])))
		binary.Write(&ico, binary.LittleEndian, uint32(off))
		off += len(imgs[i])
	}
	for _, im := range imgs {
		ico.Write(im)
	}
	os.WriteFile("assets/movio.ico", ico.Bytes(), 0o644)
}
