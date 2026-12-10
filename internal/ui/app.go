// Package ui is the Gio user interface: the App, router, pages, player and dialogs.
package ui

import (
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"movio/internal/catalog"
	"sync"
	"sync/atomic"
	"time"
)

type App struct {
	playingAt  atomic.Int64 // unix time of the last playing tick: sync keeps running while a video plays, even in the small window
	lastSource string       // provider of the source that played last: the next episode starts on the same one
	lastLang   string
	nextWant   string
	nextLang   string // handed to the next player (set only when going to another episode)
	photoMu    sync.Mutex
	photos     map[string]string // cast and crew photo URLs found so far
	w          *app.Window
	th         *material.Theme
	hwnd       uintptr
	size       image.Point

	mu    sync.Mutex
	stack []route
	cur   route

	clicks   map[string]*Clk
	lists    map[string]*layout.List
	page     layout.List
	search   widget.Editor
	insetTop int // height of the status bar when the app draws under it (px)
	imgOps   map[string]paint.ImageOp
	imgOrder []string
	bigKeys  []string
	toastMsg string
	toastAt  int64

	home        homeState
	browse      browseState
	title       titleState
	lib         libState
	setting     settingsState
	pl          *PlayerState
	modal       modalState
	ob          obState
	maximized   bool
	trailer     trailerState
	upd         updateState
	booted      bool
	needAnim    bool
	searchOpen  bool // phone layout: the search field is open in the top bar
	focusSearch bool // a shortcut asked for the search box
	searchAt    time.Time
	searchQ     string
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
	big := catalog.IsBigImage(u)
	if big {
		// the decoded image can be evicted by the big-image cache: drop our op with it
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
		if len(a.bigKeys) > 10 {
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

func (a *App) toast(msg string) {
	a.mu.Lock()
	a.toastMsg = msg
	a.toastAt = nowMs() + 2200
	a.mu.Unlock()
	a.inv()
}
