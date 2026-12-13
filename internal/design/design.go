// Package design contains the shared native controls and Qwrite colour roles.
package design

import (
	"embed"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/locales"
)

var (
	Primary    = s.Palette.Accent
	Background = s.Palette.Background
	Surface    = s.Palette.Surface
	Raised     = s.Palette.SurfaceHover
	Text       = s.Palette.Text
	Secondary  = s.Palette.TextMuted
	// Muted labels and scroll thumbs share the scheme's tertiary colour.
	Muted   = s.Palette.Scrollbar
	Border  = s.Palette.Border
	Danger  = s.Palette.Danger
	Success = s.Palette.Success
	Warning = s.Palette.Warning

	Button        = s.Of(Colors, s.Pressed(s.Scale(.98)), s.FontSize(13), s.FontWeight(500), s.Radius(8), s.Gap(6), s.Padding(7, 12), s.BorderWidth(1), s.BorderColor(Border), s.Background(Surface), s.TextColor(Text), s.Hover(s.Background(Raised)))
	PrimaryButton = s.Of(Button, s.BorderWidth(0), s.Background(Primary), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.AccentHover)))
	Ghost         = s.Of(Colors, s.Radius(7), s.Padding(6, 8), s.BorderWidth(0), s.Background(s.Transparent), s.TextColor(Secondary), s.Hover(s.Background(Text.Alpha(.055)), s.TextColor(Text)))
	Card          = s.Of(s.Background(Surface), s.BorderColor(Border), s.BorderWidth(1), s.Radius(12), s.Padding(16))
	Line          = s.Background(Border)
	Heading       = s.Of(s.FontSize(18), s.FontWeight(600), s.TextColor(Text))
	Caption       = s.Of(s.FontSize(12), s.TextColor(Secondary))
)

// Tabler Icons 3.48.0 (MIT) and VS Code Codicons (CC BY 4.0). See resources for licenses.
//
//go:embed icons/*.svg
var icons embed.FS

var artwork = map[string]*ui.SVG{}

func init() {
	entries, err := icons.ReadDir("icons")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		data, err := icons.ReadFile("icons/" + entry.Name())
		if err != nil {
			panic(err)
		}
		artwork[strings.TrimSuffix(entry.Name(), ".svg")] = ui.MustParseSVG(data)
	}
}

func Icon(name string) *ui.SVG {
	icon := artwork[name]
	if icon == nil {
		panic("unknown icon: " + name)
	}
	return icon
}

func IconButton[V ui.StringValue](name string, label V, click func()) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Style(Ghost, s.Padding(0), s.Width(30), s.Height(30)).OnClick(click).Children(func() {
		ui.Icon(Icon(name)).Style(s.FontSize(17))
	})
}

func PageHeading(title string) { ui.Text(title).Style(Heading, s.FontSize(15.5)) }

// SidebarCollapsed belongs to the main workspace. Editors have their own title bars.
var SidebarCollapsed = ui.NewSignal(false)

func BarHeight(native float32) float32 {
	if runtime.GOOS == "darwin" {
		return max(40, native)
	}
	return max(48, native)
}

func PageBar(title string, actions func(), subtitle ...string) {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(s.NoShrink(true), s.Gap(12), s.Dynamic(func() s.Attr {
		b := bar.Get()
		left := float32(16)
		if SidebarCollapsed.Get() {
			left += b.Left
		}
		return s.Of(s.Height(BarHeight(b.Height)-1), s.Padding(0, b.Right+16, 0, left))
	})).Children(func() {
		ui.Show(SidebarCollapsed.Get, func() {
			IconButton("layout-sidebar-left-expand", locales.ExpandSidebar(), func() { SidebarCollapsed.Set(false) })
		})
		PageHeading(title)
		for _, label := range subtitle {
			ui.Text(label).Style(Caption, s.FontSize(12.86), s.SingleLine(true))
		}
		ui.Spacer()
		if actions != nil {
			ui.Row().Style(s.Gap(8)).Children(actions)
		}
	})
	ui.Divider().Style(Line)
}

// Switch is the 44 × 24 control used by the workspace and editor settings.
func Switch(on *ui.Signal[bool], label string) ui.Element {
	return ui.SwitchBase(on).Label(label).Style(Colors, s.Width(44), s.Height(24), s.Radius(12), s.NoShrink(true), s.Background(Muted.Alpha(.45)), s.Checked(s.Background(Primary))).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Width(16), s.Height(16), s.Radius(8), s.Top(4), Motion, s.X(func() float32 {
			if on.Get() {
				return 24
			}
			return 4
		}), s.Background(s.LightDark(Background, Text)), s.When(on, s.Background(s.Palette.AccentText)))
	})
}
