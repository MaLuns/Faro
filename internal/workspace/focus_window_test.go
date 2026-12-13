package workspace

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestFocusCoverDisplays(t *testing.T) {
	primary := mygo.Rectangle{Width: 1920, Height: 1080}
	left := mygo.Rectangle{X: -1200, Y: -180, Width: 1200, Height: 1920}
	mirror := mygo.Rectangle{X: -1200, Y: -180, Width: 900, Height: 1440}
	screens := []mygo.Display{{Bounds: primary}, {Bounds: left}, {Bounds: mirror}}
	if got := coverBounds(left, screens); len(got) != 1 || !got[primary] {
		t.Fatalf("writing on the left display, covered %v", got)
	}
	if got := coverBounds(primary, screens[:2]); len(got) != 1 || !got[left] {
		t.Fatalf("writing on the primary display, covered %v", got)
	}
	if got := coverBounds(primary, screens[:1]); len(got) != 0 {
		t.Fatalf("after unplugging other displays, covered %v", got)
	}
	if got := coverBounds(mygo.Rectangle{}, screens); len(got) != 0 {
		t.Fatalf("while the writer's display is unknown, covered %v", got)
	}
	for _, b := range []mygo.Rectangle{primary, left} {
		opts := coverOptions(b)
		if opts.Position == nil || opts.Position.X != b.X || opts.Position.Y != b.Y || opts.Width != b.Width || opts.Height != b.Height {
			t.Errorf("cover lost the screen's position or size at %v", b)
		}
		if !opts.Hidden || !opts.Panel || !opts.Frameless || !opts.DisableFocus {
			t.Error("configure the non-activating cover before showing it")
		}
		if !opts.DisableMove || !opts.DisableResize || !opts.DisableClose {
			t.Error("a cover must stay in place until the room releases it")
		}
	}
}
