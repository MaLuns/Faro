package design

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSheetEntersAfterFirstFrame(t *testing.T) {
	item := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		SheetFor(item, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")))
		}, func(_ int, _ func()) {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ff0000")))
		})
	}, 120, 80)
	t.Cleanup(tt.Close)
	item.Set(1)
	tt.Frame()
	// The first frame must not have spent any of the fade on mounting.
	if c := tt.Image().RGBAAt(60, 50); c.G != 255 {
		t.Fatalf("sheet already visible on first frame: %v", c)
	}
	tt.Advance(80 * time.Millisecond)
	frame := tt.Image()
	if c := frame.RGBAAt(60, 50); c.G == 0 || c.G >= 250 || c.R != 255 || c.B != c.G {
		t.Fatalf("sheet did not fade in: %v", c)
	}
	if c := frame.RGBAAt(60, 1); c.G != 255 {
		t.Fatalf("sheet did not start below the top edge: %v", c)
	}
	tt.Advance(170 * time.Millisecond)
	if c := tt.Image().RGBAAt(60, 1); c.R != 255 || c.G != 0 {
		t.Fatalf("sheet did not reach the top: %v", c)
	}
}

func TestFullscreenReturnsWithoutOverlappingPages(t *testing.T) {
	open := ui.NewSignal(false)
	var page ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff"))).Children(func() {
			ui.DynamicOn(open.Get, func(on bool) {
				if on {
					FullscreenPage(func() {
						page = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ff0000")))
					})
				} else {
					SheetFor(ui.NewSignal(false), func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#0000ff")))
					}, func(bool, func()) {})
				}
			})
		})
	}, 120, 80)
	t.Cleanup(tt.Close)
	open.Set(true)
	tt.Frame()
	y := page.Bounds().Y
	tt.Frame()
	mid := page.Bounds().Y
	tt.Advance(250 * time.Millisecond)
	if !(y > mid && mid > 0 && page.Bounds().Y == 0) {
		t.Fatalf("page did not rise into place: %g -> %g", y, mid)
	}
	open.Set(false)
	tt.Frame()
	tt.Advance(90 * time.Millisecond)
	// Red fades onto the white shell. Blue is only painted after the exit.
	frame := tt.Image()
	if c := frame.RGBAAt(60, 50); c.R < 250 || c.G == 0 || c.G >= 250 || c.B != c.G {
		t.Fatalf("unexpected blend during exit: %v", c)
	}
	if c := frame.RGBAAt(60, 1); c.G < 250 {
		t.Fatalf("outgoing page did not slide down: %v", c)
	}
	tt.Advance(120 * time.Millisecond)
	if c := tt.Image().RGBAAt(60, 50); c.R != 0 || c.B != 255 {
		t.Fatalf("previous page did not appear: %v", c)
	}
	tt.SetReduceMotion(true)
	open.Set(true)
	tt.Frame()
	if c := tt.Image().RGBAAt(60, 50); c.R != 255 || c.B != 0 {
		t.Fatalf("reduced motion still animates: %v", c)
	}
}
