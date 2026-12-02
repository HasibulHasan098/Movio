package ui

// Netflix-style player controls drawn on top of the picture.
//
// The video lives in a native window that Gio cannot draw over, so the controls are drawn by mpv itself as an ASS
// overlay (gradients, seek bar, icons) and the mouse is hit-tested here (the cursor is polled, like the click on the
// picture). One overlay is rebuilt about four times a second while the controls are visible.

import (
	"fmt"
	"image"
	"strings"

	"movio/internal/winapi"
)

type ovBtn struct {
	id         string
	x, y, w, h int
}

const (
	icoPlay   = ""
	icoPause  = ""
	icoUndo   = ""
	icoRedo   = ""
	icoVolume = ""
	icoMute   = ""
	icoFull   = ""
	icoWindow = ""
	icoNext   = ""
	icoSubs   = ""
	icoAudio  = ""
	icoList   = ""
	icoSrc    = ""
	icoGear   = ""
	icoInfo   = ""
	icoLock   = ""
	icoPip    = ""
)

func assRect(x, y, w, h int) string {
	return fmt.Sprintf("m %d %d l %d %d %d %d %d %d", x, y, x+w, y, x+w, y+h, x, y+h)
}

func assCircle(cx, cy, r int) string {
	k := int(float64(r) * 0.5523)
	return fmt.Sprintf("m %d %d b %d %d %d %d %d %d b %d %d %d %d %d %d b %d %d %d %d %d %d b %d %d %d %d %d %d",
		cx-r, cy,
		cx-r, cy-k, cx-k, cy-r, cx, cy-r,
		cx+k, cy-r, cx+r, cy-k, cx+r, cy,
		cx+r, cy+k, cx+k, cy+r, cx, cy+r,
		cx-k, cy+r, cx-r, cy+k, cx-r, cy)
}

func assHex(a int) string { return fmt.Sprintf("&H%02X&", 255-a) } // opacity 0..255 -> ASS alpha

type assBuf struct{ lines []string }

func (b *assBuf) shape(path string, rgb string, opacity int) {
	b.lines = append(b.lines, fmt.Sprintf(`{\an7\pos(0,0)\bord0\shad0\1c&H%s&\1a%s\p1}%s{\p0}`, rgb, assHex(opacity), path))
}

func (b *assBuf) text(x, y, an, fs int, font, rgb string, opacity int, bold bool, s string) {
	bd := 0
	if bold {
		bd = 1
	}
	b.lines = append(b.lines, fmt.Sprintf(`{\an%d\pos(%d,%d)\bord0\shad0\fn%s\fs%d\b%d\1c&H%s&\1a%s}%s`, an, x, y, font, fs, bd, rgb, assHex(opacity), s))
}

// playerOverlay draws the controls (or removes them) and rebuilds the hit areas.
func (a *App) playerOverlay(pl *PlayerState, rect image.Rectangle, s float64, show bool, cur image.Point, inWin bool, panel string) {
	p := pl.p
	if p == nil || p.H == 0 {
		return
	}
	if !show {
		if pl.ovShown {
			p.Cmd("osd-overlay", "1", "none", "")
			pl.ovShown = false
			pl.ovBtns = nil
		}
		return
	}
	W, H := rect.Dx(), rect.Dy()
	if W < 200 || H < 200 {
		return
	}
	px := func(v float64) int { return int(v * s) }
	pt := cur.Sub(rect.Min)
	hov := func(b ovBtn) bool {
		return inWin && pt.X >= b.x && pt.X < b.x+b.w && pt.Y >= b.y && pt.Y < b.y+b.h
	}
	var b assBuf
	// soft black fade at the bottom (and a lighter one at the top) so the controls read on any picture
	gh := px(260)
	const bands = 52
	for i := 0; i < bands; i++ {
		y0, y1 := H-gh+gh*i/bands, H-gh+gh*(i+1)/bands
		op := int(215 * float64(i+1) / bands * float64(i+1) / bands)
		b.shape(assRect(0, y0, W, y1-y0), "000000", op)
	}
	th := px(120)
	for i := 0; i < 12; i++ {
		y0, y1 := th*i/12, th*(i+1)/12
		b.shape(assRect(0, y0, W, y1-y0), "000000", int(120*float64(12-i)/12*float64(12-i)/12))
	}

	var btns []ovBtn
	add := func(id string, x, y, w, h int) ovBtn {
		bt := ovBtn{id, x, y, w, h}
		btns = append(btns, bt)
		return bt
	}
	icon := func(id, glyph string, cx, cy, size int, active bool) {
		bt := add(id, cx-px(30), cy-px(30), px(60), px(60))
		op := 235
		if hov(bt) || active {
			op = 255
			b.shape(assCircle(cx, cy, px(26)), "FFFFFF", 36)
		}
		b.text(cx, cy, 5, size, "Segoe MDL2 Assets", "FFFFFF", op, false, glyph)
	}

	// ---- seek bar ----
	margin := px(44)
	timeW := px(112)
	sx0, sx1 := margin, W-margin-timeW
	sy := H - px(116)
	seekHit := add("seek", sx0-px(8), sy-px(18), sx1-sx0+px(16), px(36))
	seekOn := hov(seekHit) || pl.ovDrag == "seek"
	th2 := px(5)
	if seekOn {
		th2 = px(8)
	}
	b.shape(assRect(sx0, sy-th2/2, sx1-sx0, th2), "FFFFFF", 70)
	frac := 0.0
	if pl.dur > 0 {
		frac = pl.pos / pl.dur
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
	}
	if pl.ovDrag == "seek" {
		frac = clampF(float64(pt.X-sx0) / float64(sx1-sx0))
	}
	px1 := sx0 + int(float64(sx1-sx0)*frac)
	b.shape(assRect(sx0, sy-th2/2, px1-sx0, th2), "0914E5", 255) // Netflix red (BGR)
	kr := px(8)
	if seekOn {
		kr = px(12)
	}
	b.shape(assCircle(px1, sy, kr), "0914E5", 255)
	remain := pl.dur - pl.pos
	if pl.ovDrag == "seek" {
		remain = pl.dur * (1 - frac)
	}
	b.text(W-margin, sy, 6, px(22), "Segoe UI", "FFFFFF", 235, false, fmtTime(remain))

	// ---- buttons row ----
	ry := H - px(56)
	x := margin + px(26)
	play, pg := icoPlay, "play"
	if !pl.paused {
		play, pg = icoPause, "pause"
	}
	_ = pg
	icon("play", play, x, ry, px(34), false)
	x += px(70)
	icon("back10", icoUndo, x, ry, px(32), false)
	b.text(x, ry+px(1), 5, px(11), "Segoe UI", "FFFFFF", 235, true, "10")
	x += px(66)
	icon("fwd10", icoRedo, x, ry, px(32), false)
	b.text(x, ry+px(1), 5, px(11), "Segoe UI", "FFFFFF", 235, true, "10")
	x += px(70)
	vol, vg := p.Float("volume"), icoVolume
	if p.Bool("mute") || vol <= 0 {
		vg = icoMute
	}
	icon("mute", vg, x, ry, px(30), false)
	vx0 := x + px(36)
	vw := px(92)
	volHit := add("vol", vx0-px(6), ry-px(16), vw+px(12), px(32))
	volOn := hov(volHit) || pl.ovDrag == "vol"
	vf := vol / 100
	if pl.ovDrag == "vol" {
		vf = clampF(float64(pt.X-vx0) / float64(vw))
	}
	if vf > 1 {
		vf = 1
	}
	b.shape(assRect(vx0, ry-px(2), vw, px(4)), "FFFFFF", 80)
	b.shape(assRect(vx0, ry-px(2), int(float64(vw)*vf), px(4)), "FFFFFF", 255)
	kr2 := px(6)
	if volOn {
		kr2 = px(8)
	}
	b.shape(assCircle(vx0+int(float64(vw)*vf), ry, kr2), "FFFFFF", 255)

	// title in the middle (Netflix shows the show and episode)
	title := pl.title
	if pl.r.season > 0 {
		title = fmt.Sprintf("%s   S%d:E%d", title, pl.r.season, pl.r.episode)
	}
	b.text(W/2, ry, 5, px(22), "Segoe UI", "FFFFFF", 235, true, strings.ReplaceAll(title, "{", "("))

	// right side, from the edge inwards
	rx := W - margin - px(26)
	icon("full", map[bool]string{true: icoWindow, false: icoFull}[pl.full], rx, ry, px(30), false)
	rx -= px(64)
	icon("pip", icoPip, rx, ry, px(28), false)
	rx -= px(64)
	icon("settings", icoGear, rx, ry, px(28), panel == "settings")
	rx -= px(64)
	sp := fmt.Sprintf("%gx", speeds[pl.speedIdx])
	bt := add("speed", rx-px(30), ry-px(30), px(60), px(60))
	op := 235
	if hov(bt) || panel == "speed" {
		op = 255
	}
	b.text(rx, ry, 5, px(24), "Segoe UI", "FFFFFF", op, true, sp)
	rx -= px(64)
	icon("audio", icoAudio, rx, ry, px(28), panel == "audio")
	rx -= px(64)
	icon("subs", icoSubs, rx, ry, px(28), panel == "subs")
	rx -= px(64)
	icon("sources", icoSrc, rx, ry, px(28), panel == "sources")
	if pl.r.season > 0 || pl.r.typ == "series" {
		rx -= px(64)
		icon("eps", icoList, rx, ry, px(28), panel == "episodes")
		rx -= px(64)
		icon("next", icoNext, rx, ry, px(28), false)
	}
	// names on hover
	tips := map[string]string{
		"play": map[bool]string{true: "Pause", false: "Play"}[!pl.paused], "back10": "Back 10 seconds", "fwd10": "Forward 10 seconds",
		"mute": "Mute", "full": "Fullscreen", "pip": "Picture in picture", "settings": "Player settings", "speed": "Playback speed",
		"audio": "Audio", "subs": "Subtitles", "sources": "Sources", "eps": "Episodes", "next": "Next episode",
	}
	for _, bt := range btns {
		tip, ok := tips[bt.id]
		if !ok || !hov(bt) {
			continue
		}
		fs := px(18)
		tw := int(float64(len([]rune(tip)))*float64(fs)*0.58) + px(28)
		th := px(36)
		cx := bt.x + bt.w/2
		if cx-tw/2 < px(8) {
			cx = tw/2 + px(8)
		}
		if cx+tw/2 > W-px(8) {
			cx = W - px(8) - tw/2
		}
		ty := bt.y - px(14)
		b.shape(assRect(cx-tw/2, ty-th, tw, th), "141414", 240)
		b.text(cx, ty-th/2, 5, fs, "Segoe UI", "FFFFFF", 255, true, tip)
		break
	}
	pl.ovBtns = btns

	data := strings.Join(b.lines, "\n")
	p.Cmd("osd-overlay", "1", "ass-events", data, fmt.Sprint(W), fmt.Sprint(H))
	pl.ovShown = true
}

func clampF(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (a *App) ovHit(pl *PlayerState, rect image.Rectangle, cur image.Point) string {
	pt := cur.Sub(rect.Min)
	// topmost (last added) first; the seek and volume areas are drawn before the icons, so check icons first
	for i := len(pl.ovBtns) - 1; i >= 0; i-- {
		b := pl.ovBtns[i]
		if pt.X >= b.x && pt.X < b.x+b.w && pt.Y >= b.y && pt.Y < b.y+b.h {
			return b.id
		}
	}
	return ""
}

// ovPress handles a mouse press on one of the overlay controls; it reports whether the press was used.
func (a *App) ovPress(pl *PlayerState, rect image.Rectangle, cur image.Point) bool {
	id := a.ovHit(pl, rect, cur)
	p := pl.p
	if id == "" || p == nil {
		return false
	}
	switch id {
	case "play":
		p.TogglePause()
	case "back10":
		p.Seek(-10)
	case "fwd10":
		p.Seek(10)
	case "mute":
		p.Cmd("cycle", "mute")
	case "full":
		a.toggleFull(pl)
	case "pip":
		a.togglePip(pl)
	case "settings":
		a.togglePanel(pl, "settings")
	case "speed":
		a.togglePanel(pl, "speed")
	case "audio":
		a.togglePanel(pl, "audio")
	case "subs":
		a.togglePanel(pl, "subs")
	case "sources":
		a.togglePanel(pl, "sources")
	case "eps":
		a.togglePanel(pl, "episodes")
	case "next":
		if s, e, ok := a.nextAfter(pl); ok {
			a.gotoEpisode(pl, s, e)
		}
	case "seek", "vol":
		pl.ovDrag = id
		a.ovDrag(pl, rect, cur)
	}
	return true
}

// ovDrag applies a drag on the seek bar or the volume slider.
func (a *App) ovDrag(pl *PlayerState, rect image.Rectangle, cur image.Point) {
	p := pl.p
	if p == nil {
		return
	}
	for _, b := range pl.ovBtns {
		if b.id != pl.ovDrag {
			continue
		}
		f := clampF(float64(cur.X-rect.Min.X-b.x-8) / float64(b.w-16))
		if pl.ovDrag == "seek" {
			pl.ovSeek = f
		} else {
			pl.vol.Value = float32(f)
			p.Set("volume", fmt.Sprint(int(f*100)))
		}
	}
}

func (a *App) ovRelease(pl *PlayerState) {
	if pl.ovDrag == "seek" && pl.p != nil && pl.dur > 0 {
		pl.p.SeekTo(pl.ovSeek * pl.dur)
	}
	pl.ovDrag = ""
}

var _ = winapi.LeftButtonDown
