package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func launch(t *testing.T, path string) (*Workspace, *ui.Tester) {
	t.Helper()
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	w, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	w.globals = testRegistry{keys: map[string]bool{}}
	w.syncGlobals(false)
	tt := ui.NewTester(w.View, 1200, 800)
	t.Cleanup(tt.Close)
	return w, tt
}

func launchEmbedded(t *testing.T, path string) (*Workspace, *ui.Tester) {
	t.Helper()
	w, tt := launch(t, path)
	p := w.prefs.Peek()
	p.NewWindow = false
	w.prefs.Set(p)
	return w, tt
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v, UI %q", label, err, tt.Texts())
	}
	tt.Advance(250 * time.Millisecond)
}

func TestWritingAcrossBooks(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	path := filepath.Join(dir, "books.db")
	t.Run("write", func(t *testing.T) {
		w, tt := launchEmbedded(t, path)
		press := func(name string) { t.Helper(); click(t, tt, name) }
		create := func(name string) {
			t.Helper()
			press("新建作品")
			tt.Type(name)
			press("创建并打开")
			if !tt.Focused("正文") || !tt.HasText(name) {
				t.Fatalf("editor not ready: %q", tt.Texts())
			}
		}
		press("作品")
		create("月光")
		tt.Type("小林看见了白鹿。")
		m := w.current.Peek()
		first := m.current.Peek()
		quickChapter(t, tt)
		tt.Type("雪落长安。")
		second := m.current.Peek()
		if first == second || !second.session.Dirty() {
			t.Fatalf("expected two sessions: %q", tt.Texts())
		}
		press("第1章")
		if m.current.Peek() != first || len(m.tabs.Peek()) != 2 {
			t.Fatal("opening an existing chapter did not reuse session")
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if first.session.Document().Text().Len() != 0 || second.session.Document().Text().String() != "雪落长安。" {
			t.Fatal("undo crossed sessions")
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
		tt.Key(ui.Cmd|ui.Alt, ui.KeyF)
		tt.Advance(250 * time.Millisecond)
		tt.Type("长安")
		press("搜索")
		press("第2章 雪落长安。")
		if a, b := second.session.Document().Selection(); a != 2 || b != 4 || m.current.Peek() != second {
			t.Fatalf("search selection %d %d", a, b)
		}
		press("返回")
		if !tt.HasText("作品详情 · 月光") || !tt.HasText("小林看见了白鹿。") {
			t.Fatalf("detail out of date after writing: %q", tt.Texts())
		}
		press("返回")
		create("远山")
		tt.Type("另一部作品。")
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
			t.Fatalf("untracked=%v writes=%v", tt.Untracked(), tt.OwnedWrites())
		}
	})
	t.Run("reopen", func(t *testing.T) {
		w, tt := launchEmbedded(t, path)
		press := func(name string) { t.Helper(); click(t, tt, name) }
		press("作品")
		press("月光")
		press("继续写作")
		m := w.current.Peek()
		if got := m.current.Peek().session.Document().Text().String(); got != "小林看见了白鹿。" {
			t.Fatalf("opening a book must start at its first chapter, got %q", got)
		}
		press("第2章")
		if got := m.current.Peek().session.Document().Text().String(); got != "雪落长安。" {
			t.Fatal(got)
		}
		n := m.nodes.Peek()[1]
		draft, err := document.Load(w.db, n.DraftID)
		if err != nil || draft.Text.String() != "小林看见了白鹿。" {
			t.Fatalf("first chapter changed: %q %v", draft.Text.String(), err)
		}
		press("返回")
		press("返回")
		press("远山")
		press("打开编辑器")
		if got := w.current.Peek().current.Peek().session.Document().Text().String(); got != "另一部作品。" {
			t.Fatal(got)
		}
	})
}

func TestConflictBlocksNavigation(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	w, tt := launchEmbedded(t, filepath.Join(dir, "test.db"))
	b, err := library.CreateBook(w.db, library.NewBook("故乡"))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.open(b, 0); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	m := w.current.Peek()
	tab := m.current.Peek()
	note, err := library.AddNode(w.db, library.Node{BookID: b.ID, Kind: "note", Title: "笔记"})
	if err != nil {
		t.Fatal(err)
	}
	if err = m.reload(); err != nil {
		t.Fatal(err)
	}
	tt.Type("保留正文")
	if _, err = w.db.Execute(t.Context(), "UPDATE drafts SET revision = revision+1"); err != nil {
		t.Fatal(err)
	}
	if m.activate(note) == nil || m.current.Peek() != tab || m.closeTab(0) == nil || w.home() == nil || w.current.Peek() != m {
		t.Fatal("navigation passed a failed save")
	}
	if tab.session.Document().Text().String() != "保留正文" {
		t.Fatal("lost unsaved text")
	}
}

func TestSearchFromAnotherPanel(t *testing.T) {
	w, tt := outlineBook(t)
	m := w.current.Peek()
	tt.Type("灯火阑珊")
	for _, panel := range []string{"角色", "标记"} {
		click(t, tt, panel)
		tt.Key(ui.Cmd|ui.Alt, ui.KeyF)
		tt.Advance(250 * time.Millisecond)
		if !tt.Focused("全书关键词") {
			t.Fatalf("search not focused after %s", panel)
		}
		tt.Type("灯火")
		click(t, tt, "搜索")
		click(t, tt, "第1章 灯火阑珊")
		d := m.current.Peek().session.Document()
		if a, b := d.Selection(); a != 0 || b != 2 || d.Text().String() != "灯火阑珊" || !tt.Focused("正文") {
			t.Fatalf("%s -> %q at %d:%d, %v", panel, d.Text().String(), a, b, tt.Texts())
		}
	}
}

func TestUnavailablePreferencesDoNotBlockWriting(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	if err := os.Mkdir(filepath.Join(dir, "preferences.json"), 0700); err != nil {
		t.Fatal(err)
	}
	w, tt := launchEmbedded(t, filepath.Join(dir, "books.db"))
	click(t, tt, "作品")
	click(t, tt, "新建作品")
	tt.Type("江南")
	click(t, tt, "创建并打开")
	if !tt.Focused("正文") {
		t.Fatal(tt.Texts())
	}
	tt.Type("枕水人家")
	click(t, tt, "返回")
	click(t, tt, "继续写作")
	if got := w.current.Peek().current.Peek().session.Document().Text().String(); got != "枕水人家" {
		t.Fatal(got)
	}
}

func TestSettingsRevertFailedChanges(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	if err := os.Mkdir(filepath.Join(dir, "preferences.json"), 0700); err != nil {
		t.Fatal(err)
	}
	w, tt := launch(t, ":memory:")
	initial := w.prefs.Peek()
	click(t, tt, "设置")
	click(t, tt, "显示托盘图标")
	if tray, ok := tt.AccessByRole(ui.RoleSwitch, "显示托盘图标"); !ok || tray.Checked != initial.Tray {
		t.Fatal("failed to restore tray switch")
	}
	click(t, tt, "编辑器打开模式")
	click(t, tt, "当前窗体打开")
	if !tt.HasExactText("新窗口打开") {
		t.Fatal("failed to restore editor mode")
	}
	click(t, tt, "外观")
	accent := w.mainContext.Theme().Accent
	click(t, tt, "主题")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
	if w.mainContext.Theme().Accent != accent || w.prefs.Peek() != initial {
		t.Fatal("failed theme change remained active")
	}
	click(t, tt, "主题")
	if !tt.Focused("Faro") {
		t.Fatal("failed theme change remained selected")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	click(t, tt, "强调色")
	click(t, tt, "红色")
	if w.mainContext.Theme().Accent != accent || len(w.themeColors.Peek()) != 0 || len(readThemeColors().Peek()) != 0 {
		t.Fatal("failed color change persisted")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	tt.Scroll(findBox(t, tt, "前景").Center(), 0, 1000)
	tt.Advance(250 * time.Millisecond)
	click(t, tt, "Increase")
	if size, ok := tt.AccessByRole(ui.RoleTextField, "界面字号"); !ok || size.Value != "15" || w.prefs.Peek() != initial || readConfig() != initial || w.mainContext.Zoom() != 1 {
		t.Fatal("failed changes remained active", size.Value, w.prefs.Peek().FontSize, w.mainContext.Zoom(), tt.OwnedWrites(), tt.Untracked())
	}
	click(t, tt, "高级")
	tt.Advance(time.Second)
	click(t, tt, "界面字体")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
	if field, ok := tt.AccessByRole(ui.RoleComboBox, "界面字体"); !ok || field.Value != "默认字体" {
		t.Fatal("failed font change remained visible", field.Value)
	}
	click(t, tt, "界面字重")
	click(t, tt, "中等")
	if !tt.HasExactText("常规") || w.prefs.Peek() != initial || readConfig() != initial {
		t.Fatal("advanced settings did not roll back on error")
	}
}

func TestSidebarNavigation(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	path := filepath.Join(dir, "books.db")
	t.Run("collapse", func(t *testing.T) {
		_, tt := launch(t, path)
		for _, page := range []string{"统计", "作品", "回收站"} {
			if page != "统计" {
				click(t, tt, page)
			}
			if !tt.Checked(page) {
				t.Fatalf("%s is not active: %q", page, tt.Texts())
			}
			click(t, tt, "收起侧栏")
			if tt.HasExactText("设置") || !tt.HasExactText("展开侧栏") {
				t.Fatalf("sidebar did not collapse on %s: %q", page, tt.Texts())
			}
			click(t, tt, "展开侧栏")
			if !tt.Checked(page) {
				t.Fatalf("lost selection: %q", tt.Texts())
			}
		}
		click(t, tt, "收起侧栏")
	})
	t.Run("reopen", func(t *testing.T) {
		_, tt := launch(t, path)
		click(t, tt, "展开侧栏")
		if !tt.Checked("统计") {
			t.Fatalf("missing dashboard after relaunch: %q", tt.Texts())
		}
	})
}

func TestSidebarKeepsDashboardPeriod(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	_, tt := launch(t, ":memory:")
	click(t, tt, "统计周期")
	click(t, tt, "近 3 个月")
	click(t, tt, "收起侧栏")
	click(t, tt, "展开侧栏")
	if !tt.HasExactText("近 3 个月") {
		t.Fatalf("sidebar toggle reset dashboard period: %q", tt.Texts())
	}
}

func TestRecentBook(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launchEmbedded(t, ":memory:")
	w.dispatch(recentShortcut)
	if w.page.Peek() != 1 {
		t.Fatal("empty library did not open shelf")
	}
	add := func(title string) library.Book {
		b, err := library.CreateBook(w.db, library.NewBook(title))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := add("旧书")
	second := add("新书")
	if err := w.open(first, 0); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := w.recent(); err != nil || w.current.Peek().book.ID != second.ID {
		t.Fatal("opening a book without writing changed recency", err)
	}
	if err := w.open(first, 0); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("最新内容")
	m := w.current.Peek()
	if err := w.recent(); err != nil || w.current.Peek() != m || m.current.Peek().session.Dirty() {
		t.Fatal("recent book ignored unsaved text or reopened its session", err)
	}
	if err := w.home(); err != nil {
		t.Fatal(err)
	}
	if err := w.recent(); err != nil || w.current.Peek().book.ID != first.ID {
		t.Fatal("recent book order lost", err)
	}
}

func TestEditorSidebarSegments(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launchEmbedded(t, ":memory:")
	book, err := library.CreateBook(w.db, library.NewBook("月色"))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.open(book, 0); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	m := w.current.Peek()
	current := m.current.Peek()
	for _, width := range []int{1200, 1400} {
		tt.Resize(float32(width), 800)
		tt.Frame()
		for i, label := range []string{"章节", "笔记", "角色", "标记"} {
			click(t, tt, label)
			if m.sidebar.Peek() != i || !tt.Checked(label) || m.current.Peek() != current {
				t.Fatal(width, label, m.sidebar.Peek())
			}
		}
	}
}
