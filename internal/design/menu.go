package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Menu styles the in-window menus. The desktop menu bar and tray stay native.
func Menu(menu *ui.Menu) {
	menu.MaxWidth(280).Style(s.MinWidth(164), s.Padding(4), s.Radius(6), s.BorderWidth(1), s.BorderColor(Border), s.Background(Surface), popupShadow)
	menu.ItemStyle(s.MinHeight(30), s.Radius(4), s.Padding(5, 8), s.FontSize(12.86), s.Gap(7))
	if !ui.Untrack(ui.Current().Preferences).ReduceMotion {
		menu.Style(menuEntry)
	}
}

// MenuButton anchors the popup below the trailing edge of its trigger.
func MenuButton(label string, build func(*ui.Menu)) ui.Element {
	open := ui.NewSignal(false)
	active := s.Of(s.Background(Raised), s.TextColor(Text))
	return ui.ButtonBase().Label(label).PopoverMenuButton(build, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: s.End, Offset: 6}, Open: open,
	}).Checked(open).Style(s.Height(28), s.Radius(5), s.TextColor(Secondary), s.Hover(active), s.Checked(active))
}
