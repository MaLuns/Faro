package studio

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func books(t *testing.T) (book, book) {
	t.Helper()
	db, err := database.Open(":memory:")
	check(t, err)
	t.Cleanup(func() { check(t, db.Close()) })
	check(t, Init(db))
	first, err := library.CreateBook(db, library.NewBook("春"))
	check(t, err)
	second, err := library.CreateBook(db, library.NewBook("秋"))
	check(t, err)
	return book{db, first.ID}, book{db, second.ID}
}

func TestInitLeavesCurrentSchemaUnchanged(t *testing.T) {
	b, _ := books(t)
	schemaVersion := func() int64 {
		t.Helper()
		rows, err := b.db.Query(t.Context(), "PRAGMA schema_version")
		check(t, err)
		return rows.Values[0][0].(int64)
	}
	before := schemaVersion()
	check(t, Init(b.db))
	if after := schemaVersion(); after != before {
		t.Fatalf("reopening the library changed the schema from %d to %d", before, after)
	}
}

func TestCharactersAndRelationships(t *testing.T) {
	a, b := books(t)
	check(t, a.savePerson(&person{name: "阿青", role: "主人公", bio: "戏班班主", avatar: "raw"}))
	check(t, a.savePerson(&person{name: "小石"}))
	check(t, b.savePerson(&person{name: "阿青"}))
	people, err := a.people()
	check(t, err)
	if len(people) != 2 || people[0].avatar != "raw" {
		t.Fatal(people)
	}
	p := people[0]
	check(t, a.saveRelationship(relationship{source: p.id, target: people[1].id, label: "师徒"}))
	if b.saveRelationship(relationship{source: p.id, target: people[1].id, label: "师徒"}) == nil {
		t.Fatal("relationship crossed book boundary")
	}
	p.name = "青娘"
	if !errors.Is(b.savePerson(&p), errMissing) {
		t.Fatal("updated another book")
	}
	check(t, a.savePerson(&p))
	check(t, change(a.db, "UPDATE characters SET trashed=1 WHERE id=?", p.id))
	links, err := a.relationships()
	check(t, err)
	if len(links) != 0 {
		t.Fatal("trashed person still on graph")
	}
	n, err := CharacterCount(a.db, a.id)
	check(t, err)
	if n != 1 {
		t.Fatal(n)
	}
	check(t, library.Trash(a.db, a.id, true))
	list, err := Recycled(a.db)
	check(t, err)
	if len(list) != 0 {
		t.Fatal("character listed separately from its trashed book", list)
	}
	check(t, library.Trash(a.db, a.id, false))
	list, err = Recycled(a.db)
	check(t, err)
	if len(list) != 1 || list[0].Title != "青娘" || list[0].Meta != "主人公" {
		t.Fatal(list)
	}
	check(t, RecycleAction(a.db, list[0], false))
	links, err = a.relationships()
	check(t, err)
	if len(links) != 1 || links[0].label != "师徒" {
		t.Fatal("relationship not restored")
	}
	check(t, change(a.db, "UPDATE characters SET trashed=1 WHERE id=?", p.id))
	check(t, RecycleAction(a.db, list[0], true))
	links, err = a.relationships()
	check(t, err)
	if len(links) != 0 {
		t.Fatal("dangling relationship")
	}
}

func mainLine(t *testing.T, b book) storyLine {
	t.Helper()
	lines, err := b.lines()
	check(t, err)
	return lines[0]
}

func TestTimelineOrder(t *testing.T) {
	a, b := books(t)
	line := mainLine(t, a)
	for _, v := range []event{{title: "初见", moment: "五月"}, {title: "散场", moment: "七月"}, {title: "入门", moment: "五月"}} {
		check(t, line.saveEvent(&v))
	}
	events, err := line.events()
	check(t, err)
	g := groupEvents(events)
	if len(g) != 2 || len(g[0].items) != 2 || g[0].items[1].title != "入门" {
		t.Fatal(g)
	}
	g[0], g[1] = g[1], g[0]
	slices.Reverse(g[1].items)
	check(t, line.reorder(g))
	if !errors.Is(mainLine(t, b).reorder(g), errMissing) {
		t.Fatal("reordered a different book")
	}
	events, err = line.events()
	check(t, err)
	if events[0].title != "散场" || events[1].title != "入门" || events[2].title != "初见" {
		t.Fatal(events)
	}
	if !errors.Is(mainLine(t, b).saveEvent(&events[0]), errMissing) {
		t.Fatal("updated another book")
	}
}

func TestWritingActivity(t *testing.T) {
	a, b := books(t)
	nodes, err := library.Nodes(a.db, a.id)
	check(t, err)
	d := document.Draft{ID: nodes[1].DraftID, Text: richtext.NewText("春天")}
	check(t, document.Save(a.db, d))
	if !errors.Is(document.Save(a.db, d), document.ErrConflict) {
		t.Fatal("stale save succeeded")
	}
	d.Revision++
	d.Text = richtext.NewText("春雨")
	check(t, document.Save(a.db, d))
	v, err := Today(a.db, a.id)
	check(t, err)
	if v.Added != 3 || v.Deleted != 1 || v.Words != 2 || v.Saves != 2 {
		t.Fatal(v)
	}
	v, err = Today(a.db, b.id)
	check(t, err)
	if v.active() {
		t.Fatal(v)
	}
	check(t, change(a.db, "INSERT INTO writing_days(book_id,day,added,words,millis) VALUES(?,date('now','localtime','-1 day'),3,3,60000)", b.id))
	days, err := writingDays(a.db, 0, 7, time.Now())
	check(t, err)
	total := summarize(days)
	if total.activeDays != 2 || total.longest != 2 || total.Words != 5 || total.Seconds != 60 || rate(total.Day) != "6" {
		t.Fatal(total)
	}
	ver := ui.NewSignal(uint64(0))
	var seconds *ui.Signal[int64]
	tt := ui.NewTester(func() { seconds = Track(a.db, d.ID, ver.Get) }, 100, 100)
	defer tt.Close()
	tt.SetWindowActive(true)
	tt.Advance(3 * time.Second)
	ver.Set(1)
	tt.Frame()
	tt.Advance(8 * time.Second)
	tt.SetWindowActive(false)
	tt.Advance(time.Minute)
	if seconds.Peek() != 8 {
		t.Fatalf("focus pause: %d", seconds.Peek())
	}
	tt.SetWindowActive(true)
	ver.Set(2)
	tt.Frame()
	tt.Advance(time.Minute)
	if seconds.Peek() != 38 {
		t.Fatalf("idle pause: %d", seconds.Peek())
	}
	rows, err := a.db.Query(t.Context(), "SELECT sum(millis) FROM writing_days WHERE book_id=?", a.id)
	check(t, err)
	if ms := rows.Values[0][0].(int64); ms < 38000 || ms >= 38100 {
		t.Fatal(rows)
	}
}

func TestNotesDoNotChangeWritingActivity(t *testing.T) {
	b, _ := books(t)
	nodes, err := library.Nodes(b.db, b.id)
	check(t, err)
	check(t, document.Save(b.db, document.Draft{ID: nodes[1].DraftID, Text: richtext.NewText("正文")}))

	note, err := library.AddNode(b.db, library.Node{BookID: b.id, Kind: "note", Title: "资料"})
	check(t, err)
	check(t, document.Save(b.db, document.Draft{ID: note.DraftID, Text: richtext.NewText("故事背景")}))
	version := ui.NewSignal(uint64(0))
	tt := ui.NewTester(func() { Track(b.db, note.DraftID, version.Get) }, 100, 100)
	tt.SetWindowActive(true)
	version.Set(1)
	tt.Frame()
	tt.Advance(5 * time.Second)
	tt.Close()

	rows, err := b.db.Query(t.Context(), "SELECT words,added,deleted,saves,millis FROM writing_days WHERE book_id=?", b.id)
	check(t, err)
	if len(rows.Values) != 1 || !slices.Equal(rows.Values[0], []any{int64(2), int64(2), int64(0), int64(1), int64(0)}) {
		t.Fatalf("writing activity after editing a note: %v", rows.Values)
	}
}

func mount(t *testing.T, view func(), w, h float32) (*ui.Tester, func(string)) {
	t.Helper()
	tt := ui.NewTester(view, w, h)
	t.Cleanup(func() {
		tt.Close()
		if issues := tt.Untracked(); len(issues) > 0 {
			t.Errorf("untracked reads: %v", issues)
		}
		if issues := tt.OwnedWrites(); len(issues) > 0 {
			t.Errorf("illegal writes: %v", issues)
		}
	})
	tt.Advance(time.Second / 4)
	return tt, func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v %q", label, err, tt.Texts())
		}
		tt.Advance(time.Second / 4)
	}
}

func TestCharacterViews(t *testing.T) {
	a, _ := books(t)
	tt, click := mount(t, func() { Characters(a.db, a.id, ui.NewSignal(0)) }, 1000, 650)
	for _, name := range []string{"阿青", "小石"} {
		click("新建角色")
		tt.Type(name)
		click("保存")
		if !tt.HasText(name) {
			t.Fatal(tt.Texts())
		}
	}
	click("从阿青新建关系")
	click("图中角色 小石")
	tt.Type("师徒")
	click("保存")
	if !tt.HasText("师徒") {
		t.Fatal(tt.Texts())
	}
	click("编辑关系 师徒")
	click("取消")
	check(t, tt.RightClick("编辑关系 师徒"))
	tt.Advance(150 * time.Millisecond)
	click("删除关系")
	click("删除")
	if tt.HasText("师徒") {
		t.Fatal(tt.Texts())
	}
	sidebar, edit := mount(t, func() { CharacterSidebar(a.db, a.id) }, 260, 540)
	edit("角色 小石")
	if !sidebar.HasText("编辑角色") {
		t.Fatal(sidebar.Texts())
	}
}

func TestTimelineView(t *testing.T) {
	a, _ := books(t)
	tt, click := mountTimeline(t, a, 900, 490)
	click("记录第一个事件")
	tt.Type("初见")
	check(t, tt.Focus("故事时间"))
	tt.Type("五月")
	clickTimelineCanvas(t, tt)
	click("在五月新增事件")
	tt.Type("启程")
	clickTimelineCanvas(t, tt)
	click("编辑事件：初见")
	tt.Key(0, ui.KeyEscape)
	if !tt.HasText("初见") || !tt.HasText("启程") {
		t.Fatal(tt.Texts())
	}
}

func TestPeriodStartDates(t *testing.T) {
	for _, test := range []struct{ period, end, start string }{
		{last30Days, "2026-01-01", "2025-12-03"},
		{last3Months, "2026-12-12", "2026-09-13"},
		{last3Months, "2026-05-31", "2026-03-01"},
		{last3Months, "2024-05-30", "2024-03-01"},
		{lastYear, "2024-02-29", "2023-03-01"},
		{lastYear, "2025-02-28", "2024-02-29"},
		{lastYear, "2026-01-01", "2025-01-02"},
	} {
		end, err := time.Parse(time.DateOnly, test.end)
		check(t, err)
		first := end.AddDate(0, 0, 1-periodDays(test.period, end))
		if first.Format(time.DateOnly) != test.start {
			t.Errorf("%s ending %s started on %s, want %s", test.period, test.end, first.Format(time.DateOnly), test.start)
		}
	}
}

func TestDashboardView(t *testing.T) {
	a, _ := books(t)
	tt, click := mount(t, func() { Dashboard(a.db) }, 1280, 800)
	if !tt.HasExactText("近 30 天") || !tt.HasText("每日明细") || !tt.HasText("码字趋势") || !tt.HasText("写作日历") {
		t.Fatal(tt.Texts())
	}
	click("净增")
	for _, removed := range []string{"较近日期", "更早日期", "1 / 5", "新增 0 字", "净增 0 字"} {
		if _, ok := tt.Find(removed); ok {
			t.Fatalf("unexpected dashboard control %q", removed)
		}
	}
	today := time.Now()
	detail := func(daysAgo int) string { return "明细 " + today.AddDate(0, 0, -daysAgo).Format(time.DateOnly) }
	if _, ok := tt.Find(detail(30)); ok {
		t.Fatal("default period exceeds 30 days")
	}
	previousY := float32(-1)
	for i := range 30 {
		r, ok := tt.Find(detail(i))
		if !ok || r.Y <= previousY {
			t.Fatalf("expected consecutive details in descending order at %q, got %v", detail(i), r)
		}
		previousY = r.Y
	}
	click(detail(0))
	tt.Scroll(ui.Point{X: 600, Y: 700}, 0, 2000)
	tt.Advance(time.Second / 4)
	click(detail(29))
	tt.Scroll(ui.Point{X: 600, Y: 700}, 0, -2000)
	tt.Advance(time.Second / 4)
	click(detail(0))
	tt.SetDark(true)
	tt.SetWindowActive(false)
	tt.SetWindowActive(true)
	tt.Frame()
}

func TestEmptyTrendKeepsDatesWithoutInventingScale(t *testing.T) {
	start := time.Date(2026, time.May, 31, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	days := []Day{{Date: start}, {Date: end}}
	for metric, message := range []string{"暂无计时记录", "暂无字数变化", "暂无字数变化"} {
		pick := calendarSelection{day: ui.NewSignal(end), month: ui.NewSignal(monthStart(end))}
		tt, click := mount(t, func() { dayChart(days, metric, pick) }, 550, 220)
		if !tt.HasExactText(message) || !tt.HasExactText("0") || !tt.HasExactText("今天") ||
			tt.HasExactText("0.5") || tt.HasExactText("1") {
			t.Fatalf("unexpected labels for metric %d: %q", metric, tt.Texts())
		}
		click("2026-05-31，码字 0 分钟，新增 0 字，删除 0 字，净增 0 字")
		if pick.day.Peek() != start || pick.month.Peek() != monthStart(start) {
			t.Fatal("empty chart lost the day and month link")
		}
	}
}

func TestTrendTooltipRows(t *testing.T) {
	date := time.Date(2026, time.December, 11, 0, 0, 0, 0, time.UTC)
	days := []Day{{Date: date}, {Date: date.AddDate(0, 0, 1), Seconds: 5400, Added: 12345, Deleted: 345, Words: 12000}}
	pick := calendarSelection{day: ui.NewSignal(date), month: ui.NewSignal(monthStart(date))}
	tt, _ := mount(t, func() {
		ui.Column().Children(func() { dayChart(days, 0, pick) })
	}, 400, 400)
	check(t, tt.Hover("2026-12-11，码字 0 分钟，新增 0 字，删除 0 字，净增 0 字"))
	tt.Advance(time.Second)
	if !tt.HasExactText("0 分钟") || !tt.HasExactText("0 字") {
		t.Fatal(tt.Texts())
	}
	check(t, tt.Hover("2026-12-12，码字 1 小时 30 分，新增 12,345 字，删除 345 字，净增 12,000 字"))
	tt.Advance(time.Second)
	header, ok := tt.Find("2026-12-12")
	if !ok || tt.HasExactText("2026-12-11") {
		t.Fatal(tt.Texts())
	}
	bottom := header.Y + header.H
	for _, row := range [][2]string{{"码字时长", "1 小时 30 分"}, {"新增", "12,345 字"}, {"删除", "345 字"}, {"净增", "+12,000 字"}} {
		label, hasLabel := tt.Find(row[0])
		value, hasValue := tt.Find(row[1])
		if !hasLabel || !hasValue || label.Y < bottom || label.X+label.W >= value.X || label.Y != value.Y || label.H != value.H {
			t.Fatalf("expected a separate, single-line row for %q, got %v and %v", row, label, value)
		}
		bottom = value.Y + value.H
	}
}

func TestDashboardPeriodsAndCalendar(t *testing.T) {
	a, b := books(t)
	today := time.Now()
	thisMonth := today.AddDate(0, 0, 1-today.Day())
	lastMonth := thisMonth.AddDate(0, -1, 0)
	for i, id := range []int64{a.id, b.id} {
		day := lastMonth.AddDate(0, 0, i).Format(time.DateOnly)
		check(t, change(a.db, "INSERT INTO writing_days(book_id,day,millis) VALUES(?,?,60000)", id, day))
	}
	tt, click := mount(t, func() { Dashboard(a.db) }, 1280, 800)
	if !tt.HasExactText(thisMonth.Format("2006年1月")) || !tt.HasExactText("选择 "+thisMonth.AddDate(0, 1, -1).Format(time.DateOnly)) {
		t.Fatal("expected the complete current month")
	}
	checkLastMonth := func(active int) {
		t.Helper()
		count := fmt.Sprintf("%d / %d 天", active, thisMonth.AddDate(0, 0, -1).Day())
		if !tt.HasExactText("选择 "+lastMonth.Format(time.DateOnly)) || !tt.HasExactText(count) || tt.HasExactText("选择 "+thisMonth.Format(time.DateOnly)) {
			t.Fatalf("expected %s calendar with %s", lastMonth.Format("2006-01"), count)
		}
	}
	click("上个月")
	checkLastMonth(2)
	click("选择 " + lastMonth.Format(time.DateOnly))
	for _, p := range []struct {
		label   string
		daysAgo int
	}{{"近 3 个月", 60}, {"近一年", 300}} {
		click("统计周期")
		click(p.label)
		detail := "明细 " + today.AddDate(0, 0, -p.daysAgo).Format(time.DateOnly)
		if _, ok := tt.Find(detail); !ok {
			t.Fatalf("%s missing %s", p.label, detail)
		}
		checkLastMonth(2)
	}
	click("统计作品")
	click("春")
	checkLastMonth(1)
	click("下个月")
	if _, ok := tt.Find("选择 " + today.Format(time.DateOnly)); !ok {
		t.Fatal("next month did not return to the current month")
	}
	click("下个月")
	if !tt.HasExactText(thisMonth.AddDate(0, 1, 0).Format("2006年1月")) {
		t.Fatal("missing following month")
	}
	click("选择 " + thisMonth.AddDate(0, 1, 0).Format(time.DateOnly))
	click("明细 " + today.Format(time.DateOnly))
	click("上个月")
	click("明细 " + today.Format(time.DateOnly))
	if !tt.Checked("选择 "+today.Format(time.DateOnly)) || !tt.HasExactText("近一年") {
		t.Fatal("reselecting today's detail did not return to its month")
	}
}

func TestTimelineLayout(t *testing.T) {
	groups := groupEvents([]event{
		{id: 1, title: "初春", moment: "一月"},
		{id: 2, title: "晚春", moment: "一月"},
		{id: 3, title: "暮春", moment: "一月"},
		{id: 4, title: "过渡"},
		{id: 5, title: "尾声"},
	})
	if len(groups) != 3 {
		t.Fatal("events without a date need separate positions", groups)
	}
	l := layoutEvents(groups, 800, 344, 1)
	if l.points[0].rows != 2 || l.points[0].width != 572 || l.coordinate(298) != .5 || l.offset(1.5) != 748 {
		t.Fatal(l)
	}
	if l.offset(3) != l.points[2].start || l.coordinate(l.width-l.viewport) != 2 {
		t.Fatal("last group must align with the left edge", l)
	}
}

func TestTimelineDraftsAndKeyboard(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	for _, v := range []event{{title: "甲", moment: "一月"}, {title: "乙", moment: "一月"}, {title: "丙", moment: "二月"}} {
		check(t, line.saveEvent(&v))
	}
	tt, click := mountTimeline(t, a, 860, 620)
	check(t, tt.Focus("编辑事件：甲"))
	tt.Key(ui.Alt, ui.KeyUp)
	tt.Frame()
	check(t, tt.Focus("拖动时间点：二月"))
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	items, err := line.events()
	check(t, err)
	if items[0].title != "丙" || items[1].title != "乙" || items[2].title != "甲" {
		t.Fatalf("bad key order: %v", items)
	}
	click("编辑事件：乙")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("独立的修改")
	click("在一月新增事件")
	tt.Type("新事件")
	tt.SetWindowActive(false)
	tt.SetWindowActive(true)
	tt.Advance(time.Second / 4)
	if !tt.HasText("已保存") || !tt.HasText("4 个事件") || !tt.HasText("独立的修改") {
		t.Fatal(tt.Texts())
	}
	items, err = line.events()
	check(t, err)
	if len(items) != 4 || items[1].title != "独立的修改" || items[3].title != "新事件" {
		t.Fatal(items)
	}
	tt.Key(0, ui.KeyEscape)
	click("编辑事件：独立的修改")
	clickTimelineCanvas(t, tt)
	items, err = line.events()
	check(t, err)
	if len(items) != 3 || items[1].title != "独立的修改" {
		t.Fatal(items)
	}
}

func TestTimelineStackedAtDesktopSize(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	for _, item := range []event{{title: "出发", moment: "清晨"}, {title: "到达", moment: "清晨"}, {title: "重逢", moment: "午后"}} {
		check(t, line.saveEvent(&item))
	}
	tt, _ := mountTimeline(t, a, 1128, 444)
	bottom, ok := tt.Find("编辑事件：出发")
	top, ok2 := tt.Find("编辑事件：到达")
	right, ok3 := tt.Find("编辑事件：重逢")
	if !ok || !ok2 || !ok3 || top.X != bottom.X || bottom.Y-top.Y != 144 || right.X-bottom.X != 304 || bottom.W != 280 || bottom.H != 136 {
		t.Fatalf("unexpected stacked arrangement %v %v %v", bottom, top, right)
	}
	tt.Resize(860, 360)
	tt.Advance(time.Second / 4)
	top, _ = tt.Find("编辑事件：到达")
	bottom, _ = tt.Find("编辑事件：出发")
	if top.X-bottom.X != 292 || top.Y != bottom.Y {
		t.Fatalf("expected spill to next column: %v %v", bottom, top)
	}
}

func TestGraphDragAndInlineEdit(t *testing.T) {
	a, _ := books(t)
	for _, name := range []string{"沈乔", "赵霁", "陆山"} {
		check(t, a.savePerson(&person{name: name}))
	}
	tt, click := mount(t, func() { Characters(a.db, a.id, ui.NewSignal(0)) }, 1128, 444)
	from, ok := tt.Find("拖动连接沈乔与其他人物")
	to, ok2 := tt.Find("图中角色 赵霁")
	if !ok || !ok2 {
		t.Fatal(tt.Texts())
	}
	tt.Drag(from.Center(), to.Center())
	tt.Advance(time.Second / 4)
	if !tt.Focused("关系名称") {
		t.Fatalf("expected draft on edge after drag %v %v %v", from, to, tt.Texts())
	}
	tt.Type("旧友")
	click("放大")
	click("保存")
	links, err := a.relationships()
	check(t, err)
	if len(links) != 1 || links[0].label != "旧友" {
		t.Fatal(links)
	}
	click("图中角色 赵霁")
	click("从赵霁新建关系")
	click("图中角色 陆山")
	tt.Type("师徒")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second / 4)
	if _, ok := tt.Find("设置人物关系"); ok {
		t.Fatal("expected Esc to dismiss the draft")
	}
}

func TestTimelineCursorDragAndKeys(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	for _, label := range []string{"春", "夏", "秋", "冬"} {
		check(t, line.saveEvent(&event{title: label, moment: label}))
	}
	tt, _ := mountTimeline(t, a, 1128, 444)
	slider, ok := tt.Find("时间游标")
	if !ok {
		t.Fatal(tt.Texts())
	}
	from := ui.Point{X: slider.X + 5, Y: slider.Center().Y}
	tt.Drag(from, ui.Point{X: from.X + 141, Y: from.Y})
	tt.Advance(time.Second / 4)
	assertCursor := func(want string) {
		t.Helper()
		info, ok := tt.AccessNamed("时间游标")
		if !ok || info.Value != want {
			t.Fatalf("cursor = %q want %q", info.Value, want)
		}
	}
	assertCursor("春，1 个事件 · 50%")
	check(t, tt.Focus("时间游标"))
	tt.Key(0, ui.KeyRight)
	tt.Advance(time.Second / 4)
	assertCursor("春，1 个事件 · 60%")
	tt.Key(0, ui.KeyEnd)
	tt.Advance(time.Second / 4)
	assertCursor("冬，1 个事件 · 0%")
	tt.Key(0, ui.KeyHome)
	tt.Advance(time.Second / 4)
	assertCursor("春，1 个事件 · 0%")
}

func TestTimelineKeyboardSaveAndCancelDelete(t *testing.T) {
	a, _ := books(t)
	tt, click := mountTimeline(t, a, 1128, 444)
	click("新增事件")
	tt.Type("过河")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Advance(time.Second / 4)
	check(t, tt.RightClick("编辑事件：过河"))
	tt.Advance(150 * time.Millisecond)
	click("删除事件")
	if !tt.Focused("取消删除") || !tt.HasText("未标注时间") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second / 4)
	if _, ok := tt.Find("编辑事件：过河"); !ok {
		t.Fatal(tt.Texts())
	}
}

func TestTimelineDropIndicators(t *testing.T) {
	a, _ := books(t)
	line := mainLine(t, a)
	for _, v := range []event{{title: "甲", moment: "春"}, {title: "乙", moment: "春"}, {title: "丙", moment: "夏"}, {title: "丁", moment: "秋"}} {
		check(t, line.saveEvent(&v))
	}
	tt, _ := mountTimeline(t, a, 1128, 444)
	drag := func(source string, to ui.Point) {
		t.Helper()
		from, ok := tt.Find(source)
		if !ok {
			t.Fatal(source)
		}
		tt.PressButton(from.Center(), 0, 1)
		tt.MoveTo(to)
		if _, ok := tt.Find("插入位置"); !ok {
			t.Fatal("missing insertion cue", tt.Texts())
		}
		tt.ReleaseButton(to, 0)
		tt.Advance(time.Second / 4)
	}
	top, _ := tt.Find("编辑事件：乙")
	drag("编辑事件：甲", ui.Point{X: top.Center().X, Y: top.Y + 12})
	items, err := line.events()
	check(t, err)
	if items[0].title != "乙" || items[1].title != "甲" {
		t.Fatalf("expected insert above target: %v", items)
	}
	middle, _ := tt.Find("时间点：夏")
	drag("拖动时间点：秋", ui.Point{X: middle.X + 18, Y: middle.Center().Y})
	items, err = line.events()
	check(t, err)
	if items[2].title != "丁" || items[3].title != "丙" {
		t.Fatalf("expected insert before target: %v", items)
	}
}

func TestGraphPointerFeedback(t *testing.T) {
	a, _ := books(t)
	for _, name := range []string{"沈乔", "赵霁", "陆山"} {
		check(t, a.savePerson(&person{name: name}))
	}
	tt, _ := mount(t, func() { Characters(a.db, a.id, ui.NewSignal(0)) }, 1128, 444)
	plus, _ := tt.Find("从沈乔新建关系")
	tt.MoveTo(plus.Center())
	tt.Advance(40 * time.Millisecond)
	middle, _ := tt.Find("从沈乔新建关系")
	tt.Advance(200 * time.Millisecond)
	hover, _ := tt.Find("从沈乔新建关系")
	if middle.W <= plus.W || middle.W >= hover.W || hover.W < 1.09*plus.W {
		t.Fatalf("hover widths %f %f %f", plus.W, middle.W, hover.W)
	}
	start, _ := tt.Find("拖动连接沈乔与其他人物")
	from := start.Center()
	to := ui.Point{X: from.X + 150, Y: from.Y}
	tt.PressButton(from, 0, 1)
	tt.MoveTo(to)
	tt.Advance(time.Second / 4)
	preview := tt.Image()
	tt.ReleaseButton(to, 0)
	tt.Advance(time.Second / 4)
	plain := tt.Image()
	changed := 0
	for x := int(from.X) + 24; x < int(to.X)-24; x++ {
		for y := int(from.Y) - 3; y < int(from.Y)+4; y++ {
			if preview.RGBAAt(x, y) != plain.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed < 60 {
		t.Fatalf("temporary link not drawn or not cleared (%d changed pixels)", changed)
	}
}

func TestCalendarHoverMotion(t *testing.T) {
	a, _ := books(t)
	check(t, change(a.db, "INSERT INTO writing_days(book_id,day,millis) VALUES(?,date('now','localtime'),60000)", a.id))
	tt, _ := mount(t, func() { Dashboard(a.db) }, 1200, 800)
	target := "选择 " + time.Now().Format(time.DateOnly)
	box, ok := tt.Find(target)
	if !ok {
		t.Fatal(target)
	}
	// Compare the same control before, during and after the 150ms
	// transition, independent of the platform's font rasterizer.
	sum := func() int {
		img := tt.Image()
		n := 0
		for x := int(box.X); x < int(box.X+box.W); x++ {
			for y := int(box.Y); y < int(box.Y+box.H); y++ {
				c := img.RGBAAt(x, y)
				n += int(c.R) + int(c.G) + int(c.B) + int(c.A)
			}
		}
		return n
	}
	before := sum()
	check(t, tt.Hover(target))
	tt.Advance(50 * time.Millisecond)
	during := sum()
	tt.Advance(150 * time.Millisecond)
	after := sum()
	if during <= min(before, after) || during >= max(before, after) {
		t.Fatalf("%s abrupt hover %d %d %d", target, before, during, after)
	}
}

func TestDashboardLanguageChangeKeepsFilters(t *testing.T) {
	a, _ := books(t)
	tt, click := mount(t, func() { Dashboard(a.db) }, 1280, 800)
	defer tt.SetLocale("")
	click("统计周期")
	click("近 3 个月")
	click("统计作品")
	click("春")
	click("上个月")
	tt.SetLocale("en")
	for _, label := range []string{"Writing Trends", "Daily Breakdown", "Last 3 Months", "春", monthStart(localDay()).AddDate(0, -1, 0).Format("Jan 2006")} {
		if !tt.HasExactText(label) {
			t.Errorf("missing %q after language change", label)
		}
	}
	click("Book Filter")
	click("All Books")
	tt.SetLocale("zh-Hans")
	if !tt.HasExactText("全部作品") || !tt.HasExactText("近 3 个月") {
		t.Fatal("lost the dashboard filters")
	}
}

func TestTimelineLanguageChangeKeepsDraft(t *testing.T) {
	a, _ := books(t)
	tt, click := mountTimeline(t, a, 900, 490)
	defer tt.SetLocale("")
	click("新增事件")
	tt.Type("春雨")
	tt.SetLocale("en")
	tt.Advance(time.Second)
	if !tt.Focused("Event Title") || !tt.HasExactText("Saved") || !tt.HasExactText("1 event") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	if !tt.HasExactText("春雨") || !tt.HasExactText("No time set") {
		t.Fatal(tt.Texts())
	}
}

func TestCharacterLanguageChangeKeepsNames(t *testing.T) {
	a, _ := books(t)
	check(t, a.savePerson(&person{name: "秋"}))
	tt, click := mount(t, func() { Characters(a.db, a.id, ui.NewSignal(0)) }, 1000, 650)
	defer tt.SetLocale("")
	click("新建角色")
	tt.Type("春")
	tt.SetLocale("en")
	if !tt.Focused("Character Name") {
		t.Fatal(tt.Texts())
	}
	click("Save")
	click("New relationship from 秋")
	click("Character in graph 春")
	tt.Type("Friends")
	click("Save")
	tt.SetLocale("zh-Hans")
	if !tt.HasExactText("编辑关系 Friends") {
		t.Fatal(tt.Texts())
	}
}
