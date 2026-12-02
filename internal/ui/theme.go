package ui

import (
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget/material"
	"image/color"
	"os"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

// PLAINspoken palette (flat, no gradients/shadows) on a Netflix dark base.
var (
	cBg   = rgb(0x0a, 0x0a, 0x0a) // the streaming site's near-black (oklch 14.5%, neutral)
	cS1   = rgb(0x17, 0x17, 0x17)
	cS2   = rgb(0x26, 0x26, 0x26)
	cS3   = rgb(0x40, 0x40, 0x40)
	cInk  = rgb(0xff, 0xff, 0xff)
	cMut  = rgb(0xa3, 0xa3, 0xa3) // neutral grey
	cAcc  = rgb(0xe5, 0x09, 0x14) // Netflix red
	cGold = rgb(0xf5, 0xc5, 0x18)
	cOk   = rgb(0x46, 0xd3, 0x69) // "match" green
)

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 255} }

func alpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

var iconFace = font.Font{Typeface: "Segoe MDL2 Assets"}

func newTheme() *material.Theme {
	th := material.NewTheme()
	var coll []font.FontFace
	load := func(path string, f font.Font) {
		b, err := os.ReadFile(path)
		if err != nil {
			return
		}
		face, err := opentype.Parse(b)
		if err != nil {
			return
		}
		coll = append(coll, font.FontFace{Font: f, Face: face})
	}
	load(`C:\Windows\Fonts\segoeui.ttf`, font.Font{Typeface: "Segoe UI"})
	load(`C:\Windows\Fonts\segoeuib.ttf`, font.Font{Typeface: "Segoe UI", Weight: font.Bold})
	load(`C:\Windows\Fonts\segmdl2.ttf`, iconFace)
	if len(coll) < 2 {
		coll = append(coll, gofont.Collection()...)
		th.Face = ""
	} else {
		th.Face = "Segoe UI"
	}
	baseColl = coll
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(coll))
	th.Palette = material.Palette{Fg: cInk, Bg: cBg, ContrastBg: cAcc, ContrastFg: cInk}
	return th
}
