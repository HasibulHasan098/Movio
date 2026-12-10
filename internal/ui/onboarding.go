package ui

import (
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"image"
	"image/color"
	"math"
	"movio/internal/catalog"
	"movio/internal/util"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The first-run welcome: a full-screen flow that asks a name, the kinds of titles and genres, optionally the countries,
// then "personalizes" Home (Picked for you rows).
const (
	obName = iota
	obTaste
	obCountry
	obWorking
	obSteps
)

type obState struct {
	step           int
	at             int64 // when the current step began (ms)
	name           widget.Editor
	csearch        widget.Editor // the country search bar
	kinds          map[string]bool
	genres         map[string]bool
	langs          map[string]bool
	focused        bool
	started        bool    // the answers were saved and the Home rows are loading
	ready          bool    // those rows are in (set under a.mu)
	loadedFY       bool    // Home's picked-for-you rows were requested this run
	cx, cy, lx, ly float32 // the smooth caret: where it is drawn, and where the editor last put it
	cInit          bool
	blinkAt        time.Time
	fw, nx         float32           // name box width (dp) and Next's red amount, both eased while typing
	tint           color.NRGBA       // Next button colour on the name step
	art            map[string]string // a backdrop for each genre tile (under a.mu)
	artStarted     bool
	list, clist    layout.List // scrolling on a phone
}

func (a *App) obActive() bool {
	return !catalog.DB.Me().Onboarded
}

// obReset forgets the previous profile's answers; the flow then starts from the active profile's own.
func (a *App) obReset() {
	a.ob.kinds, a.ob.genres, a.ob.langs = nil, nil, nil
	a.ob.step, a.ob.started, a.ob.loadedFY, a.ob.focused = obName, false, false, false
	a.ob.fw, a.ob.nx, a.ob.cInit = 0, 0, false
	a.ob.csearch.SetText("")
	a.mu.Lock()
	a.home.fy = nil
	a.ob.ready = false
	a.mu.Unlock()
	a.inv()
}

// switchProfile makes another profile active; one that has not answered the welcome questions yet sees them.
func (a *App) switchProfile(n string) {
	catalog.DB.SwitchProfile(n)
	a.obReset()
}

// addProfile creates a profile and opens it, which starts the welcome flow for it.
func (a *App) addProfile(n string) {
	n = strings.TrimSpace(n)
	if n == "" {
		return
	}
	catalog.DB.AddProfile(n)
	a.switchProfile(n)
}

func (a *App) obWho() string {
	if n := strings.TrimSpace(a.ob.name.Text()); n != "" {
		return n
	}
	return "friend"
}

func (a *App) obGo(step int) {
	a.ob.step = step
	a.ob.at = nowMs()
	a.ob.focused = false
	a.inv()
}

// obEdit reopens the questions from the genres page with the current answers already picked (Settings -> Update my taste).
func (a *App) obEdit() {
	t := catalog.DB.Me()
	likes, kinds, langs, name := t.Likes, t.Kinds, t.Langs, t.Name
	a.ob.kinds, a.ob.genres, a.ob.langs = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, k := range kinds {
		a.ob.kinds[k] = true
	}
	for _, g := range likes {
		a.ob.genres[g] = true
	}
	for _, l := range langs {
		a.ob.langs[countryLabel(l)] = true
	}
	a.ob.name.SetText(name)
	a.ob.fw, a.ob.nx, a.ob.cInit = 0, 0, false
	a.ob.csearch.SetText("")
	a.ob.started = false
	a.ob.step, a.ob.at = obTaste, nowMs()
	catalog.DB.Set(func() { catalog.DB.Pd().Onboarded = false })
	a.inv()
}

// obSkip leaves the questions: nothing is asked again, Home stays the normal catalog.
func (a *App) obSkip() {
	catalog.DB.Set(func() { catalog.DB.Pd().Onboarded, catalog.DB.Setup = true, true })
	a.inv()
}

func sortedKeys(m map[string]bool, order []string) []string {
	var out []string
	for _, k := range order {
		if m[k] {
			out = append(out, k)
		}
	}
	return out
}

// obChips lays toggle chips out left to right and wraps them onto new lines.
func (a *App) obChips(gtx C, prefix string, labels []string, sel map[string]bool, h int) D {
	maxW := gtx.Constraints.Max.X
	gap := dp(gtx, 8)
	type chip struct {
		call op.CallOp
		sz   image.Point
	}
	var rows [][]chip
	var rowW []int
	x := 0
	for _, l := range labels {
		c := a.clk(prefix + l)
		if c.Clicked(gtx) {
			if sel[l] {
				delete(sel, l)
			} else {
				sel[l] = true
			}
			a.inv()
		}
		bg, fg := cS2, cInk
		if sel[l] {
			bg = cAcc
		}
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Min = image.Point{}
		d := a.capsule(g, c, l, bg, fg, h)
		call := m.Stop()
		if len(rows) == 0 || x+d.Size.X > maxW {
			rows, rowW, x = append(rows, nil), append(rowW, 0), 0
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], chip{call, d.Size})
		x += d.Size.X + gap
		rowW[len(rowW)-1] = x - gap
	}
	// every line is centred under the headings
	y := 0
	for i, r := range rows {
		cx, rh := (maxW-rowW[i])/2, 0
		for _, c := range r {
			st := op.Offset(image.Pt(cx, y)).Push(gtx.Ops)
			c.call.Add(gtx.Ops)
			st.Pop()
			cx += c.sz.X + gap
			if c.sz.Y > rh {
				rh = c.sz.Y
			}
		}
		y += rh + gap
	}
	if len(rows) > 0 {
		y -= gap
	}
	return D{Size: image.Pt(maxW, y)}
}

// obLoadArt finds a movie backdrop for every genre, so the genre tiles show pictures instead of plain buttons.
func (a *App) obLoadArt() {
	if a.ob.artStarted {
		return
	}
	a.ob.artStarted = true
	a.mu.Lock()
	a.ob.art = map[string]string{}
	a.mu.Unlock()
	go func() {
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for _, g := range genres {
			if g == "All" {
				continue
			}
			g := g
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				items, _ := catalog.TMDBBrowse("movie", g, "", 1)
				for _, m := range items {
					if m.Background == "" {
						continue
					}
					u := strings.Replace(m.Background, "/t/p/original", "/t/p/w500", 1) // a small size: 18 tiles at once
					a.mu.Lock()
					used := false
					for _, v := range a.ob.art {
						used = used || v == u
					}
					if !used {
						a.ob.art[g] = u
					}
					a.mu.Unlock()
					if !used {
						a.inv()
						return
					}
				}
			}()
		}
		wg.Wait()
	}()
}

// obGenreTiles is the genre picker: a grid of picture tiles with the genre name on them.
func (a *App) obGenreTiles(gtx C, gl []string, sel map[string]bool) D {
	maxW := gtx.Constraints.Max.X
	gap := dp(gtx, 10)
	per := 6
	if maxW < dp(gtx, 640) {
		per = 4
	}
	if maxW < dp(gtx, 420) {
		per = 3
	}
	tw := (maxW - gap*(per-1)) / per
	th := tw * 10 / 16
	rows := (len(gl) + per - 1) / per
	a.mu.Lock()
	art := make(map[string]string, len(a.ob.art))
	for k, v := range a.ob.art {
		art[k] = v
	}
	a.mu.Unlock()
	for i, g := range gl {
		r, c := i/per, i%per
		x := c * (tw + gap)
		if r == rows-1 { // the last line is centred
			n := len(gl) - r*per
			x += (maxW - (n*tw + (n-1)*gap)) / 2
		}
		st := op.Offset(image.Pt(x, r*(th+gap))).Push(gtx.Ops)
		a.obTile(gtx, g, art[g], tw, th, sel[g])
		st.Pop()
	}
	return D{Size: image.Pt(maxW, rows*th+(rows-1)*gap)}
}

func (a *App) obTile(gtx C, g, url string, w, h int, on bool) {
	c := a.clk("ob-g-" + g)
	if c.Clicked(gtx) {
		if on {
			delete(a.ob.genres, g)
		} else {
			a.ob.genres[g] = true
		}
		a.inv()
	}
	c.Layout(gtx, func(gtx C) D {
		sz := image.Pt(w, h)
		gtx.Constraints = layout.Exact(sz)
		rad := dp(gtx, 14)
		b := 0
		if on {
			b = dp(gtx, 3)
			fillRR(gtx, cAcc, sz, rad)
		}
		in := image.Pt(w-2*b, h-2*b)
		st := op.Offset(image.Pt(b, b)).Push(gtx.Ops)
		if url != "" {
			a.cover(gtx, url, in.X, in.Y, rad-b)
		} else {
			fillRR(gtx, cS2, in, rad-b)
		}
		shade := uint8(150)
		if on {
			shade = 105
		}
		fillRR(gtx, alpha(rgb(0, 0, 0), shade), in, rad-b)
		st.Pop()
		g2 := gtx
		g2.Constraints = layout.Exact(sz)
		layout.Center.Layout(g2, func(gtx C) D { return a.label(gtx, 16, cInk, g, true, 1) })
		return D{Size: sz}
	})
}

func (a *App) obDots(gtx C) D {
	r := dp(gtx, 4)
	gap := dp(gtx, 10)
	w := obSteps*2*r + (obSteps-1)*gap
	for i := 0; i < obSteps; i++ {
		col := cS3
		if i == a.ob.step {
			col = cAcc
		} else if i < a.ob.step {
			col = cMut
		}
		st := op.Offset(image.Pt(i*(2*r+gap), 0)).Push(gtx.Ops)
		fillRR(gtx, col, image.Pt(2*r, 2*r), r)
		st.Pop()
	}
	return D{Size: image.Pt(w, 2*r)}
}

func (a *App) layoutOnboarding(gtx C) D {
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	if a.ob.kinds == nil {
		a.ob.kinds, a.ob.genres, a.ob.langs = map[string]bool{}, map[string]bool{}, map[string]bool{}
		a.ob.at = nowMs()
		nm := catalog.DB.Me().Name
		if nm == "" {
			catalog.DB.Mu.Lock()
			if p := catalog.DB.Profile; p != "Main" {
				nm = p // a profile made in Settings: start from its name
			}
			catalog.DB.Mu.Unlock()
		}
		a.ob.name.SetText(nm)
	}
	// plain dark background (no gradients): easy on the eyes
	a.obLoadArt()

	// the window stays draggable and closable
	tb := gtx
	tb.Constraints = layout.Exact(image.Pt(W, dp(gtx, 40)))
	layout.Flex{}.Layout(tb,
		layout.Flexed(1, a.moveArea),
		layout.Rigid(func(gtx C) D { return a.winControls(gtx, dp(gtx, 40)) }),
	)

	p := ease(clamp01(float32(nowMs()-a.ob.at) / 480))
	if p < 1 {
		keepAnimating(gtx)
	}
	o := op.Offset(image.Pt(0, int((1-p)*float32(dp(gtx, 26))))).Push(gtx.Ops)
	f := paint.PushOpacity(gtx.Ops, p)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(W, H))
	layout.Center.Layout(g, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = util.MinInt(W-dp(gtx, 96), dp(gtx, 860))
		if a.compact(gtx) { // a phone: use the width, keep clear of the dots, scroll when it is taller than the screen
			gtx.Constraints.Max.X = W - dp(gtx, 32)
			gtx.Constraints.Max.Y = H - dp(gtx, 96)
			if a.ob.step == obCountry {
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			}
		}
		switch a.ob.step {
		case obName:
			return a.obNameStep(gtx)
		case obTaste:
			return a.obTasteStep(gtx)
		case obCountry:
			return a.obCountryStep(gtx)
		}
		return a.obWorkingStep(gtx)
	})
	f.Pop()
	o.Pop()

	// progress dots at the bottom
	dd := gtx
	dd.Constraints = layout.Exact(image.Pt(W, H))
	layout.S.Layout(dd, func(gtx C) D { return inset(gtx, 0, 0, 0, 34, func(gtx C) D { return a.obDots(gtx) }) })
	return D{Size: image.Pt(W, H)}
}

func cen(w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Center.Layout(gtx, w)
	})
}

func (a *App) obButtons(gtx C, back int, nextLabel string, next func(), skipLabel string, skip func()) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if back < 0 {
				return D{}
			}
			c := a.clk("ob-back")
			if c.Clicked(gtx) {
				a.obGo(back)
			}
			return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.capsule(gtx, c, "Back", cS2, cInk, 52) })
		}),
		layout.Rigid(func(gtx C) D {
			if skipLabel == "" {
				return D{}
			}
			c := a.clk("ob-skip")
			if c.Clicked(gtx) {
				skip()
			}
			return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.capsule(gtx, c, skipLabel, cS2, cMut, 52) })
		}),
		layout.Rigid(func(gtx C) D {
			c := a.clk("ob-next")
			if c.Clicked(gtx) {
				next()
			}
			col := cAcc
			if a.ob.step == obName {
				col = a.ob.tint
			}
			return a.capsule(gtx, c, nextLabel, col, cInk, 52)
		}),
	)
}

// obEditor is the name field's text with a smooth caret: the editor's own caret is switched off (it is only painted
// while the editor is enabled) and a caret of our own glides to each new position, then fades in and out while idle.
func (a *App) obEditor(gtx C, e *widget.Editor) D {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0) // full width, one line high: centred in the box
	e.Alignment = text.Middle
	size := unit.Sp(26)
	rec := op.Record(gtx.Ops)
	paint.ColorOp{Color: cInk}.Add(gtx.Ops)
	textMat := rec.Stop()
	rec = op.Record(gtx.Ops)
	paint.ColorOp{Color: alpha(cAcc, 120)}.Add(gtx.Ops)
	selMat := rec.Stop()
	if e.Len() == 0 { // the hint
		g := gtx
		g.Constraints.Min = image.Point{}
		rec = op.Record(gtx.Ops)
		hd := a.labelText(g, 26, cMut, "Enter your name", false, 1)
		hint := rec.Stop()
		st := op.Offset(image.Pt((gtx.Constraints.Max.X-hd.Size.X)/2, 0)).Push(gtx.Ops)
		hint.Add(gtx.Ops)
		st.Pop()
	}
	dims := e.Layout(gtx.Disabled(), a.th.Shaper, font.Font{}, size, textMat, selMat)

	cp := e.CaretCoords() // x, and the baseline's y, relative to the editor
	szPx := float32(gtx.Sp(size))
	tx, ty := cp.X, cp.Y-szPx*0.95
	ch := int(szPx * 1.2)
	now := time.Now()
	o := &a.ob
	if !o.cInit {
		o.cx, o.cy, o.lx, o.ly, o.cInit, o.blinkAt = tx, ty, tx, ty, true, now
	}
	if tx != o.lx || ty != o.ly { // typed or moved: the caret stays solid for a moment
		o.lx, o.ly, o.blinkAt = tx, ty, now
	}
	o.cx += (tx - o.cx) * 0.3
	o.cy += (ty - o.cy) * 0.3
	if math.Abs(float64(tx-o.cx)) < 0.3 {
		o.cx = tx
	}
	if math.Abs(float64(ty-o.cy)) < 0.3 {
		o.cy = ty
	}
	if gtx.Focused(e) {
		al := float64(1)
		if dt := now.Sub(o.blinkAt).Seconds(); dt > 0.5 { // idle: a soft fade in and out
			al = 0.5 + 0.5*math.Cos(2*math.Pi*(dt-0.5)/1.1)
		}
		w := dp(gtx, 2)
		r := image.Rect(int(o.cx)-w/2, int(o.cy), int(o.cx)-w/2+w, int(o.cy)+ch)
		st := clip.Rect(r).Push(gtx.Ops)
		paint.Fill(gtx.Ops, alpha(cInk, uint8(255*al)))
		st.Pop()
		gtx.Execute(op.InvalidateCmd{At: now.Add(16 * time.Millisecond)})
	}
	return dims
}

func mixCol(a, b color.NRGBA, t float32) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func (a *App) obNameStep(gtx C) D {
	e := &a.ob.name
	e.SingleLine, e.Submit, e.MaxLen = true, true, 24
	if !a.ob.focused {
		a.ob.focused = true
		gtx.Execute(key.FocusCmd{Tag: e})
		gtx.Execute(key.SoftKeyboardCmd{Show: true})
	}
	next := func() {
		if strings.TrimSpace(e.Text()) == "" {
			a.toast("Tell me your name first, bro")
			return
		}
		catalog.DB.Set(func() { catalog.DB.Pd().Name = strings.TrimSpace(e.Text()) })
		a.obGo(obTaste)
	}
	if submitted(gtx, e) {
		next()
	}
	// smooth typing: the box eases wider as the name grows, and Next eases from grey to red once there is a name
	txt := strings.TrimSpace(e.Text())
	tw := float32(utf8.RuneCountInString(e.Text()))*17 + 190
	tw = float32(math.Max(340, math.Min(560, float64(tw))))
	var tn float32
	if txt != "" {
		tn = 1
	}
	if a.ob.fw == 0 {
		a.ob.fw = tw
	}
	a.ob.fw += (tw - a.ob.fw) * 0.22
	a.ob.nx += (tn - a.ob.nx) * 0.22
	if math.Abs(float64(tw-a.ob.fw)) > 0.4 || math.Abs(float64(tn-a.ob.nx)) > 0.01 {
		keepAnimating(gtx)
	} else {
		a.ob.fw, a.ob.nx = tw, tn
	}
	a.ob.tint = mixCol(cS3, cAcc, a.ob.nx)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		cen(func(gtx C) D { return a.label(gtx, 15, cAcc, "WELCOME TO MOVIO", true, 1) }),
		cen(func(gtx C) D {
			return inset(gtx, 0, 14, 0, 6, func(gtx C) D { return a.label(gtx, 68, cInk, "Hey Bro", true, 1) })
		}),
		cen(func(gtx C) D { return a.label(gtx, 26, cMut, "What's your name?", false, 1) }),
		cen(func(gtx C) D {
			return inset(gtx, 0, 34, 0, 30, func(gtx C) D {
				gtx.Constraints.Max.X = util.MinInt(gtx.Constraints.Max.X, int(a.ob.fw*gtx.Metric.PxPerDp))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return wrap(gtx, cS2, dp(gtx, 32), func(gtx C) D {
					return inset(gtx, 30, 0, 30, 0, func(gtx C) D {
						gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, dp(gtx, 64))
						return layout.Center.Layout(gtx, func(gtx C) D {
							return a.obEditor(gtx, e)
						})
					})
				})
			})
		}),
		cen(func(gtx C) D { return a.obButtons(gtx, -1, "Next", next, "Skip for now", a.obSkip) }),
	)
}

func (a *App) obTasteStep(gtx C) D {
	kinds := []string{"Movies", "Series", "Anime"}
	var gl []string
	for _, g := range genres {
		if g != "All" {
			gl = append(gl, g)
		}
	}
	next := func() {
		if len(a.ob.genres) == 0 {
			a.toast("Pick at least one genre, bro")
			return
		}
		a.obGo(obCountry)
	}
	body := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			cen(func(gtx C) D { return a.label(gtx, 18, cMut, "Nice to meet you, "+a.obWho()+".", false, 1) }),
			cen(func(gtx C) D {
				return inset(gtx, 0, 8, 0, 22, func(gtx C) D { return a.label(gtx, a.obTitleSize(gtx), cInk, "What do you like to watch?", true, 2) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 0, 0, 22, func(gtx C) D { return a.obChips(gtx, "ob-kind-", kinds, a.ob.kinds, 46) })
			}),
			cen(func(gtx C) D {
				t := "Choose your genres"
				if n := len(a.ob.genres); n > 0 {
					t += " (" + itoa(n) + " picked)"
				}
				return inset(gtx, 0, 4, 0, 12, func(gtx C) D { return a.label(gtx, 20, cMut, t, true, 1) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 0, 0, 30, func(gtx C) D { return a.obGenreTiles(gtx, gl, a.ob.genres) })
			}),
			cen(func(gtx C) D { return a.obButtons(gtx, obName, "Next", next, "", nil) }),
		)
	}
	if a.compact(gtx) {
		a.ob.list.Axis = layout.Vertical
		return a.ob.list.Layout(gtx, 1, func(gtx C, _ int) D { return inset(gtx, 0, 0, 0, 8, body) })
	}
	return body(gtx)
}

// obTitleSize: the big question is smaller on a phone so it fits in two lines.
func (a *App) obTitleSize(gtx C) float32 {
	if a.compact(gtx) {
		return 28
	}
	return 40
}

func (a *App) obCountryStep(gtx C) D {
	q := strings.ToLower(strings.TrimSpace(a.ob.csearch.Text()))
	var labels []string
	for _, c := range countries {
		if q == "" || strings.Contains(strings.ToLower(c.label), q) || c.code == q {
			labels = append(labels, c.label)
		}
	}
	submitted(gtx, &a.ob.csearch) // Enter in the search box is not a "next"
	next := func() { a.obStartWork() }
	hint := "Optional. Pick a few, or skip to see everything."
	if n := len(a.ob.langs); n > 0 {
		hint = itoa(n) + " picked. You can search for more."
	}
	head := []layout.FlexChild{
		cen(func(gtx C) D { return a.label(gtx, 18, cMut, "Almost there, "+a.obWho()+".", false, 1) }),
		cen(func(gtx C) D {
			return inset(gtx, 0, 8, 0, 8, func(gtx C) D {
				return a.label(gtx, a.obTitleSize(gtx), cInk, "Which countries' movies do you like?", true, 2)
			})
		}),
		cen(func(gtx C) D {
			return inset(gtx, 0, 0, 0, 14, func(gtx C) D { return a.label(gtx, 16, cMut, hint, false, 2) })
		}),
		cen(func(gtx C) D { // the search bar
			return inset(gtx, 0, 0, 0, 16, func(gtx C) D {
				gtx.Constraints.Max.X = util.MinInt(gtx.Constraints.Max.X, dp(gtx, 420))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return wrap(gtx, cS2, -1, func(gtx C) D {
					return inset(gtx, 18, 0, 18, 0, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.ico(gtx, "search", dp(gtx, 18), cMut) })
							}),
							layout.Flexed(1, func(gtx C) D {
								gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, dp(gtx, 46))
								return layout.Center.Layout(gtx, func(gtx C) D {
									gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
									e := &a.ob.csearch
									e.SingleLine, e.Submit = true, true
									s := material_editor(a, e, "Search countries")
									s.TextSize = unit.Sp(17)
									return s.Layout(gtx)
								})
							}))
					})
				})
			})
		}),
	}
	chips := func(gtx C) D {
		if len(labels) == 0 {
			return inset(gtx, 0, 10, 0, 40, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 17, cMut, "No country found", false, 1) })
			})
		}
		return a.obChips(gtx, "ob-cty-", labels, a.ob.langs, 44)
	}
	buttons := cen(func(gtx C) D {
		return a.obButtons(gtx, obTaste, "Continue", next, "Skip", func() {
			a.ob.langs = map[string]bool{}
			a.obStartWork()
		})
	})
	if a.compact(gtx) { // the countries scroll between the search bar and the buttons, which stay in reach
		head = append(head,
			layout.Flexed(1, func(gtx C) D {
				a.ob.clist.Axis = layout.Vertical
				return a.ob.clist.Layout(gtx, 1, func(gtx C, _ int) D { return chips(gtx) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 10, 0, 6, func(gtx C) D {
					return layout.Center.Layout(gtx, func(gtx C) D {
						return a.obButtons(gtx, obTaste, "Continue", next, "Skip", func() { a.ob.langs = map[string]bool{}; a.obStartWork() })
					})
				})
			}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, head...)
	}
	head = append(head, layout.Rigid(func(gtx C) D { return inset(gtx, 0, 0, 0, 32, chips) }), buttons)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, head...)
}

// obStartWork saves the answers and starts loading the Home rows while the "personalizing" screen plays.
func (a *App) obStartWork() {
	var gl []string
	for _, g := range genres {
		if g != "All" {
			gl = append(gl, g)
		}
	}
	likes := sortedKeys(a.ob.genres, gl)
	kinds := sortedKeys(a.ob.kinds, []string{"Movies", "Series", "Anime"})
	var langs []string
	for _, c := range countries {
		if a.ob.langs[c.label] {
			langs = append(langs, c.code)
		}
	}
	sort.Strings(langs)
	catalog.DB.Set(func() {
		pd := catalog.DB.Pd()
		pd.Name = strings.TrimSpace(a.ob.name.Text())
		pd.Likes, pd.Kinds, pd.Langs = likes, kinds, langs
	})
	a.mu.Lock()
	a.ob.ready = false
	a.mu.Unlock()
	a.ob.started = true
	a.ob.loadedFY = true
	a.loadForYou()
	a.obGo(obWorking)
}

func (a *App) obWorkingStep(gtx C) D {
	el := nowMs() - a.ob.at
	keepAnimating(gtx)
	a.mu.Lock()
	ready := a.ob.ready
	a.mu.Unlock()
	const minMs = 4200
	if el >= minMs && (ready || el >= 9000) {
		catalog.DB.Set(func() { catalog.DB.Pd().Onboarded, catalog.DB.Setup = true, true })
		a.toast("You're all set, " + a.obWho() + "!")
		return D{}
	}
	prog := clamp01(float32(el) / minMs)
	if prog >= 1 { // waiting for the last rows: keep the bar almost full
		prog = 0.96
	}
	t := catalog.DB.Me()
	likes, kinds, langs := t.Likes, t.Kinds, t.Langs
	var cl []string
	for _, c := range langs {
		cl = append(cl, countryLabel(c))
	}
	lines := []string{"Reading your taste in " + orWord(joinWords(likes), "movies and series")}
	if len(kinds) > 0 {
		lines = append(lines, "Matching "+strings.ToLower(joinWords(kinds))+orWord(" from "+joinWords(cl), ""))
	} else {
		lines = append(lines, "Matching titles"+orWord(" from "+joinWords(cl), ""))
	}
	lines = append(lines, "Building your Home page")
	var kids []layout.FlexChild
	kids = append(kids,
		cen(func(gtx C) D { return a.spinner(gtx, dp(gtx, 64), cAcc) }),
		cen(func(gtx C) D {
			return inset(gtx, 0, 30, 0, 6, func(gtx C) D { return a.label(gtx, 40, cInk, "Personalizing your preferences", true, 1) })
		}),
		cen(func(gtx C) D {
			return a.label(gtx, 19, cMut, "You will get the best experience, "+a.obWho()+".", false, 1)
		}),
		cen(func(gtx C) D {
			return inset(gtx, 0, 30, 0, 26, func(gtx C) D {
				w, h := util.MinInt(gtx.Constraints.Max.X, dp(gtx, 440)), dp(gtx, 6)
				fillRR(gtx, cS2, image.Pt(w, h), h/2)
				fillRR(gtx, cAcc, image.Pt(int(float32(w)*prog), h), h/2)
				return D{Size: image.Pt(w, h)}
			})
		}),
	)
	for i := range lines {
		i := i
		kids = append(kids, cen(func(gtx C) D {
			vis := clamp01(float32(el-int64(i)*1300) / 500)
			if vis <= 0 {
				return D{Size: image.Pt(0, dp(gtx, 30))}
			}
			col := cMut
			if int64(i+1)*1300 <= el {
				col = cInk
			}
			fo := paint.PushOpacity(gtx.Ops, vis)
			defer fo.Pop()
			return inset(gtx, 0, 4, 0, 4, func(gtx C) D { return a.label(gtx, 17, col, lines[i], false, 1) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func orWord(s, def string) string {
	if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "from")) == "" {
		return def
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
