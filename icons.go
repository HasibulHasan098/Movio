package main

// The web app's own icons (euth-icons.js glyphs + icon-tree-animate shapes), rendered as vectors.
// Data is generated at build time by jsrc/icons.mjs into assets/icons.json.

import (
	_ "embed"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

//go:embed assets/icons.json
var iconsJSON []byte

type iconItem struct {
	D    string  `json:"d"`
	Fill bool    `json:"fill"`
	SW   float32 `json:"sw"`
	segs []seg
}

type iconDef struct {
	VB    float32    `json:"vb"`
	Items []iconItem `json:"items"`
}

type seg struct {
	op byte // M L C Z
	p  [3]f32.Point
}

var (
	iconOnce sync.Once
	iconSet  map[string]*iconDef
)

func loadIcons() {
	iconOnce.Do(func() {
		iconSet = map[string]*iconDef{}
		json.Unmarshal(iconsJSON, &iconSet)
		for _, d := range iconSet {
			for i := range d.Items {
				d.Items[i].segs = parseSVGPath(d.Items[i].D)
			}
		}
	})
}

// legacy Segoe glyph -> web icon name (so old call sites pick up the web icons)
var glyphIcon = map[string]string{
	"": "play", "": "pause", "": "skipPrev", "": "skipNext",
	"": "volumeHigh", "": "volumeMute", "": "fullscreen", "": "fullscreenExit",
	"": "back", "": "settings", "": "close", "": "check", "": "unlock", "": "lock",
	"": "external", "": "info", "": "audio", "": "subtitles",
}

func hasIcon(name string) bool { loadIcons(); _, ok := iconSet[name]; return ok }

// ico draws a web icon at size px.
func (a *App) ico(gtx C, name string, size int, col color.NRGBA) D {
	loadIcons()
	def := iconSet[name]
	if def == nil {
		return D{Size: image.Pt(size, size)}
	}
	k := float32(size) / def.VB
	for _, it := range def.Items {
		var p clip.Path
		p.Begin(gtx.Ops)
		for _, s := range it.segs {
			switch s.op {
			case 'M':
				p.MoveTo(s.p[0].Mul(k))
			case 'L':
				p.LineTo(s.p[0].Mul(k))
			case 'C':
				p.CubeTo(s.p[0].Mul(k), s.p[1].Mul(k), s.p[2].Mul(k))
			case 'Z':
				p.Close()
			}
		}
		spec := p.End()
		if it.Fill {
			paint.FillShape(gtx.Ops, col, clip.Outline{Path: spec}.Op())
		} else if it.SW > 0 {
			paint.FillShape(gtx.Ops, col, clip.Stroke{Path: spec, Width: it.SW * k}.Op())
		}
	}
	return D{Size: image.Pt(size, size)}
}

var _ layout.Dimensions

// ---------- SVG path parser (M L H V C S Q A Z, absolute + relative) ----------

func parseSVGPath(d string) []seg {
	var out []seg
	var cur, start, lastC f32.Point
	var cmd byte
	i := 0
	num := func() (float32, bool) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\n' || d[i] == '\t') {
			i++
		}
		j := i
		if j < len(d) && (d[j] == '-' || d[j] == '+') {
			j++
		}
		dot := false
		for j < len(d) && (unicode.IsDigit(rune(d[j])) || (d[j] == '.' && !dot)) {
			if d[j] == '.' {
				dot = true
			}
			j++
		}
		if j < len(d) && (d[j] == 'e' || d[j] == 'E') {
			j++
			if j < len(d) && (d[j] == '-' || d[j] == '+') {
				j++
			}
			for j < len(d) && unicode.IsDigit(rune(d[j])) {
				j++
			}
		}
		if j == i {
			return 0, false
		}
		f, err := strconv.ParseFloat(d[i:j], 32)
		i = j
		return float32(f), err == nil
	}
	flag := func() float32 {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		if i < len(d) {
			v := float32(d[i] - '0')
			i++
			return v
		}
		return 0
	}
	pt := func(rel bool) (f32.Point, bool) {
		x, ok1 := num()
		y, ok2 := num()
		if !ok1 || !ok2 {
			return f32.Point{}, false
		}
		if rel {
			x += cur.X
			y += cur.Y
		}
		return f32.Pt(x, y), true
	}
	for i < len(d) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\n') {
			i++
		}
		if i >= len(d) {
			break
		}
		if unicode.IsLetter(rune(d[i])) && d[i] != 'e' && d[i] != 'E' {
			cmd = d[i]
			i++
			if cmd == 'Z' || cmd == 'z' {
				out = append(out, seg{op: 'Z'})
				cur = start
				continue
			}
		}
		rel := cmd >= 'a'
		switch cmd {
		case 'M', 'm':
			p, ok := pt(rel)
			if !ok {
				return out
			}
			out = append(out, seg{op: 'M', p: [3]f32.Point{p}})
			cur, start = p, p
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L', 'l':
			p, ok := pt(rel)
			if !ok {
				return out
			}
			out = append(out, seg{op: 'L', p: [3]f32.Point{p}})
			cur = p
		case 'H', 'h':
			x, ok := num()
			if !ok {
				return out
			}
			if rel {
				x += cur.X
			}
			cur = f32.Pt(x, cur.Y)
			out = append(out, seg{op: 'L', p: [3]f32.Point{cur}})
		case 'V', 'v':
			y, ok := num()
			if !ok {
				return out
			}
			if rel {
				y += cur.Y
			}
			cur = f32.Pt(cur.X, y)
			out = append(out, seg{op: 'L', p: [3]f32.Point{cur}})
		case 'C', 'c':
			c1, ok1 := pt(rel)
			c2, ok2 := pt(rel)
			e, ok3 := pt(rel)
			if !ok1 || !ok2 || !ok3 {
				return out
			}
			out = append(out, seg{op: 'C', p: [3]f32.Point{c1, c2, e}})
			lastC, cur = c2, e
		case 'S', 's':
			c2, ok1 := pt(rel)
			e, ok2 := pt(rel)
			if !ok1 || !ok2 {
				return out
			}
			c1 := f32.Pt(2*cur.X-lastC.X, 2*cur.Y-lastC.Y)
			out = append(out, seg{op: 'C', p: [3]f32.Point{c1, c2, e}})
			lastC, cur = c2, e
		case 'Q', 'q':
			q, ok1 := pt(rel)
			e, ok2 := pt(rel)
			if !ok1 || !ok2 {
				return out
			}
			c1 := f32.Pt(cur.X+2*(q.X-cur.X)/3, cur.Y+2*(q.Y-cur.Y)/3)
			c2 := f32.Pt(e.X+2*(q.X-e.X)/3, e.Y+2*(q.Y-e.Y)/3)
			out = append(out, seg{op: 'C', p: [3]f32.Point{c1, c2, e}})
			cur = e
		case 'A', 'a':
			rx, _ := num()
			ry, _ := num()
			rot, _ := num()
			la := flag()
			sw := flag()
			e, ok := pt(rel)
			if !ok {
				return out
			}
			out = append(out, arcToCubics(cur, rx, ry, rot, la != 0, sw != 0, e)...)
			cur = e
		default:
			return out
		}
	}
	return out
}

// arcToCubics converts an SVG elliptical arc to cubic Béziers.
func arcToCubics(p0 f32.Point, rx, ry, rotDeg float32, large, sweep bool, p1 f32.Point) []seg {
	if rx == 0 || ry == 0 || (p0 == p1) {
		return []seg{{op: 'L', p: [3]f32.Point{p1}}}
	}
	rx, ry = float32(math.Abs(float64(rx))), float32(math.Abs(float64(ry)))
	phi := float64(rotDeg) * math.Pi / 180
	cp, sp := math.Cos(phi), math.Sin(phi)
	dx, dy := float64(p0.X-p1.X)/2, float64(p0.Y-p1.Y)/2
	x1p, y1p := cp*dx+sp*dy, -sp*dx+cp*dy
	r1, r2 := float64(rx), float64(ry)
	lam := (x1p*x1p)/(r1*r1) + (y1p*y1p)/(r2*r2)
	if lam > 1 {
		s := math.Sqrt(lam)
		r1, r2 = r1*s, r2*s
	}
	num := r1*r1*r2*r2 - r1*r1*y1p*y1p - r2*r2*x1p*x1p
	den := r1*r1*y1p*y1p + r2*r2*x1p*x1p
	co := 0.0
	if den != 0 && num > 0 {
		co = math.Sqrt(num / den)
	}
	if large == sweep {
		co = -co
	}
	cxp, cyp := co*r1*y1p/r2, -co*r2*x1p/r1
	cx := cp*cxp - sp*cyp + float64(p0.X+p1.X)/2
	cy := sp*cxp + cp*cyp + float64(p0.Y+p1.Y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	th1 := ang(1, 0, (x1p-cxp)/r1, (y1p-cyp)/r2)
	dth := ang((x1p-cxp)/r1, (y1p-cyp)/r2, (-x1p-cxp)/r1, (-y1p-cyp)/r2)
	if !sweep && dth > 0 {
		dth -= 2 * math.Pi
	} else if sweep && dth < 0 {
		dth += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dth) / (math.Pi / 2)))
	if n < 1 {
		n = 1
	}
	step := dth / float64(n)
	t := 4.0 / 3.0 * math.Tan(step/4)
	var out []seg
	a := th1
	for k := 0; k < n; k++ {
		c1, s1 := math.Cos(a), math.Sin(a)
		c2, s2 := math.Cos(a+step), math.Sin(a+step)
		pt := func(x, y float64) f32.Point {
			return f32.Pt(float32(cp*r1*x-sp*r2*y+cx), float32(sp*r1*x+cp*r2*y+cy))
		}
		q1 := pt(c1-t*s1, s1+t*c1)
		q2 := pt(c2+t*s2, s2-t*c2)
		e := pt(c2, s2)
		if k == n-1 {
			e = p1
		}
		out = append(out, seg{op: 'C', p: [3]f32.Point{q1, q2, e}})
		a += step
	}
	return out
}

var _ = strings.TrimSpace
