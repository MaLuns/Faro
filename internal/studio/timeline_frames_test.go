package studio

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTimelineEditFirstFrame(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	check(t, line.saveEvent(&event{title: "初见"}))
	check(t, line.saveEvent(&event{title: "重逢", moment: "1982"}))
	tt, _ := mountTimeline(t, a, 900, 490)
	strip, _ := tt.Find("横向故事时间轴")
	card, _ := tt.Find("编辑事件：重逢")
	axis, _ := tt.Find("故事时间导航")
	if strip.W == 0 || card.W == 0 || axis.W == 0 {
		t.Fatal(tt.Texts())
	}

	// Check the frame presented by the input itself. Advancing even one
	// more frame lets a newly measured timeline hide a blank first frame.
	before := tt.Image()
	stable := func() {
		t.Helper()
		frame := tt.Image()
		for _, r := range []ui.Rect{card, axis} {
			for y := int(r.Y); y < int(r.Y+r.H); y++ {
				for x := int(r.X); x < int(r.X+r.W); x++ {
					if frame.RGBAAt(x, y) != before.RGBAAt(x, y) {
						t.Fatalf("edit changed %v at (%d, %d)", r, x, y)
					}
				}
			}
		}
	}
	for _, exit := range []string{"canvas", "escape"} {
		check(t, tt.Click("编辑事件：初见"))
		stable()
		if !tt.Focused("事件标题") || tt.HasExactText("保存事件") || tt.HasExactText("取消编辑") {
			t.Fatal(tt.Texts())
		}
		if exit == "canvas" {
			tt.ClickAt(ui.Point{X: strip.Center().X, Y: strip.Y + 20})
		} else {
			tt.Key(0, ui.KeyEscape)
		}
		stable()
		if !tt.HasExactText("编辑事件：初见") {
			t.Fatalf("%s did not finish editing: %q", exit, tt.Texts())
		}
	}
}
