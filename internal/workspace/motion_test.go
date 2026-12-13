package workspace

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

func TestReverseSidebarMidSlide(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("sidebar.collapsed") })
	_, tt := launch(t, ":memory:")
	x := func() float32 { return findBox(t, tt, "写作概览").X }
	open := x()
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(35 * time.Millisecond)
	mid := x()
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(50 * time.Millisecond)
	returning := x()
	tt.Advance(200 * time.Millisecond)
	if mid >= returning || returning >= open || open != x() {
		t.Fatalf("sidebar did not reverse smoothly: %g -> %g -> %g -> %g", open, mid, returning, x())
	}
	tt.SetReduceMotion(true)
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	closed := x()
	tt.Advance(200 * time.Millisecond)
	if closed >= mid || x() != closed {
		t.Fatalf("sidebar did not collapse immediately: %g -> %g (mid %g)", closed, x(), mid)
	}
}

func TestLockOrchidAndPasswordMotion(t *testing.T) {
	w := &Workspace{}
	tt := ui.NewTester(w.unlockView, 640, 360)
	t.Cleanup(tt.Close)
	// Only the leaves reach the bottom edge, away from the clock and input.
	leaves := func() []byte {
		frame := tt.Image()
		return frame.Pix[frame.PixOffset(0, 315):]
	}
	start := leaves()
	tt.Advance(3 * time.Second)
	if bytes.Equal(start, leaves()) {
		t.Fatal("orchid stayed still")
	}
	if err := tt.Click("输入密码解锁"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("密码") {
		t.Fatal("first keystroke would be lost")
	}
	y := findBox(t, tt, "密码").Y
	tt.Advance(250 * time.Millisecond)
	mid := findBox(t, tt, "密码").Y
	tt.Advance(390 * time.Millisecond)
	end := findBox(t, tt, "密码").Y
	if !(y > mid && mid > end) {
		t.Fatalf("password field did not rise: %g -> %g -> %g", y, mid, end)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(700 * time.Millisecond)
	if tt.Focused("密码") || !tt.HasExactText("输入密码解锁") {
		t.Fatal("password prompt failed to dismiss")
	}
	tt.SetReduceMotion(true)
	tt.Frame()
	still := leaves()
	tt.Advance(3 * time.Second)
	if !bytes.Equal(still, leaves()) {
		t.Fatal("orchid moved with reduced motion")
	}
	if issues := tt.OwnedWrites(); len(issues) > 0 {
		t.Fatal(issues)
	}
}
