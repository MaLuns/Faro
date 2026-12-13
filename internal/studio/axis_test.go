package studio

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTimelinePointNavigation(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	for _, name := range []string{"清晨", "午后", "黄昏"} {
		check(t, line.saveEvent(&event{title: name, moment: name}))
	}
	tt, click := mountTimeline(t, a, 1348, 444)
	strip, ok := tt.Find("横向故事时间轴")
	if !ok {
		t.Fatal(tt.Texts())
	}
	assertPoint := func(name string) {
		t.Helper()
		tt.Advance(time.Second)
		cursor, ok := tt.AccessNamed("时间游标")
		card, found := tt.Find("编辑事件：" + name)
		if !ok || !found || cursor.Value != name+"，1 个事件 · 0%" || math.Abs(float64(card.X-strip.X)) >= .5 {
			t.Fatalf("expected %s at start of strip %v, got %q and card %v", name, strip, cursor.Value, card)
		}
	}
	click("定位时间点：黄昏，1 个事件")
	assertPoint("黄昏")
	tt.Wheel(strip.Center(), 0, -55, true, ui.Cmd)
	assertPoint("黄昏")
	check(t, tt.Focus("横向故事时间轴"))
	tt.Key(0, ui.KeyLeft)
	assertPoint("午后")
	tt.Key(0, ui.KeyRight)
	assertPoint("黄昏")
}

func TestTimelineNavigateWhileMergingPoints(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	for _, name := range []string{"清晨", "午后", "黄昏"} {
		check(t, line.saveEvent(&event{title: name, moment: name}))
	}
	tt, click := mountTimeline(t, a, 900, 490)
	click("编辑事件：清晨")
	check(t, tt.Focus("故事时间"))
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("午后")
	click("定位时间点：午后，1 个事件")
	tt.Advance(time.Second)
	if cursor, ok := tt.AccessNamed("时间游标"); !ok || cursor.Value != "午后，2 个事件 · 0%" {
		t.Fatalf("navigated to the old column after saving: %q", cursor.Value)
	}
}

func TestTimelineLongAxis(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	for _, name := range []string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"} {
		check(t, line.saveEvent(&event{title: name, moment: name}))
	}
	tt, _ := mountTimeline(t, a, 896, 444)
	axis, ok := tt.Find("故事时间导航")
	if !ok {
		t.Fatal(tt.Texts())
	}
	assertLast := func() {
		t.Helper()
		tt.Advance(time.Second / 4)
		cursor, ok := tt.AccessNamed("时间游标")
		label, found := tt.Find("定位时间点：癸，1 个事件")
		if !ok || !found || cursor.Value != "癸，1 个事件 · 0%" || label.X+label.W > axis.X+axis.W {
			t.Fatalf("last segment clipped or not selected: %q label %v, axis %v", cursor.Value, label, axis)
		}
	}
	check(t, tt.Focus("时间游标"))
	tt.Key(0, ui.KeyEnd)
	assertLast()
	tt.Key(0, ui.KeyHome)
	tt.Advance(time.Second / 4)
	slider, _ := tt.Find("时间游标")
	from := ui.Point{X: slider.X + 6, Y: slider.Center().Y}
	edge := ui.Point{X: axis.X + axis.W - 5, Y: from.Y}
	tt.PressButton(from, 0, 1)
	tt.MoveTo(edge)
	tt.Advance(time.Second)
	tt.ReleaseButton(edge, 0)
	assertLast()
}
