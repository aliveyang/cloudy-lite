package app

import "github.com/egoist/mygo/ui"

type privateFailureVisual struct {
	icon, text, scale, rise, textRise, space float32
}

func (out *privateOutgoing) failureVisual() privateFailureVisual {
	if out.failed {
		return privateFailureVisual{icon: 1, text: 1, scale: 1, space: 1}
	}
	return privateFailureVisual{scale: 1}
}

func (a *app) privateOutgoingRow(c *ui.Context, out *privateOutgoing) {
	v := out.failureVisual()
	row := ui.Row(c.Key("local-outgoing")).AlignItems(ui.Start)
	row.Children(func() {
		ui.Box(c).Grow(1)
		ui.Column(c.Key("outgoing-bubble")).Shrink(1).MinWidth(0).MaxWidth(448).AlignItems(ui.End).Children(func() {
			ui.Row(c).MinWidth(0).AlignItems(ui.Center).Children(func() {
				a.privateMessageBubble(c, out.message, true)
				if v.space > 0 {
					ui.Box(c.Key("failure-gutter")).Width(28*v.space).Shrink(0).Height(24).Padding(0, 0, 0, 6*v.space).Children(func() {
						icon := ui.ButtonBase(c.Key("failure")).Absolute().Right(2).Top(1).Size(22, 22).Radius(999).Border(1.5, dangerColor).
							Label("发送失败说明").Tooltip(out.detail).Opacity(v.icon).Scale(v.scale, v.scale).Translate(0, v.rise)
						icon.Children(func() { ui.Text(c, "!").FontSize(15).FontWeight(700).TextColor(dangerColor) })
						icon.Center().OnClick(func() { a.toast = out.detail })
					})
				}
			})
			if v.space > 0 {
				ui.Box(c.Key("failure-caption")).Height(20*v.space).Padding(3, 28*v.space, 0, 0).AlignSelf(ui.Stretch).Children(func() {
					ui.Text(c, "尚未送达").FontSize(11).TextColor(dangerColor).TextAlign(ui.End).Opacity(v.text).Translate(0, v.textRise)
				})
			}
		})
	})
}
