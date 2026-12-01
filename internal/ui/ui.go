package ui

import (
	"bytes"
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"image/color"
	"image/png"
	"movio/assets"
	"movio/internal/catalog"
	"movio/internal/sources"
	"os"
	"strings"
	"sync"
	"time"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

// PLAINspoken palette (flat, no gradients/shadows) on a Netflix dark base.
var (
	cBg   = rgb(0x12, 0x12, 0x12)
	cS1   = rgb(0x1b, 0x1b, 0x1a)
	cS2   = rgb(0x24, 0x24, 0x23)
	cS3   = rgb(0x2e, 0x2e, 0x2c)
	cInk  = rgb(0xf2, 0xef, 0xe9)
	cMut  = rgb(0x9a, 0x96, 0x8d)
	cAcc  = rgb(0xe5, 0x09, 0x14)
	cGold = rgb(0xff, 0x9f, 0x0a)
	cOk   = rgb(0x32, 0xd7, 0x4b)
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

type App struct {
	w    *app.Window
	th   *material.Theme
	hwnd uintptr
	size image.Point

	mu    sync.Mutex
	stack []route
	cur   route

	clicks   map[string]*Clk
	lists    map[string]*layout.List
	page     layout.List
	search   widget.Editor
	imgOps   map[string]paint.ImageOp
	imgOrder []string
	bigKeys  []string
	toastMsg string
	toastAt  int64

	home      homeState
	browse    browseState
	title     titleState
	lib       libState
	setting   settingsState
	pl        *PlayerState
	modal     modalState
	maximized bool
	trailer   trailerState
	upd       updateState
	booted    bool
	needAnim  bool
	searchAt  time.Time
	searchQ   string
}

// Clk wraps widget.Clickable so a click is never lost: Clickable.Layout consumes
// click events, which broke "Layout first, Clicked afterwards" code paths.
type Clk struct {
	widget.Clickable
	n int
}

func (c *Clk) drain(gtx C) {
	for {
		if _, ok := c.Clickable.Update(gtx); !ok {
			break
		}
		c.n++
	}
}

func (c *Clk) Layout(gtx C, w layout.Widget) D {
	c.drain(gtx)
	return c.Clickable.Layout(gtx, w)
}

func (c *Clk) Clicked(gtx C) bool {
	c.drain(gtx)
	if c.n > 0 {
		c.n--
		return true
	}
	return false
}

func (a *App) clk(k string) *Clk {
	if c, ok := a.clicks[k]; ok {
		return c
	}
	c := new(Clk)
	a.clicks[k] = c
	return c
}

func (a *App) list(k string, axis layout.Axis) *layout.List {
	if l, ok := a.lists[k]; ok {
		return l
	}
	l := &layout.List{Axis: axis}
	a.lists[k] = l
	return l
}

func (a *App) imgOp(u string) (paint.ImageOp, bool) {
	big := strings.Contains(u, "/background/large/")
	if big {
		// the decoded image can be evicted by the 4-image cache: drop our op with it
		if catalog.Image(u, a.inv) == nil {
			delete(a.imgOps, u)
			return paint.ImageOp{}, false
		}
	}
	if op, ok := a.imgOps[u]; ok {
		return op, true
	}
	img := catalog.Image(u, a.inv)
	if img == nil {
		return paint.ImageOp{}, false
	}
	if big {
		a.bigKeys = append(a.bigKeys, u)
		if len(a.bigKeys) > 4 {
			delete(a.imgOps, a.bigKeys[0])
			a.bigKeys = a.bigKeys[1:]
		}
	}
	o := paint.NewImageOp(img)
	a.imgOps[u] = o
	a.imgOrder = append(a.imgOrder, u)
	if len(a.imgOrder) > 150 { // evict the oldest quarter, never the whole cache (that flickered)
		for _, k := range a.imgOrder[:40] {
			delete(a.imgOps, k)
		}
		a.imgOrder = a.imgOrder[40:]
	}
	return o, true
}

func dp(gtx C, v int) int { return gtx.Dp(unit.Dp(v)) }

func fillRR(gtx C, col color.NRGBA, sz image.Point, r int) {
	defer sqClip(gtx.Ops, image.Rectangle{Max: sz}, r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
}

// wrap draws bg behind w. r<0 means capsule (half height).
func wrap(gtx C, bg color.NRGBA, r int, w layout.Widget) D {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	rr := r
	if r < 0 {
		rr = d.Size.Y / 2
	}
	fillRR(gtx, bg, d.Size, rr)
	call.Add(gtx.Ops)
	return d
}

func (a *App) label(gtx C, sz float32, col color.NRGBA, s string, bold bool, lines int) D {
	s = cleanText(s)
	a.ensureFonts(s)
	l := material.Label(a.th, unit.Sp(sz), s)
	l.Color = col
	if bold {
		l.Font.Weight = font.Bold
	}
	l.MaxLines = lines
	l.Truncator = "…"
	return l.Layout(gtx)
}

func (a *App) icon(gtx C, glyph string, sz float32, col color.NRGBA) D {
	name := glyph
	if n, ok := glyphIcon[glyph]; ok {
		name = n
	}
	if hasIcon(name) {
		return a.ico(gtx, name, int(float32(gtx.Metric.PxPerSp)*sz*1.05), col)
	}
	l := material.Label(a.th, unit.Sp(sz), glyph)
	l.Font = iconFace
	l.Color = col
	return l.Layout(gtx)
}

func inset(gtx C, l, t, r, b int, w layout.Widget) D {
	return layout.Inset{Left: unit.Dp(l), Top: unit.Dp(t), Right: unit.Dp(r), Bottom: unit.Dp(b)}.Layout(gtx, w)
}

// capsule is a 32dp (or custom) tall pill button.
func (a *App) capsule(gtx C, c *Clk, label string, bg, fg color.NRGBA, h int) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = dp(gtx, h)
		return wrap(gtx, bg, -1, func(gtx C) D {
			return layout.Inset{Left: unit.Dp(float32(h) * 0.5), Right: unit.Dp(float32(h) * 0.5)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 15, fg, label, true, 1) })
			})
		})
	})
}

func (a *App) iconBtn(gtx C, c *Clk, glyph string, sz float32, col color.NRGBA, box int) D {
	return c.Layout(gtx, func(gtx C) D {
		s := dp(gtx, box)
		gtx.Constraints = layout.Exact(image.Pt(s, s))
		return layout.Center.Layout(gtx, func(gtx C) D { return a.icon(gtx, glyph, sz, col) })
	})
}

// capsuleI is a capsule button with an inline icon + label (PLAINspoken: icons paired with text).
func (a *App) capsuleI(gtx C, c *Clk, ic, label string, bg, fg color.NRGBA, h int) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = dp(gtx, h)
		return wrap(gtx, bg, -1, func(gtx C) D {
			return layout.Inset{Left: unit.Dp(float32(h) * 0.42), Right: unit.Dp(float32(h) * 0.5)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.ico(gtx, ic, dp(gtx, h*5/9), fg) }),
						layout.Rigid(func(gtx C) D {
							if label == "" {
								return D{}
							}
							return inset(gtx, 7, 0, 0, 0, func(gtx C) D { return a.label(gtx, 15, fg, label, true, 1) })
						}))
				})
			})
		})
	})
}

// capsuleCount is a filter chip with a trailing count.
func (a *App) capsuleCount(gtx C, c *Clk, label, count string, bg, fg color.NRGBA, h int) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = dp(gtx, h)
		return wrap(gtx, bg, -1, func(gtx C) D {
			return layout.Inset{Left: unit.Dp(float32(h) * 0.5), Right: unit.Dp(float32(h) * 0.5)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 14, fg, label, true, 1) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 6, 0, 0, 0, func(gtx C) D { return a.label(gtx, 12, alpha(fg, 170), count, false, 1) })
						}))
				})
			})
		})
	})
}

// tip draws a small hover label above the pointer's widget (call right after the widget).
func (a *App) tip(gtx C, c *Clk, text string, w int) {
	if !c.Hovered() {
		return
	}
	st := op.Offset(image.Pt(w/2-dp(gtx, 4*len(text)/2+12), -dp(gtx, 34))).Push(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	wrap(g, cInk, -1, func(gtx C) D {
		return inset(gtx, 10, 4, 10, 4, func(gtx C) D { return a.label(gtx, 12, cBg, text, true, 1) })
	})
	st.Pop()
}

// cover draws an image scaled to cover w×h (pixels) with rounded corners.
func (a *App) cover(gtx C, url string, w, h, r int) D {
	sz := image.Pt(w, h)
	defer sqClip(gtx.Ops, image.Rectangle{Max: sz}, r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, a.pulse())
	if o, ok := a.imgOp(url); ok {
		is := o.Size()
		if is.X > 0 && is.Y > 0 {
			sx, sy := float32(w)/float32(is.X), float32(h)/float32(is.Y)
			s := sx
			if sy > s {
				s = sy
			}
			ox := (float32(is.X)*s - float32(w)) / 2
			oy := (float32(is.Y)*s - float32(h)) * 0.35
			tr := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(-ox, -oy))
			st := op.Affine(tr).Push(gtx.Ops)
			o.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			st.Pop()
		}
	}
	return D{Size: sz}
}

func (a *App) toast(msg string) {
	a.mu.Lock()
	a.toastMsg = msg
	a.toastAt = nowMs() + 2200
	a.mu.Unlock()
	a.inv()
}

var logoPNG = assets.LogoPNG

var logoOp paint.ImageOp

var logoOK bool

// logo draws the Movio fox mark at s×s px.
func logo(gtx C, s int) D {
	if !logoOK {
		if img, err := png.Decode(bytes.NewReader(logoPNG)); err == nil {
			logoOp = paint.NewImageOp(img)
			logoOK = true
		}
	}
	if logoOK {
		sc := float32(s) / float32(logoOp.Size().X)
		st := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
		logoOp.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		st.Pop()
	}
	return D{Size: image.Pt(s, s)}
}

// cleanText drops emoji/pictographs the UI font can't draw (same as the web player's plain()).
func cleanText(s string) string {
	for _, r := range s {
		if r >= 0x2190 || r == 0xFE0F || r == 0x200D {
			return sources.Plain(s)
		}
	}
	return s
}
