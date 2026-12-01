package ui

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"image"
)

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
					switch h := pl.streams[pl.sel].QualityPx(); {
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
