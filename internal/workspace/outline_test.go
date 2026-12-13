package workspace

import (
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func outlineBook(t *testing.T) (*Workspace, *ui.Tester) {
	t.Helper()
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launchEmbedded(t, ":memory:")
	b, err := library.CreateBook(w.db, library.NewBook("纸船"))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.open(b, 0); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	return w, tt
}

func hoverOutline(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	r := findBox(t, tt, title)
	tt.MoveTo(ui.Point{X: r.X + 5, Y: r.Y + r.H/2})
	tt.Advance(250 * time.Millisecond)
}

func quickChapter(t *testing.T, tt *ui.Tester) {
	t.Helper()
	hoverOutline(t, tt, "第1卷")
	click(t, tt, "在第1卷中新建章节")
	if !tt.Focused("正文") || !tt.HasExactText("第2章") {
		t.Fatalf("new chapter not ready: %q", tt.Texts())
	}
}

func autoChapterBook(t *testing.T, threshold int) (*manuscript, *ui.Tester) {
	t.Helper()
	w, tt := outlineBook(t)
	t.Cleanup(func() { preferences.Delete("editor") })
	if err := preferences.Set("editor", map[string]any{"Formatting": map[string]int{"Threshold": threshold}}); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "新建卷")
	hoverOutline(t, tt, "第2卷")
	click(t, tt, "在第2卷中新建章节")
	return w.current.Peek(), tt
}

func TestAutoChapterOnEnter(t *testing.T) {
	m, tt := autoChapterBook(t, 32_000)
	first := m.current.Peek()
	volume := findNode(m.nodes.Peek(), first.nodeID).VolumeID
	text := strings.Repeat(strings.Repeat("山", 100)+"\n", 199) + strings.Repeat("风", 99)
	tt.Type(text)
	tt.Key(0, ui.KeyEnter)
	tt.Type("雪")
	if m.current.Peek() != first || first.session.WordCount() != 20_000 {
		t.Fatal("chapter changed before Enter at the limit")
	}
	tt.Key(0, ui.KeyEnter)
	next := m.current.Peek()
	n := findNode(m.nodes.Peek(), next.nodeID)
	if n.Title != "第2章" || n.VolumeID != volume || m.selected.Peek() != n.ID || !tt.Focused("正文") {
		t.Fatalf("new chapter not ready in the same volume: %+v, %q", n, tt.Texts())
	}
	tt.Type("天亮了")
	if got := next.session.Document().Text().String(); got != "天亮了" {
		t.Fatalf("continued typing in the wrong place: %q", got)
	}
	draft, err := document.Load(m.db, first.session.ID())
	if err != nil || first.session.Dirty() || draft.Text.String() != text+"\n雪" {
		t.Fatalf("original chapter was not saved intact: %v", err)
	}
}

func TestAutoChapterIgnoresNotes(t *testing.T) {
	m, tt := autoChapterBook(t, 2)
	click(t, tt, "笔记")
	click(t, tt, "新建笔记")
	note := m.current.Peek()
	tt.Type("线索")
	tt.Key(0, ui.KeyEnter)
	if m.current.Peek() != note || note.session.Document().Text().String() != "线索\n" {
		t.Fatal("Enter should still insert a newline in notes")
	}
}

func TestAutoChapterSaveConflict(t *testing.T) {
	m, tt := autoChapterBook(t, 2)
	first := m.current.Peek()
	before := len(m.nodes.Peek())
	tt.Type("不能丢")
	if _, err := m.db.Execute(t.Context(), "UPDATE drafts SET revision=revision+1 WHERE id=?", first.session.ID()); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	nodes, err := library.Nodes(m.db, m.book.ID)
	if err != nil || len(nodes) != before {
		t.Fatalf("save conflict changed the outline: %v, %v", nodes, err)
	}
	if m.current.Peek() != first || !first.session.Dirty() || first.session.Document().Text().String() != "不能丢" || !tt.Focused("正文") {
		t.Fatal("save conflict should keep the unsaved chapter open and focused")
	}
}

func renameOutline(t *testing.T, tt *ui.Tester, from, to string) {
	t.Helper()
	hoverOutline(t, tt, from)
	click(t, tt, "重命名"+from)
	tt.Type(to)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
}

func findBox(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%q missing in %q", label, tt.Texts())
	}
	return box
}

func TestOutlineDragAndMenu(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	quickChapter(t, tt)
	renameOutline(t, tt, "第2章", "第二章")
	click(t, tt, "第1卷") // Both volumes start with 第1章.
	click(t, tt, "新建卷")
	renameOutline(t, tt, "第2卷", "第二卷")
	if err := tt.RightClick("第二卷"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	click(t, tt, "新建章节")
	renameOutline(t, tt, "第1章", "第三章")
	click(t, tt, "第1卷")
	check := func(want ...string) {
		t.Helper()
		nodes, err := library.Nodes(m.db, m.book.ID)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, n := range nodes {
			if n.VolumeID != 0 {
				titles = append(titles, findNode(nodes, n.VolumeID).Title+"/"+n.Title)
			} else {
				titles = append(titles, n.Title)
			}
		}
		if !slices.Equal(titles, want) || !slices.Equal(nodes, m.nodes.Peek()) {
			t.Fatalf("outline=%v want=%v, UI=%q", titles, want, tt.Texts())
		}
	}
	check("第1卷", "第1卷/第1章", "第1卷/第二章", "第二卷", "第二卷/第三章")
	drag := func(from, to string, after bool) {
		t.Helper()
		a := findBox(t, tt, from).Center()
		b := findBox(t, tt, to).Center()
		if after {
			b.Y += 6
		} else {
			b.Y -= 6
		}
		tt.Drag(a, b)
		tt.Advance(250 * time.Millisecond)
	}
	drag("第二章", "第1章", false)
	check("第1卷", "第1卷/第二章", "第1卷/第1章", "第二卷", "第二卷/第三章")
	drag("第1章", "第三章", true)
	check("第1卷", "第1卷/第二章", "第二卷", "第二卷/第三章", "第二卷/第1章")
	drag("第二章", "第二卷", false)
	check("第1卷", "第二卷", "第二卷/第三章", "第二卷/第1章", "第二卷/第二章")
	click(t, tt, "第二章")
	if findNode(m.nodes.Peek(), m.current.Peek().nodeID).Title != "第二章" || m.selected.Peek() != m.current.Peek().nodeID {
		t.Fatal("selecting moved chapter did not activate it")
	}
	if err := tt.RightClick("第二章"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	click(t, tt, "移动到")
	click(t, tt, "第1卷")
	check("第1卷", "第1卷/第二章", "第二卷", "第二卷/第三章", "第二卷/第1章")
	if err := tt.RightClick("第二章"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	click(t, tt, "重命名")
	tt.Type("归舟")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
	check("第1卷", "第1卷/归舟", "第二卷", "第二卷/第三章", "第二卷/第1章")
	if !tt.HasText("关闭归舟") {
		t.Fatal("tab label did not follow rename")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("untracked %v, writes %v", tt.Untracked(), tt.OwnedWrites())
	}
}

// The outline and tabs have identical labels. Aim just inside the tab,
// immediately to the left of its close button.
func chooseTab(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	at := findBox(t, tt, "关闭"+title).Center()
	at.X -= 25
	tt.ClickAt(at)
	tt.Frame()
}

func TestTabsCloseAndReopen(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	first := m.current.Peek()
	tt.Type("我回来了。")
	quickChapter(t, tt)
	second := m.current.Peek()
	click(t, tt, "笔记")
	click(t, tt, "新建笔记")
	renameOutline(t, tt, "新笔记", "车票")
	third := m.current.Peek()
	check := func(active *tab, want ...*tab) {
		t.Helper()
		if !slices.Equal(m.tabs.Peek(), want) || m.current.Peek() != active || active != nil && (m.index.Peek() != slices.Index(want, active) || m.selected.Peek() != active.nodeID) {
			t.Fatalf("tabs=%v, active=%v, selected=%v, index=%d, UI=%q", m.tabs.Peek(), m.current.Peek(), m.selected.Peek(), m.index.Peek(), tt.Texts())
		}
	}
	chooseTab(t, tt, "第1章")
	check(first, first, second, third)
	click(t, tt, "关闭第1章")
	check(second, second, third)
	chooseTab(t, tt, "车票")
	check(third, second, third)
	click(t, tt, "关闭第2章")
	check(third, third)
	click(t, tt, "关闭车票")
	check(nil)
	click(t, tt, "章节")
	click(t, tt, "第1章")
	reopened := m.current.Peek()
	if reopened == nil || reopened == first || reopened.session.Document().Text().String() != "我回来了。" {
		t.Fatal("reopened chapter did not load saved content")
	}
	check(reopened, reopened)
}

func TestTabVeto(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	quickChapter(t, tt)
	active := m.current.Peek()
	tt.Type("不能丢")
	if _, err := m.db.Execute(t.Context(), "UPDATE drafts SET revision=revision+1"); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if m.current.Peek() != active || m.selected.Peek() != active.nodeID || m.index.Peek() != 1 || len(m.tabs.Peek()) != 2 || active.session.Document().Text().String() != "不能丢" || !active.session.Dirty() {
			t.Fatalf("lost tab after failed flush: current %v, selected %d, index %d, UI %q", m.current.Peek(), m.selected.Peek(), m.index.Peek(), tt.Texts())
		}
	}
	hoverOutline(t, tt, "第2章")
	click(t, tt, "将第2章移入回收站")
	check()
	if items, err := library.RecycleBin(m.db); err != nil || len(items) != 0 {
		t.Fatalf("failed save moved the chapter to trash: %v, %v", items, err)
	}
	click(t, tt, "关闭第2章")
	check()
	chooseTab(t, tt, "第1章")
	check()
	click(t, tt, "第1章")
	check()
}

func TestTrashOpenVolumeAndRecover(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	quickChapter(t, tt)
	tt.Type("秋风又起")
	hoverOutline(t, tt, "第1卷")
	click(t, tt, "将第1卷移入回收站")
	if len(m.tabs.Peek()) != 0 || m.current.Peek() != nil || !tt.HasText("还没有章节") {
		t.Fatalf("deleted chapters remain open: %q", tt.Texts())
	}
	click(t, tt, "返回")
	click(t, tt, "回收站")
	click(t, tt, "恢复 第1卷")
	click(t, tt, "作品")
	click(t, tt, "纸船")
	click(t, tt, "第2章")
	if !tt.HasText("秋风又起") {
		t.Fatalf("lost edited chapter: %q", tt.Texts())
	}
	click(t, tt, "打开编辑器")
	if !tt.Focused("正文") || !tt.HasText("关闭第2章") {
		t.Fatalf("recovered chapter did not open: %q", tt.Texts())
	}
	if got := w.current.Peek().current.Peek().session.Document().Text().String(); got != "秋风又起" {
		t.Fatalf("lost recovered text: %q", got)
	}
}

func TestEditorNavigationFollowsTone(t *testing.T) {
	_, tt := outlineBook(t)
	t.Cleanup(func() { preferences.Delete("editor") })
	click(t, tt, "编辑器自定义")
	click(t, tt, "背景与辅助线")
	check := func() color.RGBA {
		t.Helper()
		tabs := findBox(t, tt, "打开的正文")
		tools := findBox(t, tt, "编辑历史")
		frame := tt.Image()
		// Sample the padding clear of icons, text and the settings panel.
		body := frame.RGBAAt(int(tabs.X)+4, int(tabs.Y+tabs.H)+12)
		for _, r := range []ui.Rect{tabs, tools} {
			if got := frame.RGBAAt(int(r.X)+4, int(r.Y)+4); got != body {
				t.Fatalf("navigation at %v has background %v, editor has %v", r, got, body)
			}
		}
		return body
	}
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		click(t, tt, "色调正文")
		paper := check()
		click(t, tt, "色调画布")
		canvas := check()
		click(t, tt, "色调柔和")
		soft := check()
		if paper == canvas || paper == soft || canvas == soft {
			t.Fatalf("indistinct tones: paper %v, canvas %v, soft %v", paper, canvas, soft)
		}
	}
	click(t, tt, "关闭设置")
	click(t, tt, "关闭第1章")
	click(t, tt, "编辑器自定义")
	click(t, tt, "背景与辅助线")
	click(t, tt, "色调画布")
	canvas := check()
	click(t, tt, "全部重置")
	if check() == canvas {
		t.Fatal("reset left the empty editor in the canvas tone")
	}
}

func TestEditorEmptyTabAndEscape(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	esc := func() { tt.Key(0, ui.KeyEscape); tt.Advance(time.Second) }
	click(t, tt, "关闭第1章")
	if m.current.Peek() != nil || !tt.HasText("选择章节或笔记") || !tt.HasText("写作状态栏") {
		t.Fatal("editor chrome missing after last tab was closed")
	}
	click(t, tt, "编辑器自定义")
	if !tt.HasText("文字与版式") {
		t.Fatal("settings not available without a chapter")
	}
	esc()
	if w.current.Peek() != m || tt.HasText("文字与版式") {
		t.Fatal("escape navigated away instead of closing settings")
	}
	click(t, tt, "取名助手")
	esc()
	if w.current.Peek() != m || tt.HasText("候选名称") {
		t.Fatal("escape did not dismiss the naming dialog")
	}
	click(t, tt, "第1章")
	click(t, tt, "检索与替换")
	esc()
	if w.current.Peek() != m || tt.HasText("检索正文") {
		t.Fatal("escape did not close search")
	}
	esc()
	if w.current.Peek() != nil {
		t.Fatal("escape did not exit embedded editor")
	}
}
