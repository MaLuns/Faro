package books

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/internal/studio"
)

func setup(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := database.Open(":memory:")
	check(t, err)
	t.Cleanup(func() { check(t, db.Close()) })
	check(t, studio.Init(db))
	return db
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v, %q", label, err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
}

func expect(t *testing.T, tt *ui.Tester, labels ...string) {
	t.Helper()
	for _, s := range labels {
		if !tt.HasText(s) {
			t.Fatalf("missing %q in %q", s, tt.Texts())
		}
	}
	if issues := tt.Untracked(); len(issues) > 0 {
		t.Errorf("untracked reads: %v", issues)
	}
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Errorf("writes during build: %v", writes)
	}
}

func TestShelf(t *testing.T) {
	db := setup(t)
	var opened, detail library.Book
	tt := ui.NewTester(func() {
		Shelf(db, ui.NewSignal(0), func(b library.Book) { opened = b }, func(b library.Book) { detail = b })
	}, 850, 640)
	t.Cleanup(tt.Close)
	expect(t, tt, "还没有作品", "从一个名字开始。")
	click(t, tt, "新建作品")
	tt.Type("夜色如水")
	click(t, tt, "创建并打开")
	if opened.ID == 0 || detail.ID != opened.ID || opened.TargetWords != 100000 {
		t.Fatalf("created book: %+v %q", opened, tt.Texts())
	}
	expect(t, tt, "夜色如水", "1 部作品", "暂无简介", "未分类", "连载")
	detail = library.Book{}
	click(t, tt, "夜色如水")
	if detail.ID != opened.ID {
		t.Fatalf("did not show detail")
	}
	check(t, tt.RightClick("夜色如水"))
	tt.Advance(150 * time.Millisecond)
	if tt.SystemMenu() != nil {
		t.Fatal("book context menu opened a system menu")
	}
	click(t, tt, "归档作品")
	expect(t, tt, "归档")
	click(t, tt, "更多作品操作：夜色如水")
	if tt.SystemMenu() != nil {
		t.Fatal("book actions opened a system menu")
	}
	expect(t, tt, "查看详情", "继续创作", "更换封面", "编辑作品", "恢复连载", "导出正文", "备份作品", "导入作品或恢复备份", "移入回收站")
	click(t, tt, "导出正文")
	expect(t, tt, "TXT 纯文本", "EPUB 电子书", "Markdown (.md)")
	click(t, tt, "编辑作品")
	click(t, tt, "类型")
	tt.Type("悬疑")
	click(t, tt, "保存")
	expect(t, tt, "悬疑")
}

func testCover(t *testing.T) library.Cover {
	t.Helper()
	var photo bytes.Buffer
	check(t, png.Encode(&photo, image.NewPaletted(image.Rect(0, 0, 2, 3), color.Palette{color.RGBA{R: 255, A: 255}})))
	c, err := library.NewCover(photo.Bytes())
	check(t, err)
	return c
}

func TestEditBookLayoutAndCoverRemoval(t *testing.T) {
	b := library.Book{ID: 1, Title: "雨季来信", Status: "writing", Cover: testCover(t)}
	var saved library.Book
	tt := ui.NewTester(func() {
		ui.DialogFor(ui.NewSignal(&b), func(book *library.Book, panel ui.Element) {
			bookForm(panel, *book, func() {}, func(next library.Book) error { saved = next; return nil })
		})
	}, 850, 640)
	t.Cleanup(tt.Close)
	tt.Advance(300 * time.Millisecond)
	bounds := func(role ui.AccessRole, name string) ui.Rect {
		t.Helper()
		control, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("missing %s", name)
		}
		return control.Bounds
	}
	goal := bounds(ui.RoleTextField, "目标字数")
	status := bounds(ui.RolePopUpButton, "创作状态")
	if goal.Y != status.Y || goal.H != status.H || goal.X+goal.W >= status.X {
		t.Fatalf("goal and status should share a row: %v, %v", goal, status)
	}
	summary := bounds(ui.RoleTextField, "简介")
	click(t, tt, "移除封面")
	cover := bounds(ui.RoleButton, "选择封面")
	if summary != bounds(ui.RoleTextField, "简介") || summary.Y <= cover.Y+cover.H || summary.X != cover.X || summary.X+summary.W != status.X+status.W {
		t.Fatalf("synopsis should span both columns below the cover: %v, %v, %v", summary, cover, status)
	}
	click(t, tt, "简介")
	tt.Type("一封迟到的信。")
	click(t, tt, "保存")
	if !saved.Cover.Empty() || saved.Summary != "一封迟到的信。" {
		t.Fatal("cover removal or synopsis edit was not saved")
	}
}

func TestDefaultSavePath(t *testing.T) {
	desktop := t.TempDir()
	mygo.App.SetPath(mygo.PathDesktop, desktop)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathDesktop, "") })
	for _, tc := range []struct{ title, ext, filename string }{
		{"夜色如水", "txt", "夜色如水.txt"},
		{"山/海", "txt", "山_海.txt"},
		{"春天.TXT", "txt", "春天.txt"},
		{"春天.TXT", "epub", "春天.epub"},
		{"山/海.EPUB", "epub", "山_海.epub"},
		{"夜色如水", "md", "夜色如水.md"},
		{"回家.MD", "md", "回家.md"},
		{"第1.5卷", "epub", "第1.5卷.epub"},
		{"夜色如水", "json", "Faro-42.json"},
	} {
		got, err := defaultSavePath(library.Book{ID: 42, Title: tc.title}, tc.ext)
		check(t, err)
		if want := filepath.Join(desktop, tc.filename); got != want {
			t.Errorf("save %q as %s: got %q, want %q", tc.title, tc.ext, got, want)
		}
	}
}

func TestSelectedSavePath(t *testing.T) {
	for _, tc := range []struct{ path, ext, want string }{
		{"小城", "epub", "小城.epub"},
		{"小城.EPUB", "epub", "小城.EPUB"},
		{"小城.md", "md", "小城.md"},
		{"小城.txt", "epub", ""},
		{"小城.docx", "md", ""},
	} {
		got, err := selectedSavePath(tc.path, tc.ext)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("save %q as %s: got %q, %v, want %q", tc.path, tc.ext, got, err, tc.want)
		}
	}
}

func TestShelfLanguageChange(t *testing.T) {
	db := setup(t)
	var created library.Book
	tt := ui.NewTester(func() {
		Shelf(db, ui.NewSignal(0), func(b library.Book) { created = b }, func(library.Book) {})
	}, 950, 800)
	t.Cleanup(tt.Close)
	defer tt.SetLocale("")
	click(t, tt, "新建作品")
	tt.Type("夜色如水")
	tt.SetLocale("en")
	expect(t, tt, "Book title", "Create and Open")
	click(t, tt, "Create and Open")
	expect(t, tt, "1 book", "In progress", "0 words")
	nodes, err := library.Nodes(db, created.ID)
	check(t, err)
	if len(nodes) != 2 || nodes[0].Title != "Volume 1" || nodes[1].Title != "Chapter 1" {
		t.Fatalf("English outline: %+v", nodes)
	}
	click(t, tt, "More actions for 夜色如水")
	click(t, tt, "Export Manuscript")
	expect(t, tt, "Plain Text (.txt)", "EPUB eBook", "Markdown (.md)")
	click(t, tt, "Edit Book")
	click(t, tt, "Writing status")
	click(t, tt, "Archived")
	tt.SetLocale("zh-Hans")
	expect(t, tt, "编辑作品", "归档")
	click(t, tt, "保存")
	saved, err := library.BookByID(db, created.ID)
	check(t, err)
	if saved.Title != "夜色如水" || saved.Status != "archived" {
		t.Fatalf("saved book: %+v", saved)
	}
}

func TestDetailAndTrash(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.Book{Status: "writing", Title: "北风", Genre: "奇幻", TargetWords: 100000})
	check(t, err)
	nodes, err := library.Nodes(db, b.ID)
	check(t, err)
	check(t, document.Save(db, document.Draft{ID: nodes[1].DraftID, Text: richtext.NewText("一场雪，初冬来临。")}))
	var opened int64
	tt := ui.NewTester(func() {
		Detail(db, ui.NewSignal(0), b.ID, func(string) {}, func(_ library.Book, n int64) { opened = n })
	}, 950, 680)
	t.Cleanup(tt.Close)
	expect(t, tt, "北风", "连载中", "目标 100,000 字", "章节目录", "第1卷", "第1章", "一场雪，初冬来临。")
	click(t, tt, "打开编辑器")
	if opened != nodes[1].ID {
		t.Fatalf("opened %d", opened)
	}
	click(t, tt, "第1卷") // Hide the other 第1章 before renaming the new one.
	click(t, tt, "新建卷")
	expect(t, tt, "第2卷")
	hover := func(title string) {
		r, ok := tt.Find(title)
		if !ok {
			t.Fatalf("no %q in %q", title, tt.Texts())
		}
		tt.MoveTo(ui.Point{X: r.X + 5, Y: r.Y + r.H/2})
		tt.Advance(300 * time.Millisecond)
	}
	hover("第2卷")
	click(t, tt, "在第2卷中新建章节")
	expect(t, tt, "第1章", "这一章还没有正文")
	hover("第1章")
	click(t, tt, "重命名第1章")
	tt.Type("回家")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	expect(t, tt, "回家")
	hover("回家")
	click(t, tt, "将回家移入回收站")
	if tt.HasExactText("回家") {
		t.Fatalf("chapter was not removed: %q", tt.Texts())
	}
	click(t, tt, "笔记 & 设定库")
	expect(t, tt, "还没有笔记")
	click(t, tt, "新建笔记")
	expect(t, tt, "新笔记", "这篇笔记还是空的")
	hover("新笔记")
	click(t, tt, "将新笔记移入回收站")
	click(t, tt, "取消")
	expect(t, tt, "新笔记")
	click(t, tt, "收起书籍信息")
	click(t, tt, "展开书籍信息")
	click(t, tt, "归档")
	expect(t, tt, "已归档")
	trash := ui.NewTester(func() { Trash(db, ui.NewSignal(0)) }, 850, 540)
	t.Cleanup(trash.Close)
	expect(t, trash, "章节与笔记", "回家")
	click(t, trash, "恢复 回家")
	expect(t, trash, "回收站为空")
	got, err := library.Nodes(db, b.ID)
	check(t, err)
	if len(got) != 5 {
		t.Fatalf("expected restored chapter, got %+v", got)
	}
}

func TestRefreshAfterDetachedEditor(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.NewBook("长路"))
	check(t, err)
	note, err := library.AddNode(db, library.Node{BookID: b.ID, Kind: "note", Title: "地图"})
	check(t, err)
	refresh := ui.NewSignal(0)
	detail := ui.NewTester(func() { Detail(db, refresh, b.ID, func(string) {}, func(library.Book, int64) {}) }, 970, 660)
	t.Cleanup(detail.Close)
	click(t, detail, "笔记 & 设定库")
	click(t, detail, "收起书籍信息")
	expect(t, detail, "地图", "这篇笔记还是空的")

	// A focus change without a write, such as returning from a native dialog,
	// must not tear down the inline title field.
	check(t, detail.RightClick("地图"))
	detail.Advance(150 * time.Millisecond)
	click(t, detail, "重命名")
	detail.Type("草稿")
	refresh.Set(1)
	detail.Frame()
	if !detail.Focused("重命名笔记") {
		t.Fatal("focus refresh interrupted rename", detail.Texts())
	}
	detail.Key(0, ui.KeyEnter)
	detail.Advance(300 * time.Millisecond)
	expect(t, detail, "草稿")

	check(t, library.Rename(db, b.ID, note.ID, "路线"))
	check(t, document.Save(db, document.Draft{ID: note.DraftID, Text: richtext.NewText("一路向北")}))
	refresh.Update(func(n int) int { return n + 1 })
	detail.Frame()
	expect(t, detail, "展开书籍信息", "路线", "一路向北")
	check(t, document.Save(db, document.Draft{ID: note.DraftID, Revision: 1, Text: richtext.NewText("一路向南")}))
	refresh.Update(func(n int) int { return n + 1 })
	detail.Frame()
	expect(t, detail, "路线", "一路向南")
}

func TestShelfRefreshKeepsUnsavedForm(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.NewBook("霞光"))
	check(t, err)
	nodes, err := library.Nodes(db, b.ID)
	check(t, err)
	refresh := ui.NewSignal(0)
	shelf := ui.NewTester(func() { Shelf(db, refresh, func(library.Book) {}, func(library.Book) {}) }, 950, 670)
	t.Cleanup(shelf.Close)
	click(t, shelf, "新建作品")
	shelf.Type("海边")
	b.Title = "晚霞"
	check(t, library.UpdateBook(db, b))
	check(t, document.Save(db, document.Draft{ID: nodes[1].DraftID, Text: richtext.NewText("天色已晚")}))
	refresh.Set(1)
	shelf.Frame()
	expect(t, shelf, "晚霞", "4 字")
	click(t, shelf, "创建并打开")
	expect(t, shelf, "海边", "2 部作品")
}

func TestRefreshKeepsLongOutlinePosition(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.NewBook("十里长街"))
	check(t, err)
	nodes, err := library.Nodes(db, b.ID)
	check(t, err)
	var last library.Node
	for i := 2; i <= 80; i++ {
		last, err = library.AddNode(db, library.Node{BookID: b.ID, VolumeID: nodes[0].ID, Kind: "chapter", Title: fmt.Sprintf("第%d章", i)})
		check(t, err)
	}
	refresh := ui.NewSignal(0)
	tt := ui.NewTester(func() { Detail(db, refresh, b.ID, func(string) {}, func(library.Book, int64) {}) }, 970, 660)
	t.Cleanup(tt.Close)
	first, ok := tt.Find("第1卷")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.Scroll(first.Center(), 0, 4000)
	tt.Advance(300 * time.Millisecond)
	click(t, tt, "第80章")
	before, ok := tt.Find("第79章")
	if !ok {
		t.Fatal(tt.Texts())
	}
	check(t, document.Save(db, document.Draft{ID: last.DraftID, Text: richtext.NewText("从头到尾")}))
	refresh.Set(1)
	tt.Advance(300 * time.Millisecond)
	expect(t, tt, "第80章内容预览", "从头到尾")
	after, ok := tt.Find("第79章")
	if !ok || before.Y != after.Y {
		t.Fatalf("scroll changed from %+v to %+v; %q", before, after, tt.Texts())
	}
}

func TestOutlineCollapseAndDrag(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.NewBook("山水"))
	check(t, err)
	nodes, err := library.Nodes(db, b.ID)
	check(t, err)
	_, err = library.AddNode(db, library.Node{BookID: b.ID, VolumeID: nodes[0].ID, Kind: "chapter", Title: "第二章"})
	check(t, err)
	v, err := library.AddNode(db, library.Node{BookID: b.ID, Kind: "volume", Title: "第二卷"})
	check(t, err)
	_, err = library.AddNode(db, library.Node{BookID: b.ID, VolumeID: v.ID, Kind: "chapter", Title: "终章"})
	check(t, err)
	closed := false
	tt := ui.NewTester(func() {
		ui.Shortcut(0, ui.KeyEscape, func() { closed = true })
		Detail(db, ui.NewSignal(0), b.ID, func(string) {}, func(library.Book, int64) {})
	}, 1200, 800)
	t.Cleanup(tt.Close)
	click(t, tt, "第1卷")
	expect(t, tt, "第1章内容预览")
	if tt.HasExactText("重命名第1章") {
		t.Fatal("collapsed chapter still mounted")
	}
	click(t, tt, "重命名第1卷")
	tt.Type("不应保存")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if closed || tt.HasText("不应保存") {
		t.Fatal("escape should cancel only the inline edit", tt.Texts())
	}
	click(t, tt, "第1卷")
	point := func(label string) ui.Point {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q in %q", label, tt.Texts())
		}
		return r.Center()
	}
	drag := func(target string) {
		t.Helper()
		p := point(target)
		p.Y -= 6
		tt.Drag(point("第1章"), p)
		tt.Advance(300 * time.Millisecond)
	}
	writes := func() int64 {
		rows, err := db.Query(t.Context(), "SELECT total_changes()")
		check(t, err)
		return rows.Values[0][0].(int64)
	}
	before := writes()
	drag("第二章")
	if writes() != before {
		t.Fatal("dropping in place should not write")
	}
	click(t, tt, "第二卷")
	_, err = db.Execute(t.Context(), "CREATE TRIGGER reject_move BEFORE UPDATE OF volume_id ON nodes BEGIN SELECT RAISE(ABORT, '无法移动'); END")
	check(t, err)
	drag("第二卷")
	if tt.HasExactText("终章") {
		t.Fatal("a failed drop expanded the volume")
	}
	_, err = db.Execute(t.Context(), "DROP TRIGGER reject_move")
	check(t, err)
	drag("第二卷")
	expect(t, tt, "终章", "第1章内容预览")
	nodes, err = library.Nodes(db, b.ID)
	check(t, err)
	if n := nodes[len(nodes)-1]; n.Title != "第1章" || n.VolumeID != v.ID {
		t.Fatalf("wrong destination: %+v", nodes)
	}
}

func waitForCover(t *testing.T, tt *ui.Tester, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("cover did not render")
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
}

func TestDetailRemovesCover(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	db := setup(t)
	b, err := library.CreateBook(db, library.Book{Status: "writing", Title: "墨色", Cover: testCover(t)})
	check(t, err)
	tt := ui.NewTester(func() { Detail(db, ui.NewSignal(0), b.ID, func(string) {}, func(library.Book, int64) {}) }, 960, 640)
	t.Cleanup(tt.Close)
	expect(t, tt, "更换封面")
	center := controlBox(t, tt, "更换封面").Center()
	waitForCover(t, tt, func() bool {
		pixel := tt.Image().RGBAAt(int(center.X), int(center.Y))
		return pixel.R == 255 && pixel.G == 0
	})
	checkActionFade(t, tt, "更换封面", "移除封面")
	click(t, tt, "移除封面")
	expect(t, tt, "添加封面")
	b, err = library.BookByID(db, b.ID)
	check(t, err)
	if !b.Cover.Empty() {
		t.Fatal("cover was not removed")
	}
}

func TestMissingCoverShowsPlaceholder(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	b, err := library.CreateBook(setup(t), library.Book{Status: "writing", Title: "墨色", Cover: testCover(t)})
	check(t, err)
	check(t, os.Rename(filepath.Join(dir, "covers"), filepath.Join(dir, "moved")))
	tt := ui.NewTester(func() { cover(b.Cover, 150, 225, "book", "更换封面") }, 150, 225)
	t.Cleanup(tt.Close)
	waitForCover(t, tt, func() bool { return tt.HasText("更换封面") })
	expect(t, tt, "更换封面")
}

func TestRecycleConfirmedGroupOnly(t *testing.T) {
	db := setup(t)
	add := func(title string) library.Book {
		t.Helper()
		book, err := library.CreateBook(db, library.NewBook(title))
		check(t, err)
		return book
	}
	first, other := add("待清理"), add("旅途")
	check(t, library.Trash(db, first.ID, true))
	nodes, err := library.Nodes(db, other.ID)
	check(t, err)
	check(t, library.TrashNode(db, other.ID, nodes[0].ID, true))
	refresh := ui.NewSignal(0)
	tt := ui.NewTester(func() { Trash(db, refresh) }, 950, 650)
	t.Cleanup(tt.Close)
	expect(t, tt, "作品，1 项", "章节与笔记，1 项", "分卷 · 旅途")
	click(t, tt, "永久删除 待清理")
	click(t, tt, "取消")
	expect(t, tt, "待清理")
	click(t, tt, "清理回收站")
	click(t, tt, "清空作品")
	late := add("新删除")
	check(t, library.Trash(db, late.ID, true))
	refresh.Set(1)
	tt.Advance(300 * time.Millisecond)
	expect(t, tt, "清空作品中的 1 项内容", "新删除")
	defer tt.SetLocale("")
	tt.SetLocale("en")
	expect(t, tt, "1 item in Books will be permanently deleted.", "Books, 2 items")
	click(t, tt, "Delete All")
	items, err := library.RecycleBin(db)
	check(t, err)
	if len(items) != 2 || items[0].ID != late.ID || items[1].BookID != other.ID {
		t.Fatalf("cleared outside confirmed scope: %+v", items)
	}
	expect(t, tt, "新删除", "Volume · 旅途")
}

func TestRefreshKeepsPreviewPosition(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.NewBook("北方"))
	check(t, err)
	nodes, err := library.Nodes(db, b.ID)
	check(t, err)
	first := nodes[1]
	second, err := library.AddNode(db, library.Node{BookID: b.ID, VolumeID: nodes[0].ID, Kind: "chapter", Title: "第二章"})
	check(t, err)
	body := strings.Repeat("灯火阑珊。\n", 50) + "尾声"
	check(t, document.Save(db, document.Draft{ID: first.DraftID, Text: richtext.NewText(body)}))
	check(t, document.Save(db, document.Draft{ID: second.DraftID, Text: richtext.NewText(body)}))
	refresh := ui.NewSignal(0)
	tt := ui.NewTester(func() { Detail(db, refresh, b.ID, func(string) {}, func(library.Book, int64) {}) }, 1200, 800)
	t.Cleanup(tt.Close)
	top := func() float32 {
		t.Helper()
		r, ok := tt.Find(body)
		if !ok {
			t.Fatal("preview text missing")
		}
		return r.Y
	}
	start := top()
	tt.Scroll(ui.Point{X: 650, Y: start + 30}, 0, 168)
	tt.Advance(300 * time.Millisecond)
	before := top()
	if before >= start {
		t.Fatal("preview did not scroll")
	}
	body += "。"
	check(t, document.Save(db, document.Draft{ID: first.DraftID, Revision: 1, Text: richtext.NewText(body)}))
	refresh.Set(1)
	tt.Advance(300 * time.Millisecond)
	if after := top(); before != after {
		t.Fatalf("scroll changed from %f to %f", before, after)
	}
	click(t, tt, "第二章")
	body = strings.TrimSuffix(body, "。")
	if top() != start {
		t.Fatal("new selection inherited another chapter's position")
	}
}

func TestCreateWithBlankTarget(t *testing.T) {
	db := setup(t)
	var created library.Book
	tt := ui.NewTester(func() { Shelf(db, ui.NewSignal(0), func(b library.Book) { created = b }, func(library.Book) {}) }, 1200, 800)
	t.Cleanup(tt.Close)
	click(t, tt, "新建作品")
	tt.Type("停云")
	click(t, tt, "目标字数")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-1")
	click(t, tt, "创建并打开")
	expect(t, tt, "目标字数应为非负整数")
	click(t, tt, "目标字数")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	click(t, tt, "创建并打开")
	if created.Title != "停云" || created.TargetWords != 0 {
		t.Fatalf("unexpected target: %+v", created)
	}
}

func TestDetailReflectsCharacterCountImmediately(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.NewBook("山河"))
	check(t, err)
	tt := ui.NewTester(func() { Detail(db, ui.NewSignal(0), b.ID, func(string) {}, func(library.Book, int64) {}) }, 1200, 800)
	t.Cleanup(tt.Close)
	click(t, tt, "角色库")
	expect(t, tt, "0 人", "还没有角色")
	for i, name := range []string{"秋水", "星辰"} {
		click(t, tt, "新建角色")
		tt.Type(name)
		click(t, tt, "保存")
		expect(t, tt, fmt.Sprintf("%d 人", i+1), "角色 "+name)
	}
	click(t, tt, "角色 星辰")
	click(t, tt, "更多角色操作：秋水")
	click(t, tt, "移入回收站")
	click(t, tt, "移入回收站")
	expect(t, tt, "1 人", "角色 星辰", "人物列表")

	trash := ui.NewTester(func() { Trash(db, ui.NewSignal(0)) }, 850, 540)
	t.Cleanup(trash.Close)
	expect(t, trash, "角色，1 项", "秋水")
	click(t, trash, "恢复 秋水")
	expect(t, trash, "回收站为空")
	count, err := studio.CharacterCount(db, b.ID)
	check(t, err)
	if count != 2 {
		t.Fatalf("expected both characters after restore, got %d", count)
	}
}
