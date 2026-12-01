package ui

// Colour emoji. The text engine only draws single-colour glyphs, so on one-line labels every emoji is cut out of
// the text and drawn as a small colour picture (Twemoji, downloaded once and cached like every other image).

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"image/color"
)

const emojiBase = "https://cdn.jsdelivr.net/gh/jdecked/twemoji@latest/assets/72x72/"

type emojiSeg struct {
	text string // plain text, or
	emo  string // the picture's file name (empty for text)
}

func isEmojiRune(r rune) bool {
	return r >= 0x1F300 && r <= 0x1FAFF || r >= 0x2600 && r <= 0x27BF || r == 0x2B50 || r == 0x2B55 || r == 0x231A || r == 0x231B || r == 0x23E9 || r == 0x23F0 || r == 0x23F3
}

func isRegional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

func hasEmoji(s string) bool {
	for _, r := range s {
		if r >= 0x231A && (isEmojiRune(r) || isRegional(r)) {
			return true
		}
	}
	return false
}

// splitEmoji cuts a string into plain-text runs and emoji (with their modifiers and joined sequences).
func splitEmoji(s string) []emojiSeg {
	rs := []rune(s)
	var out []emojiSeg
	var txt []rune
	flush := func() {
		if len(txt) > 0 {
			out = append(out, emojiSeg{text: string(txt)})
			txt = nil
		}
	}
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case isRegional(r) && i+1 < len(rs) && isRegional(rs[i+1]):
			flush()
			out = append(out, emojiSeg{emo: fmt.Sprintf("%x-%x", r, rs[i+1])})
			i++
		case isEmojiRune(r):
			flush()
			cps := []rune{r}
			for i+1 < len(rs) {
				n := rs[i+1]
				if n == 0xFE0F || n >= 0x1F3FB && n <= 0x1F3FF {
					if n != 0xFE0F {
						cps = append(cps, n)
					}
					i++
				} else if n == 0x200D && i+2 < len(rs) && isEmojiRune(rs[i+2]) {
					cps = append(cps, n, rs[i+2])
					i += 2
				} else {
					break
				}
			}
			var parts []string
			for _, c := range cps {
				parts = append(parts, fmt.Sprintf("%x", c))
			}
			out = append(out, emojiSeg{emo: strings.Join(parts, "-")})
		case r == 0xFE0F || r == 0x200D:
			// stray selectors are dropped
		default:
			txt = append(txt, r)
		}
	}
	flush()
	return out
}

func (a *App) emojiPic(gtx C, name string, px int) D {
	if o, ok := a.imgOp(emojiBase + name + ".png"); ok {
		is := o.Size()
		if is.X > 0 {
			sc := float32(px) / float32(is.X)
			st := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
			o.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			st.Pop()
		}
	}
	return D{Size: image.Pt(px, px)}
}

// emojiLabel lays out a one-line label that contains emoji: text runs and colour pictures side by side.
func (a *App) emojiLabel(gtx C, sz float32, col color.NRGBA, s string, bold bool) D {
	segs := splitEmoji(s)
	last := -1
	for i, sg := range segs {
		if sg.emo == "" {
			last = i
		}
	}
	px := gtx.Sp(unit.Sp(sz * 1.25))
	var kids []layout.FlexChild
	for i, sg := range segs {
		sg, i := sg, i
		if sg.emo != "" {
			kids = append(kids, layout.Rigid(func(gtx C) D {
				return layout.Inset{Right: unit.Dp(2)}.Layout(gtx, func(gtx C) D { return a.emojiPic(gtx, sg.emo, px) })
			}))
			continue
		}
		w := func(gtx C) D { return a.labelText(gtx, sz, col, sg.text, bold, 1) }
		if i == last {
			kids = append(kids, layout.Flexed(1, w)) // the last text run truncates with an ellipsis
		} else {
			kids = append(kids, layout.Rigid(w))
		}
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
}
