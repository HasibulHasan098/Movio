package ui

import (
	"fmt"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"image"
	"image/color"
	"io"
	"movio/internal/catalog"
	"movio/internal/track"
	"movio/internal/util"
	"movio/internal/winapi"
	"strings"
	"sync"
	"time"
)

// the pending sign-ins and the little bit of state the Sync card needs
var syncUI struct {
	mu      sync.Mutex
	dev     [2]*track.Device
	msg     [2]string
	syncing bool
}

var brand = [2]color.NRGBA{rgb(0xed, 0x1c, 0x24), rgb(0x1f, 0x8f, 0xe0)}

// toggle is an on/off switch.
func (a *App) toggle(gtx C, c *Clk, on bool) D {
	return c.Layout(gtx, func(gtx C) D {
		w, h := dp(gtx, 46), dp(gtx, 26)
		bg := cS3
		if on {
			bg = cAcc
		}
		fillRR(gtx, bg, image.Pt(w, h), h/2)
		k := h - dp(gtx, 6)
		x := dp(gtx, 3)
		if on {
			x = w - k - dp(gtx, 3)
		}
		off := op.Offset(image.Pt(x, dp(gtx, 3))).Push(gtx.Ops)
		fillRR(gtx, cInk, image.Pt(k, k), k/2)
		off.Pop()
		return D{Size: image.Pt(w, h)}
	})
}

// badge is the service's coloured tile with its initial.
func (a *App) badge(gtx C, s track.Service) D {
	sz := dp(gtx, 52)
	return a.ico(gtx, strings.ToLower(s.Name()), sz, brand[s])
}

func (a *App) startLogin(s track.Service) {
	d, err := track.StartLogin(s)
	if err != nil {
		a.toast("Couldn't start sign-in: " + err.Error())
		return
	}
	syncUI.mu.Lock()
	syncUI.dev[s], syncUI.msg[s] = d, ""
	syncUI.mu.Unlock()
	a.inv()
	util.OpenURL(d.Link())
	go func() {
		for {
			time.Sleep(time.Duration(d.Interval) * time.Second)
			syncUI.mu.Lock()
			live := syncUI.dev[s] == d
			syncUI.mu.Unlock()
			if !live {
				return
			}
			done, err := track.Poll(s, d)
			if done || err != nil {
				syncUI.mu.Lock()
				syncUI.dev[s] = nil
				if err != nil {
					syncUI.msg[s] = "Sign-in failed: " + err.Error()
				}
				syncUI.mu.Unlock()
				if done {
					a.toast("Connected to " + s.Name())
					a.syncNow()
				}
				a.inv()
				return
			}
		}
	}()
}

// autoSync is continuous sync: a few seconds after launch, then a tiny "anything new?" check every few minutes. The
// services ask for exactly this: only look while the person is using the app (Movio in front), and download only
// when the check says something changed.
func (a *App) autoSync() {
	time.Sleep(2 * time.Second)
	if track.RefreshPersonal(false) {
		a.inv() // recommendations and the calendar show up on Home as soon as they arrive
	}
	time.Sleep(4 * time.Second)
	last := time.Time{}
	for {
		if time.Since(last) >= 3*time.Minute && (last.IsZero() || winapi.IsForeground(a.hwnd) || time.Now().Unix()-a.playingAt.Load() < 30) {
			last = time.Now()
			if track.RefreshPersonal(false) {
				a.inv()
			}
			if track.Connected(track.Trakt) || track.Connected(track.Simkl) {
				if n, w, _ := track.SyncAll(false); n+w > 0 {
					a.inv()
				}
			}
		}
		time.Sleep(15 * time.Second)
	}
}

// syncNow sends My List up, then merges what the services have back into it.
func (a *App) syncNow() {
	syncUI.mu.Lock()
	if syncUI.syncing {
		syncUI.mu.Unlock()
		return
	}
	syncUI.syncing = true
	syncUI.mu.Unlock()
	a.inv()
	go func() {
		n, w, err := track.SyncAll(true)
		track.RefreshPersonal(true)
		syncUI.mu.Lock()
		syncUI.syncing = false
		syncUI.mu.Unlock()
		switch {
		case err != nil:
			a.toast("Sync problem: " + err.Error())
		case n+w > 0:
			a.toast(fmt.Sprintf("Synced · %d new on My List, %d watched", n, w))
		default:
			a.toast("Synced · everything is up to date")
		}
		a.inv()
	}()
}

// watchTime words a number of minutes: "3 days 4 h" or "5 h 20 min".
func watchTime(min int) string {
	h := min / 60
	switch {
	case h >= 48:
		return fmt.Sprintf("%d days %d h", h/24, h%24)
	case h > 0:
		return fmt.Sprintf("%d h %d min", h, min%60)
	}
	return fmt.Sprintf("%d min", min)
}

func ago(ts int64) string {
	if ts == 0 {
		return "never"
	}
	d := time.Since(time.Unix(ts, 0))
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

// syncRows are the rows of the Sync card: one per service, the switches, and the app keys.
func (a *App) syncRows(text func(gtx C, t, sub string) D, side func(gtx C, t, sub string, ctl layout.Widget) D) []layout.Widget {
	rows := []layout.Widget{func(gtx C) D {
		return text(gtx, "Accounts", "Connect once with a code. Movio then keeps your list and watch history in step by itself, including what you watched before.")
	}}
	for _, s := range []track.Service{track.Trakt, track.Simkl} {
		s := s
		rows = append(rows, func(gtx C) D {
			syncUI.mu.Lock()
			dev, msg := syncUI.dev[s], syncUI.msg[s]
			syncUI.mu.Unlock()
			on := track.Connected(s)
			conn, disc, cancel, open, cp := a.clk("conn"+s.Name()), a.clk("disc"+s.Name()), a.clk("cancel"+s.Name()), a.clk("open"+s.Name()), a.clk("copy"+s.Name())
			if conn.Clicked(gtx) {
				go a.startLogin(s)
			}
			if disc.Clicked(gtx) {
				track.Disconnect(s)
				go func() { track.RefreshPersonal(true); a.inv() }() // takes the personal rows off Home
			}
			if cancel.Clicked(gtx) {
				syncUI.mu.Lock()
				syncUI.dev[s] = nil
				syncUI.mu.Unlock()
			}
			if open.Clicked(gtx) && dev != nil {
				util.OpenURL(dev.Link())
			}
			if cp.Clicked(gtx) && dev != nil {
				gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(dev.Code))})
				a.toast("Code copied")
			}
			status, sc := "Not connected", cMut
			switch {
			case on:
				status, sc = "Connected · "+track.User(s), rgb(0x6c, 0xd3, 0x8c)
			case dev != nil:
				status, sc = "Waiting for you to approve…", cMut
			case msg != "":
				status, sc = msg, rgb(0xe0, 0x7a, 0x7a)
			}
			head := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.badge(gtx, s) }),
				layout.Flexed(1, func(gtx C) D {
					return inset(gtx, 18, 0, 12, 0, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.label(gtx, 19, cInk, s.Name(), true, 1) }),
							layout.Rigid(func(gtx C) D {
								return inset(gtx, 0, 4, 0, 0, func(gtx C) D {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx C) D {
											d := dp(gtx, 8)
											fillRR(gtx, sc, image.Pt(d, d), d/2)
											return D{Size: image.Pt(d, d)}
										}),
										layout.Rigid(func(gtx C) D {
											return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.label(gtx, 14, sc, status, false, 1) })
										}))
								})
							}))
					})
				}),
				layout.Rigid(func(gtx C) D {
					switch {
					case on:
						return a.capsule(gtx, disc, "Disconnect", cS3, cInk, 34)
					case dev != nil:
						return a.capsule(gtx, cancel, "Cancel", cS3, cInk, 34)
					}
					return a.capsule(gtx, conn, "Connect", cAcc, cInk, 34)
				}))
			if dev == nil {
				return head
			}
			// the code to type, big, with the page it belongs to
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return head }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 14, 0, 0, func(gtx C) D {
						return wrap(gtx, cS2, dp(gtx, 16), func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return inset(gtx, 22, 16, 22, 16, func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx C) D {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx C) D {
												return a.label(gtx, 13, cMut, "Open "+strings.TrimPrefix(dev.URL, "https://")+" and enter", false, 1)
											}),
											layout.Rigid(func(gtx C) D {
												return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 38, cInk, dev.Code, true, 1) })
											}))
									}),
									layout.Rigid(func(gtx C) D { return a.capsuleI(gtx, cp, "copy", "Copy", cS3, cInk, 38) }),
									layout.Rigid(func(gtx C) D {
										return inset(gtx, 8, 0, 0, 0, func(gtx C) D { return a.capsuleI(gtx, open, "external", "Open page", cAcc, cInk, 38) })
									}))
							})
						})
					})
				}))
		})
	}
	rows = append(rows,
		func(gtx C) D {
			st, ok := track.MyStats()
			if !ok || !track.Connected(track.Trakt) {
				return D{}
			}
			// Trakt's own totals only count what its history holds; what was watched in Movio counts too
			lm, le, lmin := catalog.DB.WatchedTotals()
			st.Movies, st.Episodes, st.Minutes = max(st.Movies, lm), max(st.Episodes, le), max(st.Minutes, lmin)
			return text(gtx, "Your watch time", fmt.Sprintf("%s watched · %d films · %d episodes. Recommendations and Coming Up on Home come from your Trakt account.", watchTime(st.Minutes), st.Movies, st.Episodes))
		},
		func(gtx C) D {
			c := a.clk("syncMark")
			if c.Clicked(gtx) {
				catalog.DB.Set(func() { catalog.DB.Pd().NoMark = !catalog.DB.Pd().NoMark })
			}
			catalog.DB.Mu.Lock()
			on := !catalog.DB.Pd().NoMark
			catalog.DB.Mu.Unlock()
			return side(gtx, "Mark as watched", "Send finished films and episodes.", func(gtx C) D { return a.toggle(gtx, c, on) })
		},
		func(gtx C) D {
			c := a.clk("syncList")
			if c.Clicked(gtx) {
				catalog.DB.Set(func() { catalog.DB.Pd().NoList = !catalog.DB.Pd().NoList })
			}
			catalog.DB.Mu.Lock()
			on := !catalog.DB.Pd().NoList
			last := catalog.DB.Pd().LastSync
			catalog.DB.Mu.Unlock()
			return side(gtx, "Sync My List", "Same list everywhere. Last sync: "+ago(last)+".", func(gtx C) D { return a.toggle(gtx, c, on) })
		},
		func(gtx C) D {
			c := a.clk("syncNow")
			if c.Clicked(gtx) {
				if !track.Connected(track.Trakt) && !track.Connected(track.Simkl) {
					a.toast("Connect Trakt or Simkl first")
				} else {
					a.syncNow()
				}
			}
			syncUI.mu.Lock()
			busy := syncUI.syncing
			syncUI.mu.Unlock()
			lbl := "Sync now"
			if busy {
				lbl = "Syncing…"
			}
			return side(gtx, "Sync now", "Checks for changes every few minutes.", func(gtx C) D {
				return a.capsuleI(gtx, c, "refresh", lbl, cS3, cInk, 34)
			})
		},
	)
	return rows
}
