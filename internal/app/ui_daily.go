package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// dailyArt is the cover of the day's songs, with the date set large over it.
func (a *app) dailyArt(c *ui.Context, now time.Time, size float32) {
	var art *artwork
	if len(a.daily) > 0 {
		art = a.art.get(netease.Sized(a.daily[0].Album.PicURL, 400), true)
	}
	radius := size * 0.07
	box := ui.Box(c).Size(size, size).Radius(radius).Background(ui.Hex("#3a3a40")).
		Border(1, a.pal.hairline)
	in := artIn(box, backdrop(art))
	box.Children(func() {
		artImage(c, backdrop(art), radius, in)
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0), At: 0.35},
				{Color: ui.RGBA(0, 0, 0, 0.4), At: 1},
			}})
		ui.Column(c).Absolute().Left(size * 0.09).Bottom(size * 0.08).TextColor(white).Children(func() {
			ui.Textf(c, "%d", now.Day()).FontSize(size * 0.44).FontWeight(300).LetterSpacing(-size * 0.02).FontFeatures("tnum").LineHeight(1)
			ui.Textf(c, "%d月 · %s", now.Month(), weekday(now)).FontSize(max(11, size*0.075)).FontWeight(600).TextColor(white.Alpha(0.85))
		})
	})
}

// dailyCard leads the home page: the day's songs, in the page's colors
// (deckColors), their first cover's glowing behind its record, the day's
// date set huge and faint behind them. The first
// cover is a sleeve with its record peeking out, the next two behind it;
// on wide pages the first picks are listed between. Lite keeps the sleeve
// and record still. Lying under another page of the home page's calendar
// (back), it takes no pointer.
func (a *app) dailyCard(c *ui.Context, now time.Time, back bool) {
	songs := a.daily
	if len(songs) == 0 {
		return
	}
	w, _ := c.Size()
	inner := w - a.sideWidth(w) - 2*pagePad
	art := a.art.get(netease.Sized(songs[0].Album.PicURL, 600), true)
	card := ui.ButtonBase(c.Key("daily")).Height(dailyHeight).Radius(dailyRadius).FocusRing(false).Label("每日推荐").TextColor(white)
	hovered := card.Hovered() && !back
	a.deckGrip(card, deckDaily)
	ours, playing := a.dailyPlaying()

	// The cover's colors, in place as it loads.
	deep, rich, glow := deckColors(art, a.pageTone())
	card.Background(deep)
	card.Border(1, white.Alpha(0.1))
	showStack, showPicks, showDay := inner >= 620, inner >= 1040, inner >= 900
	backdrop := backdrop(art)

	card.Children(func() {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			// Where the record turns: at the right, in its sleeve's stack.
			cx := r.X + r.W - dailyPadX - 12 - deckSmallCover/2
			if showStack {
				cx = r.X + r.W - dailyPadX - stackWidth + sleeveLeft + sleeveSize/2 + 30
			}
			drawDailyBackdrop(p, r, backdrop, deep, rich, glow, cx)
			// The day, set huge and faint after the words, cut off by the
			// foot, where the covers leave it room.
			if showDay {
				day := ui.Span{Text: fmt.Sprint(now.Day()), Size: 240, Weight: 800, LetterSpacing: -12, Features: "tnum", Color: white.Alpha(0.055)}
				p.Clip(r, dailyRadius, func() { p.RichText(r.X+dailyPadX+300, r.Y+r.H*0.22, 0, day) })
			}
		})
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(0, dailyPadX).Gap(28).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
				ui.Textf(c, "%d月%d日 %s · %s", now.Month(), now.Day(), weekday(now), a.dailyNote()).FontSize(12).FontWeight(600).LetterSpacing(0.3).TextColor(white.Alpha(0.66)).MaxLines(1)
				ui.Text(c, "每日推荐").FontSize(32).FontWeight(800).LetterSpacing(-0.8).LineHeight(1.15)
				ui.Text(c, dailyArtists(songs)).FontSize(13).TextColor(white.Alpha(0.8)).MaxLines(1)
				ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Children(func() {
					a.dailyPlayButton(c.Key("play"), songs, ours, playing)
					if a.profile == nil && pillButton(c.Key("login"), iconUser, "登录", white.Alpha(0.16), white).Clicked() {
						a.openLogin()
					}
				})
			})
			if showPicks {
				a.dailyPicks(c, songs, ours)
			}
			switch {
			case showStack:
				a.dailyStack(c, songs)
			case inner >= deckSmallMin:
				a.deckCoverArt(c, "small", songs[0].Album.PicURL, iconNote, hovered, deckSmallCover)
			}
		})
	})
	if a.deckClicked(card.Clicked()) {
		a.open(route{page: pageDaily})
	}
}

// The daily card's measures; the stack of covers is laid out by hand.
const (
	dailyHeight = 212
	dailyRadius = 24
	dailyPadX   = 32
	stackWidth  = 300
	sleeveLeft  = 64 // where the first cover's sleeve is in the stack
	sleeveSize  = 156
	recordSize  = 146
)

// dailyPlaying reports whether the day's songs are what plays, and whether
// they play now rather than paused.
func (a *app) dailyPlaying() (ours, playing bool) {
	if !a.queueIs(a.daily) {
		return false, false
	}
	return true, a.pl.Playing()
}

// queueIs reports whether songs are what the player plays from.
func (a *app) queueIs(songs []netease.Track) bool {
	q, cur := a.pl.Queue(), a.pl.Current()
	return cur != nil && len(q) == len(songs) && len(q) > 0 && q[0].ID == songs[0].ID && q[len(q)-1].ID == songs[len(q)-1].ID
}

// pickMark is what a song's row on the daily and style cards shows before
// its name, in a box size across: its number, or a play button under the
// pointer; on the song that plays, a round button lit up with pause, or
// play when paused. The row's click is the button's.
func (a *app) pickMark(c *ui.Context, num string, numColor ui.Color, size float32, hovered, current, playing bool) {
	box := ui.Box(c).Size(size, size).Shrink(0).Center().Radius(999)
	on := b2f(current)
	if on > 0.005 {
		lit := float32(0.2)
		if hovered {
			lit = 0.3
		}
		box.Background(white.Alpha(lit * on))
	}
	icon := size * 0.42
	box.Children(func() {
		switch {
		case current && playing:
			ui.Icon(c, iconPause).Size(icon, icon)
		case current || hovered:
			// A play icon sits a little right of its middle, as it looks.
			ui.Icon(c, iconPlay).Size(icon, icon).Margin(0, 0, 0, 1)
		default:
			ui.Text(c, num).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(numColor)
		}
	})
}

// drawDailyBackdrop paints the daily card in r: a gradient of the cover's
// colors, the cover itself blurred faintly through it, a glow behind the
// record at cx, and still grooves around it.
func drawDailyBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow ui.Color, cx float32) {
	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.12)})
		}
		// Deeper behind the words, at the left.
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		// Light around the record, without a blurred shadow.
		p.Fill(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, glow.Alpha(0.12), 60)
		// Still grooves, fainter as they go.
		const gap = 18
		for rr := float32(recordSize/2 + 6); rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-recordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			// Faded in as each leaves the record.
			a *= min(1, (rr-recordSize/2-6)/gap)
			p.Stroke(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), rr, 1)
		}
	})
	// A hairline of light around its edge, as on glass.
	p.Stroke(r, white.Alpha(0.1), dailyRadius, 1)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// dailyArtists names the first few singers of songs, and how many songs.
func dailyArtists(songs []netease.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return fmt.Sprintf("今日 %d 首", len(songs))
	}
	return fmt.Sprintf("%s 等 %d 首", strings.Join(names, "、"), len(songs))
}

// dailyPlayButton plays the day's songs; while they play it says so, its
// plays or pauses them.
func (a *app) dailyPlayButton(c *ui.Context, songs []netease.Track, ours, playing bool) {
	ink := ui.Hex("#1d1d1f")
	b := ui.ButtonBase(c).Height(38).PaddingX(20).Gap(8).Radius(999).AlignItems(ui.Center).TextColor(ink).
		Border(1, a.pal.hairline)
	fill := white
	if b.Hovered() {
		fill = ui.Hex("#f2f2f4")
	}
	b.Background(b.AnimateColor("bg", fill, motionHover))
	label := "播放"
	// As wide hovered as not, its icon and its four characters: narrower,
	// it would leave the pointer, and flicker between the two.
	switch {
	case playing && b.Hovered():
		label = "暂停播放"
	case playing:
		label = "正在播放"
	case ours:
		label = "继续播放"
	}
	b.Label(label)
	b.Children(func() {
		icon := iconPlay
		if playing {
			icon = iconPause
		}
		ui.Icon(c, icon).Size(14, 14)
		ui.Text(c, label).FontSize(14).FontWeight(650).SingleLine()
	})
	if b.Clicked() {
		if ours {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
	}
}

// dailyPicks lists the day's first songs, numbered, the one playing with
// its bars; each plays the day's songs from it.
func (a *app) dailyPicks(c *ui.Context, songs []netease.Track, ours bool) {
	cur := a.pl.Current()
	playing := a.pl.Playing()
	ui.Column(c.Key("picks")).Width(236).Shrink(0).Gap(2).Children(func() {
		for i := range min(3, len(songs)) {
			tr := &songs[i]
			row := ui.ButtonBase(c.Key(tr.ID)).Row().Gap(12).Padding(7, 12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
			a.songContext(row, tr, 0)
			bg := white.Alpha(0)
			if row.Hovered() || a.menuHeld(row) {
				bg = white.Alpha(0.1)
			}
			row.Background(row.AnimateColor("bg", bg, motionHover))
			current := ours && cur != nil && cur.ID == tr.ID
			if current && playing {
				row.Label("暂停 " + tr.Name)
			}
			row.Children(func() {
				a.pickMark(c, fmt.Sprintf("%02d", i+1), white.Alpha(0.45), 24, row.Hovered(), current, playing)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, tr.Name).FontSize(13).FontWeight(600).MaxLines(1)
					a.artistLinks(c, tr, white.Alpha(0.6), white).FontSize(11.5).MaxLines(1)
				})
			})
			if row.Clicked() {
				if current {
					a.pl.TogglePlay()
				} else {
					a.playPicked(songs, i)
				}
			}
		}
	})
}

// dailyStack is the day's first cover, as a sleeve with its record out as
// far as out, the two covers after it behind; fanned, they spread.
func (a *app) dailyStack(c *ui.Context, songs []netease.Track) {
	ui.Box(c.Key("stack")).Size(stackWidth, sleeveSize).Shrink(0).Children(func() {
		// The covers behind, the farthest first.
		for i := min(2, len(songs)-1); i >= 1; i-- {
			size := float32(sleeveSize - 18*i)
			cov := ui.Box(c.Key(i)).Absolute().Left(sleeveLeft-30*float32(i)).Top((sleeveSize-size)/2).Size(size, size).Radius(14).
				Opacity(1-0.12*float32(i)).Border(1, white.Alpha(0.1))
			cov.Children(func() { a.coverFill(c, songs[i].Album.PicURL, 240, 14) })
		}
		// The record, behind its sleeve.
		mid := float32(sleeveLeft + sleeveSize/2)
		ui.Box(c.Key("record")).Absolute().Left(mid+30-recordSize/2).Top((sleeveSize-recordSize)/2).
			Size(recordSize, recordSize).Radius(recordSize / 2).
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawRecord(p, r, bitmap(a.art.get(netease.Sized(songs[0].Album.PicURL, 240), false)), 0)
			})
		// The sleeve.
		sleeve := ui.Box(c.Key("sleeve")).Absolute().Left(sleeveLeft).Top(0).Size(sleeveSize, sleeveSize).Radius(14).
			Border(1, white.Alpha(0.12))
		sleeve.Children(func() {
			a.coverFill(c, songs[0].Album.PicURL, 400, 14)
			// Light on its gloss, and its edge.
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(14).PassThrough().Border(1, white.Alpha(0.14)).
				LinearGradient(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
					{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
					{Color: ui.RGBA(0, 0, 0, 0), At: 0.7}, {Color: ui.RGBA(0, 0, 0, 0.18), At: 1},
				}})
		})
	})
}

// drawRecord paints a vinyl record in r, its label the cover bmp, turned
// to angle: grooves catching the light, which stays where it is as the
// record turns, round a label that turns with it.
func drawRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, ui.Hex("#0e0e10"), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Stroke(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), rr, 0.7)
	}
	// The light on it, in two opposite fans.
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Stroke(r, white.Alpha(0.1), d/2, 1)
	// The label, turning: clipped still, its cover turning inside.
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, ui.Hex("#d8262d"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle), cx, cy, func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Stroke(label, ui.RGBA(0, 0, 0, 0.35), lr, 1.5)
	// The spindle hole.
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, ui.Hex("#0e0e10"), 2.5)
}

// dailyNote says, shortly, how the day's songs are picked.
func (a *app) dailyNote() string {
	if a.profile == nil {
		return "登录后为你专属生成"
	}
	return "每天 6:00 更新"
}

// dailyBlurb says whose taste the day's songs follow.
func (a *app) dailyBlurb() string {
	if a.profile == nil {
		return "大家都在听的好歌，登录后为你专属生成"
	}
	return "根据你的音乐口味生成，每天 6:00 更新"
}

func (a *app) dailyPage(c *ui.Context) {
	loading := len(a.daily) == 0
	if loading && !a.homeLoading {
		a.centered(c, "暂时没有推荐", a.loadHome)
		return
	}
	now := c.Now()
	songs := a.daily
	s := a.pageShimmer(c)
	header := func(c *ui.Context) {
		p := a.pal
		ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
			a.dailyArt(c, now, 212)
			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, "每日推荐").FontSize(12).FontWeight(600).TextColor(p.accent)
				ui.Text(c, "每日歌曲推荐").FontSize(30).FontWeight(800).LetterSpacing(-0.6)
				if loading {
					s.text(c, 13, 1.3).Width(240)
					ui.Row(c).Gap(10).Margin(8, 0, 0, 0).Children(func() {
						s.bone(c, 18).Size(112, 36)
						s.bone(c, 18).Size(112, 36)
					})
					return
				}
				ui.Text(c, fmt.Sprintf("%d 首 · %s", len(songs), a.dailyBlurb())).FontSize(13).TextColor(p.muted)
				buttons := ui.Row(c).Gap(10).Margin(8, 0, 0, 0)
				buttons.Children(func() {
					if pillButton(c.Key("play"), iconPlay, "播放全部", p.accent, p.onAccent).Clicked() {
						a.playList(songs, false)
					}
					if pillButton(c.Key("shuffle"), iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).Clicked() {
						a.playList(songs, true)
					}
					if pillButton(c.Key("history"), iconHistory, "历史日推", p.hover.Over(p.bg), p.text).Clicked() {
						a.open(route{page: pageHistoryDaily})
					}
					a.batchEntry(c)
				})
			})
		})
	}
	if loading {
		a.trackSkeleton(c, s, true, header)
		return
	}
	a.trackRows(c, songs, true, header)
}
