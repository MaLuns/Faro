package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var DetailLabel = s.Of(s.FontSize(10.7), s.FixedLineHeight(15), s.FontWeight(500), s.TextColor(Muted), s.SingleLine(true))

func DetailHeader(title, total, action string, create func()) {
	DetailHeaderRow(action, create, func() {
		ui.Text(title).Style(DetailLabel, s.MinWidth(0), s.Grow(1))
		ui.Text(total).Style(DetailLabel, s.NoShrink(true))
	})
}

// DetailHeaderRow keeps the four book panels aligned even when the title is a menu.
func DetailHeaderRow(action string, create, content func()) {
	ui.Row().Style(s.Height(36), s.NoShrink(true), s.Padding(0, 0, 0, 8), s.Gap(8)).Children(func() {
		content()
		ui.ButtonBase().Label(action).Tooltip(action).OnClick(create).Style(Ghost, s.Width(28), s.Height(28), s.Padding(0), s.Radius(6), s.Hover(s.Background(s.Transparent))).Children(func() {
			ui.Icon(Icon("plus")).Style(s.FontSize(16))
		})
	})
}
