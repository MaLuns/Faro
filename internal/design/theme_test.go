package design

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestBuiltInSurfaceTones(t *testing.T) {
	luma := func(c s.Color) uint8 {
		y, _, _ := color.RGBToYCbCr(c.R, c.G, c.B)
		return y
	}
	for _, scheme := range Appearance.Themes {
		native := scheme.Native(15)
		canvas := luma(native.Resolve(Background))
		surface := luma(native.Resolve(Surface))
		raised := luma(native.Resolve(Raised))
		if scheme.Dark {
			canvas, raised = raised, canvas
		}
		if !(canvas > surface && surface > raised) {
			t.Errorf("%s: expected surface %v between canvas %v and raised %v", scheme.Name, native.Surface, native.Background, native.SurfaceHover)
		}
	}
}

func TestThemeCatalog(t *testing.T) {
	if Appearance.Mode(false).Dark || !Appearance.Mode(true).Dark {
		t.Fatal("invalid theme catalog")
	}
	for _, scheme := range Appearance.Themes {
		native := scheme.Native(15)
		if native == ui.LightTheme() || native == ui.DarkTheme() || native.FontSize != 15 || native.Dark != scheme.Dark {
			t.Fatal(scheme.Name)
		}
		if native.Resolve(Primary) != s.Hex(scheme.Accent) || native.Resolve(Background) != s.Hex(scheme.Canvas) || native.Resolve(Text) != s.Hex(scheme.Ink) {
			t.Errorf("%s: core colors changed", scheme.Name)
		}
		if native.Selection != native.Accent.Alpha(Appearance.SelectionOpacity) || native.InactiveAccent != native.Accent {
			t.Errorf("%s: selection or inactive controls lost the accent", scheme.Name)
		}
	}
}

func TestThemeColorsValid(t *testing.T) {
	c := ThemeColors{Accent: "#123AbC", Canvas: "#ffffff", Ink: "#000000"}
	for _, n := range []int{-1, 0, 100, 101} {
		c.Contrast = n
		if c.Valid() != (n == 0 || n == 100) {
			t.Errorf("unexpected validity for contrast %d", n)
		}
	}
	c.Contrast = 45
	for _, bad := range []string{"", "abcdef", "#123", "#123   ", "#1234", "#12345678", "#12345g"} {
		c.Ink = bad
		if c.Valid() {
			t.Errorf("accepted invalid color %q", bad)
		}
	}
}

func TestThemeContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		theme := Appearance.Mode(dark)
		theme.Contrast = 0
		low := theme.Native(15)
		theme.Contrast = 100
		high := theme.Native(15)
		if low.Background != high.Background || low.Text != high.Text || low.Accent != high.Accent {
			t.Fatal("contrast changed the chosen colors")
		}
		if low.Surface == high.Surface || low.SurfaceHover == high.SurfaceHover ||
			low.Border.A >= high.Border.A || low.Resolve(Secondary).A >= high.Resolve(Secondary).A || low.Resolve(Muted).A >= high.Resolve(Muted).A {
			t.Fatalf("%s: contrast did not strengthen the derived colors", theme.Name)
		}
	}
}
