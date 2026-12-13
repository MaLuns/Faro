package workspace

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

func TestZenWriting(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	tt.Advance(time.Second)
	tt.Type("春")
	tab := m.current.Peek()
	before := findBox(t, tt, "正文")
	click(t, tt, "进入禅模式")
	for _, label := range []string{"编辑器资料", "写作状态栏", "返回", "章节"} {
		if box, ok := tt.Find(label); ok {
			t.Errorf("still showing %s at %v", label, box)
		}
	}
	after := findBox(t, tt, "正文")
	if after.X >= before.X || after.Y >= before.Y || after.W <= before.W || after.H <= before.H {
		t.Fatalf("editor did not expand: %v -> %v", before, after)
	}
	findBox(t, tt, "编辑器自定义")
	findBox(t, tt, "退出禅模式")
	if !tt.Focused("正文") {
		t.Fatal("focus lost")
	}
	tt.Type("风")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if w.current.Peek() != m || m.current.Peek() != tab || tab.session.Document().Text().String() != "春风" || findBox(t, tt, "正文") != before {
		t.Fatal(tt.Texts())
	}
	findBox(t, tt, "写作状态栏")
	findBox(t, tt, "返回")
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func setFocusField(t *testing.T, tt *ui.Tester, field, value string) {
	t.Helper()
	if err := tt.Focus(field); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(value)
}

func TestFocusRoomGoals(t *testing.T) {
	w, tt := outlineBook(t)
	tt.Advance(time.Second)
	tt.Type("第一章有许多文字")
	click(t, tt, "小黑屋模式")
	tt.Advance(time.Minute)
	now := w.mainContext.Now()
	if !tt.HasText(estimatedEnd(now, now.Add(25*time.Minute))) {
		t.Fatal("setup time did not refresh", tt.Texts())
	}
	click(t, tt, "目标时长")
	if !tt.HasText("请至少勾选一个目标") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "目标字数")
	setFocusField(t, tt, "目标字数输入框", "0")
	if !tt.HasText("请为勾选的目标填写正整数") {
		t.Fatal(tt.Texts())
	}
	setFocusField(t, tt, "目标字数输入框", "3")
	click(t, tt, "进入小黑屋")
	if !tt.Focused("正文") || !tt.HasText("0 / 3 字") {
		t.Fatal(tt.Texts(), tt.Focused("正文"))
	}
	tt.Type("江南")
	if !tt.HasText("2 / 3 字") {
		t.Fatal(tt.Texts())
	}
	tt.Type("春")
	tt.Advance(time.Second)
	if w.room.Peek() != nil || !tt.Focused("正文") {
		t.Fatal(tt.Texts())
	}
	findBox(t, tt, "写作状态栏")
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestRoomWordProgress(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	tt.Type("第一章")
	quickChapter(t, tt)
	tt.Type("第二章")
	click(t, tt, "笔记")
	click(t, tt, "新建笔记")
	note := findNode(m.nodes.Peek(), m.current.Peek().nodeID)
	click(t, tt, "小黑屋模式")
	click(t, tt, "目标字数")
	if !tt.HasText("字数目标需要先打开正文章节") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "取消")
	if err := m.activate(findNode(m.nodes.Peek(), m.tabs.Peek()[0].nodeID)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(t, tt, "小黑屋模式")
	click(t, tt, "目标时长")
	click(t, tt, "目标字数")
	setFocusField(t, tt, "目标字数输入框", "5")
	click(t, tt, "达到目标后自动退出")
	click(t, tt, "进入小黑屋")
	tt.Type("春江")
	tt.Key(0, ui.KeyBackspace)
	tt.SetClipboard(strings.Repeat("粘贴", 100))
	tt.Key(ui.Cmd, ui.KeyV)
	if m.current.Peek().session.WordCount() != 204 || !tt.HasText("1 / 5 字") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !tt.HasText("1 / 5 字") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, note.Title)
	tt.Type("不计入字数目标")
	if !tt.HasText("1 / 5 字") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "第2章")
	tt.Type("风吹")
	if !tt.HasText("3 / 5 字") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "第1章")
	tt.Type("又生")
	if !tt.HasText("目标已达成") || w.room.Peek() == nil {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyBackspace)
	click(t, tt, "退出小黑屋")
	if w.room.Peek() != nil || !tt.Focused("正文") {
		t.Fatal(tt.Texts())
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestRoomAllGoalsAndCloseGuards(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	click(t, tt, "进入禅模式")
	click(t, tt, "小黑屋模式")
	click(t, tt, "目标字数")
	setFocusField(t, tt, "目标字数输入框", "1")
	setFocusField(t, tt, "目标时长输入框", "1")
	click(t, tt, "允许提前退出")
	click(t, tt, "覆盖所有屏幕")
	click(t, tt, "进入小黑屋")
	r := w.room.Peek()
	if r == nil || !r.goals.coverAll || r.goals.early || !tt.HasText("预计") {
		t.Fatal(tt.Texts())
	}
	if _, ok := tt.Find("关闭第1章"); ok {
		t.Fatal("room allows closing a chapter")
	}
	for _, try := range []func(){
		func() { tt.Key(0, ui.KeyEscape) },
		func() { tt.Key(ui.Cmd, ui.KeyW) },
		func() {
			if w.allowClose(nil, m) {
				t.Fatal("window closed")
			}
		},
		func() {
			if !w.preventRoomClose() {
				t.Fatal("quit allowed")
			}
		},
		func() {
			if err := w.home(); err != nil {
				t.Fatal(err)
			}
		},
	} {
		try()
		tt.Advance(250 * time.Millisecond)
		if !tt.HasText("本次写作需达成目标后才能退出") || w.current.Peek() != m || len(m.tabs.Peek()) != 1 {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "继续写作")
	}
	tt.Type("明")
	if r.progress.Peek().words != 1 || w.room.Peek() != r {
		t.Fatal(tt.Texts())
	}
	tt.SetWindowActive(false)
	tt.Advance(40 * time.Second)
	if left := r.progress.Peek().secondsLeft; left > 20 || left <= 0 {
		t.Fatal(tt.Texts())
	}
	tt.Advance(20 * time.Second)
	tt.SetWindowActive(true)
	if w.room.Peek() != nil || !m.zen.Peek() {
		t.Fatal(tt.Texts())
	}
	findBox(t, tt, "退出禅模式")
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestRoomNavigationShortcuts(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	tab := m.current.Peek()
	other, err := library.CreateBook(w.db, library.NewBook("新书"))
	if err != nil {
		t.Fatal(err)
	}
	click(t, tt, "小黑屋模式")
	setFocusField(t, tt, "目标时长输入框", "1")
	click(t, tt, "进入小黑屋")
	r := w.room.Peek()
	for _, action := range []int{recentShortcut, settingsShortcut, helpShortcut} {
		if action == recentShortcut {
			w.dispatch(action) // System shortcut callback.
		} else {
			key := w.prefs.Peek().AppKeys[action]
			tt.Key(key.Mods, key.Key)
		}
		tt.Frame()
		if r == nil || w.room.Peek() != r || w.current.Peek() != m || m.current.Peek() != tab || w.showSettings.Peek() || !tt.Focused("正文") {
			t.Fatal(shortcuts[action].label(), tt.Texts())
		}
	}
	tt.Advance(time.Minute)
	w.dispatch(recentShortcut)
	tt.Frame()
	if w.current.Peek().book.ID != other.ID {
		t.Fatal("recent shortcut did not open the other book after the room ended")
	}
}

func TestRoomPrivacyLock(t *testing.T) {
	w, tt := outlineBook(t)
	if err := w.setPassword("", "保密密码"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "小黑屋模式")
	click(t, tt, "目标字数")
	setFocusField(t, tt, "目标字数输入框", "2")
	setFocusField(t, tt, "目标时长输入框", "1")
	click(t, tt, "进入小黑屋")
	r := w.room.Peek()
	tt.Type("春")
	w.dispatch(lockShortcut)
	tt.Advance(30 * time.Second)
	if !w.Locked() || tt.HasText("第1章") || tt.Focused("正文") || r == nil || w.room.Peek() != r {
		t.Fatal(tt.Texts())
	}
	if p := r.progress.Peek(); p.words != 1 || p.secondsLeft != 30 {
		t.Fatalf("progress while locked: %+v", p)
	}
	click(t, tt, "输入密码解锁")
	tt.Type("保密密码")
	tt.Key(0, ui.KeyEnter)
	waitForUnlockResult(t, w, tt, true)
	if w.room.Peek() != r || !tt.Focused("正文") || !tt.HasText("1 / 2 字") {
		t.Fatal(tt.Texts())
	}
	tt.Type("风")
	if r.progress.Peek().words != 2 || w.room.Peek() != r {
		t.Fatal(tt.Texts())
	}
	tt.Advance(30 * time.Second)
	if w.room.Peek() != nil || !tt.Focused("正文") || r.owner.current.Peek().session.Document().Text().String() != "春风" {
		t.Fatal(tt.Texts())
	}
}

func TestRoomDailyExitLimit(t *testing.T) {
	w, tt := outlineBook(t)
	t.Cleanup(func() { preferences.Delete("focus.exits") })
	now := w.mainContext.Now()
	for used := 0; used < dailyEarlyExits; used++ {
		click(t, tt, "小黑屋模式")
		if !tt.HasText(locales.FocusEarlyCount(dailyEarlyExits, dailyEarlyExits-used)) {
			t.Fatal("stale allowance", tt.Texts())
		}
		click(t, tt, "进入小黑屋")
		click(t, tt, "提前退出")
		tt.Key(0, ui.KeyEscape)
		if w.room.Peek() == nil || exitsToday(now).Used != used {
			t.Fatal("cancel consumed quota")
		}
		click(t, tt, "提前退出")
		click(t, tt, "确认提前退出")
		if w.room.Peek() != nil || exitsToday(now).Used != used+1 || !tt.Focused("正文") {
			t.Fatal(tt.Texts(), exitsToday(now))
		}
	}
	click(t, tt, "小黑屋模式")
	setFocusField(t, tt, "目标时长输入框", "1")
	click(t, tt, "进入小黑屋")
	click(t, tt, "提前退出")
	if !tt.HasText("今日提前退出次数已用完") || tt.HasText("确认提前退出") {
		t.Fatal(tt.Texts())
	}
	tt.Advance(time.Minute)
	if w.room.Peek() != nil || exitsToday(now).remaining() != 0 || exitsToday(now.AddDate(0, 0, 1)).remaining() != dailyEarlyExits {
		t.Fatal(tt.Texts())
	}
	findBox(t, tt, "写作状态栏")
}
