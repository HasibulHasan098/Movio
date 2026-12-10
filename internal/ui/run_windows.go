//go:build windows

package ui

import (
	"fmt"
	"gioui.org/app"
	"movio/internal/util"
	"movio/internal/winapi"
	"os"
	"time"
)

func platformInit() {}

// viewEvent learns the native window handle (needed for the video child window, fullscreen and the icon).
func (a *App) viewEvent(ev any) {
	e, ok := ev.(app.Win32ViewEvent)
	if !ok {
		return
	}
	a.hwnd = e.HWND
	util.Dbg(fmt.Sprintf("HWND %d", e.HWND))
	go winapi.SetWindowIcon(e.HWND)
	if !a.booted {
		a.booted = true
		a.maximized = true
		a.w.Option(app.Maximized.Option()) // open truly maximized: the work area, taskbar stays visible
		if id := os.Getenv("MOVIO_TRAILERTEST"); id != "" {
			go func() { time.Sleep(2 * time.Second); a.openTrailer(id, "Test") }()
		}
	}
	a.inv()
}
