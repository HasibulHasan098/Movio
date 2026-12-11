// Movio setup: a small wizard-style installer (Gio UI) that embeds Movio.exe (built into
// installer/payload by build.ps1). No administrator rights needed.
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/gpu/headless"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/sys/windows/registry"
)

//go:embed payload/Movio.exe
var payload []byte

//go:embed logo.png
var logoPNG []byte

//go:embed movio.ico
var icoBytes []byte

var version = "3.3.1"

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Movio`

type (
	C = layout.Context
	D = layout.Dimensions
)

var (
	cBg   = color.NRGBA{0x12, 0x12, 0x12, 255}
	cS1   = color.NRGBA{0x1b, 0x1b, 0x1a, 255}
	cS2   = color.NRGBA{0x24, 0x24, 0x23, 255}
	cS3   = color.NRGBA{0x2e, 0x2e, 0x2c, 255}
	cInk  = color.NRGBA{0xf2, 0xef, 0xe9, 255}
	cMut  = color.NRGBA{0x9a, 0x96, 0x8d, 255}
	cAcc  = color.NRGBA{0xe5, 0x09, 0x14, 255}
	cOk   = color.NRGBA{0x32, 0xd7, 0x4b, 255}
	sqExp = 2 / math.Pow(2, 1.5)
)

// ---------- install steps ----------

type opts struct {
	dir     string
	desktop bool
	start   bool
	launch  bool
}

type state struct {
	mu       sync.Mutex
	page     int // 0 options, 1 installing, 2 done, 3 error
	progress float64
	status   string
	errMsg   string
	exe      string
}

func (s *state) set(f func()) { s.mu.Lock(); f(); s.mu.Unlock() }

func ps(script string) error {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run()
}

func shortcut(lnk, target, dir string) error {
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	return ps(fmt.Sprintf("$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s,0';$s.Description='Movio';$s.Save()",
		esc(lnk), esc(target), esc(dir), esc(target)))
}

func install(o opts, st *state) {
	fail := func(msg string) { st.set(func() { st.page, st.errMsg = 3, msg }) }
	st.set(func() { st.page, st.progress, st.status = 1, 0, "Preparing…" })
	exec.Command("taskkill", "/F", "/IM", "Movio.exe").Run() // release a running copy
	time.Sleep(300 * time.Millisecond)

	if err := os.MkdirAll(o.dir, 0o755); err != nil {
		fail("Could not create the install folder.\n" + err.Error())
		return
	}
	exe := filepath.Join(o.dir, "Movio.exe")
	f, err := os.Create(exe + ".new")
	if err != nil {
		fail("Could not write to the install folder.\n" + err.Error())
		return
	}
	st.set(func() { st.status = "Copying files…" })
	const chunk = 1 << 20
	for off := 0; off < len(payload); off += chunk {
		end := off + chunk
		if end > len(payload) {
			end = len(payload)
		}
		if _, err := f.Write(payload[off:end]); err != nil {
			f.Close()
			fail("Copying failed.\n" + err.Error())
			return
		}
		p := 0.9 * float64(end) / float64(len(payload))
		st.set(func() { st.progress = p })
		time.Sleep(8 * time.Millisecond) // lets the bar animate even on fast disks
	}
	f.Close()
	os.Remove(exe)
	if err := os.Rename(exe+".new", exe); err != nil {
		fail("Could not replace Movio.exe (is it still running?).\n" + err.Error())
		return
	}

	st.set(func() { st.status, st.progress = "Creating shortcuts…", 0.93 })
	if o.start {
		lnk := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Movio.lnk`)
		os.MkdirAll(filepath.Dir(lnk), 0o755)
		shortcut(lnk, exe, o.dir)
	}
	if o.desktop {
		home, _ := os.UserHomeDir()
		shortcut(filepath.Join(home, `Desktop\Movio.lnk`), exe, o.dir)
	}

	st.set(func() { st.status, st.progress = "Registering with Windows…", 0.97 })
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE); err == nil {
		k.SetStringValue("DisplayName", "Movio")
		k.SetStringValue("DisplayVersion", version)
		k.SetStringValue("Publisher", "Hasibul Hasan")
		k.SetStringValue("URLInfoAbout", "https://github.com/HasibulHasan098/Movio")
		k.SetStringValue("HelpLink", "https://github.com/HasibulHasan098/Movio/issues")
		k.SetStringValue("Comments", "Ad-free movies, series and anime")
		k.SetStringValue("InstallLocation", o.dir)
		k.SetStringValue("DisplayIcon", exe)
		k.SetStringValue("UninstallString", `"`+exe+`" --uninstall`)
		k.SetDWordValue("NoModify", 1)
		k.SetDWordValue("NoRepair", 1)
		k.SetDWordValue("EstimatedSize", uint32(len(payload)/1024))
		k.Close()
	}
	// App Paths: lets Windows Search, Run, Raycast and other launchers find Movio.exe by name
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\App Paths\Movio.exe`, registry.SET_VALUE); err == nil {
		k.SetStringValue("", exe)
		k.SetStringValue("Path", o.dir)
		k.Close()
	}
	// tell the shell the Start Menu changed so launchers re-index right away
	ps(`Add-Type -Namespace W -Name S -MemberDefinition '[DllImport("shell32.dll")] public static extern void SHChangeNotify(int e,int f,System.IntPtr a,System.IntPtr b);'; [W.S]::SHChangeNotify(0x08000000,0,[IntPtr]::Zero,[IntPtr]::Zero)`)
	st.set(func() { st.page, st.progress, st.status, st.exe = 2, 1, "Done", exe })
}

// ---------- UI ----------

type ui struct {
	w      *app.Window
	th     *material.Theme
	st     *state
	dir    widget.Editor
	desk   *widget.Clickable
	menu   *widget.Clickable
	launch *widget.Clickable
	b      map[string]*widget.Clickable
	on     map[string]bool
	logo   paint.ImageOp
	hwnd   uintptr
}

func (u *ui) btn(k string) *widget.Clickable {
	if c, ok := u.b[k]; ok {
		return c
	}
	c := new(widget.Clickable)
	u.b[k] = c
	return c
}

func sq(ops *op.Ops, r image.Rectangle, rad int) clip.Op {
	if m := minI(r.Dx(), r.Dy()) / 2; rad > m {
		rad = m
	}
	x0, y0, x1, y1, rr := float32(r.Min.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Max.Y), float32(rad)
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(x0+rr, y0))
	p.LineTo(f32.Pt(x1-rr, y0))
	corner := func(cx, cy float32, f func(s, c float32) (float32, float32)) {
		for i := 1; i <= 22; i++ {
			t := float64(i) / 22 * math.Pi / 2
			dx, dy := f(float32(math.Pow(math.Sin(t), sqExp)), float32(math.Pow(math.Cos(t), sqExp)))
			p.LineTo(f32.Pt(cx+dx*rr, cy+dy*rr))
		}
	}
	corner(x1-rr, y0+rr, func(s, c float32) (float32, float32) { return s, -c })
	p.LineTo(f32.Pt(x1, y1-rr))
	corner(x1-rr, y1-rr, func(s, c float32) (float32, float32) { return c, s })
	p.LineTo(f32.Pt(x0+rr, y1))
	corner(x0+rr, y1-rr, func(s, c float32) (float32, float32) { return -s, c })
	p.LineTo(f32.Pt(x0, y0+rr))
	corner(x0+rr, y0+rr, func(s, c float32) (float32, float32) { return -c, -s })
	p.Close()
	return clip.Outline{Path: p.End()}.Op()
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func fill(gtx C, col color.NRGBA, sz image.Point, r int) {
	defer sq(gtx.Ops, image.Rectangle{Max: sz}, r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
}

func wrap(gtx C, bg color.NRGBA, r int, w layout.Widget) D {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	c := m.Stop()
	if r < 0 {
		r = d.Size.Y / 2
	}
	fill(gtx, bg, d.Size, r)
	c.Add(gtx.Ops)
	return d
}

func (u *ui) label(gtx C, sz float32, col color.NRGBA, s string, bold bool) D {
	l := material.Label(u.th, unit.Sp(sz), s)
	l.Color = col
	if bold {
		l.Font.Weight = font.Bold
	}
	return l.Layout(gtx)
}

func inset(gtx C, l, t, r, b int, w layout.Widget) D {
	return layout.Inset{Left: unit.Dp(l), Top: unit.Dp(t), Right: unit.Dp(r), Bottom: unit.Dp(b)}.Layout(gtx, w)
}

func dp(gtx C, v int) int { return gtx.Dp(unit.Dp(v)) }

func minU(a uint8, b int) uint8 {
	if int(a)+b > 255 {
		return 255
	}
	return a + uint8(b)
}

func (u *ui) button(gtx C, c *widget.Clickable, label string, bg, fg color.NRGBA, h int) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = dp(gtx, h)
		col := bg
		if c.Hovered() {
			col = color.NRGBA{minU(bg.R, 16), minU(bg.G, 16), minU(bg.B, 16), 255}
		}
		return wrap(gtx, col, -1, func(gtx C) D {
			return inset(gtx, h*6/10, 0, h*6/10, 0, func(gtx C) D {
				gtx.Constraints.Min.Y = dp(gtx, h)
				return layout.Center.Layout(gtx, func(gtx C) D { return u.label(gtx, 15, fg, label, true) })
			})
		})
	})
}

func (u *ui) toggle(gtx C, key, text string, c *widget.Clickable) D {
	if c.Clicked(gtx) {
		u.on[key] = !u.on[key]
	}
	return c.Layout(gtx, func(gtx C) D {
		return inset(gtx, 0, 6, 0, 6, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return u.label(gtx, 15, cInk, text, false) }),
				layout.Rigid(func(gtx C) D {
					w, h := dp(gtx, 44), dp(gtx, 24)
					track := cS3
					if u.on[key] {
						track = cAcc
					}
					fill(gtx, track, image.Pt(w, h), h/2)
					k := h - dp(gtx, 6)
					x := dp(gtx, 3)
					if u.on[key] {
						x = w - k - dp(gtx, 3)
					}
					st := op.Offset(image.Pt(x, dp(gtx, 3))).Push(gtx.Ops)
					fill(gtx, cInk, image.Pt(k, k), k/2)
					st.Pop()
					return D{Size: image.Pt(w, h)}
				}))
		})
	})
}

func (u *ui) winButtons(gtx C, h int) D {
	one := func(k, glyph string, hover color.NRGBA, act system.Action) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			c := u.btn(k)
			if c.Clicked(gtx) {
				u.w.Perform(act)
			}
			return c.Layout(gtx, func(gtx C) D {
				w := dp(gtx, 46)
				gtx.Constraints = layout.Exact(image.Pt(w, h))
				if c.Hovered() {
					paint.FillShape(gtx.Ops, hover, clip.Rect{Max: image.Pt(w, h)}.Op())
				}
				return layout.Center.Layout(gtx, func(gtx C) D {
					l := material.Label(u.th, unit.Sp(11), glyph)
					l.Font = font.Font{Typeface: "Segoe MDL2 Assets"}
					l.Color = cInk
					return l.Layout(gtx)
				})
			})
		})
	}
	return layout.Flex{}.Layout(gtx, one("min", "\uE921", cS2, system.ActionMinimize), one("close", "\uE8BB", cAcc, system.ActionClose))
}

func (u *ui) layout(gtx C) D {
	paint.Fill(gtx.Ops, cBg)
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	bar := dp(gtx, 40)
	leftW := dp(gtx, 270)

	// left brand panel
	fill(gtx, cS1, image.Pt(leftW, H), 0)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(leftW, H))
	layout.Center.Layout(g, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				s := dp(gtx, 150)
				sc := float32(s) / float32(u.logo.Size().X)
				a := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
				u.logo.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				a.Pop()
				return D{Size: image.Pt(s, s)}
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 14, 0, 0, func(gtx C) D { return u.label(gtx, 32, cAcc, "Movio", true) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 2, 0, 0, func(gtx C) D { return u.label(gtx, 14, cMut, "Version "+version, false) })
			}),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 18, 0, 0, func(gtx C) D { return u.label(gtx, 13, cMut, "Ad-free movies, series and anime", false) })
			}))
	})
	// drag over the brand panel
	func() {
		defer clip.Rect{Max: image.Pt(leftW, H)}.Push(gtx.Ops).Pop()
		system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
	}()

	// title bar over the right side (drag area + window buttons)
	st := op.Offset(image.Pt(leftW, 0)).Push(gtx.Ops)
	g = gtx
	g.Constraints = layout.Exact(image.Pt(W-leftW, bar))
	layout.Flex{}.Layout(g,
		layout.Flexed(1, func(gtx C) D {
			sz := gtx.Constraints.Max
			defer clip.Rect{Max: sz}.Push(gtx.Ops).Pop()
			system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
			return D{Size: sz}
		}),
		layout.Rigid(func(gtx C) D { return u.winButtons(gtx, bar) }))
	st.Pop()

	// content
	u.st.mu.Lock()
	page, prog, status, errMsg, exe := u.st.page, u.st.progress, u.st.status, u.st.errMsg, u.st.exe
	u.st.mu.Unlock()
	st = op.Offset(image.Pt(leftW+dp(gtx, 44), bar+dp(gtx, 14))).Push(gtx.Ops)
	g = gtx
	g.Constraints = layout.Exact(image.Pt(W-leftW-dp(gtx, 88), H-bar-dp(gtx, 44)))
	switch page {
	case 0:
		u.pageOptions(g)
	case 1:
		u.pageProgress(g, prog, status)
	case 2:
		u.pageDone(g, exe)
	default:
		u.pageError(g, errMsg)
	}
	st.Pop()
	return D{Size: gtx.Constraints.Max}
}

func (u *ui) head(gtx C, title, sub string) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.label(gtx, 26, cInk, title, true) }),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 0, 6, 0, 18, func(gtx C) D { return u.label(gtx, 14, cMut, sub, false) })
		}))
}

func (u *ui) pageOptions(gtx C) D {
	if u.btn("cancel").Clicked(gtx) {
		u.w.Perform(system.ActionClose)
	}
	if u.btn("install").Clicked(gtx) {
		o := opts{dir: strings.TrimSpace(u.dir.Text()), desktop: u.on["desktop"], start: u.on["start"], launch: u.on["launch"]}
		if o.dir == "" {
			o.dir = defaultDir()
		}
		go func() {
			install(o, u.st)
			if o.launch {
				u.st.mu.Lock()
				exe, ok := u.st.exe, u.st.page == 2
				u.st.mu.Unlock()
				if ok {
					time.Sleep(700 * time.Millisecond)
					exec.Command(exe).Start()
					os.Exit(0)
				}
			}
		}()
	}
	title := "Install Movio"
	label := "Install"
	if existing() {
		title, label = "Update Movio", "Update"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return u.head(gtx, title, "Pick a folder and the shortcuts you want. No administrator rights needed.")
		}),
		layout.Rigid(func(gtx C) D { return u.label(gtx, 13, cMut, "Install location", false) }),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 0, 6, 0, 14, func(gtx C) D {
				return wrap(gtx, cS2, dp(gtx, 20), func(gtx C) D {
					gtx.Constraints.Min.Y = dp(gtx, 40)
					return inset(gtx, 16, 11, 16, 0, func(gtx C) D {
						u.dir.SingleLine = true
						e := material.Editor(u.th, &u.dir, defaultDir())
						e.TextSize = unit.Sp(14)
						e.Color, e.HintColor = cInk, cMut
						return e.Layout(gtx)
					})
				})
			})
		}),
		layout.Rigid(func(gtx C) D { return u.toggle(gtx, "desktop", "Create a desktop shortcut", u.desk) }),
		layout.Rigid(func(gtx C) D { return u.toggle(gtx, "start", "Add to the Start menu", u.menu) }),
		layout.Rigid(func(gtx C) D { return u.toggle(gtx, "launch", "Start Movio when finished", u.launch) }),
		layout.Rigid(func(gtx C) D {
			return inset(gtx, 0, 14, 0, 0, func(gtx C) D {
				return u.label(gtx, 12, cMut, fmt.Sprintf("Needs about %d MB of disk space.", len(payload)/1024/1024+5), false)
			})
		}),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)} }),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 1)} }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return u.button(gtx, u.btn("cancel"), "Cancel", cS2, cInk, 42) })
				}),
				layout.Rigid(func(gtx C) D { return u.button(gtx, u.btn("install"), label, cAcc, cInk, 42) }))
		}))
}

func (u *ui) pageProgress(gtx C, prog float64, status string) D {
	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(30 * time.Millisecond)})
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.head(gtx, "Installing Movio…", "This only takes a moment.") }),
		layout.Flexed(1, func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						w, h := gtx.Constraints.Max.X, dp(gtx, 12)
						fill(gtx, cS2, image.Pt(w, h), h/2)
						if fw := int(float64(w) * prog); fw > h {
							fill(gtx, cAcc, image.Pt(fw, h), h/2)
						} else if prog > 0 {
							fill(gtx, cAcc, image.Pt(h, h), h/2)
						}
						return D{Size: image.Pt(w, h)}
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 14, 0, 0, func(gtx C) D {
							return layout.Flex{}.Layout(gtx,
								layout.Flexed(1, func(gtx C) D { return u.label(gtx, 14, cMut, status, false) }),
								layout.Rigid(func(gtx C) D { return u.label(gtx, 14, cInk, fmt.Sprintf("%d%%", int(prog*100)), true) }))
						})
					}))
			})
		}))
}

func (u *ui) tick(gtx C, col color.NRGBA, size int) D {
	fill(gtx, col, image.Pt(size, size), size/2)
	var p clip.Path
	p.Begin(gtx.Ops)
	k := float32(size)
	p.MoveTo(f32.Pt(k*0.28, k*0.52))
	p.LineTo(f32.Pt(k*0.44, k*0.68))
	p.LineTo(f32.Pt(k*0.74, k*0.34))
	paint.FillShape(gtx.Ops, cBg, clip.Stroke{Path: p.End(), Width: k * 0.09}.Op())
	return D{Size: image.Pt(size, size)}
}

func (u *ui) pageDone(gtx C, exe string) D {
	if u.btn("launchnow").Clicked(gtx) {
		exec.Command(exe).Start()
		os.Exit(0)
	}
	if u.btn("closedone").Clicked(gtx) {
		os.Exit(0)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return u.tick(gtx, cOk, dp(gtx, 76)) }),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 18, 0, 0, func(gtx C) D { return u.label(gtx, 26, cInk, "Movio is ready", true) })
					}),
					layout.Rigid(func(gtx C) D {
						return inset(gtx, 0, 6, 0, 0, func(gtx C) D { return u.label(gtx, 14, cMut, "Find it in the Start menu or on your desktop.", false) })
					}))
			})
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 1)} }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 0, 10, 0, func(gtx C) D { return u.button(gtx, u.btn("closedone"), "Close", cS2, cInk, 42) })
				}),
				layout.Rigid(func(gtx C) D { return u.button(gtx, u.btn("launchnow"), "Launch Movio", cAcc, cInk, 42) }))
		}))
}

func (u *ui) pageError(gtx C, msg string) D {
	if u.btn("closeerr").Clicked(gtx) {
		os.Exit(1)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.head(gtx, "Setup couldn't finish", "Nothing else was changed.") }),
		layout.Rigid(func(gtx C) D { return u.label(gtx, 14, cInk, msg, false) }),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)} }),
		layout.Rigid(func(gtx C) D { return u.button(gtx, u.btn("closeerr"), "Close", cS2, cInk, 42) }))
}

// ---------- helpers ----------

func defaultDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Movio") }

func existing() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	pSendMessage      = user32.NewProc("SendMessageW")
	pCreateIconRes    = user32.NewProc("CreateIconFromResourceEx")
	pSetWindowPos     = user32.NewProc("SetWindowPos")
	pGetWindowRect    = user32.NewProc("GetWindowRect")
	pGetSystemMetrics = user32.NewProc("GetSystemMetrics")
)

func setIcon(hwnd uintptr) {
	n := int(icoBytes[4]) | int(icoBytes[5])<<8
	for _, want := range []int{32, 64} {
		for i := 0; i < n; i++ {
			e := icoBytes[6+16*i:]
			w := int(e[0])
			if w == 0 {
				w = 256
			}
			if w != want {
				continue
			}
			size := int(e[8]) | int(e[9])<<8 | int(e[10])<<16 | int(e[11])<<24
			off := int(e[12]) | int(e[13])<<8 | int(e[14])<<16 | int(e[15])<<24
			h, _, _ := pCreateIconRes.Call(uintptr(unsafe.Pointer(&icoBytes[off])), uintptr(size), 1, 0x00030000, uintptr(want), uintptr(want), 0)
			which := uintptr(0)
			if want == 64 {
				which = 1
			}
			pSendMessage.Call(hwnd, 0x80, which, h)
		}
	}
}

func centre(hwnd uintptr) {
	var r [4]int32
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0])))
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	w, h := int(r[2]-r[0]), int(r[3]-r[1])
	pSetWindowPos.Call(hwnd, 0, uintptr((int(sw)-w)/2), uintptr((int(sh)-h)/2), 0, 0, 0x0001|0x0004) // NOSIZE|NOZORDER
}

func silentInstall() {
	st := &state{}
	install(opts{dir: defaultDir(), desktop: true, start: true}, st)
	if st.page == 3 {
		os.Exit(1)
	}
}

func main() {
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "/S") || strings.EqualFold(a, "--silent") {
			silentInstall()
			return
		}
	}
	th := material.NewTheme()
	var coll []font.FontFace
	for _, f := range []struct {
		path string
		face font.Font
	}{
		{`C:\Windows\Fonts\segoeui.ttf`, font.Font{Typeface: "Segoe UI"}},
		{`C:\Windows\Fonts\segoeuib.ttf`, font.Font{Typeface: "Segoe UI", Weight: font.Bold}},
		{`C:\Windows\Fonts\segmdl2.ttf`, font.Font{Typeface: "Segoe MDL2 Assets"}},
	} {
		if b, err := os.ReadFile(f.path); err == nil {
			if face, err := opentype.Parse(b); err == nil {
				coll = append(coll, font.FontFace{Font: f.face, Face: face})
			}
		}
	}
	th.Face = "Segoe UI"
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(coll))
	th.Palette.Fg = cInk

	img, _ := png.Decode(bytes.NewReader(logoPNG))
	u := &ui{th: th, st: &state{}, b: map[string]*widget.Clickable{}, on: map[string]bool{"desktop": true, "start": true, "launch": true},
		desk: new(widget.Clickable), menu: new(widget.Clickable), launch: new(widget.Clickable), logo: paint.NewImageOp(img)}
	u.dir.SetText(defaultDir())

	if out := os.Getenv("SETUP_SHOT"); out != "" { // dev: render a wizard page to PNG
		pg := 0
		fmt.Sscan(os.Getenv("SETUP_PAGE"), &pg)
		u.st.page, u.st.progress, u.st.status, u.st.errMsg = pg, 0.62, "Copying files…", "Could not write to the install folder."
		hw, _ := headless.NewWindow(1560, 940)
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(1560, 940)), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}
		u.w = new(app.Window)
		u.layout(gtx)
		hw.Frame(&ops)
		img := image.NewRGBA(image.Rect(0, 0, 1560, 940))
		hw.Screenshot(img)
		f, _ := os.Create(out)
		png.Encode(f, img)
		f.Close()
		return
	}

	go func() {
		u.w = new(app.Window)
		u.w.Option(app.Title("Movio Setup"), app.Decorated(false), app.Size(unit.Dp(780), unit.Dp(470)), app.MinSize(unit.Dp(780), unit.Dp(470)), app.MaxSize(unit.Dp(780), unit.Dp(470)))
		var ops op.Ops
		for {
			switch e := u.w.Event().(type) {
			case app.Win32ViewEvent:
				u.hwnd = e.HWND
				go func() { setIcon(e.HWND); centre(e.HWND) }()
				u.w.Invalidate()
			case app.DestroyEvent:
				os.Exit(0)
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				u.layout(gtx)
				e.Frame(gtx.Ops)
			}
		}
	}()
	app.Main()
}
