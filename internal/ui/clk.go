package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"time"
)

// Clk wraps widget.Clickable so a click is never lost: Clickable.Layout consumes
// click events, which broke "Layout first, Clicked afterwards" code paths.
type Clk struct {
	widget.Clickable
	n  int
	h  float32 // eased hover amount (see Glow)
	at time.Time

	pressAt time.Time // long-press tracking (phone)
	fired   bool
	lp      bool // a long press just opened a menu: swallow the click that follows
}

func (c *Clk) drain(gtx C) {
	for {
		if _, ok := c.Clickable.Update(gtx); !ok {
			break
		}
		c.n++
	}
}

func (c *Clk) Layout(gtx C, w layout.Widget) D {
	c.drain(gtx)
	return c.Clickable.Layout(gtx, w)
}

func (c *Clk) Clicked(gtx C) bool {
	c.drain(gtx)
	if c.n > 0 {
		c.n--
		return true
	}
	return false
}

func (a *App) clk(k string) *Clk {
	if c, ok := a.clicks[k]; ok {
		return c
	}
	c := new(Clk)
	a.clicks[k] = c
	return c
}
