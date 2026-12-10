package ui

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"time"
	"gioui.org/op/clip"
	"image"
	"movio/internal/catalog"
	"movio/internal/track"
	"movio/internal/util"
)

// rightClick calls f when the area just drawn (size sz, at the current offset) is right-clicked. The press still
// reaches the widget behind (pass-through), so normal clicks keep working.
func (a *App) rightClick(gtx C, key string, sz image.Point, f func()) {
	tag := a.clk(key + "-rc")
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: sz}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
	pass.Pop()
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		pe, is := ev.(pointer.Event)
		if !is {
			continue
		}
		switch {
		case pe.Kind == pointer.Press && pe.Buttons.Contain(pointer.ButtonSecondary):
			f()
		case pe.Kind == pointer.Press && isAndroid:
			tag.pressAt, tag.fired = time.Now(), false
		case pe.Kind == pointer.Release:
			tag.pressAt = time.Time{}
		case pe.Kind == pointer.Cancel:
			tag.pressAt = time.Time{}
			a.clk(key).lp = false
		}
	}
	if isAndroid && !tag.pressAt.IsZero() && !tag.fired { // a long press opens the quick menu
		if due := tag.pressAt.Add(500 * time.Millisecond); time.Now().After(due) {
			tag.fired = true
			a.clk(key).lp = true
			f()
		} else {
			gtx.Execute(op.InvalidateCmd{At: due})
		}
	}
}

// openCtx shows the quick menu for a title (right-click on a card).
func (a *App) openCtx(m catalog.Meta, o cardOpt) {
	a.mu.Lock()
	a.modal = modalState{kind: "ctx", meta: m, opt: o}
	a.mu.Unlock()
	a.inv()
}

type ctxItem struct {
	ic, label, hint string
	do              func()
	danger          bool
}

func (a *App) ctxItems(m catalog.Meta, o cardOpt) []ctxItem {
	typ := m.Type
	if typ == "" {
		typ = "movie"
	}
	watch := route{kind: "watch", typ: typ, id: m.ID}
	if o.watch != nil {
		watch = *o.watch
	} else if typ == "series" {
		watch.season, watch.episode = a.nextEpisode(m)
	}
	label := "Play"
	if p, ok := catalog.DB.Latest(m.ID); ok && p.T > 10 && p.D > 0 && p.T/p.D < 0.95 {
		label = "Resume"
	}
	inList := catalog.DB.InList(m.ID)
	listLabel, listIc := "Add to My List", "add"
	if inList {
		listLabel, listIc = "Remove from My List", "check"
	}
	items := []ctxItem{
		{ic: "play", label: label, hint: "Enter", do: func() { a.go_(watch) }},
		{ic: "info", label: "Details", do: func() { a.go_(route{kind: "title", typ: typ, id: m.ID}) }},
		{ic: listIc, label: listLabel, do: func() {
			added := catalog.DB.ToggleList(m.Mini())
			track.ListChanged(m.Mini(), added)
			if added {
				a.toast("Added to My List")
			} else {
				a.toast("Removed from My List")
			}
		}},
		{ic: "menu", label: "Add to playlist…", do: func() { a.openModal("playlist", m) }},
		{ic: "link", label: "Open on IMDb", do: func() { util.OpenURL("https://www.imdb.com/title/" + m.ID + "/") }},
	}
	if o.remove != nil {
		items = append(items, ctxItem{ic: "close", label: "Remove from this list", do: o.remove, danger: true})
	}
	return items
}

// ctxBody is the content of the quick menu: the title, then one row per action.
func (a *App) ctxBody(gtx C, ms *modalState) D {
	items := a.ctxItems(ms.meta, ms.opt)
	var kids []layout.FlexChild
	kids = append(kids, layout.Rigid(func(gtx C) D {
		sub := ms.meta.YearStr()
		if ms.meta.Type == "series" {
			sub = util.FirstNonEmpty(sub, "") + "  ·  Series"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.label(gtx, 20, cInk, ms.meta.Name, true, 2) }),
			layout.Rigid(func(gtx C) D {
				return inset(gtx, 0, 2, 0, 10, func(gtx C) D { return a.label(gtx, 13, cMut, sub, false, 1) })
			}))
	}))
	for i, it := range items {
		i, it := i, it
		kids = append(kids, layout.Rigid(func(gtx C) D {
			c := a.clk(fmt.Sprint("ctx", i))
			if c.Clicked(gtx) {
				a.closeModal()
				it.do()
				return D{}
			}
			fg := cInk
			if it.danger {
				fg = rgb(0xe0, 0x7a, 0x7a)
			}
			return inset(gtx, 0, 0, 0, 4, func(gtx C) D {
				return c.Layout(gtx, func(gtx C) D {
					return wrap(gtx, mixc(cS1, cS3, c.Glow(gtx)), dp(gtx, 14), func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return inset(gtx, 16, 12, 16, 12, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.ico(gtx, it.ic, dp(gtx, 20), fg) }),
								layout.Flexed(1, func(gtx C) D {
									return inset(gtx, 14, 0, 0, 0, func(gtx C) D { return a.label(gtx, 15, fg, it.label, false, 1) })
								}),
								layout.Rigid(func(gtx C) D {
									if it.hint == "" || isAndroid {
										return D{}
									}
									return a.label(gtx, 12, cMut, it.hint, false, 1)
								}))
						})
					})
				})
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

var shortcutList = [][2]string{
	{"Back", "Esc  ·  Backspace  ·  Alt + ←"},
	{"Search", "/  ·  Ctrl + K"},
	{"Home · Movies · Series · Anime · My List", "1  2  3  4  5"},
	{"Settings", ","},
	{"This list", "?"},
	{"Play / resume (title page)", "Enter  ·  P"},
	{"Add or remove from My List (title page)", "L"},
	{"Trailer (title page)", "T"},
	{"Next or previous banner (home)", "→  ·  ←"},
	{"Quick menu on any title", "Right-click"},
	{"Player: pause · seek · volume", "Space  ·  ← →  ·  ↑ ↓"},
	{"Player: fullscreen · mute", "F  ·  M"},
}

func (a *App) keysBody(gtx C) D {
	var kids []layout.FlexChild
	kids = append(kids, layout.Rigid(func(gtx C) D {
		return inset(gtx, 0, 0, 0, 12, func(gtx C) D { return a.label(gtx, 22, cInk, "Keyboard shortcuts", true, 1) })
	}))
	for _, s := range shortcutList {
		s := s
		kids = append(kids, layout.Rigid(func(gtx C) D {
			return inset(gtx, 0, 0, 0, 10, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return a.label(gtx, 14, cMut, s[0], false, 2) }),
					layout.Rigid(func(gtx C) D {
						return wrap(gtx, cS2, dp(gtx, 10), func(gtx C) D {
							return inset(gtx, 10, 4, 10, 4, func(gtx C) D { return a.label(gtx, 13, cInk, s[1], true, 1) })
						})
					}))
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}
