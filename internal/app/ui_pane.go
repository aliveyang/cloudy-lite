package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Panes are what floats over the app: menus, popovers, dialogs, toasts and
// the settings. All take their look from pane: a solid surface and a
// hairline border.

// A paneInk holds the colors of what is on a pane.
type paneInk struct {
	text, muted, faint ui.Color
	hover, press, line ui.Color
}

// inkOn returns the colors for a pane, white where it is dark. onDark is for
// a pane over Now Playing, which is dark whatever the theme.
func (a *app) inkOn(onDark bool) paneInk {
	if onDark || a.pal.dark {
		return paneInk{white, white.Alpha(0.6), white.Alpha(0.42), white.Alpha(0.1), white.Alpha(0.16), white.Alpha(0.1)}
	}
	ink := ui.Hex("#1d1d1f")
	return paneInk{ink, ink.Alpha(0.62), ink.Alpha(0.42), ink.Alpha(0.07), ink.Alpha(0.12), ink.Alpha(0.1)}
}

// pane gives e the look of a pane, rounded by radius: a menu's, a
// popover's or a toast's.
func (a *app) pane(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Radius(radius)
	return a.plainPane(e, onDark)
}

// dialogPane is pane for a dialog or the settings.
func (a *app) dialogPane(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Radius(radius)
	return a.plainPane(e, onDark)
}

// paneSurface is pane without its shadow, for a pane that casts its own.
func (a *app) paneSurface(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Radius(radius)
	return a.plainPane(e, onDark)
}

// A menuAction is a row of a menu: what it does, or more rows it opens.
type menuAction struct {
	label string // what it says, in full
	// title and note say it in two parts where there is room for them: the
	// name of what it opens, and what kind of thing that is.
	title, note string
	icon        *ui.SVG
	checked     bool
	tag         string // the membership it needs, marked as NetEase marks it: "VIP" or "SVIP"
	// locked, if set, says why it cannot be chosen: it shows dimmed, and a
	// press says so, keeping the menu open.
	locked string
	danger bool // it deletes: red under the pointer
	do     func()
	sub    [][]menuAction
	// key tells the row apart from others of the same label, as two of the
	// listener's playlists of one name (#365); nil, its label does.
	key any
	// pictured shows cover in place of its icon, or a cover's place while
	// it has none: a playlist's, for the listener to know it by more than
	// its name (viewers' ask, 2026-12-05).
	pictured bool
	cover    string
}

// paneMenu is the menu open, one at a time, in a pane of its own over all:
// behind a button, or where the pointer pressed.
type paneMenu struct {
	open     bool
	x, y     float32
	up       float32 // what it rises from, where there is no room below y
	onDark   bool
	groups   [][]menuAction
	head     func(c *ui.Context, ink paneInk)
	sub      *menuAction // what shows in place of groups, if anything
	anchor   ui.Handle   // the control it opens under, for a window that changes size
	anchored bool
	closedAt time.Time // when a press outside closed it
	query    string    // what a long list in it is searched for
	at       ui.Rect   // where it showed, which it goes from as it closes
	from     ui.Rect   // what it grows out of: its button, or a little of itself round the pointer
	fromR    float32   // the corner radius of from
	source   uint64    // the element pressed for it with the secondary button, which keeps its hover
	src      ui.Handle // that element, to close the menu once it moves, as its list scrolls
	srcAt    ui.Rect   // where it was laid out as the menu opened
	natural  float32   // how tall the page showing is, laid out, for the pane to ease to as pages change
	rise     bool      // it opened upward from up, chosen as it opened
	page     string    // the page showing: "" the menu, else the label of its sub
	pageAt   time.Time // when page came, for the page coming in to wait for the one going
}

// menuSearchFrom is how many rows a menu's list has for a search over it:
// the playlists to add a song to, say.
const menuSearchFrom = 9

// menuSearchHeight is how tall the search of a long list is.
const menuSearchHeight = 40

// listed is the list of m that shows: its groups, or those of its sub.
func (m *paneMenu) listed() [][]menuAction {
	if m.sub != nil {
		return m.sub.sub
	}
	return m.groups
}

// searchable reports whether m's list is long enough for a search.
func (m *paneMenu) searchable() bool {
	n := 0
	for _, g := range m.listed() {
		n += len(g)
	}
	return n >= menuSearchFrom
}

// matching keeps of groups the actions whose names have q, and the groups
// with any left.
func matching(groups [][]menuAction, q string) [][]menuAction {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return groups
	}
	var out [][]menuAction
	for _, g := range groups {
		var kept []menuAction
		for _, act := range g {
			name := act.title
			if name == "" {
				name = act.label
			}
			if strings.Contains(strings.ToLower(name+" "+act.note), q) {
				kept = append(kept, act)
			}
		}
		if len(kept) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

// menuWidth is how wide a menu is; the heights are what its rows take, to
// place it before it is built.
const (
	menuWidth      = 268
	menuRowHeight  = 39
	menuLineHeight = 9
	menuHeadHeight = 66
	menuListHeight = 300
	menuTallest    = 520 // the most a menu's own groups take before they scroll
)

// menuRows is how tall groups are in a menu.
func menuRows(groups [][]menuAction) float32 {
	h := float32(0)
	for i, g := range groups {
		if i > 0 {
			h += menuLineHeight
		}
		h += float32(len(g)) * menuRowHeight
	}
	return h
}

// height returns how tall m shows in a window winH tall.
func (m *paneMenu) height(winH float32) float32 {
	search := float32(0)
	if m.searchable() {
		search = menuSearchHeight
	}
	if m.sub != nil {
		return 12 + menuRowHeight + menuLineHeight + search + min(menuRows(m.sub.sub), menuListHeight)
	}
	return m.chrome() + search + min(menuRows(m.groups), m.room(winH))
}

// chrome is how tall a menu is around its groups: its padding, and its head
// if it has one.
func (m *paneMenu) chrome() float32 {
	h := float32(12)
	if m.head != nil {
		h += menuHeadHeight
	}
	return h
}

// room is how tall the groups of m may be before they scroll: a long menu,
// such as the playlists to add a song to, keeps in the window.
func (m *paneMenu) room(winH float32) float32 {
	room := winH - 16 - m.chrome()
	if m.searchable() {
		room -= menuSearchHeight
	}
	return max(min(room, menuTallest), 3*menuRowHeight)
}

// openMenu opens a menu at x, y, rising from up where there is no room below.
func (a *app) openMenu(x, y, up float32, onDark bool, groups [][]menuAction, head func(c *ui.Context, ink paneInk)) {
	a.menu = paneMenu{open: true, x: x, y: y, up: up, onDark: onDark, groups: groups, head: head}
	a.redraw()
}

// menuBelow opens a menu under b, a button, unless the press on b just closed
// it: a click on a button of an open menu closes it, as a press outside it.
func (a *app) menuBelow(b ui.Element, onDark bool, groups [][]menuAction, head func(c *ui.Context, ink paneInk)) {
	if time.Since(a.menu.closedAt) < 300*time.Millisecond {
		return
	}
	r := b.Bounds()
	a.openMenu(r.X, r.Y+r.H+8, r.Y-8, onDark, groups, head)
	b.Bind(&a.menu.anchor)
	a.menu.anchored = true
}

// contextMenu opens a menu where the secondary button presses el.
func (a *app) contextMenu(el ui.Element, onDark bool, groups func() [][]menuAction, head func(c *ui.Context, ink paneInk)) {
	if a.menu.open && a.menu.source != 0 && a.menu.source == el.ID() {
		el.Bind(&a.menu.src) // each frame, to find it where it is now
	}
	if !el.RightClicked() {
		return
	}
	// A second right click closes the menu open, wherever it lands, rather
	// than open another (1.3.12, the user's ask): the press closed it as a
	// press outside, just now, or it is still open, its overlay built later.
	if a.menu.open || time.Since(a.menu.closedAt) < 300*time.Millisecond {
		a.menu.open, a.menu.closedAt = false, time.Now()
		return
	}
	// Asked only now: an element asking for the pointer is built each time
	// it moves over it, which over the rows of a list adds up.
	x, y, _ := el.PointerPosition()
	r := el.Bounds()
	a.openMenu(r.X+x, r.Y+y, r.Y+y, onDark, groups(), head)
	a.menu.source = el.ID()
	el.Bind(&a.menu.src)
}

// menuOverlay builds the menu open, if one is.
func (a *app) menuOverlay(c *ui.Context) {
	m := &a.menu
	if !m.open {
		m.source = 0
		return
	}
	w, h := c.Size()
	ink := a.inkOn(m.onDark)
	x, y := m.at.X, m.at.Y
	if m.open && m.source != 0 {
		// What it was opened on moved, or left: its list scrolled, under
		// the wheel. The menu goes, as a context menu does (1.3.12).
		// Laid out, not as posed: a row easing in as its page does moves
		// by its pose, which is no scroll.
		e := c.Resolve(m.src)
		// Gone is not moved: the bar's cover is another as the song
		// changes, its menu still for the song it opened on. A row
		// scrolled out of its list moved on its way out.
		if b := e.LayoutBounds(); e.Valid() && b.H > 0 {
			if m.srcAt.H == 0 {
				m.srcAt = b
			} else if abs32(b.Y-m.srcAt.Y) > 2 || abs32(b.X-m.srcAt.X) > 2 {
				m.open, m.closedAt = false, time.Now()
			}
		}
	}
	if m.open {
		var button ui.Rect
		if m.anchored {
			r := m.anchor.Bounds(c)
			if e := c.Resolve(m.anchor); e.Valid() {
				r = e.LayoutBounds()
			}
			if r.W <= 0 || r.H <= 0 {
				m.open, m.sub = false, nil
				return
			}
			m.x, m.y, m.up = r.X, r.Y+r.H+8, r.Y-8
			button = r
		}
		x, y = min(max(m.x, 8), w-menuWidth-8), m.y
		tall := m.height(h)
		if m.at.W == 0 {
			// Up or down is chosen once, as it opens: a page of it
			// taller or shorter keeps the side it opened to.
			m.rise = y+tall > h-8
		}
		if m.rise {
			y = max(m.up-tall, 8)
		}
		m.at = ui.Rect{X: x, Y: y, W: menuWidth, H: tall}
		_ = button
	}
	ui.Overlay(c, func() {
		// Its height follows the page showing.
		fullH := float32(0)
		if m.natural > 0 {
			fullH = m.natural
			if m.open {
				if m.rise {
					y = max(m.up-fullH, 8)
				} else {
					y = max(min(m.y, h-8-fullH), 8)
				}
				m.at.Y, m.at.H = y, fullH
			}
		}
		spec := overlayPaneSpec{key: "menu", full: ui.Rect{X: x, Y: y, W: menuWidth, H: fullH}, guess: m.at.H, radius: 20, onDark: m.onDark}
		shape, _ := a.overlayPane(c, spec, func(panel ui.Element) {
			panel.Padding(6).Gap(1).TextColor(ink.text).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("菜单")
			panel.Children(func() {
				// The menu and a list of it are pages: the list comes in from the
				// right as the menu goes out to the left, and back the other way.
				if sub := m.sub; sub != nil {
					page := ui.Column(c.Key("menu-page-" + sub.label)).Gap(1).Shrink(0)
					m.measure(page)
					m.pageIn(page, "sub:"+sub.label)
					page.Children(func() {
						slot := menuSlot(sub.sub)
						if a.menuRowIn(c.Key("back"), menuAction{label: "返回", title: sub.label, icon: iconBack}, false, max(slot, menuIcon), ink).Clicked() {
							m.sub, m.query = nil, ""
						}
						menuLine(c.Key("back-line"), ink)
						matched := a.menuSearch(c, ink, sub.sub)
						ui.Scroll(c.Key("menu-list")).MaxHeight(menuListHeight).Gap(1).Children(func() { a.menuGroups(c, matched, max(slot, menuIcon), ink) })
					})
					return
				}
				page := ui.Column(c.Key("menu-page")).Gap(1).Shrink(0)
				m.measure(page)
				m.pageIn(page, "")
				page.Children(func() {
					if m.head != nil {
						m.head(c, ink)
						menuLine(c.Key("head-line"), ink)
					}
					groups := a.menuSearch(c, ink, m.groups)
					slot := menuSlot(m.groups)
					if room := m.room(h); menuRows(m.groups) > room {
						ui.Scroll(c.Key("menu-groups")).MaxHeight(room).Gap(1).Children(func() { a.menuGroups(c, groups, slot, ink) })
					} else {
						a.menuGroups(c, groups, slot, ink)
					}
				})
			})
		})
		if m.open && (shape.PressedOutside() || shape.OverlayShortcut(0, ui.KeyEscape)) {
			// The page showing stays as it goes: put back to the menu's first
			// page now, it would change pages and height while it shrank.
			// It opens next at its first page (openMenu).
			m.open, m.closedAt = false, time.Now()
		}
	})
}

// menuHeld reports whether el is what the menu open was opened for with the
// secondary button: it keeps its hover while the menu shows, as on macOS.
func (a *app) menuHeld(el ui.Element) bool {
	return a.menu.source != 0 && a.menu.source == el.ID() && a.menu.open
}

// menuSearch searches a long list of the menu open, returning the filtered
// groups once per frame so callers do not run matching twice.
func (a *app) menuSearch(c *ui.Context, ink paneInk, listed [][]menuAction) [][]menuAction {
	m := &a.menu
	if !m.searchable() {
		return matching(listed, m.query)
	}
	field := ui.Row(c.Key("menu-search-row")).Height(32).Margin(0, 2, 6, 2).PaddingX(10).Gap(7).Radius(14).AlignItems(ui.Center).Background(ink.hover)
	field.Children(func() {
		ui.Icon(c, iconSearch).Size(13, 13).TextColor(ink.muted)
		ui.TextInputBase(c.Key("menu-search"), &m.query).AutoFocus().Grow(1).MinWidth(0).
			Placeholder("搜索").FontSize(12.5).Label("搜索")
		if m.query != "" && iconButton(c.Key("menu-search-clear"), iconX, 11, ink.muted, "清除搜索").Size(20, 20).Clicked() {
			m.query = ""
		}
	})
	matched := matching(listed, m.query)
	if len(matched) == 0 {
		ui.Text(c.Key("menu-search-none"), "没有找到").FontSize(12.5).TextColor(ink.muted).Padding(10, 12)
	}
	return matched
}

// menuGroups lists groups in the menu, a line between them; slot is the
// room of the icons of its page's rows, as menuSlot finds it.
func (a *app) menuGroups(c *ui.Context, groups [][]menuAction, slot float32, ink paneInk) {
	// Rows of one label and no key of their own are told apart by how
	// many came before: with one key, they would be one row to the pointer.
	seen := map[string]int{}
	for i, group := range groups {
		if i > 0 {
			menuLine(c.Key(i), ink)
		}
		for _, act := range group {
			if act.key == nil {
				if n := seen[act.label]; n > 0 {
					act.key = menuRepeat{act.label, n}
				}
				seen[act.label]++
			}
			if row := a.menuRowIn(c, act, act.sub != nil, slot, ink); row.Clicked() {
				if act.locked != "" {
					a.toast = act.locked
					continue
				}
				if act.sub != nil {
					a.menu.sub, a.menu.query = &act, ""
				} else {
					a.menu.open = false // on the page it was chosen on, as it goes
					act.do()
				}
			}
		}
	}
}

// menuRepeat keys the nth row of a label another row of the menu has.
type menuRepeat struct {
	label string
	n     int
}

// menuPlaylist keys a row that names the listener's playlist of that ID.
type menuPlaylist int64

// How wide the icons of a menu's rows are: icons, and covers. A page of
// covers puts the icons of its other rows in the middle of as wide a room,
// for all the words to start in one line.
const (
	menuIcon  = 16
	menuCover = 26
)

// menuSlot is the room the icons of the rows of groups take: none, that of
// an icon, or that of a cover. Rows with none keep the room then, for all
// the words to start in one line. Give every row of a menu an icon, or
// none (TestMenusHaveIconsOrNone).
func menuSlot(groups [][]menuAction) float32 {
	slot := float32(0)
	for _, g := range groups {
		for _, act := range g {
			switch {
			case act.pictured:
				return menuCover
			case act.icon != nil:
				slot = menuIcon
			}
		}
	}
	return slot
}

// menuRow is a row of a menu, its corners concentric with the pane's,
// lighter under the pointer; opens says that it opens more, icons that rows
// of the menu have icons.
func (a *app) menuRow(c *ui.Context, act menuAction, opens, icons bool, ink paneInk) ui.Element {
	slot := float32(0)
	if icons {
		slot = menuIcon
	}
	return a.menuRowIn(c, act, opens, slot, ink)
}

// menuRowIn is menuRow with its icon in a room slot wide.
func (a *app) menuRowIn(c *ui.Context, act menuAction, opens bool, slot float32, ink paneInk) ui.Element {
	var key any = act.label
	if act.key != nil {
		key = act.key
	}
	b := ui.ButtonBase(c.Key(key)).Role(ui.RoleMenuItem).Label(act.label).Height(38).PaddingX(10).Gap(11).Radius(14).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case act.locked != "":
		// Dimmed, and still: its tooltip says why.
		b.Opacity(0.42).Tooltip(act.locked)
	case b.Pressed():
		bg = ink.press
	case b.Hovered() || b.FocusVisible():
		bg = ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	title := act.title
	if title == "" {
		title = act.label
	}
	mark, words := ink.muted, ink.text
	if act.danger {
		if b.Hovered() || b.FocusVisible() {
			mark, words = dangerColor, dangerColor
		}
		mark, words = b.AnimateColor("mark", mark, motionHover), b.AnimateColor("words", words, motionHover)
	}
	b.Children(func() {
		switch {
		case act.pictured:
			a.cover(c.Key("cover"), act.cover, 96, menuCover, 8).Shrink(0)
		case act.icon != nil && slot > menuIcon:
			ui.Box(c.Key("icon-room")).Size(slot, menuIcon).Shrink(0).Center().Children(func() {
				ui.Icon(c, act.icon).Size(menuIcon, menuIcon).TextColor(mark)
			})
		case act.icon != nil:
			ui.Icon(c, act.icon).Size(menuIcon, menuIcon).Shrink(0).TextColor(mark)
		case slot > 0:
			ui.Box(c.Key("no-icon")).Size(slot, menuIcon).Shrink(0)
		}
		ui.Text(c, title).FontSize(13.5).FontWeight(500).SingleLine().Grow(1).Shrink(1).MinWidth(0).TextColor(words)
		if act.tag != "" {
			vipTag(c, act.tag, act.tag == "SVIP")
		}
		if act.note != "" {
			ui.Text(c, act.note).FontSize(12).TextColor(ink.faint).Shrink(0)
		}
		if act.checked {
			ui.Icon(c, iconCheck).Size(15, 15).Shrink(0).TextColor(a.pal.accent)
		}
		if opens {
			ui.Icon(c, iconForward).Size(14, 14).Shrink(0).TextColor(ink.faint)
		}
	})
	return b
}

// menuLine parts groups of a menu.
func menuLine(c *ui.Context, ink paneInk) {
	ui.Box(c).Height(0.5).Margin(4, 10).Background(ink.line)
}

// valueSelect is paneSelect as the settings' rows have it: the value and
// its ⌄, with no capsule round it.
func (a *app) valueSelect(c *ui.Context, label string, selected *string, options []string, family ...func(option string) string) bool {
	a.selectPlain = true
	defer func() { a.selectPlain = false }()
	return a.paneSelect(c, label, selected, options, family...)
}

// paneSelect is a select of options, its list a pane, reporting a change.
// family, if given, is the font each option is shown in.
func (a *app) paneSelect(c *ui.Context, label string, selected *string, options []string, family ...func(option string) string) bool {
	before := *selected
	font := func(e ui.Element, option string) {
		if len(family) > 0 {
			e.Font(family[0](option))
		}
	}
	ink := a.inkOn(false)
	sel := ui.SelectBase(c, selected)
	const rowH, rowGap, pad = 34, 1, 6
	if a.selectPlain {
		// Its ⌄ points where the list opens: up where there is no room
		// for it below, as the popup is placed (ui's alongTarget).
		turn := float32(0)
		if selectOpensUp(c, sel.Trigger.Bounds(), len(options)*(rowH+rowGap)-rowGap+2*pad+6) {
			turn = 180
		}
		// In the settings, a value and its ⌄, with no capsule round it:
		// the rows there have three controls, not a capsule of each kind.
		bg := ui.Transparent
		if sel.Trigger.Hovered() {
			bg = ink.hover
		}
		sel.Trigger.MinWidth(0).MaxWidth(320).Height(32).PaddingX(10).Gap(6).Radius(8).AlignItems(ui.Center).FocusRing(false).Label(label).Tooltip(*selected).
			Background(sel.Trigger.AnimateColor("bg", bg, motionHover)).Children(func() {
			font(ui.Text(c, *selected).FontSize(14).SingleLine().Shrink(1).MinWidth(0).TextColor(ink.muted), *selected)
			needsTag(c, *selected)
			ui.Icon(c, iconDown).Size(12, 12).Shrink(0).TextColor(ink.faint).Rotate(turn)
		})
	} else {
		bg := ink.hover
		if sel.Trigger.Hovered() {
			bg = ink.press
		}
		sel.Trigger.MinWidth(112).MaxWidth(220).Height(32).PaddingX(14).Gap(8).Radius(999).Border(0.5, ink.line).AlignItems(ui.Center).FocusRing(false).Label(label).
			Background(sel.Trigger.AnimateColor("bg", bg, motionHover)).Children(func() {
			font(ui.Text(c, *selected).FontSize(13).SingleLine().Grow(1).Shrink(1).MinWidth(0).TextColor(ink.text), *selected)
			needsTag(c, *selected)
			ui.Icon(c, iconUpDown).Size(13, 13).Shrink(0).TextColor(ink.faint)
		})
	}
	key := "select:" + label
	list := func(item func(o string) ui.Element, after func()) func(body ui.Element) {
		return func(body ui.Element) {
			body.Padding(pad).Gap(rowGap)
			body.Children(func() {
				for _, o := range options {
					row := item(o).Height(rowH).PaddingX(10).Gap(8).Radius(14).AlignItems(ui.Center)
					row.Children(func() {
						font(ui.Text(c, o).FontSize(13).SingleLine().Grow(1).Shrink(1).MinWidth(0), o)
						needsTag(c, o)
						if o == *selected {
							ui.Icon(c, iconCheck).Size(14, 14).Shrink(0).TextColor(a.pal.accent)
						}
					})
				}
				if after != nil {
					after()
				}
			})
		}
	}
	sel.Popup(func(panel ui.Element) {
		panel.Width(190).Margin(6, 0, 0, 0).TextColor(ink.text)
		a.popoverPanel(c, key, 20, 190, 0, func(body ui.Element) {
			list(func(o string) ui.Element {
				item := sel.Item(o)
				if item.Highlighted() {
					item.Background(ink.hover)
				}
				return item
			}, nil)(body)
		})
	})
	return *selected != before
}

// paneToasts builds the window's toasts as panes, above the player.
func (a *app) paneToasts(c *ui.Context) {
	ink := a.inkOn(a.nowPlaying)
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(0, 0, playerBarHeight+10, 0).AlignItems(ui.Center).Justify(ui.End).Gap(8)
		for _, t := range toasts {
			toast := ui.ToastBase(c, t)
			a.pane(toast.Root, 20, a.nowPlaying)
			toast.Root.Row().Padding(10, 16).TextColor(ink.text)
			toast.Root.Children(func() { ui.Text(c, t.Title).FontSize(13).FontWeight(500) })
		}
	})
}

// plainPane paints e as a pane with no glass: solid, with a hairline.
func (a *app) plainPane(e ui.Element, onDark bool) ui.Element {
	if onDark || a.pal.dark {
		return e.Background(ui.Hex("#232327")).Border(0.5, white.Alpha(0.12))
	}
	return e.Background(ui.Hex("#f6f6f8")).Border(0.5, ui.RGBA(0, 0, 0, 0.12))
}

// pageIn fades page, named name, in as it takes the place of another page;
// the menu's first page comes with the pane, as it grows.
func (m *paneMenu) pageIn(page ui.Element, name string) {
	if name != m.page {
		m.page = name
		page.Jump("in", 1)
	}
	page.Jump("in", 1)
	page.Opacity(1)
}

// measure notes how tall page, the page of m showing, was laid out, with
// the pane's padding round it.
func (m *paneMenu) measure(page ui.Element) {
	if b := page.LayoutBounds(); b.H > 0 {
		m.natural = b.H + 12
	}
}

// selectOpensUp reports whether a select's list, h tall under trigger,
// opens above it: as package ui places a popup, where it overflows the
// window less than below.
func selectOpensUp(c *ui.Context, trigger ui.Rect, h int) bool {
	_, win := c.Size()
	const margin = 4
	over := func(y float32) float32 { return max(0, margin-y) + max(0, y+float32(h)-(win-margin)) }
	below, above := over(trigger.Y+trigger.H), over(trigger.Y-float32(h))
	return below > 0 && above < below
}
