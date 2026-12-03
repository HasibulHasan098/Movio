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

	"movio/internal/util"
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

// ovSend sends one overlay layer to mpv, but only when it changed (talking to mpv every frame was the lag).
func (pl *PlayerState) ovSend(id int, data string, W, H int) {
	if pl.ovCache == nil {
		pl.ovCache = map[int]string{}
	}
	if pl.ovCache[id] == data {
		return
	}
	pl.ovCache[id] = data
	pl.p.Cmd("osd-overlay", fmt.Sprint(id), "ass-events", data, fmt.Sprint(W), fmt.Sprint(H))
}

func (pl *PlayerState) ovClear() {
	if pl.p == nil || pl.p.H == 0 {
		return
	}
	for id := range pl.ovCache {
		if id == 3 {
			continue // the skip button stays while the controls are hidden
		}
		pl.p.Cmd("osd-overlay", fmt.Sprint(id), "none", "")
		delete(pl.ovCache, id)
	}
	pl.ovBtns = nil
	pl.ovShown = false
}

// playerOverlay draws the controls (or removes them) and rebuilds the hit areas.
func (a *App) playerOverlay(pl *PlayerState, rect image.Rectangle, s float64, show bool, cur image.Point, inWin bool, panel string) {
	p := pl.p
	if p == nil || p.H == 0 {
		return
	}
	if !show {
		pl.ovClear()
		return
	}
	W, H := rect.Dx(), rect.Dy()
	if W < 160 || H < 120 {
		return
	}
	px := func(v float64) int { return int(v * s) }
	pt := cur.Sub(rect.Min)
	hov := func(b ovBtn) bool {
		return inWin && pt.X >= b.x && pt.X < b.x+b.w && pt.Y >= b.y && pt.Y < b.y+b.h
	}
	// layer 1: the fades (static, sent only when the size changes)
	var g assBuf
	pipMode := pl.pip
	gh := px(250)
	if pipMode {
		gh = px(110)
	}
	bands := 40
	if pipMode {
		bands = 14
	}
	for i := 0; i < bands; i++ {
		y0, y1 := H-gh+gh*i/bands, H-gh+gh*(i+1)/bands
		g.shape(assRect(0, y0, W, y1-y0), "000000", int(215*float64(i+1)/float64(bands)*float64(i+1)/float64(bands)))
	}
	th := px(110)
	nt := 24
	if pipMode {
		nt = 8
	}
	for i := 0; i < nt; i++ {
		y0, y1 := th*i/nt, th*(i+1)/nt
		g.shape(assRect(0, y0, W, y1-y0), "000000", int(120*float64(nt-i)/float64(nt)*float64(nt-i)/float64(nt)))
	}
	pl.ovSend(1, strings.Join(g.lines, "\n"), W, H)

	var b assBuf
	var btns []ovBtn
	add := func(id string, x, y, w, h int) ovBtn {
		bt := ovBtn{id, x, y, w, h}
		btns = append(btns, bt)
		return bt
	}
	icon := func(id, glyph string, cx, cy, size int, active bool) {
		bt := add(id, cx-px(26), cy-px(26), px(52), px(52))
		op := 235
		if hov(bt) || active {
			op = 255
			b.shape(assCircle(cx, cy, px(23)), "FFFFFF", 36)
		}
		b.text(cx, cy, 5, size, "Segoe MDL2 Assets", "FFFFFF", op, false, glyph)
	}
	frac := 0.0
	if pl.dur > 0 {
		frac = clampF(pl.pos / pl.dur)
	}
	margin := px(44)
	if pipMode {
		margin = px(16)
	}
	timeW := px(112)
	if pipMode {
		timeW = px(84)
	}
	sx0, sx1 := margin, W-margin-timeW
	sy := H - px(116)
	if pipMode {
		sy = H - px(62)
	}
	seekHit := add("seek", sx0-px(8), sy-px(16), sx1-sx0+px(16), px(32))
	seekOn := hov(seekHit) || pl.ovDrag == "seek"
	th2 := px(5)
	if seekOn {
		th2 = px(8)
	}
	if pl.ovDrag == "seek" {
		frac = clampF(float64(pt.X-sx0) / float64(sx1-sx0))
	}
	b.shape(assRect(sx0, sy-th2/2, sx1-sx0, th2), "FFFFFF", 70)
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
	tfs := px(22)
	if pipMode {
		tfs = px(17)
	}
	b.text(W-margin, sy, 6, tfs, "Segoe UI", "FFFFFF", 235, false, fmtTime(remain))

	play := icoPlay
	if !pl.paused {
		play = icoPause
	}
	if pipMode {
		// picture-in-picture: title top-left, restore and close top-right; play, -10/+10, mute bottom-left, next and
		// speed bottom-right (nothing here needs a side panel, which the small window does not have)
		ry := H - px(24)
		x := margin + px(18)
		icon("play", play, x, ry, px(24), false)
		x += px(46)
		if W >= px(300) {
			icon("back10", icoUndo, x, ry, px(22), false)
			b.text(x, ry+px(1), 5, px(8), "Segoe UI", "FFFFFF", 235, true, "10")
			x += px(46)
			icon("fwd10", icoRedo, x, ry, px(22), false)
			b.text(x, ry+px(1), 5, px(8), "Segoe UI", "FFFFFF", 235, true, "10")
			x += px(46)
		}
		if W >= px(420) {
			vg := icoVolume
			if p.Bool("mute") || p.Float("volume") <= 0 {
				vg = icoMute
			}
			icon("mute", vg, x, ry, px(22), false)
		}
		rx := W - margin - px(18)
		bt := add("speedcycle", rx-px(22), ry-px(22), px(44), px(44))
		op := 235
		if hov(bt) {
			op = 255
			b.shape(assCircle(rx, ry, px(20)), "FFFFFF", 36)
		}
		b.text(rx, ry, 5, px(17), "Segoe UI", "FFFFFF", op, true, fmt.Sprintf("%gx", speeds[pl.speedIdx]))
		if W >= px(340) && (pl.r.season > 0 || pl.r.typ == "series") {
			rx -= px(46)
			icon("next", icoNext, rx, ry, px(22), false)
		}
		if W >= px(300) {
			b.text(margin, px(34), 4, px(17), "Segoe UI", "FFFFFF", 235, true, strings.ReplaceAll(pl.title, "{", "("))
		}
		tr := W - px(16) - px(24)
		icon("pipclose", "", tr, px(32), px(20), false)
		icon("pipexit", icoFull, tr-px(48), px(32), px(22), false)
	} else {
		ry := H - px(56)
		x := margin + px(26)
		icon("play", play, x, ry, px(34), false)
		x += px(62)
		icon("back10", icoUndo, x, ry, px(30), false)
		b.text(x, ry+px(1), 5, px(10), "Segoe UI", "FFFFFF", 235, true, "10")
		x += px(60)
		icon("fwd10", icoRedo, x, ry, px(30), false)
		b.text(x, ry+px(1), 5, px(10), "Segoe UI", "FFFFFF", 235, true, "10")
		x += px(62)
		vol, vg := p.Float("volume"), icoVolume
		if p.Bool("mute") || vol <= 0 {
			vg = icoMute
		}
		icon("mute", vg, x, ry, px(28), false)
		leftEnd := x + px(30)
		if W > px(1100) {
			vx0 := x + px(34)
			vw := px(84)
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
			leftEnd = vx0 + vw + px(10)
		}
		// right side: the most useful controls first; whatever does not fit is left out (never overlaps)
		type rbtn struct{ id, glyph string }
		list := []rbtn{{"full", map[bool]string{true: icoWindow, false: icoFull}[pl.full]}, {"pip", icoPip}, {"speed", ""}, {"quality", ""}, {"audio", icoAudio}, {"subs", icoSubs}, {"sources", icoSrc}}
		if pl.r.season > 0 || pl.r.typ == "series" {
			list = append(list, rbtn{"eps", icoList}, rbtn{"next", icoNext})
		}
		list = append(list, rbtn{"settings", icoGear})
		step := px(58)
		avail := (W - margin - px(26)) - leftEnd - px(24)
		n := avail / step
		if n > len(list) {
			n = len(list)
		}
		if n < 1 {
			n = 1
		}
		rx := W - margin - px(26)
		for k := 0; k < n; k++ {
			it := list[k]
			if it.id == "speed" {
				bt := add("speed", rx-px(26), ry-px(26), px(52), px(52))
				op := 235
				if hov(bt) || (panel != "" && panel == "speed") {
					op = 255
				}
				b.text(rx, ry, 5, px(22), "Segoe UI", "FFFFFF", op, true, fmt.Sprintf("%gx", speeds[pl.speedIdx]))
			} else if it.id == "quality" {
				bt := add("quality", rx-px(26), ry-px(26), px(52), px(52))
				op := 235
				if hov(bt) || (panel != "" && panel == "quality") {
					op = 255
				}
				b.text(rx, ry, 5, px(17), "Segoe UI", "FFFFFF", op, true, a.curQuality(pl))
			} else {
				icon(it.id, it.glyph, rx, ry, px(27), panel != "" && panel == map[string]string{"subs": "subs", "sources": "sources", "eps": "episodes", "audio": "audio", "settings": "settings"}[it.id])
			}
			rx -= step
		}
		// the title fits in the middle when there is room
		gap := rx + px(26) - leftEnd
		if gap > px(300) {
			title := pl.title
			b.text(leftEnd+gap/2, ry, 5, px(21), "Segoe UI", "FFFFFF", 235, true, strings.ReplaceAll(title, "{", "("))
		}
	}
	// names on hover
	tips := map[string]string{
		"play": map[bool]string{true: "Pause", false: "Play"}[!pl.paused], "back10": "Back 10 seconds", "fwd10": "Forward 10 seconds",
		"mute": "Mute", "full": "Fullscreen", "pip": "Picture in picture", "settings": "Player settings", "speed": "Playback speed",
		"quality": "Video quality", "audio": "Audio", "subs": "Subtitles", "sources": "Sources", "eps": "Episodes", "next": "Next episode",
		"pipexit": "Back to full player", "pipclose": "Close", "speedcycle": "Playback speed",
	}
	for _, bt := range btns {
		tip, ok := tips[bt.id]
		if !ok || !hov(bt) {
			continue
		}
		fs := px(18)
		if pipMode {
			fs = px(15)
		}
		tw := int(float64(len([]rune(tip)))*float64(fs)*0.58) + px(26)
		thh := fs + px(16)
		cx := bt.x + bt.w/2
		if cx-tw/2 < px(6) {
			cx = tw/2 + px(6)
		}
		if cx+tw/2 > W-px(6) {
			cx = W - px(6) - tw/2
		}
		ty := bt.y - px(8)
		if bt.y < H/2 { // controls at the top get their name underneath
			ty = bt.y + bt.h + thh + px(4)
		}
		b.shape(assRect(cx-tw/2, ty-thh, tw, thh), "141414", 240)
		b.text(cx, ty-thh/2, 5, fs, "Segoe UI", "FFFFFF", 255, true, tip)
		break
	}
	pl.ovBtns = btns
	pl.ovSend(2, strings.Join(b.lines, "\n"), W, H)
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
	if b := pl.skipBtn; pl.skipID != "" && pt.X >= b.x && pt.X < b.x+b.w && pt.Y >= b.y && pt.Y < b.y+b.h {
		return pl.skipID
	}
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
	util.Dbg(fmt.Sprintf("overlay press %q cur=%v rect=%v n=%d", id, cur, rect, len(pl.ovBtns)))
	p := pl.p
	if id == "" || p == nil {
		return false
	}
	switch id {
	case "skip", "nextep":
		a.skipDo(pl, id, pl.skipTo)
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
	case "pipexit":
		a.togglePip(pl)
	case "speedcycle":
		pl.speedIdx = (pl.speedIdx + 1) % len(speeds)
		p.Set("speed", fmt.Sprint(speeds[pl.speedIdx]))
	case "pipclose":
		a.togglePip(pl)
		a.back()
	case "settings":
		a.togglePanel(pl, "settings")
	case "speed":
		a.togglePanel(pl, "speed")
	case "quality":
		a.togglePanel(pl, "quality")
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

// ovOnButton reports whether the point is over one of the overlay controls.
func (a *App) ovOnButton(pl *PlayerState, rect image.Rectangle, cur image.Point) bool {
	return a.ovHit(pl, rect, cur) != ""
}

// curQuality is the label of the quality button: the playing source's quality, or "Auto".
func (a *App) curQuality(pl *PlayerState) string {
	pl.mu.Lock()
	defer pl.mu.Unlock()
	if pl.sel >= 0 && pl.sel < len(pl.streams) {
		if q := qualityLabel(pl.streams[pl.sel].QualityPx()); q != "" {
			return q
		}
	}
	return "Auto"
}
