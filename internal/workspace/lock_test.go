package workspace

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaLuns/faro/internal/library"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

func waitForUnlockResult(t *testing.T, w *Workspace, tt *ui.Tester, success bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for w.Locked() && !tt.HasText("密码不正确") {
		if tt.HasText("正在验证") {
			t.Fatal("verification flashed a status message")
		}
		if time.Now().After(deadline) {
			t.Fatal("verification timed out")
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	tt.Advance(250 * time.Millisecond)
	if w.Locked() == success || tt.HasText("密码不正确") == success {
		t.Fatalf("unexpected result: locked=%t, error shown=%t", w.Locked(), tt.HasText("密码不正确"))
	}
}

func TestLockAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	path := filepath.Join(dir, "library.db")
	t.Run("lock during edit", func(t *testing.T) {
		w, tt := launchEmbedded(t, path)
		b, err := library.CreateBook(w.db, library.NewBook("秘密"))
		if err != nil {
			t.Fatal(err)
		}
		click(t, tt, "设置")
		click(t, tt, "启用应用锁")
		if !tt.Focused("设置密码") {
			t.Fatal(tt.Texts())
		}
		tt.Type("正确的密码")
		click(t, tt, "启用")
		click(t, tt, "关闭设置")
		if err := w.open(b, 0); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Type("未保存正文")
		w.dispatch(lockShortcut) // System shortcut callback.
		tt.Advance(time.Second)
		if !w.Locked() || tt.HasText("秘密") || tt.HasText("第1章") || tt.Focused("正文") || w.current.Peek().current.Peek().session.Dirty() {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "输入密码解锁")
		tt.Type("wrong")
		tt.Key(0, ui.KeyEnter)
		tt.Key(0, ui.KeyEnter)
		waitForUnlockResult(t, w, tt, false)
		if !tt.Focused("密码") {
			t.Fatal(tt.Texts())
		}
		tt.Type("前正确的密码")
		tt.Advance(300 * time.Millisecond)
		if !w.Locked() || tt.HasText("密码不正确") {
			t.Fatal("did not leave time for trailing padding or clear the previous error")
		}
		tt.Type("后")
		tt.Advance(time.Second)
		waitForUnlockResult(t, w, tt, true)
		if !tt.Focused("正文") || w.current.Peek().current.Peek().session.Document().Text().String() != "未保存正文" {
			t.Fatal(tt.Texts())
		}
	})
	t.Run("startup unlocks after typing stops without Enter", func(t *testing.T) {
		w, tt := launch(t, path)
		if !w.Locked() || tt.HasText("秘密") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "输入密码解锁")
		for _, r := range "正确的密码" {
			tt.Type(string(r))
			tt.Advance(150 * time.Millisecond)
			if !w.Locked() || tt.HasText("密码不正确") {
				t.Fatal("unexpected unlock or error while typing")
			}
		}
		tt.Advance(500 * time.Millisecond)
		waitForUnlockResult(t, w, tt, true)
		click(t, tt, "设置")
		click(t, tt, "启用应用锁")
		tt.Type("正确的密码")
		click(t, tt, "确认关闭")
		click(t, tt, "关闭设置")
		if w.lockEnabled.Peek() {
			t.Fatal(tt.Texts())
		}
	})
	t.Run("disabled", func(t *testing.T) {
		w, tt := launch(t, path)
		if w.Locked() {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "作品")
		if !tt.HasText("秘密") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestDisableLockRequiresCurrentPassword(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	if err := w.setPassword("", "正确的密码"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "设置")
	click(t, tt, "启用应用锁")
	if !w.lockEnabled.Peek() || !tt.HasExactText("关闭应用锁") || !tt.Focused("当前密码") || tt.HasExactText("新密码") {
		t.Fatal(tt.Texts())
	}
	tt.Type("前正确的密码后")
	click(t, tt, "确认关闭")
	if !w.lockEnabled.Peek() || !tt.HasExactText("密码不正确") {
		t.Fatal("accepted a padded password when disabling the lock")
	}
	click(t, tt, "取消")
	if toggle, ok := tt.AccessByRole(ui.RoleSwitch, "启用应用锁"); !ok || !toggle.Checked || !tt.HasExactText("立即锁定") {
		t.Fatal("cancel did not keep the lock enabled")
	}
	click(t, tt, "启用应用锁")
	tt.Type("正确的密码")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	if !w.lockEnabled.Peek() || tt.HasExactText("关闭应用锁") {
		t.Fatal("Escape did not cancel the confirmation")
	}
	if err := w.loadLock(); err != nil {
		t.Fatal(err)
	}
	if !w.lockEnabled.Peek() || !w.Locked() {
		t.Fatal("dismissing the confirmation disabled the lock on disk")
	}
}

func TestLockTracksLatestInput(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	if err := w.setPassword("", "4567"); err != nil {
		t.Fatal(err)
	}
	w.lock()
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEnter)
	tt.Type("4567")
	tt.Advance(610 * time.Millisecond)
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(time.Second)
	tt.Type("7")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if !w.Locked() || tt.HasText("密码不正确") || !tt.HasExactText("输入密码解锁") {
		t.Fatal("a superseded check changed the lock screen")
	}
	tt.Key(0, ui.KeyEnter)
	// The final digit of the password would be character 21.
	tt.Type(strings.Repeat("0", 17) + "4567")
	tt.Advance(time.Second)
	waitForUnlockResult(t, w, tt, false)
	tt.Type(strings.Repeat("0", 16) + "4567")
	tt.Advance(time.Second)
	waitForUnlockResult(t, w, tt, true)
}

func TestSettingsAndThemes(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("workspace") })
	w, tt := launch(t, ":memory:")
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Advance(time.Second)
	click(t, tt, "外观")
	click(t, tt, "深色")
	click(t, tt, "主题")
	click(t, tt, "Absolutely")
	if p := w.prefs.Peek(); p.ColorMode != "dark" || p.DarkTheme != 3 || readConfig() != p {
		t.Fatal(p)
	}
	click(t, tt, "跟随系统")
	click(t, tt, "快捷键")
	click(t, tt, "打开设置快捷键")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Advance(time.Second)
	if w.prefs.Peek().AppKeys[settingsShortcut].Key != ui.KeyK {
		t.Fatal(w.prefs.Peek())
	}
	click(t, tt, "关闭设置")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Advance(time.Second)
	if !w.showSettings.Peek() {
		t.Fatal(tt.Texts())
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestPasswordChangesKeepDisabledLock(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	if err := w.setPassword("", "三个字"); err == nil || w.lockEnabled.Peek() {
		t.Fatal("short password accepted")
	}
	long := strings.Repeat("海", 19) + "岸"
	if err := w.setPassword("", long); err != nil {
		t.Fatal(err)
	}
	if err := w.verify(strings.Repeat("海", 20)); err == nil {
		t.Fatal("password was truncated")
	}
	if w.setPassword(long, long+"外") == nil {
		t.Fatal("accepted more than 20 characters")
	}
	click(t, tt, "设置")
	click(t, tt, "启用应用锁")
	tt.Type(long)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
	if w.lockEnabled.Peek() {
		t.Fatal("lock was not disabled")
	}
	click(t, tt, "修改密码")
	tt.Type(long)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("新密码") {
		t.Fatal("Tab did not move from the current to the new password")
	}
	tt.Type("新的密码")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
	if w.setPassword("前新的密码后", "其他密码") == nil {
		t.Fatal("padding must not be accepted when changing the password")
	}
	if err := w.loadLock(); err != nil {
		t.Fatal(err)
	}
	if w.lockEnabled.Peek() || w.Locked() || w.verify("新的密码") != nil || w.verify(long) == nil {
		t.Fatal("changing a disabled lock changed its state or retained the old password")
	}
}

func TestSettingsApplyImmediatelyAcrossTabs(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("workspace") })
	w, tt := launch(t, ":memory:")
	want := w.prefs.Peek()
	assertSaved := func() {
		t.Helper()
		if !w.showSettings.Peek() || tt.HasExactText("保存") || tt.HasExactText("取消") {
			t.Fatalf("expected settings without a footer: %q", tt.Texts())
		}
		if w.prefs.Peek() != want || readConfig() != want || w.mainContext.Zoom() != float32(want.FontSize)/15 {
			t.Fatalf("settings not applied and saved: tray=%t newWindow=%t fontSize=%d", want.Tray, want.NewWindow, want.FontSize)
		}
	}
	click(t, tt, "设置")
	click(t, tt, "显示托盘图标")
	want.Tray = false
	assertSaved()
	click(t, tt, "编辑器打开模式")
	click(t, tt, "当前窗体打开")
	want.NewWindow = false
	assertSaved()
	click(t, tt, "外观")
	tt.Scroll(findBox(t, tt, "前景").Center(), 0, 1000)
	tt.Advance(250 * time.Millisecond)
	click(t, tt, "Increase")
	want.FontSize = 16
	assertSaved()
	click(t, tt, "通用设置")
	assertSaved()
	click(t, tt, "关闭设置")
	click(t, tt, "设置")
	if tray, ok := tt.AccessByRole(ui.RoleSwitch, "显示托盘图标"); !ok || tray.Checked || !tt.HasExactText("当前窗体打开") {
		t.Fatalf("general settings reset on reopen: %q", tt.Texts())
	}
	click(t, tt, "外观")
	assertSaved()
	if size, ok := tt.AccessByRole(ui.RoleTextField, "界面字号"); !ok || size.Value != "16" {
		t.Fatalf("font size reset on reopen: %q", size.Value)
	}
}
