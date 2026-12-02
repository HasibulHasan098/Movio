package ui

import (
	"fmt"
	"gioui.org/app"
	"gioui.org/unit"
	"movio/internal/catalog"
	"movio/internal/util"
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

// togglePip turns the player into a small always-on-top window (picture-in-picture) and back. The window is
// resized by Gio itself (so its surface follows) and then placed in the corner of the screen.
func (a *App) togglePip(pl *PlayerState) {
	pl.pip = !pl.pip
	util.Dbg(fmt.Sprint("togglePip -> ", pl.pip))
	if pl.pip {
		if pl.full {
			a.toggleFull(pl)
		}
		pl.mu.Lock()
		pl.panel = ""
		pl.mu.Unlock()
		hwnd := a.hwnd
		winapi.PipSave(hwnd)
		go func() { // window-style and window-enable calls must not run inside the UI frame
			winapi.SetMaximizeBox(hwnd, false)
		}()
		a.opt(app.MinSize(unit.Dp(240), unit.Dp(150)), app.Size(unit.Dp(360), unit.Dp(225))) // a small window; the app's normal minimum is much bigger
		go func() {
			time.Sleep(350 * time.Millisecond) // let the resize land before placing the window
			winapi.PipPlace(hwnd, int(24*winapi.Dpi(hwnd)/96))
			a.inv()
		}()
	} else {
		hwnd := a.hwnd
		pl.pipCursor = winapi.CursorArrow
		go func() {
			winapi.SetMaximizeBox(hwnd, true)
		}()
		go func() {
			w, h := winapi.PipRestore(hwnd)
			dpi := winapi.Dpi(hwnd)
			a.opt(app.MinSize(unit.Dp(720), unit.Dp(480)), app.Size(unit.Dp(float32(w*96/dpi)), unit.Dp(float32(h*96/dpi))))
			a.inv()
		}()
	}
}

func (a *App) togglePanel(pl *PlayerState, name string) {
	pl.mu.Lock()
	if pl.panel == name {
		pl.panel = ""
	} else {
		pl.panel = name
	}
	open := pl.panel == "sources"
	pl.mu.Unlock()
	if open {
		go a.searchMore(pl) // the other servers are searched only when the list is wanted
	}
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
