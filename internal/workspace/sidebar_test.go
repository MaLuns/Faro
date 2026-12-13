package workspace

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"

	d "github.com/MaLuns/faro/internal/design"
)

func TestOpaqueSidebar(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	for _, preset := range d.Appearance.Themes {
		w.themePreview.Set(preset.ID)
		tt.SetDark(preset.Dark)
		tt.Frame()
		if w.mainContext.Theme().Dark != preset.Dark {
			t.Fatalf("expected dark mode %t", preset.Dark)
		}
		tint := s.Hex(preset.Canvas).Mix(s.Hex(preset.Ink), .02)
		want := color.RGBA{tint.R, tint.G, tint.B, 255}
		if got := tt.Image().RGBAAt(60, 400); got != want {
			t.Fatalf("%s (dark=%t) sidebar = %v, want %v", preset.Name, preset.Dark, got, want)
		}
	}
}

func TestAbsolutelyDarkSidebars(t *testing.T) {
	w, tt := outlineBook(t)
	tt.SetDark(true)
	w.themePreview.Set(3) // Absolutely dark
	tt.Advance(time.Second)
	want := color.RGBA{0x31, 0x31, 0x2f, 255}
	if got := tt.Image().RGBAAt(60, 400); got != want {
		t.Fatalf("writer sidebar = %v, want %v", got, want)
	}
	w.settings(1)
	tt.Frame()
	tt.Advance(time.Second)
	frame := tt.Image()
	if got := frame.RGBAAt(150, 400); got != want {
		t.Fatalf("settings sidebar = %v, want %v", got, want)
	}
	if got := frame.RGBAAt(500, 80); got != (color.RGBA{0x2d, 0x2d, 0x2b, 255}) {
		t.Fatalf("settings background = %v, want #2D2D2B", got)
	}
}
