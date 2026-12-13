package books

import (
	"bytes"
	"testing"
	"time"

	"github.com/MaLuns/faro/internal/library"
	"github.com/egoist/mygo/ui"
)

// Compare the rendered control area across frames, independent of fonts and
// theme colours. The tester uses its own clock and never sleeps.
func controlPixels(tt *ui.Tester, r ui.Rect) []byte {
	frame := tt.Image()
	var pixels []byte
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		offset := frame.PixOffset(int(r.X), y)
		pixels = append(pixels, frame.Pix[offset:offset+4*int(r.W)]...)
	}
	return pixels
}

func controlBox(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%q not found: %q", label, tt.Texts())
	}
	return r
}

func TestOutlineTurnsChevronButChangesListImmediately(t *testing.T) {
	nodes := []library.Node{{ID: 1, Kind: "volume", Title: "春"}, {ID: 2, VolumeID: 1, Kind: "chapter", Title: "序言"}}
	tt := ui.NewTester(func() {
		Outline(nodes, false, ui.NewSignal(int64(0)), ui.NewSet(int64(1)), nil, nil, nil, nil, nil)
	}, 250, 200)
	t.Cleanup(tt.Close)
	check(t, tt.Hover("春"))
	tt.Advance(200 * time.Millisecond)
	box := controlBox(t, tt, "春")
	icon := ui.Rect{X: box.X, Y: box.Y + (box.H-12)/2, W: 12, H: 12}
	arrow := func() []byte { return controlPixels(tt, icon) }
	down := arrow()
	check(t, tt.Click("春"))
	if tt.HasExactText("序言") {
		t.Fatal("content remained visible during collapse")
	}
	tt.Advance(38 * time.Millisecond)
	mid := arrow()
	tt.Advance(80 * time.Millisecond)
	right := arrow()
	if bytes.Equal(down, right) || bytes.Equal(mid, down) || bytes.Equal(mid, right) {
		t.Fatal("chevron did not rotate through a distinct intermediate frame")
	}
	check(t, tt.Click("春"))
	if !tt.HasExactText("序言") {
		t.Fatal("content waited for arrow animation")
	}
	tt.Advance(35 * time.Millisecond)
	check(t, tt.Click("春"))
	tt.Advance(160 * time.Millisecond)
	if !bytes.Equal(arrow(), right) {
		t.Fatal("reversed rotation failed to settle")
	}
	tt.SetReduceMotion(true)
	check(t, tt.Click("春"))
	if !bytes.Equal(arrow(), down) {
		t.Fatal("reduced motion should skip rotation")
	}
}

func TestEditStatusPicker(t *testing.T) {
	db := setup(t)
	b, err := library.CreateBook(db, library.NewBook("秋天"))
	check(t, err)
	tt := ui.NewTester(func() { Shelf(db, ui.NewSignal(0), func(library.Book) {}, func(library.Book) {}) }, 1200, 800)
	t.Cleanup(tt.Close)
	click(t, tt, "更多作品操作：秋天")
	click(t, tt, "编辑作品")
	click(t, tt, "创作状态")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)
	expect(t, tt, "编辑作品", "保存")
	click(t, tt, "创作状态")
	click(t, tt, "归档")
	click(t, tt, "保存")
	b, err = library.BookByID(db, b.ID)
	check(t, err)
	if b.Status != "archived" {
		t.Fatalf("unexpected status %s", b.Status)
	}
	expect(t, tt, "归档")
}

func checkActionFade(t *testing.T, tt *ui.Tester, hover, action string) {
	t.Helper()
	box := controlBox(t, tt, action)
	before := controlPixels(tt, box)
	check(t, tt.Hover(hover))
	tt.Advance(34 * time.Millisecond)
	mid := controlPixels(tt, box)
	tt.Advance(110 * time.Millisecond)
	after := controlPixels(tt, box)
	if bytes.Equal(before, mid) || bytes.Equal(after, mid) || bytes.Equal(before, after) {
		t.Fatalf("%s did not fade on hover", action)
	}
	if controlBox(t, tt, action) != box {
		t.Fatalf("%s moved during hover", action)
	}
	tt.MoveTo(ui.Point{X: 1, Y: 180})
	tt.Advance(170 * time.Millisecond)
	if !bytes.Equal(before, controlPixels(tt, box)) {
		t.Fatalf("%s did not return to rest", action)
	}
	check(t, tt.Focus(action))
	tt.Advance(170 * time.Millisecond)
	if bytes.Equal(before, controlPixels(tt, box)) {
		t.Fatalf("%s did not appear on keyboard focus", action)
	}
}

func TestRecycleHoverAndFocus(t *testing.T) {
	tt := ui.NewTester(func() {
		trashRow(library.Recycled{Icon: "book", Title: "归途", Meta: "奇幻"}, func() {}, func() {})
	}, 460, 200)
	t.Cleanup(tt.Close)
	checkActionFade(t, tt, "归途", "恢复 归途")
}

func TestDragChapterFromIndentAndCancel(t *testing.T) {
	nodes := []library.Node{{ID: 1, Kind: "volume", Title: "春"}, {ID: 2, VolumeID: 1, Kind: "chapter", Title: "序言"}, {ID: 3, VolumeID: 1, Kind: "chapter", Title: "正文"}}
	moves := 0
	tt := ui.NewTester(func() {
		Outline(nodes, false, ui.NewSignal(int64(0)), ui.NewSet(int64(1)), func(library.Node) {}, nil, nil, nil, func(library.Node, int64, int64) { moves++ })
	}, 280, 250)
	t.Cleanup(tt.Close)
	src, dst := controlBox(t, tt, "正文"), controlBox(t, tt, "序言")
	from, to := ui.Point{X: src.X - 20, Y: src.Center().Y}, dst.Center()
	to.Y -= 6
	tt.Press(from, 0)
	tt.MoveTo(to)
	tt.Key(0, ui.KeyEscape)
	tt.Release(to)
	if moves != 0 {
		t.Fatal("cancelled drag moved the chapter")
	}
	tt.Drag(from, to)
	if moves != 1 {
		t.Fatalf("status after cancelled drag: %d moves", moves)
	}
}

func TestShelfMotion(t *testing.T) {
	db := setup(t)
	_, err := library.CreateBook(db, library.NewBook("雨季"))
	check(t, err)
	tt := ui.NewTester(func() { Shelf(db, ui.NewSignal(0), func(library.Book) {}, func(library.Book) {}) }, 1200, 800)
	t.Cleanup(tt.Close)
	card := controlBox(t, tt, "雨季")
	tt.MoveTo(card.Center())
	tt.Press(card.Center(), 0)
	if now := controlBox(t, tt, "雨季"); now != card {
		t.Fatalf("card moved on press: %v -> %v", card, now)
	}
	tt.Release(card.Center())

	trigger := controlBox(t, tt, "更多作品操作：雨季")
	check(t, tt.Click("更多作品操作：雨季"))
	start := controlBox(t, tt, "查看详情")
	tt.Advance(130 * time.Millisecond)
	end := controlBox(t, tt, "查看详情")
	if end.Y <= start.Y || end.Y <= trigger.Y+trigger.H || end.X+end.W > trigger.X+trigger.W+1 {
		t.Fatalf("menu should enter under the right edge of %v: %v -> %v", trigger, start, end)
	}
	tt.Key(0, ui.KeyEscape)
	check(t, tt.Click("新建作品"))
	first := controlBox(t, tt, "选择封面")
	tt.Advance(64 * time.Millisecond)
	mid := controlBox(t, tt, "选择封面")
	tt.Advance(130 * time.Millisecond)
	last := controlBox(t, tt, "选择封面")
	if first.W >= mid.W || mid.W >= last.W || last.W != 150 {
		t.Fatalf("dialog size %g -> %g -> %g", first.W, mid.W, last.W)
	}
	tt.Key(0, ui.KeyEscape)
	tt.SetReduceMotion(true)
	check(t, tt.Click("新建作品"))
	if r := controlBox(t, tt, "选择封面"); r != last {
		t.Fatalf("reduced motion should skip scaling %v", r)
	}
}

func detailTester(t *testing.T) *ui.Tester {
	t.Helper()
	db := setup(t)
	b, err := library.CreateBook(db, library.Book{Status: "writing", Title: "雨季来信", Summary: "雨季的最后一天，沈舟收到一封来自十年前的信。"})
	check(t, err)
	tt := ui.NewTester(func() {
		Detail(db, ui.NewSignal(0), b.ID, func(string) {}, func(library.Book, int64) {})
	}, 1200, 800)
	t.Cleanup(tt.Close)
	tt.Advance(300 * time.Millisecond)
	return tt
}

func TestDetailTabLayoutAndKeys(t *testing.T) {
	tt := detailTester(t)
	tabs := controlBox(t, tt, "作品资料")
	toggle := controlBox(t, tt, "收起书籍信息")
	title := controlBox(t, tt, "章节目录")
	add := controlBox(t, tt, "新建卷")
	panel := func(label, action string) {
		t.Helper()
		tt.Advance(200 * time.Millisecond)
		expect(t, tt, label)
		if controlBox(t, tt, "作品资料") != tabs || controlBox(t, tt, "收起书籍信息") != toggle {
			t.Fatalf("tab bar moved when showing %s", label)
		}
		if r := controlBox(t, tt, label); r.X != title.X || r.Y != title.Y || r.H != title.H {
			t.Fatalf("%s at %+v, chapter header at %+v", label, r, title)
		}
		// The timeline spans the full panel, so its plus is at the far right.
		if r := controlBox(t, tt, action); r.Y != add.Y || r.H != add.H || r.W != add.W || (action != "新增事件" && r.X != add.X) {
			t.Fatalf("%s at %+v, chapter action at %+v", action, r, add)
		}
	}
	check(t, tt.Click("笔记 & 设定库"))
	panel("笔记列表", "新建笔记")
	check(t, tt.Focus("笔记 & 设定库"))
	tt.Key(0, ui.KeyRight)
	panel("人物列表", "新建角色")
	tt.Key(0, ui.KeyEnd)
	panel("故事时间线", "新增事件")
	tt.Key(0, ui.KeyHome)
	panel("章节目录", "新建卷")
}

func TestDetailInfoReversesInPlace(t *testing.T) {
	tt := detailTester(t)
	y := func() float32 { return controlBox(t, tt, "作品资料").Y }
	open := y()
	check(t, tt.Click("收起书籍信息"))
	tt.Advance(40 * time.Millisecond)
	closing := y()
	check(t, tt.Click("展开书籍信息"))
	tt.Advance(60 * time.Millisecond)
	opening := y()
	tt.Advance(220 * time.Millisecond)
	if !(4 < closing && closing < opening && opening < open && y() == open) {
		t.Fatalf("expected a smooth reversal, got %g -> %g -> %g -> %g", open, closing, opening, y())
	}
	tt.SetReduceMotion(true)
	title := controlBox(t, tt, "雨季来信")
	visible := controlPixels(tt, title)
	check(t, tt.Click("收起书籍信息"))
	if y() != 4 || tt.Click("继续写作") == nil {
		t.Fatalf("collapsed header still takes space or input at %g", y())
	}
	check(t, tt.Click("展开书籍信息"))
	if y() != open || !bytes.Equal(controlPixels(tt, title), visible) {
		t.Fatalf("reduced-motion header did not reopen immediately at %g: %g", open, y())
	}
	expect(t, tt, "章节目录")
}

func TestDetailTimelineKeepsFocusWhileFolding(t *testing.T) {
	tt := detailTester(t)
	click(t, tt, "时间线")
	click(t, tt, "新增事件")
	tt.Type("回到小城")
	check(t, tt.Click("收起书籍信息"))
	check(t, tt.Click("编辑事件：回到小城"))
	check(t, tt.Focus("事件说明"))
	tt.Type("雨季")
	tt.Advance(60 * time.Millisecond)
	if !tt.Focused("事件说明") {
		t.Fatal("folding the header moved focus out of the timeline description")
	}
	tt.Type("结束")
	tt.Advance(200 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyEnter)
	expect(t, tt, "回到小城", "雨季结束")
}

func TestDetailTimelineSavesWhenLeavingTab(t *testing.T) {
	tt := detailTester(t)
	click(t, tt, "时间线")
	click(t, tt, "切换时间线")
	click(t, tt, "新建时间线")
	tt.Type("回忆")
	click(t, tt, "创建")
	click(t, tt, "新增事件")
	tt.Type("收到明信片")
	check(t, tt.Click("章节"))
	tt.Advance(time.Second / 4)
	click(t, tt, "时间线")
	expect(t, tt, "回忆", "收到明信片", "1 个事件")
	click(t, tt, "切换时间线")
	click(t, tt, "故事时间线")
	expect(t, tt, "0 个事件")
}
