package ui

import (
	"errors"
	"fmt"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	youtube "github.com/kkdai/youtube/v2"
	"image"
	"movio/internal/gfx"
	"movio/internal/mpv"
	"movio/internal/proxy"
	"movio/internal/util"
	"movio/internal/winapi"
	"sort"
	"sync"
	"time"
)

type trailerState struct {
	mu      sync.Mutex
	open    bool
	ytID    string
	title   string
	status  string
	child   uintptr
	p       *mpv.Player
	playing bool
	rect    image.Rectangle
	shown   bool
	gen     int
}

// resolveTrailer returns the best video URL (plus a separate audio URL when the video is video-only).
func resolveTrailer(id string) (video, audio string, err error) {
	youtube.DefaultClient = youtube.AndroidClient
	c := youtube.Client{}
	v, err := c.GetVideo(id)
	if err != nil {
		return "", "", err
	}
	best := func(fs youtube.FormatList) *youtube.Format {
		if len(fs) == 0 {
			return nil
		}
		sort.SliceStable(fs, func(i, j int) bool { return fs[i].Bitrate > fs[j].Bitrate })
		return &fs[0]
	}
	// YouTube only serves the 360p muxed stream (video + audio) in full; the split HD streams are cut off after the first MB
	var mux youtube.FormatList
	for _, f := range v.Formats {
		if f.AudioChannels > 0 && f.QualityLabel != "" {
			mux = append(mux, f)
		}
	}
	if m := best(mux); m != nil {
		u, err := c.GetStreamURL(v, m)
		return u, "", err
	}
	return "", "", errors.New("no playable trailer stream")
}

func (a *App) openTrailer(ytID, title string) {
	t := &a.trailer
	t.mu.Lock()
	if t.open {
		t.mu.Unlock()
		return
	}
	t.open, t.ytID, t.title, t.status, t.playing, t.gen = true, ytID, title, "Loading trailer…", false, t.gen+1
	gen := t.gen
	t.mu.Unlock()
	a.inv()
	go func() {
		vu, au, err := resolveTrailer(ytID)
		util.Dbg(fmt.Sprintf("TRAILER resolved err=%v video=%d audio=%d", err, len(vu), len(au)))
		t.mu.Lock()
		stale := !t.open || t.gen != gen
		t.mu.Unlock()
		if stale {
			return
		}
		if err != nil {
			t.mu.Lock()
			t.status = "Couldn't load this trailer. " + err.Error()
			t.mu.Unlock()
			a.inv()
			return
		}
		child := winapi.CreateVideoChild(a.hwnd)
		util.Dbg(fmt.Sprintf("TRAILER child=%d", child))
		p, err := mpv.NewPlayer(child)
		if err != nil {
			winapi.DestroyChild(child)
			t.mu.Lock()
			t.status = "Player error: " + err.Error()
			t.mu.Unlock()
			a.inv()
			return
		}
		t.mu.Lock()
		if !t.open || t.gen != gen {
			t.mu.Unlock()
			p.Destroy()
			winapi.DestroyChild(child)
			return
		}
		t.child, t.p = child, p
		t.mu.Unlock()
		winapi.SetChildVisible(child, false)
		// googlevideo answers 403 unless the request carries the same (Android) client identity: go through our proxy
		ytUA := youtube.IOSClient.UserAgent
		vu = proxy.StoreProxy(vu, map[string]string{"user-agent": ytUA, "origin": "https://youtube.com", "sec-fetch-mode": "navigate"})
		if au != "" {
			au = proxy.StoreProxy(au, map[string]string{"user-agent": ytUA, "origin": "https://youtube.com", "sec-fetch-mode": "navigate"})
		}
		if au != "" {
			p.Cmd("loadfile", vu, "replace", "-1", "audio-file="+au)
		} else {
			p.Cmd("loadfile", vu, "replace")
		}
		for i := 0; i < 60; i++ {
			time.Sleep(500 * time.Millisecond)
			t.mu.Lock()
			stale = !t.open || t.gen != gen
			t.mu.Unlock()
			if stale {
				return
			}
			if p.Get("duration") != "" && p.Get("time-pos") != "" {
				t.mu.Lock()
				t.status, t.playing = "", true
				t.mu.Unlock()
				util.Dbg(fmt.Sprintf("TRAILER playing dur=%s w=%s h=%s hwdec=%s pos=%s", p.Get("duration"), p.Get("video-params/w"), p.Get("video-params/h"), p.Get("hwdec-current"), p.Get("time-pos")))
				a.inv()
				return
			}
		}
		t.mu.Lock()
		t.status = "The trailer took too long to start."
		t.mu.Unlock()
		a.inv()
	}()
}

func (a *App) closeTrailer() {
	t := &a.trailer
	t.mu.Lock()
	p, child := t.p, t.child
	t.open, t.p, t.child, t.playing, t.shown = false, nil, 0, false, false
	t.rect = image.Rectangle{}
	t.mu.Unlock()
	if p != nil {
		p.Destroy()
	}
	if child != 0 {
		winapi.DestroyChild(child)
	}
	a.inv()
}

// layoutTrailer draws the popup (dim + panel) and positions the video surface inside it.
func (a *App) layoutTrailer(gtx C) {
	t := &a.trailer
	t.mu.Lock()
	open, status, title, playing, child, p := t.open, t.status, t.title, t.playing, t.child, t.p
	t.mu.Unlock()
	if !open {
		return
	}
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	bg := a.clk("trbg")
	bg.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(W, H))
		paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 205), clip.Rect{Max: image.Pt(W, H)}.Op())
		return D{Size: image.Pt(W, H)}
	})
	if bg.Clicked(gtx) || a.clk("trclose").Clicked(gtx) {
		a.closeTrailer()
		return
	}
	// panel: 16:9 video + 52dp header
	pw := util.MinInt(W-dp(gtx, 80), int(float64(H-dp(gtx, 180))*16/9))
	if pw > dp(gtx, 1180) {
		pw = dp(gtx, 1180)
	}
	vh := pw * 9 / 16
	hh := dp(gtx, 52)
	ph := vh + hh
	px, py := (W-pw)/2, (H-ph)/2
	st := op.Offset(image.Pt(px, py)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(pw, ph))
	a.clk("trpanel").Layout(g, func(gtx C) D {
		fill := image.Rect(0, 0, pw, ph)
		paint.FillShape(gtx.Ops, cS1, gfx.SqClip(gtx.Ops, fill, dp(gtx, 26)))
		paint.FillShape(gtx.Ops, rgb(0, 0, 0), clip.Rect{Min: image.Pt(0, hh), Max: image.Pt(pw, ph)}.Op())
		layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = hh
				return layout.Center.Layout(gtx, func(gtx C) D {
					return inset(gtx, 22, 0, 0, 0, func(gtx C) D {
						return layout.W.Layout(gtx, func(gtx C) D { return a.label(gtx, 16, cInk, "Trailer · "+title, true, 1) })
					})
				})
			}),
			layout.Rigid(func(gtx C) D {
				if playing && p != nil {
					c := a.clk("trplay")
					if c.Clicked(gtx) {
						p.TogglePause()
					}
					return inset(gtx, 0, 0, 6, 0, func(gtx C) D {
						return layout.Center.Layout(gtx, func(gtx C) D {
							ic := "pause"
							if p.Bool("pause") {
								ic = "play"
							}
							return a.iconBtn(gtx, c, ic, 18, cInk, 40)
						})
					})
				}
				return D{}
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.Y = hh
				return layout.Center.Layout(gtx, func(gtx C) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return a.iconBtn(gtx, a.clk("trclose"), "close", 16, cInk, 40) })
				})
			}))
		return D{Size: image.Pt(pw, ph)}
	})
	if status != "" || !playing {
		sv := op.Offset(image.Pt(0, hh)).Push(gtx.Ops)
		g2 := gtx
		g2.Constraints = layout.Exact(image.Pt(pw, vh))
		layout.Center.Layout(g2, func(gtx C) D {
			if status != "" && status != "Loading trailer…" {
				return a.label(gtx, 15, cMut, status, false, 3)
			}
			return a.spinner(gtx, dp(gtx, 48), cAcc)
		})
		sv.Pop()
	}
	st.Pop()

	// native video surface sits over the black area
	rect := image.Rect(px, py+hh, px+pw, py+hh+vh)
	t.mu.Lock()
	if child != 0 {
		if rect != t.rect {
			t.rect = rect
			winapi.MoveChild(child, rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy())
		}
		if t.shown != playing {
			t.shown = playing
			winapi.SetChildVisible(child, playing)
		}
	}
	t.mu.Unlock()
	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(200 * time.Millisecond)})
}
