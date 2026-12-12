package app

type privatePresentation struct {
	contents, chat bool
}

// Cancel requests immediately and keep the visible tree for the shared dialog
// exit. Forced closes use closePrivateMessages directly.
func (a *app) requestPrivateClose() {
	d := &a.dm
	if !d.open {
		return
	}
	a.closePrivateMessages()
	a.redraw()
}

func (p *privatePresentation) admit(open bool) {
	if !open {
		return
	}
	p.contents, p.chat = true, true
}
