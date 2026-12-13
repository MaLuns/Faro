package editor

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/document"
)

func bounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("%s not found: %v", name, tt.Texts())
	}
	return r
}

func TestSelectionDirectionAndLinks(t *testing.T) {
	preferencesDir(t)
	session, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("人在桥边站了许久，走过那条小路。")
	session.Select(7, 12)
	tt.Frame()
	forward := bounds(t, tt, "选区格式")
	session.Select(12, 7)
	tt.Frame()
	reverse := bounds(t, tt, "选区格式")
	if math.Abs(float64(forward.X-reverse.X)) > 1 || forward.Y != reverse.Y {
		t.Fatalf("direction changed placement: %+v vs %+v", forward, reverse)
	}
	click(t, tt, "链接")
	tt.Type("example.org")
	tt.Key(0, ui.KeyEnter)
	if !tt.Focused("正文") {
		t.Fatal("lost body focus after applying link")
	}
	session.Select(8, 9)
	tt.Frame()
	click(t, tt, "链接")
	click(t, tt, "移除")
	for i := 7; i < 12; i++ {
		if session.doc.Text().AttributesAt(i).Link != "" {
			t.Fatalf("left a partial link at %d", i)
		}
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if session.doc.Text().AttributesAt(7).Link != "https://example.org" {
		t.Fatal("link not restored on undo")
	}
	click(t, tt, "链接")
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("链接地址") {
		t.Fatal("Escape did not dismiss link popup")
	}
}

func TestLiteralBackticks(t *testing.T) {
	preferencesDir(t)
	session, tt := setup(t, func(document.Draft) error { return nil })
	tt.Key(0, ui.KeyBackquote)
	tt.Type("山")
	tt.Key(0, ui.KeyBackquote)
	if got := session.doc.Text(); got.String() != "`山`" || got.AttributesAt(1).Code {
		t.Fatalf("backticks changed formatting: %q", got.String())
	}
	tt.Type("**海*")
	tt.Type("*")
	if got := session.doc.Text(); got.String() != "`山`海" || !got.AttributesAt(3).Bold() {
		t.Fatal("Markdown bold shortcut did not work")
	}
}

func TestOnlyConfiguredEditorShortcuts(t *testing.T) {
	preferencesDir(t)
	session, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("山海")
	tt.Key(ui.Cmd, ui.KeyA)
	before := session.doc.Version()
	for _, k := range []ui.KeyShortcut{
		{Mods: ui.Cmd, Key: ui.KeyE}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyE},
		{Mods: ui.Cmd | ui.Shift, Key: ui.KeyX}, {Mods: ui.Cmd, Key: ui.KeyBracketRight},
		{Mods: ui.Cmd | ui.Shift, Key: ui.Key7}, {Mods: ui.Cmd | ui.Shift, Key: ui.Key8},
		{Mods: ui.Cmd | ui.Shift, Key: ui.KeyL}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyBackslash},
		{Mods: ui.Cmd | ui.Alt, Key: ui.Key2}, {Mods: ui.Cmd, Key: ui.KeyK},
	} {
		tt.Key(k.Mods, k.Key)
		if session.doc.Version() != before || !tt.Focused("正文") {
			t.Fatalf("unbound shortcut %#v affected editor", k)
		}
	}
	for _, name := range []string{"code", "bullets", "heading1", "alignRight", "link"} {
		tt.Command(name)
		if session.doc.Version() != before || !tt.Focused("正文") {
			t.Fatalf("unexpected native command %s", name)
		}
	}
	keys := DefaultShortcuts()
	keys[bold] = ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.Key2}
	SetShortcuts(keys)
	defer SetShortcuts(DefaultShortcuts())
	tt.Key(ui.Cmd|ui.Alt, ui.Key2)
	if !tt.Checked("粗体") || session.doc.Text().ParagraphStyleAt(0).Heading != 0 {
		t.Fatal("editor binding did not take precedence over heading")
	}
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Key(0, ui.KeyRight)
	tt.Key(ui.Cmd, ui.KeyV)
	if got := session.doc.Text().String(); got != "山海山海" {
		t.Fatalf("copy, navigation or paste failed: %q", got)
	}
	tt.Command("undo")
	if got := session.doc.Text().String(); got != "山海" {
		t.Fatalf("native undo failed: %q", got)
	}
}

func TestEditingShortcutsAndSearchFocus(t *testing.T) {
	preferencesDir(t)
	_, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("山 山海 山")
	tt.Key(ui.Cmd, ui.KeyA)
	for _, i := range []int{bold, italic, underline, strike, highlight} {
		key := DefaultShortcuts()[i]
		tt.Key(key.Mods, key.Key)
		if !tt.Checked(commands[i].label()) {
			t.Fatal("inactive after shortcut", commands[i].label())
		}
	}
	keys := DefaultShortcuts()
	keys[bold] = ui.KeyShortcut{Key: ui.KeyF5}
	keys[nextResult] = ui.KeyShortcut{Key: ui.KeyF6}
	SetShortcuts(keys)
	defer SetShortcuts(DefaultShortcuts())
	tt.Key(ui.Cmd, ui.KeyB)
	if !tt.Checked("粗体") {
		t.Fatal("old binding still active")
	}
	tt.Key(0, ui.KeyF5)
	if tt.Checked("粗体") {
		t.Fatal("new binding inactive")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("山")
	click(t, tt, "全词匹配")
	if !tt.HasText("1/2") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "正则表达式")
	if !tt.HasText("1/3") {
		t.Fatal("regex still requires whole words", tt.Texts())
	}
	if info, ok := tt.AccessNamed("全词匹配"); !ok || !info.Disabled {
		t.Fatal("whole words still interactive")
	}
	click(t, tt, "替换")
	if err := tt.Focus("替换为"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused("检索正文") || !tt.HasText("1/3") {
		t.Fatal("find shortcut closed search", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("1/3") {
		t.Fatal("old binding navigated", tt.Texts())
	}
	tt.Key(0, ui.KeyF6)
	if !tt.HasText("2/3") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if !tt.Focused("正文") {
		t.Fatal("search closed without restoring focus")
	}
}

func TestHistoryBrowseAndRetry(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(session.View, 760, 540)
	defer tt.Close()
	tt.Type("秋水")
	if session.SaveIndicator() != design.Warning {
		t.Fatal("dirty indicator")
	}
	click(t, tt, "版本历史")
	if !tt.HasText("暂无历史版本") || !session.Dirty() || !tt.Focused("历史版本") {
		t.Fatal("browsing committed the draft", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("暂无历史版本") || !tt.Focused("版本历史") {
		t.Fatal("Escape did not close history")
	}
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(t, tt, "版本历史")
	if !tt.HasText("暂无历史版本") || tt.HasExactText("v1") {
		t.Fatal("first save should not show itself in history", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Focus("正文")
	tt.Type("共长天一色")
	click(t, tt, "版本历史")
	click(t, tt, "预览版本 v1")
	tt.SetWindowActive(false)
	if tt.HasText("v1") {
		t.Fatal("history remained visible on window blur")
	}
	tt.SetWindowActive(true)
	tt.Focus("正文")
	click(t, tt, "版本历史")
	if _, ok := tt.Find("版本 v1 正文"); ok {
		t.Fatal("previous preview reopened with history")
	}
	write := session.write
	session.write = func(document.Draft) error { return errors.New("disk full") }
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "应用版本 v1")
	if !tt.HasText("恢复失败") || !session.Dirty() || session.SaveIndicator() != design.Danger || session.doc.Text().String() != "秋水共长天一色" {
		t.Fatal("unsafe restore", tt.Texts())
	}
	session.write = write
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "应用版本 v1")
	if session.doc.Text().String() != "秋水" || session.SaveIndicator() != design.Success || tt.HasText("恢复失败") {
		t.Fatal(tt.Texts())
	}
}

func TestCustomPanelAndSaveDelay(t *testing.T) {
	preferencesDir(t)
	session := openSessionWithText(t, richtext.NewText("雨季来信"))
	tt := ui.NewTester(func() { editorView(session) }, 992, 760)
	defer tt.Close()
	click(t, tt, "编辑器自定义")
	tt.Advance(160 * time.Millisecond)
	panel := bounds(t, tt, "编辑器自定义设置")
	body := bounds(t, tt, "正文")
	if panel.W != 380 || panel.X != 600 || panel.Y != body.Y-16 || body.X != 0 || body.W != 992 {
		t.Fatalf("panel %v, body %v", panel, body)
	}
	if err := tt.Focus("自动保存毫秒数"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("9")
	if got := readSettings().SaveDelay; got != 800 {
		t.Fatal("persisted incomplete delay", got)
	}
	click(t, tt, "背景与辅助线")
	if got := readSettings().SaveDelay; got != 100 {
		t.Fatal("delay not clamped on blur", got)
	}
	if tt.HasText("自动保存间隔") || tt.HasText("辅助线样式") || tt.HasText("图片强度") || tt.HasText("高斯模糊") {
		t.Fatal("irrelevant options", tt.Texts())
	}
	click(t, tt, "色调画布")
	click(t, tt, "横格辅助线")
	if !tt.HasText("辅助线样式") || readSettings().Tone != "canvas" {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "重置横格辅助线")
	if tt.HasText("辅助线样式") {
		t.Fatal("guide style visible after disabling guides")
	}
	click(t, tt, "排版与输入辅助")
	if tt.HasText("自动保存间隔") {
		t.Fatal("autosave delay should only appear in Layout")
	}
	click(t, tt, "一键排版")
	if !tt.HasText("正文已经符合当前排版规则") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "关闭排版提示")
	click(t, tt, "文字与版式")
	if !tt.HasText("自动保存间隔") || readSettings().SaveDelay != 100 {
		t.Fatal("missing saved delay after returning to Layout")
	}
	click(t, tt, "全部重置")
	if readSettings() != defaults() {
		t.Fatalf("reset failed: %+v", readSettings())
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestScrollbarAtPageEdge(t *testing.T) {
	preferencesDir(t)
	o := defaults()
	o.Indent = 0
	if err := saveSettings(defaults(), o); err != nil {
		t.Fatal(err)
	}
	text := richtext.NewText(strings.Repeat("春\n", 80))
	session := openSessionWithText(t, text)
	tt := ui.NewTester(session.View, 1600, 600)
	defer tt.Close()

	check := func(width, inset float32) {
		t.Helper()
		tt.Resize(width, 600)
		tt.Frame()
		if r, visible := session.doc.CaretRect(); !visible || r.X != inset {
			t.Fatalf("text at width %g: caret %v, want inset %g", width, r, inset)
		}
		tt.MoveTo(ui.Point{X: width / 2, Y: 100})
		frame := tt.Image()
		x := int(width) - 1
		if frame.RGBAAt(x, 40) == frame.RGBAAt(x-12, 40) {
			t.Fatalf("missing scrollbar at the right edge of width %g", width)
		}
	}
	check(1600, 200)
	check(1000, 24)
	check(800, 20)
	check(1600, 200)
	tt.Drag(ui.Point{X: 1599, Y: 40}, ui.Point{X: 1599, Y: 300})
	if session.scroll.Y() == 0 {
		t.Fatal("dragging at the edge did not scroll the document")
	}
}

func TestLongSearchAndWritingStatus(t *testing.T) {
	preferencesDir(t)
	session, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("开头\n" + strings.Repeat("长城内外。\n", 250) + "结尾")
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("1,004 字") || !tt.HasText("本次 +1,004") {
		t.Fatal(tt.Texts())
	}
	session.Select(0, 0)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("结尾")
	tt.Advance(100 * time.Millisecond)
	if _, ok := session.doc.CaretRect(); !ok {
		t.Fatal("distant search result was not scrolled into view")
	}
	if a, b := session.doc.Selection(); a != 1503 || b != 1505 {
		t.Fatal(a, b)
	}
}

func TestCustomHistoryAndHeldKeys(t *testing.T) {
	preferencesDir(t)
	session, tt := setup(t, func(document.Draft) error { return nil })
	keys := DefaultShortcuts()
	keys[undo] = ui.KeyShortcut{Key: ui.KeyJ, Mods: ui.Cmd}
	keys[redo] = ui.KeyShortcut{Key: ui.KeyK, Mods: ui.Cmd}
	SetShortcuts(keys)
	defer SetShortcuts(DefaultShortcuts())
	tt.Type("落霞")
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Command("undo")
	if session.doc.Text().String() != "落霞" {
		t.Fatal("implicit undo")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Key(ui.Cmd, ui.KeyY)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Command("redo")
	if session.doc.Text().Len() != 0 {
		t.Fatal("implicit redo")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if session.doc.Text().String() != "落霞" {
		t.Fatal("rebound redo")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.KeyPress(ui.Cmd, ui.KeyB)
	tt.KeyRepeat(ui.Cmd, ui.KeyB)
	tt.KeyRelease(ui.Cmd, ui.KeyB)
	if !tt.Checked("粗体") {
		t.Fatal("repeat toggled bold")
	}
	keys[bold] = ui.KeyShortcut{}
	SetShortcuts(keys)
	tt.Key(ui.Cmd, ui.KeyB)
	if !tt.Checked("粗体") {
		t.Fatal("cleared bold binding still active")
	}
	keys[bold] = keys[italic]
	SetShortcuts(keys)
	tt.Key(ui.Cmd, ui.KeyI)
	if !tt.Checked("粗体") || tt.Checked("斜体") {
		t.Fatal("conflict must not trigger either command")
	}
}

func TestReopenChapterSelection(t *testing.T) {
	preferencesDir(t)
	active := ui.NewSignal(true)
	text := richtext.NewText(strings.Repeat("开篇正文。\n", 250) + "尾声。")
	session := openSessionWithText(t, text)
	tt := ui.NewTester(func() { ui.Show(active, session.View) }, 760, 540)
	defer tt.Close()
	if a, b := session.doc.Selection(); a != 0 || b != 0 || session.scroll.Y() != 0 {
		t.Fatal("chapter did not open at the beginning", a, b, session.scroll.Y())
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("尾声")
	active.Set(false)
	tt.Frame()
	active.Set(true)
	tt.Frame()
	if session.searchOpen.Peek() || !tt.Focused("正文") {
		t.Fatal(tt.Texts())
	}
	// The editor reports its measured size and scroll position after
	// mounting. Their observers place the bubble on the following frame.
	tt.Frame()
	r := bounds(t, tt, "选区格式")
	if r.Y < 0 || r.Y+r.H > 540 {
		t.Fatal("menu outside viewport after remount", r)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}
