package ui

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"movio/internal/catalog"
	"movio/internal/gfx"
	"movio/internal/sources"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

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
	return inset(gtx, 16, 16, 16, 10, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				fillRR(gtx, cAcc, image.Pt(dp(gtx, 4), dp(gtx, 18)), dp(gtx, 2))
				return D{Size: image.Pt(dp(gtx, 14), dp(gtx, 18))}
			}),
			layout.Rigid(func(gtx C) D { return a.label(gtx, 19, cInk, t, true, 1) }))
	})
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

func (a *App) sidePanel(gtx C, pl *PlayerState, panel string, streams []*sources.Src, sel int) {
	p := pl.p
	switch panel {
	case "sources":
		a.sourcesPanel(gtx, pl, streams, sel)
	case "episodes":
		view := pl.epSeason
		if view == 0 {
			view = pl.r.season
		}
		var rs []prow
		var seasons []int
		seen := map[int]bool{}
		for _, v := range pl.meta.Videos {
			if v.Season > 0 && !seen[v.Season] {
				seen[v.Season] = true
				seasons = append(seasons, v.Season)
			}
		}
		sort.Ints(seasons)
		if len(seasons) > 1 { // season switcher first
			for _, sn := range seasons {
				sn := sn
				rs = append(rs, prow{fmt.Sprint("pesn", sn), fmt.Sprintf("Season %d", sn), "", sn == view, func() { pl.epSeason = sn }})
			}
		}
		eps := a.episodesOf(pl, view)
		a.list("pnl-eps", layout.Vertical).Layout(gtx, 1+len(rs)+len(eps), func(gtx C, i int) D {
			switch {
			case i == 0:
				return a.panelTitle(gtx, "Episodes")
			case i <= len(rs):
				r := rs[i-1]
				return a.panelRow(gtx, r.key, r.label, r.sub, r.on, r.f)
			}
			v := eps[i-1-len(rs)]
			return a.epPanelRow(gtx, pl, v)
		})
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
		var cur *sources.Src
		if sel >= 0 && sel < len(streams) {
			cur = streams[sel]
		}
		var dubs []*sources.Src // the same provider's other dubs: switching to one reloads that stream at the same place
		if cur != nil && dubKey(cur) != "" {
			best := map[string]*sources.Src{} // per language the stream nearest to the current quality
			for _, m := range streams {
				l := strings.ToLower(m.Language())
				if m == cur || m.Source != cur.Source || m.Language() == "" || isMultiLang(m) || l == strings.ToLower(cur.Language()) || m.Health == "UNWATCHABLE" {
					continue
				}
				b := best[l]
				if b == nil || qDist(m, cur) < qDist(b, cur) {
					best[l] = m
				}
			}
			for _, m := range streams { // in ranking order
				if best[strings.ToLower(m.Language())] == m {
					dubs = append(dubs, m)
				}
			}
		}
		if p != nil {
			tr := p.Tracks("audio")
			for _, t := range tr {
				t := t
				label := t.Label()
				if len(dubs) > 0 && len(tr) == 1 && cur != nil && t.Lang == "" { // a single unnamed track of a dub: name it
					label = langName(cur.Language())
				}
				rs = append(rs, prow{fmt.Sprint("aud", t.ID), label, "", t.Selected, func() { p.Set("aid", fmt.Sprint(t.ID)) }})
			}
		}
		for _, m := range dubs {
			m := m
			idx := 0
			for i, x := range streams {
				if x == m {
					idx = i
				}
			}
			rs = append(rs, prow{"dub" + m.ID, langName(m.Language()), "Switch to this audio (the film reloads at the same spot)", false, func() { a.switchStream(pl, idx) }})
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
		px := map[string]int{}
		for i, s := range streams {
			q := qualityLabel(s.QualityPx()) // one spelling per quality (1080p, never 1080P as well)
			if q == "" {
				q = "Auto"
			}
			if _, ok := seen[q]; !ok {
				seen[q] = i
				px[q] = s.QualityPx()
				qs = append(qs, q)
			}
		}
		sort.SliceStable(qs, func(x, y int) bool { return px[qs[x]] > px[qs[y]] })
		var rs []prow
		curQ := ""
		if pl.sel < len(streams) {
			if curQ = qualityLabel(streams[pl.sel].QualityPx()); curQ == "" {
				curQ = "Auto"
			}
		}
		if len(streams) > 0 {
			cur := streams[min(max(pl.sel, 0), len(streams)-1)] // the same provider's stream of that quality, if it has one
			for i, s := range streams {
				q := qualityLabel(s.QualityPx())
				if q == "" {
					q = "Auto"
				}
				if s.Source == cur.Source && streams[seen[q]].Source != cur.Source {
					seen[q] = i
				}
			}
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

// epPanelRow is one episode of the player's episode list: its real frame, number, title and watch progress.
func (a *App) epPanelRow(gtx C, pl *PlayerState, v catalog.Video) D {
	c := a.clk(fmt.Sprint("pep", v.Season, "-", v.Episode))
	if c.Clicked(gtx) {
		a.gotoEpisode(pl, v.Season, v.Episode)
	}
	on := v.Season == pl.r.season && v.Episode == pl.r.episode
	t := v.Title
	if t == "" {
		t = v.Name
	}
	if t == "" {
		t = fmt.Sprintf("Episode %d", v.Episode)
	}
	bg := cS2
	if on {
		bg = cS3
	}
	pr, hasPr := catalog.DB.Get(fmt.Sprintf("%s:%d:%d", pl.meta.ID, v.Season, v.Episode))
	return inset(gtx, 12, 0, 12, 8, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			return wrap(gtx, bg, dp(gtx, 14), func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inset(gtx, 8, 8, 12, 8, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							fw, fh := dp(gtx, 128), dp(gtx, 72)
							var fd D
							if u := a.epThumb(pl.meta, v); u != "" {
								fd = a.cover(gtx, u, fw, fh, dp(gtx, 9))
							} else {
								fd = a.epTile(gtx, v.Episode, fw, fh, dp(gtx, 9))
							}
							if hasPr && pr.D > 0 {
								func() {
									defer gfx.SqClip(gtx.Ops, image.Rectangle{Max: fd.Size}, dp(gtx, 9)).Push(gtx.Ops).Pop()
									paint.FillShape(gtx.Ops, rgba(255, 255, 255, 70), clip.Rect{Min: image.Pt(0, fh-dp(gtx, 3)), Max: image.Pt(fw, fh)}.Op())
									paint.FillShape(gtx.Ops, cAcc, clip.Rect{Min: image.Pt(0, fh-dp(gtx, 3)), Max: image.Pt(int(float64(fw)*pr.T/pr.D), fh)}.Op())
								}()
							}
							return fd
						}),
						layout.Flexed(1, func(gtx C) D {
							return inset(gtx, 12, 0, 0, 0, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return a.label(gtx, 14, cInk, fmt.Sprintf("%d. %s", v.Episode, t), on, 2) }),
									layout.Rigid(func(gtx C) D {
										if !on {
											return D{}
										}
										return inset(gtx, 0, 3, 0, 0, func(gtx C) D { return a.label(gtx, 11, cOk, "NOW PLAYING", true, 1) })
									}))
							})
						}))
				})
			})
		})
	})
}

// qDist is how far a stream's quality is from the current one (a lower quality is preferred over a higher one).
func qDist(m, cur *sources.Src) int {
	d := m.QualityPx() - cur.QualityPx()
	if d > 0 {
		return d*2 + 1
	}
	return -d
}
