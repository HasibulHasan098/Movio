package main

import (
	"fmt"
	"image"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"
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
	if err := getJSON(fmt.Sprintf("%s/subtitles/%s/%s.json", subAddon, pl.r.typ, pl.stremioID()), &r, 10*time.Minute); err != nil {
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

// Track is one audio/subtitle/video track reported by libmpv.
type Track struct {
	ID       int
	Type     string
	Lang     string
	Title    string
	Codec    string
	Selected bool
	External bool
}

func (p *Player) Tracks(typ string) []Track {
	n := int(p.Float("track-list/count"))
	var out []Track
	for i := 0; i < n; i++ {
		pre := fmt.Sprintf("track-list/%d/", i)
		if p.Get(pre+"type") != typ {
			continue
		}
		out = append(out, Track{
			ID: int(p.Float(pre + "id")), Type: typ, Lang: p.Get(pre + "lang"), Title: p.Get(pre + "title"),
			Codec: p.Get(pre + "codec"), Selected: p.Bool(pre + "selected"), External: p.Bool(pre + "external"),
		})
	}
	return out
}

func (t Track) Label() string {
	var parts []string
	if t.Lang != "" {
		parts = append(parts, strings.ToUpper(t.Lang))
	}
	if t.Title != "" {
		parts = append(parts, t.Title)
	}
	if t.Codec != "" {
		parts = append(parts, t.Codec)
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Track %d", t.ID)
	}
	return strings.Join(parts, " · ")
}

var (
	pSetWindowPos = user32.NewProc("SetWindowPos")
)

func setTopmost(hwnd uintptr, on bool) {
	var after uintptr
	if on {
		after = ^uintptr(0) // HWND_TOPMOST (-1)
	} else {
		after = ^uintptr(1) // HWND_NOTOPMOST (-2)
	}
	pSetWindowPos.Call(hwnd, after, 0, 0, 0, 0, 0x0003)
}

func (a *App) togglePip(pl *PlayerState) {
	pl.pip = !pl.pip
	if pl.pip {
		a.opt(app.Size(unit.Dp(520), unit.Dp(330)))
		go setTopmost(a.hwnd, true)
		pl.mu.Lock()
		pl.panel = ""
		pl.mu.Unlock()
	} else {
		a.opt(app.Size(unit.Dp(1280), unit.Dp(800)))
		go setTopmost(a.hwnd, false)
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

func (a *App) controls(gtx C, pl *PlayerState) {
	p := pl.p
	if p == nil {
		return
	}
	if pl.lock {
		layout.Inset{Left: 20, Right: 20}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if a.clk("punlock").Clicked(gtx) {
						pl.lock = false
					}
					return a.iconBtn(gtx, a.clk("punlock"), "unlock", 20, cInk, 44)
				}),
				layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cMut, "Player locked — tap to unlock", false, 1) }))
		})
		return
	}

	btn := func(k, glyph string, size float32, f func()) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			c := a.clk(k)
			if c.Clicked(gtx) {
				f()
			}
			return a.iconBtn(gtx, c, glyph, size, cInk, 40)
		})
	}
	pl.mu.Lock()
	panel := pl.panel
	pl.mu.Unlock()
	if pl.vol.Update(gtx) {
		p.Set("volume", fmt.Sprint(int(pl.vol.Value*100)))
	}

	play := "play"
	if !pl.paused {
		play = "pause"
	}
	vol := "volumeHigh"
	if p.Bool("mute") {
		vol = "volumeMute"
	}
	hasEps := pl.r.season > 0

	seekRow := func(gtx C) D {
		if pl.seek.Update(gtx) && pl.dur > 0 {
			p.SeekTo(float64(pl.seek.Value) * pl.dur)
		}
		right := fmtTime(pl.dur)
		if pl.remain {
			right = "-" + fmtTime(pl.dur-pl.pos)
		}
		tc := a.clk("ptime")
		if tc.Clicked(gtx) {
			pl.remain = !pl.remain
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = dp(gtx, 56)
				return a.label(gtx, 13, cMut, fmtTime(pl.pos), false, 1)
			}),
			layout.Flexed(1, func(gtx C) D {
				s := material.Slider(a.th, &pl.seek)
				s.Color = cAcc
				return s.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				return tc.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = dp(gtx, 64)
					return inset(gtx, 10, 0, 0, 0, func(gtx C) D { return a.label(gtx, 13, cMut, right, false, 1) })
				})
			}))
	}

	if pl.pip {
		layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				btn("pplay", play, 20, func() { p.TogglePause() }),
				layout.Flexed(1, func(gtx C) D { return seekRow(gtx) }),
				btn("ppip", "fullscreenExit", 20, func() { a.togglePip(pl) }))
		})
		return
	}

	layout.Inset{Left: 20, Right: 20, Top: 6}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(seekRow),
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					btn("pprev", "skipPrev", 20, func() {
						eps := a.episodeList(pl)
						for i, v := range eps {
							if v.Episode == pl.r.episode && i > 0 {
								a.gotoEpisode(pl, v.Season, eps[i-1].Episode)
								return
							}
						}
					}),
					layout.Rigid(func(gtx C) D {
						c := a.clk("pb10")
						if c.Clicked(gtx) {
							p.Seek(-10)
						}
						return inset(gtx, 0, 0, 2, 0, func(gtx C) D { return a.capsuleI(gtx, c, "back10", "", cS2, cInk, 32) })
					}),
					btn("pplay", play, 22, func() { p.TogglePause() }),
					layout.Rigid(func(gtx C) D {
						c := a.clk("pf10")
						if c.Clicked(gtx) {
							p.Seek(10)
						}
						return a.capsuleI(gtx, c, "forward10", "", cS2, cInk, 32)
					}),
					btn("pnext", "skipNext", 20, func() {
						if s, e, ok := a.nextAfter(pl); ok {
							a.gotoEpisode(pl, s, e)
						}
					}),
					btn("pvol", vol, 18, func() { p.Cmd("cycle", "mute") }),
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Max.X = dp(gtx, 90)
						gtx.Constraints.Min.X = dp(gtx, 90)
						s := material.Slider(a.th, &pl.vol)
						s.Color = cInk
						return s.Layout(gtx)
					}),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 1)} }),
					btn("pfull", "fullscreen", 20, func() { a.toggleFull(pl) }),
				)
			}),
			layout.Rigid(func(gtx C) D {
				ib := func(k, name, tip string, on bool, f func()) layout.FlexChild {
					return layout.Rigid(func(gtx C) D {
						c := a.clk(k)
						if c.Clicked(gtx) {
							f()
						}
						return inset(gtx, 0, 0, 4, 0, func(gtx C) D {
							w := dp(gtx, 40)
							d := c.Layout(gtx, func(gtx C) D {
								gtx.Constraints = layout.Exact(image.Pt(w, dp(gtx, 36)))
								fg := cInk
								if on {
									fillRR(gtx, cInk, image.Pt(w, dp(gtx, 36)), dp(gtx, 18))
									fg = cBg
								} else if c.Hovered() {
									fillRR(gtx, cS2, image.Pt(w, dp(gtx, 36)), dp(gtx, 18))
								}
								return layout.Center.Layout(gtx, func(gtx C) D { return a.ico(gtx, name, dp(gtx, 22), fg) })
							})
							a.tip(gtx, c, tip, w)
							return d
						})
					})
				}
				qn := "qualityAll"
				pl.mu.Lock()
				if pl.sel < len(pl.streams) {
					switch h := pl.streams[pl.sel].quality(); {
					case h >= 2160:
						qn = "quality4k"
					case h >= 1440:
						qn = "quality2k"
					case h >= 1080:
						qn = "qualityFhd"
					case h >= 720:
						qn = "qualityHd"
					case h >= 480:
						qn = "qualitySd"
					}
				}
				pl.mu.Unlock()
				kids := []layout.FlexChild{
					layout.Rigid(func(gtx C) D {
						c := a.clk("pspeed")
						if c.Clicked(gtx) {
							a.togglePanel(pl, "speed")
						}
						bg, fg := cS2, cInk
						if panel == "speed" {
							bg, fg = cInk, cBg
						}
						return inset(gtx, 0, 0, 6, 0, func(gtx C) D {
							return a.capsuleI(gtx, c, "speed", fmt.Sprintf("%gx", speeds[pl.speedIdx]), bg, fg, 34)
						})
					}),
					ib("paudio", "audio", "Audio tracks", panel == "audio", func() { a.togglePanel(pl, "audio") }),
					ib("psub", "subtitles", "Subtitles", panel == "subs", func() { a.togglePanel(pl, "subs") }),
					ib("pqual", qn, "Video quality", panel == "quality", func() { a.togglePanel(pl, "quality") }),
					ib("psrc", "sources", "Stream sources", panel == "sources", func() { a.togglePanel(pl, "sources") }),
				}
				if hasEps {
					kids = append(kids, ib("peps", "episodes", "Episodes", panel == "episodes", func() { a.togglePanel(pl, "episodes") }))
				}
				kids = append(kids,
					ib("pset", "tuning", "Player settings", panel == "settings", func() { a.togglePanel(pl, "settings") }),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 1)} }),
					ib("pinfo", "info", "Info", panel == "info", func() { a.togglePanel(pl, "info") }),
					ib("plock", "lock", "Lock player", false, func() { pl.lock = true }),
				)
				return inset(gtx, 0, 2, 0, 0, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...) })
			}),
		)
	})
}

func (a *App) panelRow(gtx C, key, label, sub string, on bool, f func()) D {
	c := a.clk(key)
	if c.Clicked(gtx) {
		f()
	}
	bg := cS2
	if on {
		bg = cS3
	}
	return inset(gtx, 12, 0, 12, 8, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			return wrap(gtx, bg, dp(gtx, 14), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 14, 10, 14, 10, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 15, cInk, label, on, 1) }),
						layout.Rigid(func(gtx C) D {
							if sub == "" {
								return D{}
							}
							return a.label(gtx, 12, cMut, sub, false, 2)
						}))
				})
			})
		})
	})
}

func (a *App) panelTitle(gtx C, t string) D {
	return inset(gtx, 16, 14, 16, 10, func(gtx C) D { return a.label(gtx, 18, cInk, t, true, 1) })
}

type prow struct {
	key, label, sub string
	on              bool
	f               func()
}

func (a *App) rows(gtx C, id, title string, rs []prow) D {
	return a.list("pnl-"+id, layout.Vertical).Layout(gtx, len(rs)+1, func(gtx C, i int) D {
		if i == 0 {
			return a.panelTitle(gtx, title)
		}
		r := rs[i-1]
		return a.panelRow(gtx, r.key, r.label, r.sub, r.on, r.f)
	})
}

func (a *App) sidePanel(gtx C, pl *PlayerState, panel string, streams []*Src, sel int) {
	p := pl.p
	switch panel {
	case "sources":
		a.sourcesPanel(gtx, pl, streams, sel)
	case "episodes":
		eps := a.episodeList(pl)
		var rs []prow
		for _, v := range eps {
			v := v
			t := v.Title
			if t == "" {
				t = v.Name
			}
			rs = append(rs, prow{fmt.Sprint("pep", v.Episode), fmt.Sprintf("%d. %s", v.Episode, t), "", v.Episode == pl.r.episode, func() { a.gotoEpisode(pl, v.Season, v.Episode) }})
		}
		a.rows(gtx, "eps", fmt.Sprintf("Season %d", pl.r.season), rs)
	case "speed":
		var rs []prow
		for i, sp := range speeds {
			i, sp := i, sp
			rs = append(rs, prow{fmt.Sprint("spd", i), fmt.Sprintf("%gx", sp), "", i == pl.speedIdx, func() {
				pl.speedIdx = i
				if p != nil {
					p.Set("speed", fmt.Sprint(sp))
				}
			}})
		}
		a.rows(gtx, "spd", "Playback speed", rs)
	case "audio":
		var rs []prow
		if p != nil {
			for _, t := range p.Tracks("audio") {
				t := t
				rs = append(rs, prow{fmt.Sprint("aud", t.ID), t.Label(), "", t.Selected, func() { p.Set("aid", fmt.Sprint(t.ID)) }})
			}
		}
		if len(rs) == 0 {
			rs = append(rs, prow{"aud-none", "No audio tracks yet", "", false, func() {}})
		}
		a.rows(gtx, "aud", "Audio tracks", rs)
	case "subs":
		rs := []prow{{"sub-off", "Off", "", false, func() {
			if p != nil {
				p.Set("sid", "no")
			}
		}}}
		if p != nil {
			for _, t := range p.Tracks("sub") {
				t := t
				rs = append(rs, prow{fmt.Sprint("sub", t.ID), t.Label(), "", t.Selected, func() { p.Set("sid", fmt.Sprint(t.ID)) }})
			}
		}
		pl.mu.Lock()
		ext := append([]ExtSub(nil), pl.extSubs...)
		pl.mu.Unlock()
		sort.SliceStable(ext, func(i, j int) bool { return ext[i].Lang < ext[j].Lang })
		for i, e := range ext {
			e := e
			rs = append(rs, prow{fmt.Sprint("xsub", i), strings.ToUpper(e.Lang) + " · OpenSubtitles", "", false, func() {
				if p != nil {
					p.Cmd("sub-add", e.URL, "select", e.Lang, e.Lang)
				}
			}})
		}
		a.list("pnl-subs", layout.Vertical).Layout(gtx, len(rs)+2, func(gtx C, i int) D {
			switch {
			case i == 0:
				return a.panelTitle(gtx, "Subtitles")
			case i == 1:
				return inset(gtx, 12, 0, 12, 8, func(gtx C) D {
					dec, inc := a.clk("subsm"), a.clk("subbig")
					if dec.Clicked(gtx) && p != nil {
						pl.subSize -= 5
						p.Set("sub-scale", fmt.Sprint(1+float64(pl.subSize)/100))
					}
					if inc.Clicked(gtx) && p != nil {
						pl.subSize += 5
						p.Set("sub-scale", fmt.Sprint(1+float64(pl.subSize)/100))
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cMut, "Size", false, 1) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 10, 0, 6, 0, func(gtx C) D { return a.capsule(gtx, dec, "A−", cS2, cInk, 30) })
						}),
						layout.Rigid(func(gtx C) D { return a.capsule(gtx, inc, "A+", cS2, cInk, 30) }))
				})
			}
			r := rs[i-2]
			return a.panelRow(gtx, r.key, r.label, r.sub, r.on, r.f)
		})
	case "quality":
		seen := map[string]int{}
		var qs []string
		for i, s := range streams {
			q := s.Quality
			if q == "" {
				q = "Auto"
			}
			if _, ok := seen[q]; !ok {
				seen[q] = i
				qs = append(qs, q)
			}
		}
		var rs []prow
		curQ := ""
		if pl.sel < len(streams) {
			curQ = streams[pl.sel].Quality
		}
		for _, q := range qs {
			q := q
			idx := seen[q]
			rs = append(rs, prow{"q" + q, q, "Switch to the best " + q + " source", strings.EqualFold(q, curQ), func() { a.switchStream(pl, idx) }})
		}
		a.rows(gtx, "qual", "Video quality", rs)
	case "sleep":
		opts := []struct {
			l string
			m int
		}{{"Off", 0}, {"15 minutes", 15}, {"30 minutes", 30}, {"45 minutes", 45}, {"60 minutes", 60}, {"90 minutes", 90}, {"End of episode", -1}}
		var rs []prow
		for _, o := range opts {
			o := o
			rs = append(rs, prow{"sl" + o.l, o.l, "", false, func() {
				pl.sleepAt, pl.sleepEOE = time.Time{}, false
				switch {
				case o.m > 0:
					pl.sleepAt = time.Now().Add(time.Duration(o.m) * time.Minute)
					a.toast("Sleep timer set: " + o.l)
				case o.m < 0:
					pl.sleepEOE = true
					a.toast("Will pause at the end of the episode")
				default:
					a.toast("Sleep timer off")
				}
			}})
		}
		a.rows(gtx, "sleep", "Sleep timer", rs)
	case "info":
		var rs []prow
		add := func(k, v string) {
			if v != "" {
				rs = append(rs, prow{"inf" + k, k, v, false, func() {}})
			}
		}
		add("Title", pl.title)
		if p != nil {
			add("Resolution", strings.TrimSpace(p.Get("video-params/w")+"×"+p.Get("video-params/h")))
			add("Video codec", p.Get("video-codec"))
			add("Audio codec", p.Get("audio-codec-name"))
			add("Frame rate", p.Get("container-fps"))
			add("Hardware decoding", p.Get("hwdec-current"))
			add("Container", p.Get("file-format"))
		}
		if pl.sel < len(streams) {
			s := streams[pl.sel]
			add("Source", s.Source)
			add("Release", s.Label())
		}
		a.rows(gtx, "info", "Info", rs)
	case "settings":
		rs := []prow{
			{"set-asp0", "Aspect: Auto", "", false, func() { p.Set("video-aspect-override", "-1") }},
			{"set-asp1", "Aspect: 16:9", "", false, func() { p.Set("video-aspect-override", "16:9") }},
			{"set-asp2", "Aspect: 4:3", "", false, func() { p.Set("video-aspect-override", "4:3") }},
			{"set-fill", "Fill screen (crop)", "", false, func() { p.Set("panscan", "1.0") }},
			{"set-fit", "Fit (no crop)", "", false, func() { p.Set("panscan", "0.0") }},
			{"set-sd1", "Subtitle delay +0.5s", "", false, func() { p.Cmd("add", "sub-delay", "0.5") }},
			{"set-sd2", "Subtitle delay −0.5s", "", false, func() { p.Cmd("add", "sub-delay", "-0.5") }},
			{"set-ad1", "Audio delay +0.1s", "", false, func() { p.Cmd("add", "audio-delay", "0.1") }},
			{"set-ad2", "Audio delay −0.1s", "", false, func() { p.Cmd("add", "audio-delay", "-0.1") }},
			{"set-loop", "Loop this video", "", false, func() { p.Cmd("cycle-values", "loop-file", "inf", "no") }},
			{"set-sleep", "Sleep timer", "Pause automatically after a while", false, func() { a.togglePanel(pl, "sleep") }},
			{"set-shot", "Screenshot", "Saved to Pictures", false, func() {
				p.Cmd("screenshot")
				a.toast("Screenshot saved")
			}},
		}
		if p == nil {
			rs = nil
		}
		a.rows(gtx, "set", "Player settings", rs)
	}
	_ = unsafe.Pointer(nil)
	_ = syscall.Errno(0)
}
