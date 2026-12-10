package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"movio/internal/catalog"
	"movio/internal/track"
	"time"
)

// handleKeys is the keyboard layer for every page except the player (which has its own keys).
func (a *App) handleKeys(gtx C, r route) {
	if a.trailer.open || gtx.Focused(&a.search) { // typing, or the trailer owns the keyboard
		return
	}
	a.mu.Lock()
	modal := a.modal.kind
	a.mu.Unlock()
	fs := []event.Filter{
		key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameDeleteBackward}, key.Filter{Name: key.NameBack},
		key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow},
		key.Filter{Name: "/", Optional: key.ModShift}, key.Filter{Name: ","},
		key.Filter{Name: "1"}, key.Filter{Name: "2"}, key.Filter{Name: "3"}, key.Filter{Name: "4"}, key.Filter{Name: "5"},
		key.Filter{Name: "L"}, key.Filter{Name: "T"}, key.Filter{Name: "P"}, key.Filter{Name: key.NameReturn},
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, is := ev.(key.Event)
		if !is || ke.State != key.Press {
			continue
		}
		if modal != "" { // a dialog is open: Esc closes it, nothing else reaches the page
			if ke.Name == key.NameEscape && modal != "tour" {
				a.closeModal()
			}
			continue
		}
		a.keyAction(r, ke)
	}
}

func (a *App) keyAction(r route, ke key.Event) {
	switch ke.Name {
	case key.NameEscape, key.NameDeleteBackward:
		a.goBack()
	case key.NameBack: // the phone's back gesture: one page back, and leave the app from the first page
		a.mu.Lock()
		n := len(a.stack)
		a.mu.Unlock()
		if n > 0 {
			a.goBack()
		} else {
			a.perform(system.ActionClose)
		}
	case key.NameLeftArrow:
		if ke.Modifiers.Contain(key.ModAlt) {
			a.goBack()
		} else if r.kind == "home" {
			a.stepHero(-1)
		}
	case key.NameRightArrow:
		if r.kind == "home" {
			a.stepHero(1)
		}
	case "/":
		if ke.Modifiers.Contain(key.ModShift) {
			a.mu.Lock()
			a.modal = modalState{kind: "keys"}
			a.mu.Unlock()
			a.inv()
		} else {
			a.focusSearch = true
			a.inv()
		}
	case ",":
		a.go_(route{kind: "settings"})
	case "1":
		a.goRoot(route{kind: "home"})
	case "2":
		a.goRoot(route{kind: "browse", typ: "movie"})
	case "3":
		a.goRoot(route{kind: "browse", typ: "series"})
	case "4":
		a.goRoot(route{kind: "browse", typ: "anime"})
	case "5":
		a.goRoot(route{kind: "library"})
	case "L", "T", "P", key.NameReturn:
		if r.kind != "title" {
			return
		}
		a.mu.Lock()
		m := a.title.meta
		a.mu.Unlock()
		if m == nil {
			return
		}
		switch ke.Name {
		case "L":
			added := catalog.DB.ToggleList(m.Mini())
			track.ListChanged(m.Mini(), added)
			if added {
				a.toast("Added to My List")
			} else {
				a.toast("Removed from My List")
			}
		case "T":
			if yt := m.TrailerID(); yt != "" {
				a.openTrailer(yt, m.Name)
			}
		default:
			rt := route{kind: "watch", typ: m.Type, id: m.ID}
			if m.Type == "series" {
				rt.season, rt.episode = a.nextEpisode(*m)
			}
			a.go_(rt)
		}
	}
}

// goBack goes to the previous page (nothing happens on the first page).
func (a *App) goBack() {
	a.mu.Lock()
	n := len(a.stack)
	a.mu.Unlock()
	if n > 0 {
		a.back()
	}
}

func (a *App) stepHero(d int) {
	a.mu.Lock()
	n := len(a.home.heroes)
	if n > 1 {
		a.home.heroIdx = (a.home.heroIdx + d + n) % n
		a.home.heroAt = time.Now()
	}
	a.mu.Unlock()
	a.inv()
}
