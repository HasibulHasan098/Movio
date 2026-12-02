package ui

import (
	"fmt"
	"movio/internal/catalog"
	"movio/internal/winapi"
	"time"
)

// ExtSub is a subtitle from the OpenSubtitles Stremio addon.
type ExtSub struct {
	Lang string `json:"lang"`
	URL  string `json:"url"`
	ID   string `json:"id"`
}

const subAddon = "https://opensubtitles-v3.strem.io"

func (a *App) loadExtSubs(pl *PlayerState) {
	var r struct {
		Subtitles []ExtSub `json:"subtitles"`
	}
	if err := catalog.GetJSON(fmt.Sprintf("%s/subtitles/%s/%s.json", subAddon, pl.r.typ, pl.stremioID()), &r, 10*time.Minute); err != nil {
		return
	}
	if len(r.Subtitles) > 80 {
		r.Subtitles = r.Subtitles[:80]
	}
	pl.mu.Lock()
	pl.extSubs = r.Subtitles
	pl.mu.Unlock()
	a.inv()
}

func setTopmost(hwnd uintptr, on bool) {
	var after uintptr
	if on {
		after = ^uintptr(0) // HWND_TOPMOST (-1)
	} else {
		after = ^uintptr(1) // HWND_NOTOPMOST (-2)
	}
	winapi.PSetWindowPos.Call(hwnd, after, 0, 0, 0, 0, 0x0003)
}

// togglePip turns the player into a small always-on-top window (picture-in-picture) and back.
func (a *App) togglePip(pl *PlayerState) {
	pl.pip = !pl.pip
	if pl.pip {
		if pl.full {
			a.toggleFull(pl)
		}
		pl.mu.Lock()
		pl.panel = ""
		pl.mu.Unlock()
		winapi.SetPip(a.hwnd, true, 560, 360)
	} else {
		winapi.SetPip(a.hwnd, false, 0, 0)
	}
}

func (a *App) togglePanel(pl *PlayerState, name string) {
	pl.mu.Lock()
	if pl.panel == name {
		pl.panel = ""
	} else {
		pl.panel = name
	}
	pl.mu.Unlock()
}

func (a *App) sleepTick(pl *PlayerState) {
	p := pl.p
	if p == nil {
		return
	}
	if !pl.sleepAt.IsZero() && time.Now().After(pl.sleepAt) {
		pl.sleepAt = time.Time{}
		p.Set("pause", "yes")
		a.toast("Sleep timer: paused")
	}
	if pl.sleepEOE && pl.dur > 0 && pl.pos > pl.dur-3 {
		pl.sleepEOE = false
		p.Set("pause", "yes")
		a.toast("Sleep timer: episode ended")
	}
}
