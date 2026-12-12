package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// deskMain is the line the desktop lyrics show large: its text, its words
// if it is sung word by word, and its size.
type deskMain struct {
	text  string
	words []lyrics.Word
	size  float32
	// scroll says it is too long for its room even smaller: it slides
	// along as it is sung, from at to end (deskScrollLine).
	scroll  bool
	at, end time.Duration
	// reading is how the line reads (音译), over it lying, to its right
	// standing.
	reading string
}

const (
	// deskRoom is how wide a line of the desktop lyrics may be: the window,
	// less its sides, a capsule's and an edge's.
	deskRoom = deskW - 48 - 56 - 8
	// deskShrink is how much smaller than its size the line under the one
	// sung goes, at most, to fit; longer, it ends in an ellipsis.
	deskShrink = 0.72
)

// deskLines returns the line the desktop lyrics show large, and the one
// under it, if any: what follows it, or says it in Chinese.
func (a *app) deskLines() (main deskMain, next string) {
	scale := float32(1)
	if a.settings.DeskScale > 0 {
		scale = float32(a.settings.DeskScale)
	}
	tr := a.pl.Current()
	if tr == nil {
		return deskMain{text: mygo.App.Name(), size: 30 * scale}, ""
	}
	lines, _ := a.shownLyrics()
	cur := lyrics.Index(lines, a.lyricPos())
	if len(lines) == 0 || cur < 0 {
		return deskMain{text: tr.Name, size: 30 * scale}, ""
	}
	l := &lines[cur]
	s := &a.settings
	main = deskMain{text: l.Text, words: l.Words, size: 32 * scale, at: l.At, end: l.End}
	if !l.Timed {
		// Its words share its time evenly (SpreadWords), not where they are
		// sung: it lights whole, as in Now Playing (npLine).
		main.words = nil
	}
	var subs []string
	if s.DeskTrans && l.Translation != "" {
		subs = append(subs, l.Translation)
	}
	if s.DeskRoman && l.Roman != "" {
		main.reading = l.Roman
	}
	if len(subs) == 0 && s.DeskNext && cur+1 < len(lines) {
		subs = append(subs, lines[cur+1].Text)
	}
	if len(subs) > 0 {
		next = subs[0]
	}
	if s.DeskVertical {
		// Standing, too tall for its column, it slides up it as it is sung.
		var tall float32
		for _, p := range deskPieces([]rune(main.text), main.size, 800, a.deskFamily()) {
			tall += p.h
		}
		main.scroll = false
		return main, next
	}
	return main, next
}

// deskReadingSize is the size of the line's reading, of its size as
// designed.
const deskReadingSize = 16

// deskNextSize returns the size the line under the one sung shows at: as
// large as it is, or smaller, down to deskShrink of that, to fit. Longer
// still, it ends in an ellipsis.
func (a *app) deskNextSize(text string, size float32) float32 {
	if text == "" {
		return size
	}
	w, _ := ui.ShapeText(text, ui.Font{Family: a.deskFamily(), Size: size, Weight: 700}, 0).Size()
	if w <= deskRoom {
		return size
	}
	return max(size*deskRoom/w*0.98, size*deskShrink)
}

// deskFamily is the font of the desktop lyrics.
func (a *app) deskFamily() string {
	if a.settings.DeskFont != "" {
		return familyOf(a.settings.DeskFont)
	}
	return a.lyricFamily()
}

// shaped is the text of the line as deskShape lays it out: its words
// together, if it has them.
func (m deskMain) shaped() string {
	if len(m.words) == 0 {
		return m.text
	}
	var b strings.Builder
	for _, wd := range m.words {
		b.WriteString(wd.Text)
	}
	return b.String()
}
