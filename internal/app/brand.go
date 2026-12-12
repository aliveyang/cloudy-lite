package app

import (
	"bytes"
	_ "embed"
	"image"
	"log"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/cloudmark"
)

// Where the app's source is, as the AGPL asks of a modified version, and what
// it was made from.
const (
	appSource    = "https://github.com/aliveyang/cloudy-lite"
	cloudyOrigin = "https://github.com/nya-owo/cloudy"
	appOrigin    = "https://github.com/egoist/mygo-cloudmusic"
	releaseRepo  = "aliveyang/cloudy-lite"
)

func embeddedBitmap(b []byte) func() *ui.Bitmap {
	return sync.OnceValue(func() *ui.Bitmap {
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			log.Printf("brand: %v", err)
			return nil
		}
		return ui.NewBitmap(img)
	})
}

// markView is the icon's C alone, in one colour: what shows where a page
// has nothing to show.
func markView(c *ui.Context, size float32, color ui.Color) ui.Element {
	return ui.Box(c).Size(size, size).Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillPath(markPath(cloudmark.Mark(), r.X+r.W/2, r.Y+r.H/2, r.W*.42), color)
	})
}

// aboutCard says what the app is, its version, whose it is and where its
// source is: the version said once, here, with the check for a newer one
// beside it; the links under it, a line of their own.
func (a *app) aboutCard(k *settingsKit) {
	c, ink := k.c, k.ink
	v := mygo.App.Version()
	ui.Row(c).Padding(18, 14, 14, 18).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Image(c, a.iconBitmap(a.settings.IconLook, c.Theme().Dark)).Size(56, 56).Fit(ui.Cover).Shrink(0)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, mygo.App.Name()).FontSize(18).FontWeight(700).Shrink(0)
				ui.Text(c, v).FontSize(13.5).FontFeatures("tnum").TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0)
				if strings.Contains(v, "-preview") {
					ui.Box(c).Height(20).PaddingX(8).Radius(8).Center().Shrink(0).Background(a.pal.accent.Alpha(0.14)).Children(func() {
						ui.Text(c, "预览版").FontSize(11.5).FontWeight(600).TextColor(a.pal.accent)
					})
				}
			})
			ui.Text(c, "基于 Cloudy 的 Lite 分支 · 由 aliveyang 维护 · AGPL-3.0 · 与网易云音乐官方无关").FontSize(12.5).TextColor(ink.muted).LineHeight(1.4)
		})
	})
	line := ink.line.Alpha(0.75)
	ui.Row(c).Padding(6, 12, 8, 12).Gap(6).AlignItems(ui.Center).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + 18, Y: r.Y, W: r.W - 36, H: 1}, line, 0)
	}).Children(func() {
		if aboutLink(c.Key("source"), ink, a.pal.accent, "Cloudy Lite 源码").Clicked() {
			openLink(appSource)
		}
		if aboutLink(c.Key("cloudy"), ink, a.pal.accent, "上游 Cloudy").Clicked() {
			openLink(cloudyOrigin)
		}
		if aboutLink(c.Key("origin"), ink, a.pal.accent, "原项目 egoist/mygo-cloudmusic").Clicked() {
			openLink(appOrigin)
		}
	})
}

// aboutLink is a link under the about card: its words and an arrow out.
func aboutLink(c *ui.Context, ink paneInk, accent ui.Color, label string) ui.Element {
	b := ui.ButtonBase(c).Height(28).PaddingX(6).Gap(4).Radius(8).AlignItems(ui.Center).Shrink(0).FocusRing(false).Label(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).TextColor(accent)
	b.Children(func() {
		ui.Text(c, label).FontSize(13).SingleLine()
		ui.Icon(c, iconExternal).Size(12, 12)
	})
	return b
}

// openLink opens a page in the browser, off the frame.
func openLink(url string) {
	go func() {
		if err := mygo.Shell.OpenExternal(url); err != nil {
			log.Printf("open %s: %v", url, err)
		}
	}()
}

// markPath is an outline of the icon's grid, its disc at (x, y) of r.
func markPath(o cloudmark.Outline, x, y, r float32) *ui.Path {
	k := float64(r) / cloudmark.R
	pt := func(q cloudmark.Pt) (float32, float32) {
		return x + float32((q.X-cloudmark.CX)*k), y + float32((q.Y-cloudmark.CY)*k)
	}
	path := &ui.Path{}
	path.MoveTo(pt(o.Start))
	for _, sg := range o.Segs {
		ex, ey := pt(sg.P[2])
		if sg.Line {
			path.LineTo(ex, ey)
			continue
		}
		ax, ay := pt(sg.P[0])
		bx, by := pt(sg.P[1])
		path.CubeTo(ax, ay, bx, by, ex, ey)
	}
	return path.Close()
}
