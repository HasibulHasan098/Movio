// Package mpv loads libmpv (embedded, unpacked on first run) and exposes a small Player API.
package mpv

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"movio/assets"
	"movio/internal/util"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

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

var mpvDLLgz = assets.MpvDLLgz

var (
	dll                                                                    *syscall.LazyDLL
	pCreate, pInit, pCommand, pSetOpt, pSetProp, pGetProp, pFree, pDestroy *syscall.LazyProc
)

func cstr(s string) *byte { b, _ := syscall.BytePtrFromString(s); return b }

func gostr(p uintptr) string {
	if p == 0 {
		return ""
	}
	var n int
	for *(*byte)(unsafe.Pointer(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(unsafe.Pointer(p)), n))
}

// extractMPV unpacks the embedded libmpv next to user data (once per version).
func extractMPV() (string, error) {
	dir := filepath.Join(util.DataDir(), "bin")
	os.MkdirAll(dir, 0o755)
	out := filepath.Join(dir, "libmpv-2.dll")
	if st, err := os.Stat(out); err == nil && st.Size() > 1<<20 {
		return out, nil
	}
	zr, err := gzip.NewReader(util.BytesReader(mpvDLLgz))
	if err != nil {
		return "", err
	}
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, zr); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	return out, os.Rename(tmp, out)
}

func loadMPV() error {
	path, err := extractMPV()
	if err != nil {
		return err
	}
	dll = syscall.NewLazyDLL(path)
	pCreate = dll.NewProc("mpv_create")
	pInit = dll.NewProc("mpv_initialize")
	pCommand = dll.NewProc("mpv_command")
	pSetOpt = dll.NewProc("mpv_set_option_string")
	pSetProp = dll.NewProc("mpv_set_property_string")
	pGetProp = dll.NewProc("mpv_get_property_string")
	pFree = dll.NewProc("mpv_free")
	pDestroy = dll.NewProc("mpv_terminate_destroy")
	return pCreate.Find()
}

// Player wraps one libmpv instance.
type Player struct{ H uintptr }

func NewPlayer(wid uintptr) (*Player, error) {
	if dll == nil {
		if err := loadMPV(); err != nil {
			return nil, err
		}
	}
	h, _, _ := pCreate.Call()
	if h == 0 {
		return nil, errors.New("mpv_create failed")
	}
	p := &Player{H: h}
	if wid != 0 {
		p.Opt("wid", strconv.FormatUint(uint64(wid), 10))
	}
	p.Opt("osc", "no")
	p.Opt("screenshot-directory", filepath.Join(os.Getenv("USERPROFILE"), "Pictures"))
	p.Opt("ytdl", "no")
	p.Opt("load-scripts", "no")
	p.Opt("config", "no")
	p.Opt("input-default-bindings", "no")
	p.Opt("input-vo-keyboard", "no")
	p.Opt("cursor-autohide", "always")
	// Everything on the GPU: native D3D11 decode (frames stay in video memory, no CPU copy),
	// then the D3D11 renderer does scaling/colour. Fall back to other hardware paths, never silently to software first.
	p.Opt("profile", "fast")
	p.Opt("hwdec", "d3d11va,d3d11va-copy,nvdec,auto")
	p.Opt("hwdec-codecs", "all")
	p.Opt("vo", "gpu-next")
	p.Opt("gpu-api", "d3d11")
	p.Opt("gpu-context", "d3d11")
	p.Opt("d3d11-flip", "yes")
	p.Opt("swapchain-depth", "2")
	p.Opt("video-sync", "audio")
	p.Opt("interpolation", "no")
	p.Opt("dither-depth", "no")
	p.Opt("deband", "no")
	p.Opt("vd-lavc-dr", "yes")
	p.Opt("vd-lavc-fast", "yes")
	p.Opt("vd-lavc-threads", "2")
	p.Opt("scale", "bilinear")
	p.Opt("cscale", "bilinear")
	p.Opt("dscale", "bilinear")
	p.Opt("keep-open", "yes")
	p.Opt("cache", "yes")
	p.Opt("demuxer-max-bytes", "24MiB")
	p.Opt("demuxer-max-back-bytes", "4MiB")
	p.Opt("user-agent", util.UserAgent)
	p.Opt("sub-auto", "fuzzy")
	p.Opt("tls-verify", "no")
	if lf := os.Getenv("MOVIO_MPVLOG"); lf != "" {
		p.Opt("log-file", lf)
		p.Opt("msg-level", "all=v")
	}
	if r, _, _ := pInit.Call(h); int32(r) < 0 {
		return nil, errors.New("mpv_initialize failed")
	}
	return p, nil
}

func (p *Player) Opt(k, v string) {
	if p.H == 0 {
		return
	}
	pSetOpt.Call(p.H, uintptr(unsafe.Pointer(cstr(k))), uintptr(unsafe.Pointer(cstr(v))))
}

func (p *Player) Set(k, v string) {
	if p.H == 0 {
		return
	}
	pSetProp.Call(p.H, uintptr(unsafe.Pointer(cstr(k))), uintptr(unsafe.Pointer(cstr(v))))
}

func (p *Player) Get(k string) string {
	if p.H == 0 {
		return ""
	}
	r, _, _ := pGetProp.Call(p.H, uintptr(unsafe.Pointer(cstr(k))))
	if r == 0 {
		return ""
	}
	s := gostr(r)
	pFree.Call(r)
	return s
}

func (p *Player) Float(k string) float64 { f, _ := strconv.ParseFloat(p.Get(k), 64); return f }

func (p *Player) Bool(k string) bool { return p.Get(k) == "yes" }

func (p *Player) Cmd(args ...string) int {
	if p.H == 0 {
		return -1
	}
	ptrs := make([]*byte, len(args)+1)
	for i, a := range args {
		ptrs[i] = cstr(a)
	}
	r, _, _ := pCommand.Call(p.H, uintptr(unsafe.Pointer(&ptrs[0])))
	return int(int32(r))
}

func (p *Player) Load(url string, startSec float64) {
	if startSec > 5 {
		p.Set("start", strconv.FormatFloat(startSec, 'f', 0, 64))
	} else {
		p.Set("start", "none")
	}
	rc := p.Cmd("loadfile", url, "replace")
	util.Dbg(fmt.Sprintf("loadfile rc=%d", rc))
}

func (p *Player) TogglePause() { p.Cmd("cycle", "pause") }

func (p *Player) Seek(d float64) { p.Cmd("seek", strconv.FormatFloat(d, 'f', 1, 64), "relative") }

func (p *Player) SeekTo(t float64) { p.Cmd("seek", strconv.FormatFloat(t, 'f', 1, 64), "absolute") }

func (p *Player) Destroy() {
	if p.H != 0 {
		pDestroy.Call(p.H)
		p.H = 0
	}
}
