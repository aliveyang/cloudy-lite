package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The account menu opens at once above the account row at the foot of the
// sidebar. The row stays where it was, the menu's last row.

const (
	accountPad   = 6   // the pane's padding round its rows, as a menu's
	accountWider = 16  // how far past the row the pane reaches, to the right
	accountGuess = 166 // the menu's height before it has been laid out
)

// accountFull is where the open account menu is, h tall, over row: its foot
// on the row's, the row inside it as its last row.
func accountFull(row ui.Rect, h float32) ui.Rect {
	return ui.Rect{X: row.X - accountPad, Y: row.Y + row.H + accountPad - h, W: row.W + 2*accountPad + accountWider, H: h}
}

// accountMenu builds the account menu over row while it shows.
func (a *app) accountMenu(c *ui.Context, row ui.Element) {
	if !a.accountOpen {
		return
	}
	r := row.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	p := a.pal
	prof := a.profile
	open := a.accountOpen
	h := a.accountMenuH
	if h <= 0 {
		h = accountGuess
	}
	full := accountFull(r, h)
	ui.Overlay(c, func() {
		pane := ui.Box(c.Key("account-pane")).Absolute().Left(full.X).Top(full.Y).Size(full.W, full.H).Clip()
		a.pane(pane, 20, false)
		pane.Children(func() {
			menu := ui.Column(c.Key("account-menu")).Absolute().Left(0).Top(0).Width(full.W).
				Padding(accountPad).Gap(1).TextColor(p.text).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户")
			menu.Children(func() {
				a.accountItems(c, open)
				// Room for the row, which shows over it.
				ui.Box(c.Key("account-room")).Height(r.H)
			})
			if b := menu.LayoutBounds(); b.H > 0 {
				a.accountMenuH = b.H
			}
		})
		// The row, over the pane, where it is in the sidebar: the menu's
		// last row.
		here := ui.ButtonBase(c.Key("account-here")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).PaddingX(8).Gap(10).
			Radius(14).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).TextColor(p.text).
			Label(prof.Nickname).Expanded(open)
		if here.Hovered() {
			here.Background(p.hover)
		}
		here.Children(func() { a.accountRowContent(c, prof) })
		// A press outside the pane puts it away, the row's too: the click
		// that follows on the row must not open it again.
		if open && (pane.PressedOutside() || pane.OverlayShortcut(0, ui.KeyEscape)) {
			a.accountOpen, a.accountShut = false, c.Now()
		}
		if here.Clicked() {
			switch {
			case open:
				a.accountOpen = false
			case c.Now().Sub(a.accountShut) > 300*time.Millisecond:
				a.accountOpen = true // again, as it goes
			}
		}
	})
}
