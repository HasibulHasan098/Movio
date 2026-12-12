package ui

import (
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"image"
	"movio/internal/catalog"
	"movio/internal/util"
	"strings"
)

type modalState struct {
	kind    string // tour | playlist | confirm
	step    int
	meta    catalog.Meta
	opt     cardOpt // for the quick menu
	text    string
	onOK    func()
	okLabel string
	noLabel string
	newName widget.Editor
}

func (a *App) openModal(kind string, m catalog.Meta) {
	a.mu.Lock()
	a.modal = modalState{kind: kind, meta: m}
	a.mu.Unlock()
	a.inv()
}

func (a *App) confirm(msg string, ok func()) {
	a.mu.Lock()
	a.modal = modalState{kind: "confirm", text: msg, onOK: ok}
	a.mu.Unlock()
	a.inv()
}

// confirmLabels is confirm with the two button names chosen by the caller.
func (a *App) confirmLabels(msg, okLabel, noLabel string, ok func()) {
	a.mu.Lock()
	a.modal = modalState{kind: "confirm", text: msg, onOK: ok, okLabel: okLabel, noLabel: noLabel}
	a.mu.Unlock()
	a.inv()
}

func (a *App) closeModal() {
	a.mu.Lock()
	a.modal.kind = ""
	a.mu.Unlock()
	a.inv()
}

// maybeTour shows the first-run walkthrough once.
func (a *App) maybeTour() {
	if catalog.DB.Setup {
		return
	}
	a.mu.Lock()
	if a.modal.kind == "" {
		a.modal = modalState{kind: "tour"}
	}
	a.mu.Unlock()
	catalog.DB.Set(func() { catalog.DB.Setup = true })
}

var tourSteps = [][2]string{
	{"Welcome to Movio", "Movies, series & anime — ad-free, with no pop-ups or trackers. Browse, search, build a watchlist and pick up where you left off."},
	{"Add your sources", "Torrentio is included by default. In Settings → Sources you can remove it or add other Stremio-compatible addons you are allowed to use."},
	{"Make it yours", "Create profiles, pick a card size and preferred quality, and back everything up any time."},
}

func (a *App) layoutModal(gtx C) {
	a.mu.Lock()
	ms := &a.modal
	kind := ms.kind
	a.mu.Unlock()
	if kind == "" {
		return
	}
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	bg := a.clk("modalbg")
	bg.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(W, H))
		paint.FillShape(gtx.Ops, alpha(rgb(0, 0, 0), 185), clip.Rect{Max: image.Pt(W, H)}.Op())
		return D{Size: image.Pt(W, H)}
	})
	if bg.Clicked(gtx) && kind != "tour" {
		a.closeModal()
		return
	}
	box := func(gtx C, body layout.Widget) D {
		pos := layout.Center // on a phone the card is a sheet at the foot of the screen
		if a.compact(gtx) {
			pos = layout.S
		}
		return pos.Layout(gtx, func(gtx C) D {
			g := gtx
			g.Constraints.Max.X = util.MinInt(dp(gtx, 520), W-dp(gtx, 40))
			if a.compact(gtx) {
				g.Constraints.Max.X = W - dp(gtx, 16)
			}
			g.Constraints.Min.X = g.Constraints.Max.X
			return a.clk("modalbox").Layout(g, func(gtx C) D {
				return wrap(gtx, cS1, dp(gtx, 24), func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					if a.compact(gtx) {
						return inset(gtx, 20, 22, 20, 22+8, body)
					}
					return inset(gtx, 22, 20, 22, 20, body)
				})
			})
		})
	}
	area := gtx
	area.Constraints = layout.Exact(image.Pt(W, H))
	switch kind {
	case "tour":
		i := ms.step
		box(area, func(gtx C) D {
			if a.clk("tournext").Clicked(gtx) {
				if i+1 < len(tourSteps) {
					a.mu.Lock()
					a.modal.step++
					a.mu.Unlock()
				} else {
					a.closeModal()
				}
			}
			if a.clk("tourskip").Clicked(gtx) {
				a.closeModal()
			}
			if a.clk("toursettings").Clicked(gtx) {
				a.closeModal()
				a.go_(route{kind: "settings"})
			}
			nl := "Next"
			if i == len(tourSteps)-1 {
				nl = "Get started"
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.label(gtx, 22, cInk, tourSteps[i][0], true, 2) }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 10, 0, 18, func(gtx C) D { return a.label(gtx, 16, rgb(0xdd, 0xd9, 0xd0), tourSteps[i][1], false, 6) })
				}),
				layout.Rigid(func(gtx C) D {
					kids := []layout.FlexChild{
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, a.clk("tournext"), nl, cAcc, cInk, 44) })
						}),
					}
					if i == 1 {
						kids = append(kids, layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, a.clk("toursettings"), "Open Settings", cS3, cInk, 44) })
						}))
					}
					kids = append(kids, layout.Rigid(func(gtx C) D { return a.capsule(gtx, a.clk("tourskip"), "Skip", cS3, cInk, 44) }))
					return layout.Flex{}.Layout(gtx, kids...)
				}))
		})
	case "ctx":
		box(area, func(gtx C) D { return a.ctxBody(gtx, ms) })
	case "keys":
		box(area, func(gtx C) D { return a.keysBody(gtx) })
	case "confirm":
		box(area, func(gtx C) D {
			if a.clk("cfyes").Clicked(gtx) {
				f := ms.onOK
				a.closeModal()
				if f != nil {
					f()
				}
			}
			if a.clk("cfno").Clicked(gtx) {
				a.closeModal()
			}
			label, no := ms.okLabel, ms.noLabel
			if label == "" {
				label = "Delete"
			}
			if no == "" {
				no = "Cancel"
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.label(gtx, 18, cInk, ms.text, true, 3) }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 16, 0, 0, func(gtx C) D {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 0, 8, 0, func(gtx C) D { return a.capsule(gtx, a.clk("cfyes"), label, cAcc, cInk, 40) })
							}),
							layout.Rigid(func(gtx C) D { return a.capsule(gtx, a.clk("cfno"), no, cS3, cInk, 40) }))
					})
				}))
		})
	case "playlist":
		m := ms.meta
		names := catalog.DB.PlaylistNames()
		box(area, func(gtx C) D {
			if a.clk("pldone").Clicked(gtx) {
				a.closeModal()
			}
			if a.clk("plcreate").Clicked(gtx) || submitted(gtx, &ms.newName) {
				if n := strings.TrimSpace(ms.newName.Text()); n != "" {
					catalog.DB.NewPlaylist(n, m.Mini())
					ms.newName.SetText("")
					a.toast("Added to “" + n + "”")
				}
			}
			var kids []layout.FlexChild
			kids = append(kids, layout.Rigid(func(gtx C) D { return a.label(gtx, 20, cInk, "Add to playlist", true, 1) }))
			for _, n := range names {
				n := n
				kids = append(kids, layout.Rigid(func(gtx C) D {
					c := a.clk("plpick" + n)
					if c.Clicked(gtx) {
						catalog.DB.TogglePlaylist(n, m.Mini())
					}
					in := catalog.DB.InPlaylist(n, m.ID)
					lab := n
					bgc := cS2
					if in {
						lab = n
						bgc = cS3
					}
					return inset(gtx, 0, 8, 0, 0, func(gtx C) D {
						return c.Layout(gtx, func(gtx C) D {
							return wrap(gtx, bgc, -1, func(gtx C) D {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return inset(gtx, 16, 8, 16, 8, func(gtx C) D { return a.label(gtx, 15, cInk, lab, in, 1) })
							})
						})
					})
				}))
			}
			kids = append(kids, layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 14, 0, 0, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D { return a.field(gtx, &ms.newName, "New playlist name", 36) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("plcreate"), "Create", cAcc, cInk, 36) })
						}))
				})
			}), layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 14, 0, 0, func(gtx C) D { return a.capsule(gtx, a.clk("pldone"), "Done", cS3, cInk, 36) })
			}))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		})
	}
}
