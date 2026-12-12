package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// settingSwitch is the switch of the settings.
func settingSwitch(c *ui.Context, on *bool) ui.Element {
	t := c.Theme()
	sw := ui.SwitchBase(c, on).Size(44, 26).Radius(13).Shrink(0).FocusRing(false)
	pos := b2f(*on)
	stretch := float32(0)
	off := ui.RGBA(120, 120, 128, 0.3)
	if t.Dark {
		off = ui.RGBA(120, 120, 128, 0.42)
	}
	sw.Background(off.Mix(t.Accent, min(max(pos, 0), 1)))
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		const in = 2
		d := r.H - 2*in
		knob := switchKnob(r, in, pos, stretch)
		p.Shadow(knob, d/2, 0, 1.5, 4, 0, ui.RGBA(0, 0, 0, 0.28))
		p.Fill(knob, white, d/2)
	})
	return sw
}

const switchStretch = 6

func switchKnob(r ui.Rect, in, pos, stretch float32) ui.Rect {
	d := r.H - 2*in
	return ui.Rect{X: r.X + in + pos*(r.W-r.H-stretch), Y: r.Y + in, W: d + stretch, H: d}
}

func (a *app) settingsNowPlayingPage(k *settingsKit) {
	s := &a.settings
	k.group("播放页", func() {
		k.row("空闲时隐藏控件", "鼠标静止 3 秒后只留封面、歌名、进度和播放键", func() {
			k.toggle("np-calm", "播放页空闲时隐藏控件", &s.NpCalm, false, nil)
		})
		k.row("歌词字号", "鼠标移到播放页也能调", func() {
			labels, values := scaleChoices(70, 160)
			k.choose("lyric-scale", "歌词字号", scaleLabel(s.LyricScale), labels, func(i int) {
				s.LyricScale = values[i]
				a.changed()
			})
		})
	})
	k.group("歌词与评论", func() {
		k.row("原文下方", "意译是翻译，音译是日语、韩语等的读音", func() {
			under := a.lyricUnder()
			a.segmentedControl(k.c.Key("lyric-under"), &under, lyricUnderLabels, true, a.setLyricUnder)
		})
		k.row("隐藏制作信息", "不显示作词、作曲、编曲等行", func() {
			k.toggle("hide-credits", "隐藏制作信息", &s.HideCredits, false, nil)
		})
	})
}

func (a *app) settingsLyricsPage(k *settingsKit) {
	s := &a.settings
	k.group("歌词", func() {
		k.row("其他来源逐字歌词", "网易云只有逐行歌词时，去其他歌词库找逐字歌词；Lite 仍只按行显示", func() {
			k.toggle("more-words", "其他来源逐字歌词", &s.MoreWords, false, func() { moreWordsOn.Store(s.MoreWords) })
		})
		k.row("热评模式", "歌词处换成这首歌的热门评论，一条接一条地轮换", func() {
			k.toggle("hot-comments", "热评模式", &s.HotComments, false, func() { s.HotAll = s.HotComments })
		})
		k.sub("仅在间奏时显示热评", "只在前奏、间奏与尾奏时显示热评", s.HotComments, func() {
			quiet := !s.HotAll
			k.toggle("hot-quiet", "仅在间奏时显示热评", &quiet, false, func() { s.HotAll = !quiet })
		})
	})
	k.group("桌面歌词", func() {
		k.row("桌面歌词", "在其他窗口之上显示当前歌词，按行切换", func() {
			k.toggle("desk-lyrics", "桌面歌词", &s.DeskLyrics, false, a.applyDeskLyrics)
		})
		k.sub("样式", "鼠标移到歌词上点「样式」也能切换", s.DeskLyrics, func() {
			labels := make([]string, len(deskStyles))
			chosen := deskStyles[0].label
			for i, d := range deskStyles {
				labels[i] = d.label
				if d.id == s.DeskStyle {
					chosen = d.label
				}
			}
			k.choose("desk-style", "桌面歌词样式", chosen, labels, func(i int) {
				s.DeskStyle = deskStyles[i].id
				a.changed()
			})
		})
		k.sub("字号", "", s.DeskLyrics, func() {
			labels, values := scaleChoices(int(deskScaleMin*100), int(deskScaleMax*100))
			k.choose("desk-scale", "桌面歌词字号", scaleLabel(s.DeskScale), labels, func(i int) {
				s.DeskScale = values[i]
				a.changed()
			})
		})
		k.sub("锁定", "鼠标穿过歌词，不挡住下面的内容", s.DeskLyrics, func() {
			k.toggle("desk-lock", "锁定桌面歌词", &s.DeskLock, false, a.applyDeskLyrics)
		})
		k.sub("竖排", "歌词竖着排列，一字一行，翻译在左侧", s.DeskLyrics, func() {
			vertical := s.DeskVertical
			k.toggle("desk-vertical", "竖排桌面歌词", &vertical, false, func() { a.setDeskVertical(vertical) })
		})
		k.sub("停止播放时隐藏", "暂停或停止后自动隐藏，继续播放时再出现", s.DeskLyrics, func() {
			k.toggle("desk-hide-stopped", "停止播放时隐藏桌面歌词", &s.DeskHideStopped, false, nil)
		})
		k.sub("全屏时也显示", "关闭时，玩全屏游戏或看全屏视频会自动隐藏桌面歌词，避免掉帧", s.DeskLyrics, func() {
			k.toggle("desk-over-fullscreen", "全屏时也显示桌面歌词", &s.DeskOverFullscreen, false, nil)
		})
	})
}

func (a *app) settingsAppearancePage(k *settingsKit) {
	c, s := k.c, &a.settings
	a.settingsThemeGroup(k)
	k.group("文字", func() {
		k.row("界面缩放", "也可以按 Ctrl 加 + 或 - 调整，Ctrl 加 0 恢复", func() {
			labels, values := scaleChoices(80, 200)
			k.choose("ui-zoom", "界面缩放", scaleLabel(s.UIZoom), labels, func(i int) {
				s.UIZoom = values[i]
				if s.UIZoom == 1 {
					s.UIZoom = 0
				}
				a.changed()
			})
		})
		a.fontRows(c, k)
	})
}

func (a *app) settingsHomePage(k *settingsKit) {
	s := &a.settings
	a.deckSettings(k)
	k.group("侧边栏", func() {
		a.sideSettings(k)
		k.rowOf(settingRow{label: "侧边栏大小", desc: "歌单、专辑的封面和文字大小",
			tip: "拖动侧边栏右边缘可以调整宽度，双击边缘恢复"}, func() {
			labels := make([]string, len(sidebarSizes))
			i := 0
			for j, sz := range sidebarSizes {
				labels[j] = sz.label
				if sz.id == s.SidebarSize {
					i = j
				}
			}
			if k.pick("sidebar-size", "侧边栏大小", &i, labels...) {
				s.SidebarSize = sidebarSizes[i].id
				a.changed()
			}
		})
		k.row("列出全部歌单", "关闭时每组只列出前 8 个，其余在「我的主页」里", func() {
			k.toggle("sidebar-all", "侧边栏列出全部歌单", &s.SidebarAll, false, func() { a.mineSidebar.expanded = nil })
		})
		k.row("歌单按最近播放排序", "「我喜欢的音乐」固定在最前，其余按在这台电脑上最近播放的先后排列", func() {
			k.toggle("sidebar-recent", "侧边栏歌单按最近播放排序", &s.SidebarRecent, false, nil)
		})
	})
}

func (a *app) nowPlayingPreview(c *ui.Context, pinned bool) {}

func (a *app) placePreview(r ui.Rect) {}

func (a *app) previewPinned() bool { return false }

// opens is a row that opens what is under it.
func (k *settingsKit) opens(key, name, label, desc string, open bool, toggle func()) {
	o := &rowOpens{key: key, name: name, open: open, toggle: toggle}
	k.rowOf(settingRow{label: label, desc: desc, opens: o}, func() {
		c := k.c
		bg := ui.Color{}
		if o.hovered {
			bg = k.ink.hover
		}
		chevron := ui.Box(c.Key(key+"-chevron")).Size(30, 30).Radius(999).Center().Shrink(0)
		chevron.Background(chevron.AnimateColor("bg", bg, motionHover))
		chevron.Children(func() {
			ui.Icon(c, iconDown).Size(15, 15).TextColor(k.ink.muted).Rotate(-90 * (1 - b2f(open)))
		})
	})
}

func (k *settingsKit) rowOpening(o *rowOpens) ui.Element {
	if o == nil {
		return ui.Row(k.c)
	}
	row := ui.Row(k.c.Key(o.key)).Role(ui.RoleDisclosure).Label(o.name).Expanded(o.open).FocusRing(false)
	o.hovered, o.at = row.Hovered(), row.Bounds()
	if row.Clicked() {
		o.toggle()
	}
	lit := ui.Color{}
	switch {
	case row.Pressed():
		lit = k.ink.press
	case row.Hovered():
		lit = k.ink.hover
	}
	o.lit = row.AnimateColor("lit", lit, motionHover)
	return row
}

func rowLit(p *ui.Painter, b ui.Rect, o *rowOpens) {
	if o != nil && o.lit.A > 0 {
		p.Fill(ui.Rect{X: b.X + 6, Y: b.Y + 3, W: b.W - 12, H: b.H - 6}, o.lit, 14)
	}
}

func wordLit(w lyrics.Word, pos time.Duration) float32 {
	if pos <= w.Start {
		return 0
	}
	if pos >= w.End || w.End <= w.Start {
		return 1
	}
	return clamp01(float32(pos-w.Start) / float32(w.End-w.Start))
}
