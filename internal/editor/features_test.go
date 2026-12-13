package editor

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/internal/studio"
)

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func TestFindReplace(t *testing.T) {
	session, tt := setup(t, func(d document.Draft) error { return nil })
	tt.Type("🌱林晨走了。")
	tt.Key(0, ui.KeyEnter)
	tt.Type("林晨回头。")
	session.Select(1, 3)
	tt.Frame()
	click(t, tt, "粗体")
	initial := session.doc.Text()
	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused("检索正文") {
		t.Fatalf("find did not take focus: %v", tt.Texts())
	}
	tt.Type("林晨")
	if !tt.HasText("1/2") {
		t.Fatalf("initial match: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if a, b := session.doc.Selection(); a != 7 || b != 9 {
		t.Fatalf("second match = [%d, %d]", a, b)
	}
	click(t, tt, "上一处")
	if a, b := session.doc.Selection(); a != 1 || b != 3 {
		t.Fatalf("first match = [%d, %d]", a, b)
	}
	click(t, tt, "替换")
	if err := tt.Focus("替换为"); err != nil {
		t.Fatal(err)
	}
	tt.Type("小青")
	click(t, tt, "全部替换")
	if session.doc.Text().String() != "🌱小青走了。\n小青回头。" || !session.doc.Text().AttributesAt(1).Bold() {
		t.Fatal("replace lost text or formatting")
	}
	click(t, tt, "关闭检索")
	tt.Key(ui.Cmd, ui.KeyZ)
	if !session.doc.Text().Equal(initial) {
		t.Fatalf("undo did not restore formatting, paragraph ids and text: %q", session.doc.Text().String())
	}
	if issues := tt.Untracked(); len(issues) != 0 {
		t.Errorf("untracked reads: %v", issues)
	}
}

func openSession(t *testing.T) *Session {
	t.Helper()
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := studio.Init(db); err != nil {
		t.Fatal(err)
	}
	book, err := library.CreateBook(db, library.NewBook("山海记"))
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := library.Nodes(db, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	session, err := Open(db, book.ID, nodes[1].DraftID)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func reopenSession(t *testing.T, s *Session) *Session {
	t.Helper()
	reopened, err := Open(s.db, s.bookID, s.id)
	if err != nil {
		t.Fatal(err)
	}
	return reopened
}

func openSessionWithText(t *testing.T, text richtext.Text) *Session {
	t.Helper()
	session := openSession(t)
	session.doc.SetText(text)
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	return reopenSession(t, session)
}

func TestNoteShowsItsBooksActivity(t *testing.T) {
	chapter := openSessionWithText(t, richtext.NewText("春风"))
	note, err := library.AddNode(chapter.db, library.Node{BookID: chapter.bookID, Kind: "note", Title: "资料"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := Open(chapter.db, note.BookID, note.DraftID)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(session.View, 1280, 600)
	defer tt.Close()
	tt.Type("故事背景")
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("本次 +4") || !tt.HasText("今日 2") {
		t.Fatalf("expected note edits and the book's chapter total, got %v", tt.Texts())
	}
}

func TestHistoryRestore(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	db := session.db
	tt := ui.NewTester(session.View, 760, 540)
	defer tt.Close()
	tt.Type("春风")
	session.doc.SetHeading(1)
	tt.Key(0, ui.KeyEnter)
	tt.Type("十里")
	session.Select(3, 4)
	session.doc.ToggleBold()
	session.Select(5, 5)
	first := session.Document().Text()
	if !session.Dirty() || first.ParagraphStyleAt(0).Heading != 1 || !first.AttributesAt(3).Bold() || first.AttributesAt(4).Bold() {
		t.Fatal("expected a heading and a partially bold paragraph")
	}
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	tt.Type("外")
	latest := session.Document().Text()
	click(t, tt, "版本历史")
	if !tt.HasText("v1") {
		t.Fatalf("versions: %v", tt.Texts())
	}
	checkReadOnly := func(label, want string) {
		t.Helper()
		field, ok := tt.AccessByRole(ui.RoleTextField, label)
		if !ok || field.Offscreen || !field.ReadOnly || field.Value != want {
			t.Fatalf("%s: expected read-only %q, got %+v", label, want, field)
		}
		tt.ClickAt(field.Bounds.Center())
		tt.Type("不可写入")
		if field, ok := tt.AccessByRole(ui.RoleTextField, label); !ok || !field.Focused || field.Value != want {
			t.Fatalf("read-only field %q lost focus or changed after typing: %+v", label, field)
		}
	}
	checkFormatting := func(want int) {
		t.Helper()
		headings, bold := 0, 0
		for _, field := range tt.Access().Nodes {
			if field.Role != ui.RoleTextField || field.Label == "正文" {
				continue
			}
			for _, run := range field.TextRuns {
				text := string([]rune(field.Value)[run.Start:run.End])
				if text == "春风" && run.Heading == 1 {
					headings++
				}
				if text == "十" && run.Weight == 700 {
					bold++
				}
			}
		}
		if headings != want || bold != want {
			t.Fatalf("expected %d formatted copies, got %d headings and %d bold spans", want, headings, bold)
		}
	}
	click(t, tt, "预览版本 v1")
	if !tt.HasExactText("预览 v1") || !session.Dirty() || session.Revision() != 1 || !session.Document().Text().Equal(latest) {
		t.Fatal("preview changed the draft or did not open", tt.Texts())
	}
	checkReadOnly("版本 v1 正文", first.String())
	checkFormatting(1)
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "对比版本 v1")
	checkReadOnly("十里外", "十里外")
	checkReadOnly("十里", "十里")
	checkFormatting(2)
	if !session.Dirty() || session.Revision() != 1 || !session.Document().Text().Equal(latest) {
		t.Fatal("comparison changed the draft")
	}
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "应用版本 v1")
	if session.Dirty() || !session.Document().Text().Equal(first) || session.Revision() != 3 {
		t.Fatalf("incorrect restored version %d: %q", session.Revision(), session.Document().Text().String())
	}
	got, err := document.Load(db, session.id)
	if err != nil || !got.Text.Equal(first) {
		t.Fatalf("reopened history: %v %v", got, err)
	}
	prev, err := document.LoadVersion(db, session.id, 2)
	if err != nil || !prev.Text.Equal(latest) {
		t.Fatalf("lost pre-restore text: %v %v", prev, err)
	}
	history, err := document.History(db, session.id)
	if err != nil || len(history) != 3 || history[0].Summary() != "恢复版本 1" {
		t.Fatalf("restore history: %v, %v", history, err)
	}
	if issues := tt.Untracked(); len(issues) != 0 {
		t.Errorf("untracked reads: %v", issues)
	}
}

func TestHistoryDiffFormattingOnly(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	const text = "北风正紧。"
	session.doc.SetText(richtext.NewText(text))
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	session.doc.SetSelection(0, 2)
	session.doc.ToggleItalic()
	session.doc.SetSelection(0, 0)
	current := session.doc.Text()
	tt := ui.NewTester(session.View, 1200, 800)
	defer tt.Close()
	click(t, tt, "版本历史")
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "对比版本 v1")
	if !tt.HasExactText("仅排版不同") || tt.HasExactText("文字相同") || tt.HasExactText("−0") || tt.HasExactText("+0") {
		t.Fatal("incorrect formatting-only comparison header", tt.Texts())
	}
	var italic []bool
	for _, field := range tt.Access().Nodes {
		if field.Role == ui.RoleTextField && field.Label != "正文" && field.Value == text {
			italic = append(italic, len(field.TextRuns) > 0 && field.TextRuns[0].Italic && field.TextRuns[0].End == 2)
		}
	}
	if len(italic) != 2 || !italic[0] || italic[1] {
		t.Fatalf("expected italic only on the current side, got %v", italic)
	}
	if !session.Dirty() || session.Revision() != 1 || !session.doc.Text().Equal(current) {
		t.Fatal("comparing formatting changed the draft")
	}
}

func TestHistoryDiffAlignsInsertedParagraph(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	session.doc.SetText(richtext.NewText("桥头。\n灯亮了。\n渡船靠岸。"))
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	current := richtext.NewText("桥头。\n渡船靠岸。")
	session.doc.SetText(current)
	tt := ui.NewTester(session.View, 1200, 800)
	defer tt.Close()
	click(t, tt, "版本历史")
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "对比版本 v1")
	inserted, ok := tt.AccessByRole(ui.RoleInsertion, "灯亮了。")
	if !ok || inserted.Offscreen {
		t.Fatal("missing inserted paragraph", tt.Texts())
	}
	var ends []ui.Rect
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleTextField && node.ReadOnly && node.Value == "渡船靠岸。" && !node.Offscreen {
			ends = append(ends, node.Bounds)
		}
	}
	if len(ends) != 2 || ends[0].Y != ends[1].Y || ends[0].Y <= inserted.Bounds.Y || ends[0].X >= inserted.Bounds.X {
		t.Fatalf("unchanged paragraphs should line up below the insertion on the right: %v, %v", ends, inserted.Bounds)
	}
	if !session.Dirty() || session.Revision() != 1 || session.doc.Text().String() != current.String() {
		t.Fatal("comparing an inserted paragraph committed or changed the draft")
	}
}

func editorView(session *Session) {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		PageBackground(s.Of(s.Position(s.Absolute), s.Insets(0)))
		ui.Row().Children(func() {
			ui.Spacer()
			Toolbar(session, nil, func() {})
		})
		session.View()
	})
}

func preferencesDir(t *testing.T) {
	t.Helper()
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() {
		if err := preferences.Delete("editor"); err != nil {
			t.Error(err)
		}
		mygo.App.SetPath(mygo.PathUserData, "")
	})
}

func TestSettings(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 780, 740)
	defer tt.Close()
	tt.Type("正文")
	click(t, tt, "编辑器自定义")
	click(t, tt, "正文加粗")
	if !readSettings().Bold {
		t.Fatal("formatting setting was not persisted")
	}
	click(t, tt, "背景")
	click(t, tt, "横格辅助线")
	click(t, tt, "排版")
	click(t, tt, "中英文间留空")
	if got := readSettings(); !got.Bold || !got.Guides || !got.Formatting.SpaceLatin {
		t.Fatalf("saved settings: %+v", got)
	}
	click(t, tt, "关闭设置")
	if !tt.Focused("正文") || session.doc.Text().String() != "正文" {
		t.Fatalf("lost focus or contents: %v", tt.Texts())
	}
	tt.Type("T1")
	click(t, tt, "一键排版")
	if got := session.doc.Text().String(); got != "正文 T1" {
		t.Fatalf("missing space: %q", got)
	}
	click(t, tt, "撤销")
	if got := session.doc.Text().String(); got != "正文T1" {
		t.Fatalf("bad undo: %q", got)
	}
	click(t, tt, "编辑器自定义")
	click(t, tt, "全部重置")
	if readSettings() != defaults() {
		t.Fatal("reset did not restore defaults")
	}
	if issues := tt.Untracked(); len(issues) != 0 {
		t.Errorf("untracked reads: %v", issues)
	}
}

func TestEditorLocaleSwitch(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 780, 740)
	defer tt.Close()
	defer tt.SetLocale("")
	tt.Type("Morning")
	tt.SetLocale("en")
	if !tt.Focused("Document text") || !tt.HasExactText("1 word") || !tt.HasExactText("Unsaved") {
		t.Fatalf("editor did not switch to English: %v", tt.Texts())
	}
	tt.Type(" light")
	click(t, tt, "Find and Replace")
	tt.Type("light")
	tt.SetLocale("zh-Hans")
	if !tt.Focused("检索正文") || !tt.HasExactText("1/1") || !tt.HasExactText("2 字") {
		t.Fatalf("search did not survive the language change: %v", tt.Texts())
	}
	if session.doc.Text().String() != "Morning light" || !session.Dirty() {
		t.Fatal("language change altered the draft")
	}
	click(t, tt, "关闭检索")
	click(t, tt, "编辑器自定义")
	click(t, tt, "背景")
	click(t, tt, "横格辅助线")
	tt.SetLocale("en")
	click(t, tt, "Guide style")
	click(t, tt, "Dotted")
	tt.SetLocale("zh-Hans")
	if !tt.HasExactText("点线") || readSettings().GuideStyle != "dotted" {
		t.Fatalf("guide choice depends on the display language: %v", tt.Texts())
	}
}

func TestShortcuts(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 780, 740)
	defer tt.Close()
	defer SetShortcuts(DefaultShortcuts())
	keys := DefaultShortcuts()
	keys[searchDocument] = ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}
	SetShortcuts(keys)
	if err := tt.Focus("正文"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	if tt.Focused("检索正文") {
		t.Fatal("old shortcut still active")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	if !tt.Focused("检索正文") {
		t.Fatalf("new shortcut inactive: %v", tt.Texts())
	}
	if issues := tt.Untracked(); len(issues) != 0 {
		t.Errorf("untracked reads: %v", issues)
	}
}
