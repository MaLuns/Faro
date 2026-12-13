package editor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestEditorPanelMotion(t *testing.T) {
	preferencesDir(t)
	for _, reduced := range []bool{false, true} {
		session := openSession(t)
		tt := ui.NewTester(session.View, 992, 760)
		tt.SetReduceMotion(reduced)
		session.settingsOpen.Set(true)
		tt.Frame()
		start := bounds(t, tt, "编辑器自定义设置")
		tt.Advance(65 * time.Millisecond)
		mid := bounds(t, tt, "编辑器自定义设置")
		tt.Advance(95 * time.Millisecond)
		end := bounds(t, tt, "编辑器自定义设置")
		if reduced && (start != end || mid != end) || !reduced && !(608 >= start.X && start.X > mid.X && mid.X > end.X && end.X == 600) {
			t.Fatalf("reduced=%t: inspector moved %v -> %v -> %v", reduced, start, mid, end)
		}
		tt.Key(ui.Cmd, ui.KeyF)
		if !tt.Focused("检索正文") || session.settingsOpen.Peek() || tt.Animating() == reduced {
			t.Fatalf("reduced=%t: expected focused search, animating=%t", reduced, tt.Animating())
		}
		initial := bounds(t, tt, "检索正文")
		tt.Advance(145 * time.Millisecond)
		if tt.Animating() || bounds(t, tt, "检索正文") != initial {
			t.Fatal("search should fade in place within 140ms")
		}
		tt.Key(0, ui.KeyEscape)
		if !tt.Focused("正文") || tt.Animating() {
			t.Fatal("search exit must be immediate")
		}
		tt.Close()
	}
}

func TestSavingPulseOnlyWhileSaving(t *testing.T) {
	session := openSession(t)
	tt := ui.NewTester(func() { session.SaveDot().Label("状态") }, 80, 32)
	defer tt.Close()
	width := func() float32 { return bounds(t, tt, "状态").W }
	for _, reduced := range []bool{false, true} {
		tt.SetReduceMotion(reduced)
		session.status.Set(saving)
		tt.Frame()
		minimum := width()
		tt.Advance(690 * time.Millisecond)
		peak := width()
		tt.Advance(690 * time.Millisecond)
		if reduced {
			if tt.Animating() || minimum != 6 || peak != 6 {
				t.Fatal("reduced motion should show a steady saving dot")
			}
		} else if !tt.Animating() || minimum >= 5 || peak < 5.9 || width() >= 5 {
			t.Fatalf("save pulse widths %f %f %f", minimum, peak, width())
		}
		session.status.Set(saved)
		tt.Frame()
		if tt.Animating() || width() != 6 {
			t.Fatal("save pulse still running after commit")
		}
	}
}

func TestBackgroundSettingsRetainEditor(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 992, 760)
	defer tt.Close()
	tt.Type("雨过天晴")
	session.Select(1, 3)
	body := session.body.ID()
	click(t, tt, "编辑器自定义")
	tt.Advance(160 * time.Millisecond)
	click(t, tt, "背景与辅助线")
	click(t, tt, "色调柔和")
	click(t, tt, "横格辅助线")
	click(t, tt, "关闭设置")
	if a, b := session.doc.Selection(); a != 1 || b != 3 || session.body.ID() != body || !tt.Focused("正文") {
		t.Fatal("changing background remounted the editor or disturbed selection")
	}
}

func TestSliderThumbMotion(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 992, 760)
	defer tt.Close()
	click(t, tt, "编辑器自定义")
	tt.Advance(200 * time.Millisecond)
	slider, ok := tt.AccessByRole(ui.RoleSlider, "字号")
	if !ok {
		t.Fatal("missing font size slider")
	}
	point := slider.Bounds.Center()
	tt.Press(point, 0)
	tt.Advance(160 * time.Millisecond)
	if readSettings().FontSize != 41 || tt.Animating() {
		t.Fatal("slider did not settle at midpoint", readSettings().FontSize)
	}
	tt.Release(point)
	if !tt.Animating() {
		t.Fatal("thumb did not contract")
	}
	tt.Advance(120 * time.Millisecond)
	if tt.Animating() {
		t.Fatal("thumb still contracting")
	}
}
