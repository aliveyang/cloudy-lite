package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// The home page leads with a desk calendar: the daily card and the style
// songs' page are its pages, bound at the top through a row of holes, the
// front one whole and the one under it showing a strip at its foot, named,
// over a board under them all. A page flips up and out, toward the
// listener, around its holes, till it is a line, and is gone; it comes
// back at the foot of the stack, fading in, and the next one rises into
// its place. A click on the strip flips, as does pulling the front page
// up, which follows the pointer, or the down key while it has the focus.
// Hovering the strip lifts the front page's foot, as a finger under it
// would; the first few times the calendar shows, it lifts by itself once,
// with a word on how to flip.

// deckPage is one of the calendar's pages.
type deckPage int8

const (
	deckDaily deckPage = iota
	deckStyle
	deckFM
	deckRadar
	deckWeek
)

// deckState is which page of the calendar is in front, and what a click
// or a key asked for.
type deckState struct {
	front  deckPage
	chosen bool // front was picked, as the pages came

	// What a press or a key asked for, done once the calendar is built.
	flipNow, backNow bool
	// The front page was let go of, pulled: the release is no click.
	let bool

	// The page a bookmark asked for, the pages before it flipping by in
	// turn; and whether the listener edits what the calendar holds.
	target             deckPage
	targeting, editing bool
}

// The calendar's measures.
const (
	deckSmallMin   = 400 // pages this wide, too narrow for what they show at the right, show a cover there
	deckSmallCover = 110 // this large
	deckPeek       = 16  // how much of the page under shows at the foot
	deckBoard      = 8   // and of the board under all the pages
	deckHoleY      = 12  // how far down the pages their holes are
	deckHoleR      = 3   // how big they are
	deckHoleGap    = 18  // and how far apart
	deckTabW       = 26  // how far the bookmarks stand out at the right
	deckTabTop     = 14  // how far down the first is
	deckTabH       = 34  // how tall each is
	deckTabGap     = 3   // and how far apart
	deckEditH      = 26  // the one that edits the calendar
)

// deckPages is the calendar's pages, those the listener keeps in it that
// have what they show, in their order; the first time there are some,
// the one in front is what plays, the style songs or the FM, the first
// page otherwise.
func (a *app) deckPages() []deckPage {
	var pages []deckPage
	for _, pg := range a.settings.deckOrder() {
		if a.settings.deckOn(pg) && a.deckHas(pg) {
			pages = append(pages, pg)
		}
	}
	d := &a.deck
	if len(pages) > 0 && !d.chosen {
		d.chosen = true
		d.front = pages[0]
		switch {
		case slices.Contains(pages, deckStyle) && a.queueIs(a.style.songs.Songs):
			d.front = deckStyle
		case slices.Contains(pages, deckFM) && a.fmPlaying() != nil:
			d.front = deckFM
		}
	}
	return pages
}

// deckOrder is the pages from the one in front back.
func (a *app) deckOrder(pages []deckPage) []deckPage {
	at := 0
	for i, pg := range pages {
		if pg == a.deck.front {
			at = i
		}
	}
	order := make([]deckPage, 0, len(pages))
	for i := range pages {
		order = append(order, pages[(at+i)%len(pages)])
	}
	a.deck.front = order[0]
	return order
}

// deckNext flips the front page away, on from as far as it was pulled.
func (a *app) deckNext(c *ui.Context, order []deckPage) {
	d := &a.deck
	if len(order) < 2 {
		return
	}
	// Lite turns the page at once: no leaf, no flight, no extra frames.
	d.front = order[1]
	a.deckLearned()
}

// deckBack brings the page under all the others to the front, as the up
// key does: it rises into place without flipping.
func (a *app) deckBack(c *ui.Context, order []deckPage) {
	d := &a.deck
	if len(order) < 2 {
		return
	}
	d.front = order[len(order)-1]
	a.deckLearned()
}

// deckLearned notes that the listener flipped a page, who needs showing
// no more.
func (a *app) deckLearned() {
	a.deck.flipNow, a.deck.backNow = false, false
}

// grip is what pulls a page of the calendar: the page's card.
type grip interface {
	Dragged() (dx, dy float32, ok bool)
	DragEnded() (vx, vy float32, ok bool)
	Shortcut(mods ui.Modifiers, key ui.Key) bool
}

// deckGrip lets the front page, pg, be pulled up by its card g, its foot
// under the pointer: let go past two fifths of the way, or flung up, it
// flips away; short of that it falls back. The down key flips it and the
// up key brings the last page back.
func (a *app) deckGrip(g grip, pg deckPage) {
	d := &a.deck
	if pg != d.front {
		return
	}
	// Lite turns the page at once: a drag up is read as a gesture, with
	// no lifted card and no follow-through.
	if _, dy, ok := g.Dragged(); ok && dy < -48 {
		d.let, d.flipNow = true, true
	}
	if g.Shortcut(0, ui.KeyDown) {
		d.flipNow = true
	}
	if g.Shortcut(0, ui.KeyUp) {
		d.backNow = true
	}
}

// homeDeck is the calendar at the head of the home page.
func (a *app) homeDeck(c *ui.Context, now time.Time) {
	pages := a.deckPages()
	if len(pages) == 0 {
		return
	}
	d := &a.deck
	order := a.deckOrder(pages)
	n := len(order)
	// Two pages show under the front one at most; the bookmarks show them all.
	peeks := min(n-1, 2)
	tall := float32(dailyHeight)
	if n > 1 {
		tall += float32(peeks)*deckPeek + deckBoard
	}
	page := func(pg deckPage, back bool) {
		switch pg {
		case deckDaily:
			a.dailyCard(c, now, back)
		case deckStyle:
			a.styleCard(c, back)
		case deckFM:
			a.fmSheet(c, back)
		case deckRadar:
			a.radarSheet(c, back)
		case deckWeek:
			a.weekSheet(c, back)
		}
	}
	deck := ui.Box(c.Key("deck")).Height(tall)
	spread, fan := a.deckSpread(c, deck)
	peek := lerp(deckPeekRest, deckPeek, fan)
	tone := a.pageTone()
	holes := lerp(deckHoleRest, deckHoleOpen, spread)
	deck.Children(func() {
		// The board under the pages, as the calendar spreads.
		if n > 1 && spread > 0.003 {
			ui.Box(c.Key("board")).Absolute().Top(float32(peeks)*peek+deckBoard*fan).Left(0).Right(deckTabW).Height(dailyHeight).
				Radius(dailyRadius).Background(a.pal.faint.Alpha(0.5)).Border(1, a.pal.hairline).Opacity(clamp01(spread))
		}
		a.deckTabs(c, pages)

		// The pages under the front one, the farthest first, each lower
		// and darker.
		for depth := n - 1; depth >= 1; depth-- {
			pg := order[depth]
			if depth > peeks {
				continue
			}
			sheet := ui.Box(c.Key(pg)).Absolute().Top(0).Left(0).Right(deckTabW).Height(dailyHeight)
			sheet.Jump("lift", 0)
			y := float32(depth) * peek
			sheet.Jump("show", 1)
			sheet.Translate(0, y)
			sheet.Children(func() {
				page(pg, true)
				deckHoles(c, holes)
				deckPaper(c, tone, deckPaperAt(float32(depth), spread))
				deckEdge(c)
			})
		}

		// The front page.
		front := order[0]
		sheet := ui.Box(c.Key(front)).Absolute().Top(0).Left(0).Right(deckTabW).Height(dailyHeight)
		sheet.Jump("show", 1)

		// Lite keeps the page flat: hover says it with color, not lift.
		sheet.Translate(0, 0)
		sheet.Jump("lift", 0)
		sheet.Children(func() {
			page(front, false)
			deckHoles(c, holes)
			if peek > 0 {
				deckPaper(c, tone, deckPaperAt(0, spread))
			}
			deckEdge(c)
		})

		// The strip at the foot, which flips.
		if n > 1 {
			strip := ui.ButtonBase(c.Key("deck-next")).Absolute().Left(0).Right(deckTabW).Top(dailyHeight - 6).Height(deckPeek + deckBoard + 6).
				FocusRing(false).Label("翻到" + deckName(order[1]))
			if strip.Clicked() {
				d.flipNow = true
			}
			ink := 0.62 + 0.38*b2f(strip.Hovered())
			// Its words are on the page under the front one, shown once
			// that shows far enough.
			ink *= clamp01((peek - deckPeek/2) / (deckPeek / 2))
			at := slices.Index(pages, order[0]) + 1
			strip.Children(func() { deckStrip(c, order, at, ink) })
		}
	})

	d.let = false
	switch {
	case d.flipNow:
		d.flipNow = false
		a.deckNext(c, order)
	case d.backNow:
		d.backNow = false
		a.deckBack(c, order)
	}

	// On to a bookmark's page, a page at a time.
	if d.targeting {
		switch {
		case !slices.Contains(pages, d.target), d.front == d.target:
			d.targeting = false
		case d.front != d.target:
			d.front, d.targeting = d.target, false
		}
	}

}

// deckStrip is what shows on the strip of the page under the front one,
// in white as strong as ink: its name, and which page of how many is in
// front.
func deckStrip(c *ui.Context, order []deckPage, at int, ink float32) {
	ui.Row(c).Absolute().Left(dailyPadX).Right(dailyPadX).Top(6).Height(deckPeek).AlignItems(ui.Center).TextColor(white.Alpha(ink)).Children(func() {
		ui.Box(c).Grow(1).Basis(0)
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconUp).Size(11, 11)
			ui.Text(c, deckName(order[1])).FontSize(11).FontWeight(650).SingleLine()
		})
		ui.Row(c).Grow(1).Basis(0).Justify(ui.End).Children(func() {
			ui.Text(c, fmt.Sprintf("%d / %d", at, len(order))).FontSize(11).FontFeatures("tnum").SingleLine()
		})
	})
}

// deckEdge is a page's cut edge at its foot, catching the light, which
// tells it from the page under it of the same colors.
func deckEdge(c *ui.Context) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(ui.Rect{X: r.X, Y: r.Y + r.H - dailyRadius, W: r.W, H: dailyRadius}, 0, func() {
			p.Stroke(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, white.Alpha(0.22), dailyRadius, 1)
		})
	})
}

// deckHoles is the row of holes along the top of a page, through which
// the pages are bound: as dark as dark, the paper's cut edge catching the
// light under each, faint at rest and plain as the calendar spreads.
func deckHoles(c *ui.Context, dark float32) {
	lip := 0.28 * dark / deckHoleOpen
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(2 * deckHoleY).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		from := r.X + dailyRadius + 12
		span := r.W - 2*(dailyRadius+12)
		count := int(span/deckHoleGap) + 1
		gap := span / float32(max(1, count-1))
		y := r.Y + deckHoleY
		for i := range count {
			x := from + float32(i)*gap
			hole := ui.Rect{X: x - deckHoleR, Y: y - deckHoleR, W: 2 * deckHoleR, H: 2 * deckHoleR}
			p.Fill(hole, ui.RGBA(0, 0, 0, dark), deckHoleR)
			p.Clip(ui.Rect{X: hole.X - 1, Y: y, W: hole.W + 2, H: deckHoleR + 2}, 0, func() {
				p.Stroke(ui.Rect{X: hole.X - 0.5, Y: hole.Y - 0.5, W: hole.W + 1, H: hole.H + 1}, white.Alpha(lip), deckHoleR+0.5, 1)
			})
		}
	})
}

// deckClicked reports whether the card of a page of the calendar was
// clicked, and not let go of after a pull.
func (a *app) deckClicked(clicked bool) bool {
	return clicked && !a.deck.let
}
