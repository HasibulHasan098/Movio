package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"movio/internal/catalog"
	"movio/internal/util"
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
	fy      []row // "Picked for you" rows built from the welcome answers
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
	srcAddon             widget.Editor // the addon link field on the Sources page
	tmdbInit             bool
	pname                widget.Editor // the name field in the profile card
	pnameFor             string        // which profile the name field currently shows
	tab                  string        // the section picked in the sidebar
	srcTab               int           // Sources: 0 plugins, 1 addons, 2 priority
}

func (a *App) go_(r route) {
	if a.trailer.open {
		a.closeTrailer()
	}
	util.Dbg("go " + r.kind + " " + r.typ + " " + r.id)
	a.mu.Lock()
	if a.cur == r {
		a.mu.Unlock()
		return
	}
	if a.cur.kind != "" {
		a.stack = append(a.stack, a.cur)
	}
	a.cur = r
	a.mu.Unlock()
	a.enter(r)
}

// goRoot opens one of the main sections (logo, tabs, number keys): they are starting points, so Back history is cleared.
func (a *App) goRoot(r route) {
	a.mu.Lock()
	a.stack = nil
	if a.cur == r {
		a.mu.Unlock()
		return
	}
	a.cur = route{}
	a.mu.Unlock()
	a.go_(r)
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
