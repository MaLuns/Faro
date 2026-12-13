package studio

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func mountTimeline(t *testing.T, b book, w, h float32) (*ui.Tester, func(string)) {
	t.Helper()
	return mount(t, func() { Timeline(b.db, b.id, 800*time.Millisecond) }, w, h)
}

func clickTimelineCanvas(t *testing.T, tt *ui.Tester) {
	t.Helper()
	r, ok := tt.Find("横向故事时间轴")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W - 40, Y: r.Y + 25})
}

func TestTimelineClickOutsideCard(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	first, second := event{title: "相识", moment: "春"}, event{title: "分别", moment: "夏"}
	check(t, line.saveEvent(&first))
	check(t, line.saveEvent(&second))
	tt, click := mountTimeline(t, a, 900, 490)
	click("编辑事件：相识")
	check(t, tt.Click("事件说明"))
	tt.Type("初次见面")
	card, ok := tt.Find("编辑时间线事件")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.ClickAt(ui.Point{X: card.X + card.W - 8, Y: card.Y + card.H - 8})
	check(t, tt.Click("故事时间"))
	if !tt.Focused("故事时间") {
		t.Fatal("clicking inside the card ended the edit")
	}
	expectEvents(t, line, first, second)

	check(t, tt.Click("编辑事件：分别"))
	first.body = "初次见面"
	expectEvents(t, line, first, second)
	if !tt.Focused("事件标题") {
		t.Fatal("the other card did not open on the same click")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("再会")
	check(t, tt.Click("定位时间点：夏，1 个事件"))
	second.title = "再会"
	expectEvents(t, line, first, second)
	if !tt.HasExactText("编辑事件：再会") {
		t.Fatal(tt.Texts())
	}
	tt.Advance(time.Second)
	if cursor, ok := tt.AccessNamed("时间游标"); !ok || cursor.Value != "夏，1 个事件 · 0%" {
		t.Fatalf("saving swallowed the navigation click: %q", cursor.Value)
	}
}

func TestTimelineSwitchAndManage(t *testing.T) {
	a, _ := books(t)
	main := mainLine(t, a)
	tt, click := mountTimeline(t, a, 900, 490)
	tt.SetSystemMenus(true)
	menu := func(label string) {
		t.Helper()
		click("切换时间线")
		if tt.SystemMenu() != nil {
			t.Fatal("expected in-window menu")
		}
		click(label)
	}
	click("新增事件")
	tt.Type("相识")
	menu("新建时间线")
	tt.Type("往事")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second / 4)
	branch := storyLines(t, a, 2)[1]
	if !branch.active || !tt.HasText("往事") || tt.HasText("相识") || !tt.HasText("0 个事件") {
		t.Fatal(tt.Texts())
	}
	click("新增事件")
	check(t, tt.Focus("事件说明"))
	tt.Type("一封旧信")
	menu("故事时间线")
	if !tt.HasText("相识") || tt.HasText("一封旧信") {
		t.Fatal(tt.Texts())
	}
	click("事件操作：相识")
	check(t, tt.Hover("移动到时间线"))
	tt.Advance(time.Second / 2)
	click("往事")
	expectEvents(t, main)
	menu("往事")
	if !tt.HasText("一封旧信") || !tt.HasText("相识") {
		t.Fatal(tt.Texts())
	}
	menu("重命名时间线")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("童年")
	click("保存")
	if !tt.HasText("童年") {
		t.Fatal(tt.Texts())
	}
	menu("删除时间线")
	click("取消")
	menu("删除时间线")
	click("删除")
	if !tt.HasText("故事时间线") || !tt.HasText("2 个事件") || !tt.HasText("一封旧信") || !tt.HasText("相识") {
		t.Fatal(tt.Texts())
	}
}

func TestTimelineAutosaveAndUndo(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	tt, click := mountTimeline(t, a, 900, 490)
	for range 4 {
		click("新增事件")
	}
	if tt.HasText("未命名事件") {
		t.Fatal(tt.Texts())
	}
	expectEvents(t, line)
	check(t, tt.Focus("事件说明"))
	tt.Type("逆流")
	tt.Advance(time.Second)
	if !tt.Focused("事件说明") || !tt.HasText("已保存") || !tt.HasText("1 个事件") {
		t.Fatal(tt.Texts())
	}
	got, err := line.events()
	check(t, err)
	if len(got) != 1 || got[0].body != "逆流" {
		t.Fatal(got)
	}
	tt.Type("而上")
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	saved := event{id: got[0].id, body: "逆流而上"}
	expectEvents(t, line, saved)
	check(t, tt.Focus("故事时间"))
	tt.Type("初夏")
	clickTimelineCanvas(t, tt)
	if tt.HasExactText("事件标题") || !tt.HasText("时间点：初夏") {
		t.Fatal(tt.Texts())
	}
	saved.moment = "初夏"
	expectEvents(t, line, saved)
	click("在初夏新增事件")
	click("新增事件")
	tt.Key(0, ui.KeyEscape)
	expectEvents(t, line, saved)
	click("编辑事件：未命名事件")
	tt.Type("新标题")
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	expectEvents(t, line, saved)
}

func TestTimelineFlushOnClose(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	tt := ui.NewTester(func() { Timeline(a.db, a.id, time.Minute) }, 900, 490)
	tt.Advance(time.Second / 4)
	check(t, tt.Click("新增事件"))
	tt.Advance(time.Second / 4)
	check(t, tt.Focus("故事时间"))
	tt.Type("落日")
	tt.Close()
	items, err := line.events()
	check(t, err)
	if len(items) != 1 || items[0].moment != "落日" {
		t.Fatal(items)
	}
}

func TestTimelineSaveFailureRetainsCard(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	tt, click := mountTimeline(t, a, 900, 490)
	_, err := a.db.Execute(t.Context(), "CREATE TRIGGER prevent_save BEFORE INSERT ON timeline BEGIN SELECT raise(ABORT,'写入失败'); END")
	check(t, err)
	click("新增事件")
	tt.Type("未寄出的信")
	clickTimelineCanvas(t, tt)
	if !tt.HasText("保存失败，请重试") || !tt.HasExactText("新增时间线事件") {
		t.Fatal(tt.Texts())
	}
	click("新增事件")
	if !tt.HasText("保存失败，请重试") {
		t.Fatal(tt.Texts())
	}
	expectEvents(t, line)
	_, err = a.db.Execute(t.Context(), "DROP TRIGGER prevent_save")
	check(t, err)
	clickTimelineCanvas(t, tt)
	if !tt.HasText("未寄出的信") || !tt.HasText("1 个事件") {
		t.Fatal(tt.Texts())
	}
}

func TestTimelineSavesDuringContinuousTyping(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	tt, click := mountTimeline(t, a, 900, 490)
	click("新增事件")
	for range 10 {
		tt.Type("雨")
		tt.Advance(time.Second / 2)
	}
	items, err := line.events()
	check(t, err)
	if len(items) != 1 || items[0].title != "雨雨雨雨雨雨雨雨雨雨" {
		t.Fatal(items)
	}
	tt.Type("停")
	tt.Advance(300 * time.Millisecond)
	expectEvents(t, line, items[0])
	tt.Advance(time.Second)
	items[0].title += "停"
	expectEvents(t, line, items[0])
}
