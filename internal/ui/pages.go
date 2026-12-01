package ui

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"image"
	"movio/internal/catalog"
	"movio/internal/util"
	"sort"
	"strings"
	"time"
)

func nowMs() int64 { return time.Now().UnixMilli() }

type route struct {
	kind    string // home browse title watch library settings
	typ     string
	id      string
	query   string
	genre   string
	year    string
	season  int
	episode int
}

type row struct {
	title string
	items []catalog.Meta
	top   bool
}

type homeState struct {
	loaded  bool
	rows    []row
	heroes  []catalog.Meta
	heroIdx int
	heroAt  time.Time
}

type browseState struct {
	year    widget.Editor
	key     string
	loading bool
	items   []catalog.Meta
}

type titleState struct {
	more    []catalog.Meta
	id      string
	meta    *catalog.Meta
	err     string
	season  int
	loading bool
}

type libState struct{}

type settingsState struct {
	addon, tmdb, profile widget.Editor
	tmdbInit             bool
}

func (a *App) go_(r route) {
	if a.trailer.open {
		a.closeTrailer()
	}
	util.Dbg("go " + r.kind + " " + r.typ + " " + r.id)
	a.mu.Lock()
	if a.cur.kind != "" {
		a.stack = append(a.stack, a.cur)
	}
	a.cur = r
	a.mu.Unlock()
	a.enter(r)
}

func (a *App) back() {
	a.closePlayer()
	a.mu.Lock()
	if n := len(a.stack); n > 0 {
		a.cur = a.stack[n-1]
		a.stack = a.stack[:n-1]
	} else {
		a.cur = route{kind: "home"}
	}
	r := a.cur
	a.mu.Unlock()
	a.enter(r)
}

func (a *App) enter(r route) {
	a.page.Position = layout.Position{}
	switch r.kind {
	case "home":
		go a.loadHome()
	case "browse":
		go a.loadBrowse(r)
	case "title":
		go a.loadTitle(r)
	case "watch":
		a.openPlayer(r)
	}
	a.inv()
}

func (a *App) loadHome() {
	a.mu.Lock()
	if a.home.loaded {
		a.mu.Unlock()
		return
	}
	a.home.loaded = true
	a.mu.Unlock()
	type job struct {
		title, typ, cat, genre string
		top                    bool
	}
	jobs := []job{
		{"Top 10 Today", "movie", "top", "", true},
		{"Trending Movies", "movie", "top", "", false},
		{"Trending Series", "series", "top", "", false},
		{"Anime & Animation", "series", "top", "Animation", false},
	}
	for _, g := range []string{"Action", "Comedy", "Horror", "Sci-Fi", "Thriller", "Romance", "Documentary", "Fantasy"} {
		jobs = append(jobs, job{g + " Movies", "movie", "top", g, false})
	}
	jobs = append(jobs, job{"Drama Series", "series", "top", "Drama", false}, job{"Crime Series", "series", "top", "Crime", false}, job{"Comedy Series", "series", "top", "Comedy", false})
	for i, j := range jobs {
		extra := map[string]string{}
		if j.genre != "" {
			extra["genre"] = j.genre
		}
		items, err := catalog.Catalog(j.typ, j.cat, extra)
		if err != nil || len(items) == 0 {
			continue
		}
		if j.top && len(items) > 10 {
			items = items[:10]
		}
		a.mu.Lock()
		a.home.rows = append(a.home.rows, row{j.title, items, j.top})
		if i == 2 { // movies + series loaded: build hero list
			var hs []catalog.Meta
			for _, r := range a.home.rows {
				if r.title == "Trending Movies" || r.title == "Trending Series" {
					for k := 0; k < len(r.items) && k < 4; k++ {
						if r.items[k].Background != "" {
							hs = append(hs, r.items[k])
						}
					}
				}
			}
			sort.SliceStable(hs, func(x, y int) bool { return hs[x].Rating > hs[y].Rating })
			if len(hs) > 7 {
				hs = hs[:7]
			}
			a.home.heroes = hs
			a.home.heroAt = time.Now()
		}
		a.mu.Unlock()
		a.inv()
	}
}

func (a *App) loadBrowse(r route) {
	key := r.typ + "|" + r.genre + "|" + r.query + "|" + r.year
	a.mu.Lock()
	if a.browse.key == key && len(a.browse.items) > 0 {
		a.mu.Unlock()
		return
	}
	a.browse.key, a.browse.loading, a.browse.items = key, true, nil
	a.mu.Unlock()
	var items []catalog.Meta
	seen := map[string]bool{}
	add := func(l []catalog.Meta) {
		for _, m := range l {
			if !seen[m.ID] {
				seen[m.ID] = true
				items = append(items, m)
			}
		}
	}
	types := []string{"movie", "series"}
	if r.typ == "movie" || r.typ == "series" {
		types = []string{r.typ}
	}
	genre := r.genre
	if r.typ == "anime" {
		types = []string{"series", "movie"}
		genre = "Animation"
	}
	for _, t := range types {
		extra := map[string]string{}
		if r.query != "" {
			extra["search"] = r.query
		} else if genre != "" {
			extra["genre"] = genre
		}
		if l, err := catalog.Catalog(t, "top", extra); err == nil {
			add(l)
		}
		if r.query == "" {
			for _, skip := range []string{"50", "100"} {
				e2 := map[string]string{"skip": skip}
				if genre != "" {
					e2["genre"] = genre
				}
				if l, err := catalog.Catalog(t, "top", e2); err == nil {
					add(l)
				}
			}
		}
	}
	if r.year != "" {
		var f []catalog.Meta
		for _, m := range items {
			if strings.HasPrefix(m.YearStr(), r.year) {
				f = append(f, m)
			}
		}
		items = f
	}
	if r.query != "" {
		q := strings.ToLower(r.query)
		sort.SliceStable(items, func(i, j int) bool {
			return relevance(items[i].Name, q) > relevance(items[j].Name, q)
		})
	}
	a.mu.Lock()
	a.browse.items = items
	a.browse.loading = false
	a.mu.Unlock()
	a.inv()
}

func relevance(name, q string) int {
	n := strings.ToLower(name)
	switch {
	case n == q:
		return 1000
	case strings.HasPrefix(n, q):
		return 800
	case strings.Contains(n, q):
		return 600
	}
	return 0
}

func (a *App) loadTitle(r route) {
	a.mu.Lock()
	if a.title.id == r.id && a.title.meta != nil {
		a.mu.Unlock()
		return
	}
	a.title = titleState{id: r.id, loading: true}
	a.mu.Unlock()
	m, err := catalog.GetMeta(r.typ, r.id)
	a.mu.Lock()
	a.title.loading = false
	if err != nil || m.Name == "" {
		a.title.err = "Couldn't load this title."
	} else {
		a.title.meta = &m
		a.title.season = 1
		if lp, ok := catalog.DB.Latest(m.ID); ok && lp.Season > 0 {
			a.title.season = lp.Season
		}
		for _, v := range m.Videos {
			if lp, ok := catalog.DB.Latest(m.ID); ok && lp.Season > 0 {
				break
			}
			if v.Season > 0 {
				a.title.season = v.Season
				break
			}
		}
	}
	a.mu.Unlock()
	a.inv()
	if err == nil && len(m.Genres) > 0 {
		if l, e := catalog.Catalog(r.typ, "top", map[string]string{"genre": m.Genres[0]}); e == nil {
			var f []catalog.Meta
			for _, x := range l {
				if x.ID != m.ID {
					f = append(f, x)
				}
			}
			a.mu.Lock()
			if a.title.id == r.id {
				a.title.more = f
			}
			a.mu.Unlock()
			a.inv()
		}
	}
}

func (a *App) layoutApp(gtx C) D {
	paint.FillShape(gtx.Ops, cBg, clip.Rect{Max: gtx.Constraints.Max}.Op())
	a.size = gtx.Constraints.Max
	if util.DbgOn {
		rc := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
		event.Op(gtx.Ops, a)
		rc.Pop()
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: a, Kinds: pointer.Press | pointer.Release | pointer.Move})
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok {
				util.Dbg(fmt.Sprintf("ptr %v %v", pe.Kind, pe.Position))
			}
		}
	}
	a.mu.Lock()
	r := a.cur
	a.mu.Unlock()

	if r.kind == "watch" {
		return a.layoutPlayer(gtx)
	}
	if a.pl != nil {
		a.closePlayer()
	}
	var body layout.Widget
	switch r.kind {
	case "browse":
		body = func(gtx C) D { return a.pageBrowse(gtx) }
	case "title":
		body = func(gtx C) D { return a.pageTitle(gtx) }
	case "library":
		body = func(gtx C) D { return a.pageLibrary(gtx) }
	case "settings":
		body = func(gtx C) D { return a.pageSettings(gtx) }
	case "legal":
		body = func(gtx C) D { return a.pageLegal(gtx) }
	default:
		body = func(gtx C) D { return a.pageHome(gtx) }
	}
	// content first (scrolls under the bar), nav on top
	body(gtx)
	a.nav(gtx, r)
	a.toastLayout(gtx)
	a.layoutUpdate(gtx)
	a.maybeTour()
	a.layoutModal(gtx)
	a.layoutTrailer(gtx)
	if a.trailer.open {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if ke, is := ev.(key.Event); is && ke.State == key.Press {
				a.closeTrailer()
			}
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: "K", Required: key.ModCtrl})
		if !ok {
			break
		}
		if ke, is := ev.(key.Event); is && ke.State == key.Press {
			gtx.Execute(key.FocusCmd{Tag: &a.search})
		}
	}
	if a.needAnim {
		a.needAnim = false
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(60 * time.Millisecond)})
	}
	return D{Size: gtx.Constraints.Max}
}

func (a *App) toastLayout(gtx C) {
	a.mu.Lock()
	msg, until := a.toastMsg, a.toastAt
	a.mu.Unlock()
	if msg == "" || nowMs() > until {
		return
	}
	op.Offset(image.Pt(0, gtx.Constraints.Max.Y-dp(gtx, 70))).Add(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	layout.Center.Layout(g, func(gtx C) D {
		return wrap(gtx, cInk, -1, func(gtx C) D {
			return inset(gtx, 18, 8, 18, 8, func(gtx C) D { return a.label(gtx, 15, cBg, msg, true, 1) })
		})
	})
}

func (a *App) nav(gtx C, r route) {
	h := dp(gtx, 60)
	w := gtx.Constraints.Max.X
	paint.FillShape(gtx.Ops, cBg, clip.Rect{Max: image.Pt(w, h)}.Op())
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	wide := w >= dp(gtx, 1000)
	badge := w >= dp(gtx, 1250)

	// Editor.Layout consumes its events, so read them first
	for {
		ev, ok := a.search.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			if q := strings.TrimSpace(a.search.Text()); q != "" {
				go a.submitSearch(q)
			}
		case widget.ChangeEvent:
			a.searchAt = time.Now().Add(450 * time.Millisecond)
			a.searchQ = strings.TrimSpace(a.search.Text())
		}
	}
	brand := func(gtx C) D {
		return inset(gtx, 16, 0, 0, 0, func(gtx C) D {
			return a.clk("brand").Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return logo(gtx, dp(gtx, 40)) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 8, 0, 8, 0, func(gtx C) D { return a.label(gtx, 22, cAcc, "Movio", true, 1) })
					}))
			})
		})
	}
	tabs := func(gtx C) D {
		list := []struct{ k, label, typ string }{{"home", "Home", ""}, {"browse", "Movies", "movie"}, {"browse", "Series", "series"}, {"browse", "Anime", "anime"}, {"library", "My List", ""}}
		var kids []layout.FlexChild
		for _, t := range list {
			t := t
			on := r.kind == t.k && (t.k != "browse" || (r.typ == t.typ && r.query == ""))
			kids = append(kids, layout.Rigid(func(gtx C) D {
				col, bg := cMut, alpha(cS2, 0)
				if on {
					col, bg = cInk, cS2
				}
				return inset(gtx, 0, 0, 4, 0, func(gtx C) D { return a.capsule(gtx, a.clk("tab"+t.label), t.label, bg, col, 32) })
			}))
		}
		return layout.Flex{}.Layout(gtx, kids...)
	}
	right := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				if !badge {
					return D{}
				}
				return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
					return wrap(gtx, cS2, -1, func(gtx C) D {
						return inset(gtx, 12, 0, 12, 0, func(gtx C) D {
							gtx.Constraints.Min.Y = dp(gtx, 30)
							return layout.Center.Layout(gtx, func(gtx C) D { return a.label(gtx, 12, cOk, "AD-FREE", true, 1) })
						})
					})
				})
			}),
			layout.Rigid(func(gtx C) D {
				sw := dp(gtx, 250)
				if !wide {
					sw = dp(gtx, 190)
				}
				gtx.Constraints.Max.X, gtx.Constraints.Min.X = sw, sw
				clear := a.clk("searchclear")
				if clear.Clicked(gtx) {
					a.search.SetText("")
					a.searchQ = ""
					a.searchAt = time.Time{}
				}
				return wrap(gtx, cS1, dp(gtx, 17), func(gtx C) D {
					gtx.Constraints.Min.Y = dp(gtx, 34)
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							ic := a.clk("searchico")
							if ic.Clicked(gtx) {
								gtx.Execute(key.FocusCmd{Tag: &a.search})
							}
							return ic.Layout(gtx, func(gtx C) D {
								return layout.Center.Layout(gtx, func(gtx C) D {
									return inset(gtx, 12, 0, 6, 0, func(gtx C) D { return a.icon(gtx, "", 14, cMut) })
								})
							})
						}),
						layout.Flexed(1, func(gtx C) D {
							// the editor fills the whole slot so a click anywhere in the field focuses it
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							gtx.Constraints.Min.Y = dp(gtx, 34)
							return layout.Inset{Left: unit.Dp(8), Top: unit.Dp(7)}.Layout(gtx, func(gtx C) D {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return material_editor(a, &a.search, "Search titles…").Layout(gtx)
							})
						}),
						layout.Rigid(func(gtx C) D {
							if a.search.Text() == "" {
								return D{Size: image.Pt(dp(gtx, 10), 1)}
							}
							return a.iconBtn(gtx, clear, "close", 12, cMut, 30)
						}))
				})
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 4, 0, 6, 0, func(gtx C) D { return a.iconBtn(gtx, a.clk("settings"), "gear", 20, cMut, 36) })
			}),
			layout.Rigid(func(gtx C) D { return a.winControls(gtx, h) }),
		)
	}
	layout.Flex{Alignment: layout.Middle}.Layout(g,
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, brand) }),
		layout.Rigid(func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D { return inset(gtx, 14, 0, 0, 0, tabs) })
		}),
		layout.Flexed(1, a.moveArea),
		layout.Rigid(func(gtx C) D { return layout.Center.Layout(gtx, right) }),
	)

	if a.clk("brand").Clicked(gtx) {
		a.go_(route{kind: "home"})
	}
	for _, t := range []struct{ label, k, typ string }{{"Home", "home", ""}, {"Movies", "browse", "movie"}, {"Series", "browse", "series"}, {"Anime", "browse", "anime"}, {"My List", "library", ""}} {
		if a.clk("tab" + t.label).Clicked(gtx) {
			a.go_(route{kind: t.k, typ: t.typ})
		}
	}
	if a.clk("settings").Clicked(gtx) {
		a.go_(route{kind: "settings"})
	}
	if len(a.searchQ) > 2 && !a.searchAt.IsZero() {
		if time.Now().After(a.searchAt) {
			q := a.searchQ
			a.searchAt = time.Time{}
			a.openSearch(q)
		} else {
			gtx.Execute(op.InvalidateCmd{At: a.searchAt})
		}
	}
}

// submitSearch: Enter on an exact title opens it directly, otherwise show results.
func (a *App) submitSearch(q string) {
	var all []catalog.Meta
	for _, t := range []string{"movie", "series"} {
		all = append(all, catalog.Search(t, q)...)
	}
	best, score := catalog.Meta{}, 0
	for _, m := range all {
		if sc := relevance(m.Name, strings.ToLower(q)); sc > score {
			best, score = m, sc
		}
	}
	a.searchAt = time.Time{}
	if score >= 800 && best.ID != "" {
		a.go_(route{kind: "title", typ: best.Type, id: best.ID})
		return
	}
	a.openSearch(q)
}

func (a *App) card(gtx C, m catalog.Meta, key string, w int) D {
	return a.cardX(gtx, m, key, w, cardOpt{})
}

func (a *App) cardX(gtx C, m catalog.Meta, key string, w int, o cardOpt) D {
	pw := dp(gtx, w)
	ph := pw * 3 / 2
	c := a.clk(key)
	rm := a.clk(key + "-x")
	if o.remove != nil && rm.Clicked(gtx) {
		o.remove()
	}
	d := c.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				d := a.cover(gtx, catalog.PosterURL(m.ID, m.Poster), pw, ph, dp(gtx, 14))
				if m.Rating != "" {
					st := op.Offset(image.Pt(dp(gtx, 8), ph-dp(gtx, 30))).Push(gtx.Ops)
					wrap(gtx, cGold, -1, func(gtx C) D {
						return inset(gtx, 8, 2, 8, 2, func(gtx C) D { return a.label(gtx, 12, rgb(0, 0, 0), m.Rating, true, 1) })
					})
					st.Pop()
				}
				if o.pg > 0 {
					bw := int(float64(pw) * o.pg / 100)
					paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, ph-dp(gtx, 4)), Max: image.Pt(bw, ph)}.Op())
				}
				return d
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = pw
				return inset(gtx, 0, 6, 0, 0, func(gtx C) D { return a.label(gtx, 14, cInk, m.Name, false, 1) })
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = pw
				sub := m.YearStr()
				if o.sub != "" {
					sub = o.sub
				}
				return a.label(gtx, 12, cMut, sub, false, 1)
			}),
		)
	})
	if o.remove != nil {
		st := op.Offset(image.Pt(pw-dp(gtx, 32), dp(gtx, 8))).Push(gtx.Ops)
		rm.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(dp(gtx, 24), dp(gtx, 24)))
			return wrap(gtx, alpha(rgb(0, 0, 0), 190), -1, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(dp(gtx, 24), dp(gtx, 24)))
				return layout.Center.Layout(gtx, func(gtx C) D { return a.icon(gtx, "", 12, cInk) })
			})
		})
		st.Pop()
	}
	if c.Clicked(gtx) {
		if o.watch != nil {
			a.go_(*o.watch)
		} else {
			a.go_(route{kind: "title", typ: m.Type, id: m.ID})
		}
	}
	return d
}

func (a *App) rowView(gtx C, id, title string, items []catalog.Meta, top bool) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 24, 18, 0, 8, func(gtx C) D { return a.label(gtx, 20, cInk, title, true, 1) })
		}),
		layout.Rigid(func(gtx C) D {
			l := a.list("row-"+id, layout.Horizontal)
			prev, next := a.clk("rowl-"+id), a.clk("rowr-"+id)
			if prev.Clicked(gtx) {
				l.ScrollBy(-4)
			}
			if next.Clicked(gtx) {
				l.ScrollBy(4)
			}
			d := layout.Inset{Left: 24}.Layout(gtx, func(gtx C) D {
				return l.Layout(gtx, len(items), func(gtx C, i int) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
						if top {
							return layout.Flex{Alignment: layout.End}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									return a.label(gtx, 72, cS3, fmt.Sprint(i+1), true, 1)
								}),
								layout.Rigid(func(gtx C) D { return a.card(gtx, items[i], fmt.Sprintf("c-%s-%d", id, i), catalog.DB.CardWidth()) }))
						}
						return a.card(gtx, items[i], fmt.Sprintf("c-%s-%d", id, i), catalog.DB.CardWidth())
					})
				})
			})
			// scroll arrows, vertically centred on the posters
			bs := dp(gtx, 44)
			y := (d.Size.Y - bs) / 2
			arrow := func(c *Clk, ic string, x int) {
				st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
				g := gtx
				g.Constraints = layout.Exact(image.Pt(bs, bs))
				c.Layout(g, func(gtx C) D {
					fillRR(gtx, alpha(rgb(0, 0, 0), 230), image.Pt(bs, bs), bs/2)
					return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, ic, dp(gtx, 20), cInk) })
				})
				st.Pop()
			}
			if l.Position.First > 0 || l.Position.Offset > 0 {
				arrow(prev, "arrowLeft", dp(gtx, 8))
			}
			if l.Position.BeforeEnd {
				arrow(next, "arrowRight", gtx.Constraints.Max.X-bs-dp(gtx, 8))
			}
			return d
		}),
	)
}

func (a *App) pageHome(gtx C) D {
	a.mu.Lock()
	rows := append([]row(nil), a.home.rows...)
	heroes := append([]catalog.Meta(nil), a.home.heroes...)
	idx := a.home.heroIdx
	if len(heroes) > 1 && time.Since(a.home.heroAt) > 8*time.Second {
		a.home.heroIdx = (a.home.heroIdx + 1) % len(heroes)
		a.home.heroAt = time.Now()
		idx = a.home.heroIdx
	}
	a.mu.Unlock()
	if len(heroes) > 1 {
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(time.Second)})
	}
	for i := range heroes {
		if a.clk(fmt.Sprint("hp", i)).Clicked(gtx) {
			a.mu.Lock()
			a.home.heroIdx, a.home.heroAt = i, time.Now()
			a.mu.Unlock()
			idx = i
		}
	}
	cont := catalog.DB.Continue()
	wl := mini2meta(catalog.DB.Watchlist())
	n := 1 + len(rows)
	if len(rows) == 0 {
		n += 3 // skeleton rows while the first catalogs load
	}
	if len(wl) > 0 {
		n++
	}
	if len(cont) > 0 {
		n++
	}
	a.page.Axis = layout.Vertical
	return a.page.Layout(gtx, n, func(gtx C, i int) D {
		if i == 0 {
			return a.hero(gtx, heroes, idx)
		}
		i--
		if len(cont) > 0 {
			if i == 0 {
				var ms []catalog.Meta
				for _, p := range cont {
					ms = append(ms, catalog.Meta{ID: p.Mini.ID, Type: p.Mini.Type, Name: p.Mini.Name, Year: p.Mini.Year, Rating: p.Mini.Rating})
				}
				return a.rowView(gtx, "cont", "Continue Watching", ms, false)
			}
			i--
		}
		if len(wl) > 0 {
			if i == 0 {
				return a.rowView(gtx, "wl", "My Watchlist", wl, false)
			}
			i--
		}
		if len(rows) == 0 {
			return a.skeletonRow(gtx, i)
		}
		return a.rowView(gtx, fmt.Sprint(i), rows[i].title, rows[i].items, rows[i].top)
	})
}

func (a *App) hero(gtx C, heroes []catalog.Meta, idx int) D {
	w := gtx.Constraints.Max.X
	h := a.size.Y * 62 / 100
	if h < dp(gtx, 380) {
		h = dp(gtx, 380)
	}
	if len(heroes) == 0 {
		fillRR(gtx, a.pulse(), image.Pt(w, h), 0)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		a.loadingBlock(g, "Loading your picks…")
		return D{Size: image.Pt(w, h+dp(gtx, 10))}
	}
	m := heroes[idx%len(heroes)]
	if len(heroes) > 1 { // warm the next backdrop so rotation never flashes
		nx := heroes[(idx+1)%len(heroes)]
		a.imgOp(catalog.BackdropURL(nx.ID, nx.Background))
	}
	a.cover(gtx, catalog.BackdropURL(m.ID, m.Background), w, h, 0)
	paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 125), clip.Rect{Max: image.Pt(w, h)}.Op())
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: 24, Bottom: 116}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 560)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if m.Logo != "" {
						if _, ok := a.imgOp(m.Logo); ok {
							return inset(gtx, 0, 0, 0, 4, func(gtx C) D { return a.fit(gtx, m.Logo, dp(gtx, 420), dp(gtx, 120)) })
						}
					}
					return a.label(gtx, 40, cInk, m.Name, true, 2)
				}),
				layout.Rigid(func(gtx C) D {
					meta := strings.Join(util.FilterEmpty(m.YearStr(), map[string]string{"movie": "Movie", "series": "Series"}[m.Type], strings.Join(firstN(m.Genres, 3), " · ")), "  ·  ")
					return inset(gtx, 0, 6, 0, 6, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								if m.Rating == "" {
									return D{}
								}
								return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
									return wrap(gtx, cGold, -1, func(gtx C) D {
										return inset(gtx, 8, 1, 8, 1, func(gtx C) D { return a.label(gtx, 13, rgb(0, 0, 0), "IMDb "+m.Rating, true, 1) })
									})
								})
							}),
							layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cMut, meta, false, 1) }))
					})
				}),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 0, 14, func(gtx C) D { return a.label(gtx, 15, rgb(0xdd, 0xd9, 0xd0), m.Description, false, 3) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
								return a.capsuleI(gtx, a.clk("heroplay"), "play", "Play", cInk, cBg, 44)
							})
						}),
						layout.Rigid(func(gtx C) D { return a.capsuleI(gtx, a.clk("herodet"), "info", "Details", alpha(cS3, 230), cInk, 44) }))
				}),
			)
		})
	})
	// poster picker (like Netflix: the box art tells you which title it is; hover shows the name)
	layout.Inset{Left: 24, Bottom: 14}.Layout(g, func(gtx C) D {
		return layout.SW.Layout(gtx, func(gtx C) D {
			var kids []layout.FlexChild
			for i := range heroes {
				i := i
				kids = append(kids, layout.Rigid(func(gtx C) D {
					on := i == idx%len(heroes)
					return inset(gtx, 0, 0, 8, 0, func(gtx C) D {
						c := a.clk(fmt.Sprint("hp", i))
						tw, th := dp(gtx, 46), dp(gtx, 69)
						if on {
							tw, th = dp(gtx, 56), dp(gtx, 84)
						}
						d := c.Layout(gtx, func(gtx C) D {
							d := a.cover(gtx, catalog.PosterURL(heroes[i].ID, heroes[i].Poster), tw, th, dp(gtx, 9))
							if !on {
								paint.FillShape(gtx.Ops, alpha(cBg, 130), sqClip(gtx.Ops, image.Rectangle{Max: d.Size}, dp(gtx, 9)))
							}
							return d
						})
						a.tip(gtx, c, heroes[i].Name, tw)
						return d
					})
				}))
			}
			return layout.Flex{Alignment: layout.End}.Layout(gtx, kids...)
		})
	})
	if a.clk("heroplay").Clicked(gtx) {
		a.go_(route{kind: "watch", typ: m.Type, id: m.ID})
	}
	if a.clk("herodet").Clicked(gtx) {
		a.go_(route{kind: "title", typ: m.Type, id: m.ID})
	}
	return D{Size: image.Pt(w, h+dp(gtx, 6))}
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// skeletonRow: breathing placeholder cards shown while a catalog row loads.
func (a *App) skeletonRow(gtx C, i int) D {
	cw := catalog.DB.CardWidth()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 24, 18, 0, 8, func(gtx C) D {
				sz := image.Pt(dp(gtx, 170+30*(i%2)), dp(gtx, 20))
				fillRR(gtx, a.pulse(), sz, dp(gtx, 10))
				return D{Size: sz}
			})
		}),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 24, 0, 0, 0, func(gtx C) D {
				var kids []layout.FlexChild
				for k := 0; k < 9; k++ {
					kids = append(kids, layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 0, 10, 0, func(gtx C) D {
							sz := image.Pt(dp(gtx, cw), dp(gtx, cw)*3/2)
							fillRR(gtx, a.pulse(), sz, dp(gtx, 14))
							return D{Size: sz}
						})
					}))
				}
				return layout.Flex{}.Layout(gtx, kids...)
			})
		}))
}

// openSearch shows results; typing again while already on results replaces them (no history spam).
func (a *App) openSearch(q string) {
	a.mu.Lock()
	cur := a.cur
	a.mu.Unlock()
	r := route{kind: "browse", typ: "all", query: q}
	if cur.kind == "browse" && cur.query != "" {
		a.mu.Lock()
		a.cur = r
		a.mu.Unlock()
		a.enter(r)
		return
	}
	a.go_(r)
}
