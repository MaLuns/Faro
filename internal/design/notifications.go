package design

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/locales"
)

func Error(c *ui.Context, text string) {
	c.AddToast(ui.Toast{Title: text, Type: "error", Timeout: 5 * time.Second})
}

func NotifySuccess(c *ui.Context, text string) {
	c.AddToast(ui.Toast{Title: text, Type: "success", Timeout: 3 * time.Second})
}

// Notifications uses MyGo's queue so closing a window also ends its timers.
func Notifications() {
	c := ui.Current()
	curve := ui.CubicBezier(.22, 1, .36, 1)
	slide := entrance(180*time.Millisecond, curve, s.X(8))
	drop := entrance(180*time.Millisecond, curve, s.Y(-6))
	ui.ToastViewportBase(func(v ui.Element) {
		v.PassThrough(true).Style(s.Position(s.Absolute), s.Top(30), s.Left(14), s.Right(14), s.Align(s.End), s.Gap(8))
	}, func(t ui.ToastParts) {
		move := !ui.Untrack(c.Preferences).ReduceMotion
		t.Root.Style(s.NoShrink(true), s.Background(Surface), s.BorderWidth(1))
		if t.Type == "error" {
			t.Root.IgnoreInput(true).Role(ui.RoleAlert).Style(s.AlignSelf(s.Center), s.MaxWidth(1000), s.Padding(7, 12), s.Radius(8), s.BorderColor(Danger.Alpha(.35)), s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: Text.Alpha(.14)}))
			if move {
				t.Root.Style(drop)
			}
			ui.Text(t.Title).Style(s.TextColor(Danger), s.FontSize(15), s.FixedLineHeight(20))
			return
		}
		t.Root.Style(s.MarginTop(24), s.Direction(s.Horizontal), s.MinHeight(38), s.MaxWidth(340), s.Align(s.Center), s.Gap(8), s.Padding(7, 7, 7, 11), s.Radius(6), s.BorderColor(Border), popupShadow)
		if move {
			t.Root.Style(slide)
		}
		ui.Icon(Icon("circle-check")).Style(s.FontSize(18), s.TextColor(Success))
		ui.Text(t.Title).Style(s.FontSize(12.86), s.FixedLineHeight(18), s.TextColor(Text), s.MinWidth(0))
		t.CloseButton().Label(locales.DismissNotification()).Style(Ghost, s.Padding(0), s.Width(24), s.Height(24), s.Radius(4), s.NoShrink(true)).Children(func() {
			ui.Icon(Icon("x")).Style(s.FontSize(14))
		})
	})
}
