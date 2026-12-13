package design

import (
	"errors"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/locales"
)

type Theme struct {
	ID   int
	Name string
	Dark bool
	ThemeColors
}

type ThemeColors struct {
	Accent, Canvas, Ink string
	Contrast            int
}

// SidebarColor keeps the sidebar tint independent of control contrast.
func SidebarColor(canvas, ink s.Color) s.Color {
	return canvas.Mix(ink, .02)
}

func SidebarBackground() s.Attr {
	c := ui.Current()
	return s.Background(func() s.Color {
		t := c.Theme()
		return SidebarColor(t.Background, t.Text)
	})
}

func (c ThemeColors) Valid() bool { return c.validate("") == nil }

func (c ThemeColors) validate(name string) error {
	for _, color := range []string{c.Accent, c.Canvas, c.Ink} {
		if _, err := s.ParseHex(color); err != nil || len(color) != 7 || color[0] != '#' || strings.TrimSpace(color) != color {
			return errors.New(locales.ThemeInvalidColor(name, color))
		}
	}
	if c.Contrast < 0 || c.Contrast > 100 {
		return errors.New(locales.ThemeInvalidContrast(name))
	}
	return nil
}

func (p Theme) Native(size float32) *ui.Theme {
	theme := ui.LightTheme()
	if p.Dark {
		theme = ui.DarkTheme()
	}
	t := theme.WithAccent(s.Hex(p.Accent))
	t.FontSize = size
	if runtime.GOOS == "darwin" {
		t.Font = "PingFang SC"
	}
	t.Radius = 8
	t.Background = s.Hex(p.Canvas)
	t.Text = s.Hex(p.Ink)

	contrast := float32(p.Contrast) / 100
	layer := .02 + .03*contrast
	t.Surface = t.Background.Mix(t.Text, layer)
	t.SurfaceHover = t.Background.Mix(t.Text, 2*layer)
	t.SurfacePressed = t.SurfaceHover
	t.Border = t.Text.Alpha(.06 + .04*contrast)
	t.TextMuted = t.Text.Alpha(.65 + .10*contrast)
	t.Scrollbar = t.Text.Alpha(.45 + .10*contrast)
	t.ScrollbarWidth = 5
	t.Focus = t.Accent
	t.FocusRingWidth = 1
	t.InactiveAccent = t.Accent
	t.Selection = t.Accent.Alpha(Appearance.SelectionOpacity)
	t.Danger = s.Hex(Appearance.Danger)
	t.Success = s.Hex(Appearance.Success)
	t.Warning = s.Hex(Appearance.Warning)
	return t
}
