package ui

import (
	"fmt"
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"movio/internal/catalog"
	"movio/internal/p2p"
	"movio/internal/sources"
	"movio/internal/uninstall"
	"movio/internal/util"
	"movio/internal/winapi"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"
	"time"
)

// parseRoute lets a shortcut/deep link open a title: movio.exe watch:movie:tt123 | watch:series:tt123:1:2 | title:movie:tt123
func parseRoute(arg string) route {
	f := strings.Split(arg, ":")
	if len(f) >= 3 && (f[0] == "watch" || f[0] == "title") {
		r := route{kind: f[0], typ: f[1], id: f[2]}
		if len(f) >= 5 {
			r.season, _ = strconv.Atoi(f[3])
			r.episode, _ = strconv.Atoi(f[4])
		}
		return r
	}
	switch f[0] {
	case "browse":
		r := route{kind: "browse", typ: "all"}
		if len(f) > 1 {
			r.typ = f[1]
		}
		if len(f) > 2 {
			r.query = f[2]
		}
		return r
	case "library", "settings":
		return route{kind: f[0]}
	case "legal":
		if len(f) > 1 {
			return route{kind: "legal", id: f[1]}
		}
	}
	return route{kind: "home"}
}

func Run() {
	if pf := os.Getenv("MOVIO_PPROF"); pf != "" { // dev: CPU profile of seconds 60-75
		go func() {
			time.Sleep(60 * time.Second)
			if f, err := os.Create(pf); err == nil {
				pprof.StartCPUProfile(f)
				time.Sleep(15 * time.Second)
				pprof.StopCPUProfile()
				f.Close()
			}
		}()
	}
	if len(os.Args) > 1 && os.Args[1] == "--uninstall" {
		uninstall.UninstallApp()
		return
	}
	go p2p.PurgeCache()    // remove torrent cache left behind by a crash or kill
	debug.SetGCPercent(60) // no soft memory limit: a limit below the live heap makes the GC spin at 100% CPU
	winapi.EnableEfficiencyMode()
	catalog.DB.Load()
	a := &App{
		clicks: map[string]*Clk{},
		lists:  map[string]*layout.List{},
		imgOps: map[string]paint.ImageOp{},
		th:     newTheme(),
		cur:    route{kind: "home"},
	}
	if os.Getenv("MOVIO_SHOT") != "" && len(os.Args) > 1 {
		a.cur = parseRoute(os.Args[1])
	}
	if h := os.Getenv("MOVIO_TORRENTTEST"); h != "" {
		torrentCacheTest(h)
	}
	if a := os.Getenv("MOVIO_SRCTEST"); a != "" {
		srcTest(a)
	}
	if out := os.Getenv("MOVIO_SHOT"); out != "" {
		runShot(a, out)
	}
	if os.Getenv("MOVIO_SHOT") == "" {
		go a.checkUpdate()
		go a.autoSync()
	}
	if os.Getenv("MOVIO_SHOT") == "" {
		util.Prefetch("v3-cinemeta.strem.io", "images.metahub.space", "raw.githubusercontent.com", "api.github.com", "api.themoviedb.org")
		sources.RefreshManifests()
	}
	a.search.SingleLine = true
	a.search.Submit = true
	go func() {
		for {
			time.Sleep(20 * time.Second)
			winapi.TrimMemory()
		}
	}()
	go func() {
		a.w = new(app.Window)
		a.w.Option(app.Title("Movio"), app.Decorated(false), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(unit.Dp(720), unit.Dp(480)))
		if len(os.Args) > 1 {
			a.cur = parseRoute(os.Args[1])
		}
		a.enter(a.cur)
		if err := a.loop(); err != nil {
			os.Exit(1)
		}
		p2p.CloseTorrentClient()
		os.Exit(0)
	}()
	app.Main()
}

func (a *App) loop() error {
	runtime.LockOSThread()
	var ops op.Ops
	for {
		ev := a.w.Event()
		if _, fr := ev.(app.FrameEvent); !fr {
			util.Dbg(fmt.Sprintf("event %T", ev))
		}
		switch e := ev.(type) {
		case app.ConfigEvent:
			a.maximized = e.Config.Mode == app.Maximized // follows snap, Win+Up and double click too
			a.inv()
		case app.Win32ViewEvent:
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
		case app.DestroyEvent:
			a.closeTrailer()
			a.closePlayer()
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			a.layoutApp(gtx)
			e.Frame(gtx.Ops)
		}
	}
}
