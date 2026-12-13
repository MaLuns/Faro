package design

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNestedDialogBlurLifecycle(t *testing.T) {
	first, next := ui.NewSignal(false), ui.NewSignal(false)
	var root ui.Element
	tt := ui.NewTester(func() {
		root = ui.Current().Root()
		ui.Dialog(first, Modal)
		ui.Dialog(next, Modal)
	}, 680, 480)
	t.Cleanup(tt.Close)
	set := func(open *ui.Signal[bool], on bool, depth int) {
		t.Helper()
		open.Set(on)
		tt.Advance(300 * time.Millisecond)
		if got := len(modalStack[root]); got != depth {
			t.Fatalf("stack depth %d, want %d", got, depth)
		}
	}
	set(first, true, 1)
	set(next, true, 2)
	set(next, false, 1)
	set(first, false, 0)
	if _, ok := modalStack[root]; ok {
		t.Fatal("closed dialog retained its window")
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	set(first, true, 0)
}

func TestNotificationPositionAndExpiry(t *testing.T) {
	var c *ui.Context
	tt := ui.NewTester(func() {
		c = ui.Current()
		Notifications()
	}, 800, 600)
	t.Cleanup(tt.Close)
	box := func(text string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("missing %q", text)
		}
		return r
	}
	NotifySuccess(c, "已保存")
	Error(c, "写入失败")
	tt.Frame()
	success, errorBox := box("已保存"), box("写入失败")
	tt.Advance(200 * time.Millisecond)
	s, e := box("已保存"), box("写入失败")
	if success.X <= s.X || errorBox.Y >= e.Y || s.Y+s.H > e.Y {
		t.Fatalf("unexpected notification positions %v -> %v, %v -> %v", success, s, errorBox, e)
	}
	tt.Advance(3 * time.Second)
	if tt.HasExactText("已保存") || !tt.HasExactText("写入失败") {
		t.Fatal("unexpected toast expiry")
	}
	tt.Advance(2 * time.Second)
	if tt.HasExactText("写入失败") {
		t.Fatal("error remained visible")
	}
}
