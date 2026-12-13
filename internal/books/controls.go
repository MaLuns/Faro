package books

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

var (
	small   = s.Of(s.Height(28), s.FontSize(13), s.Padding(0, 10), s.Radius(6), s.NoShrink(true))
	medium  = s.Of(s.Height(32), s.FontSize(13), s.Padding(0, 12), s.Radius(8), s.NoShrink(true))
	caption = s.Of(d.Caption, s.FontSize(13), s.FixedLineHeight(17))
	reveal  = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
)

func button(icon, label string, style s.Attr, click func()) ui.Element {
	return ui.Button("").Label(label).Style(style, small).OnClick(click).Children(func() {
		size := float32(16)
		if icon == "plus" {
			size = 14
		}
		ui.Icon(d.Icon(icon)).Style(s.FontSize(size))
		ui.Text(label)
	})
}

func iconButton(icon, label string, size float32, click func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).Style(d.Ghost, s.Padding(0), s.Radius(size/2-8), s.Width(size), s.Height(size), s.Hover(s.Background(d.Raised))).OnClick(click).Children(func() {
		ui.Icon(d.Icon(icon)).Style(s.FontSize(size/2 + 2))
	})
}

func coverPicker(photo library.Cover, icon string, emptyLabel func() string, save func(library.Cover)) ui.Element {
	frame := s.Of(s.NoShrink(true), s.BorderWidth(1), s.BorderColor(d.Border), s.Radius(12), s.Background(d.Raised), s.Overflow(s.Clip))
	choose := coverChooser(save)
	if photo.Empty() {
		return ui.ButtonBase().Label(emptyLabel).Style(frame).OnClick(choose).Children(func() {
			cover(photo, 0, 0, icon, emptyLabel())
		})
	}
	return ui.Box().Group().Style(frame).Children(func() {
		overlay := s.Of(reveal, d.Motion, s.Position(s.Absolute), s.Background(d.Surface.Alpha(.95)))
		ui.ButtonBase().Label(locales.BooksChangeCover).OnClick(choose).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			cover(photo, 0, 0, icon, locales.BooksChangeCover())
			ui.Row().Style(overlay, s.Bottom(8), s.Left(4), s.Right(4), s.Height(28), s.Radius(8), s.Gap(4), s.Justify(s.Center), s.TextColor(d.Text)).Children(func() {
				ui.Icon(d.Icon("photo")).Style(s.FontSize(14))
				ui.Text(locales.BooksChangeCover).Style(s.FontSize(12), s.SingleLine(true))
			})
		})
		ui.ButtonBase().Label(locales.BooksRemoveCover).Tooltip(locales.BooksRemoveCover).Style(overlay, s.Top(6), s.Right(6), s.Width(24), s.Height(24), s.Radius(6), s.TextColor(d.Secondary), s.Hover(s.TextColor(d.Danger))).OnClick(func() { save(library.Cover{}) }).Children(func() {
			ui.Icon(d.Icon("x")).Style(s.FontSize(14))
		})
	})
}

// MyGo tints each template icon with the text color of its popover row.
var menuIcons = map[string]*mygo.MenuIcon{}

func menuIcon(name string) *mygo.MenuIcon {
	if menuIcons[name] == nil {
		icon, err := mygo.NewMenuIconSVG(d.Icon(name), true)
		if err != nil {
			panic(err)
		}
		menuIcons[name] = icon
	}
	return menuIcons[name]
}

func empty(icon, title, description string, action func()) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 32)).Children(func() {
		ui.Box().Style(s.Width(44), s.Height(44), s.NoShrink(true), s.Radius(12), s.Background(d.Raised), s.Align(s.Center), s.Justify(s.Center), s.Margin(0, 0, 16, 0)).Children(func() {
			ui.Icon(d.Icon(icon)).Style(s.FontSize(20), s.TextColor(d.Secondary))
		})
		ui.Text(title).Style(s.FontSize(15), s.FixedLineHeight(21), s.FontWeight(600))
		ui.Text(description).Style(s.FontSize(15), s.FixedLineHeight(24), s.TextColor(d.Secondary), s.TextAlign(s.Center), s.MaxWidth(384), s.Margin(4, 0, 0, 0))
		if action != nil {
			ui.Row().Style(s.Margin(16, 0, 0, 0)).Children(action)
		}
	})
}

// The modal body scrolls independently so the footer is always reachable.
func modal(panel ui.Element, title func() string, width float32, close, body, footer func()) {
	d.Modal(panel)
	size := ui.Current().Size()
	panel.Label(title).Style(s.Padding(0), s.Gap(0), s.MaxWidth(width), s.Radius(16), s.BorderColor(d.Border), s.BorderWidth(1), s.Background(d.Surface), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
		return s.Width(min(width, size.Get().Width-40))
	}))
	ui.Row().Style(s.NoShrink(true), s.Height(48), s.Padding(0, 16)).Children(func() {
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(600), s.Grow(1), s.SingleLine(true))
		iconButton("x", locales.Close(), 32, close)
	})
	ui.Divider().Style(d.Line)
	ui.ScrollView().Style(s.Padding(16), s.MinHeight(0), s.Dynamic(func() s.Attr {
		h := size.Get().Height
		return s.MaxHeight(min(h*.7, h-148))
	})).Children(body)
	ui.Divider().Style(d.Line)
	ui.Row().Style(s.NoShrink(true), s.Padding(12, 16), s.Gap(8), s.Justify(s.End)).Children(footer)
}

func confirm(panel ui.Element, title, question, action func() string, close, run func()) {
	modal(panel, title, 512, close, func() {
		ui.Text(question).Style(s.FontSize(15), s.FixedLineHeight(24), s.TextColor(d.Secondary))
	}, func() {
		ui.Button(locales.Cancel()).Style(d.Button, medium).OnClick(close).Focus()
		ui.Button(action).Style(d.PrimaryButton, medium, s.Background(d.Danger), s.Hover(s.Background(d.Danger.Alpha(.9)))).OnClick(func() { close(); run() })
	})
}
