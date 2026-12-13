package studio

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func graphBox(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("missing %q in %v", label, tt.Texts())
	}
	return r
}

func checkPoint(t *testing.T, got, want ui.Point) {
	t.Helper()
	if abs32(got.X-want.X) > 1 || abs32(got.Y-want.Y) > 1 {
		t.Fatalf("point = %v, want %v", got, want)
	}
}

func TestGraphMoveAndFit(t *testing.T) {
	b, _ := books(t)
	a, p := person{name: "阿青"}, person{name: "小石"}
	check(t, b.savePerson(&a))
	check(t, b.savePerson(&p))
	check(t, b.saveRelationship(relationship{source: a.id, target: p.id, label: "师徒"}))
	build := func() { Characters(b.db, b.id, ui.NewSignal(0)) }
	tt, click := mount(t, build, 1000, 650)
	center := func(label string) ui.Point { return graphBox(t, tt, label).Center() }
	original := center("图中角色 小石")
	tt.Pinch(original, 1.2)
	checkPoint(t, center("图中角色 小石"), original)
	focus, label := center("图中角色 阿青"), center("编辑关系 师徒")
	tt.PressButton(original, 0, 1)
	tt.MoveTo(ui.Point{X: original.X + 72, Y: original.Y + 20})
	checkPoint(t, center("图中角色 小石"), ui.Point{X: original.X + 72, Y: original.Y + 20})
	checkPoint(t, center("编辑关系 师徒"), ui.Point{X: label.X + 36, Y: label.Y + 10})
	got, err := b.graphPositions()
	check(t, err)
	if len(got) != 0 {
		t.Fatal("drag wrote to the database before release", got)
	}
	end := ui.Point{X: original.X + 160, Y: original.Y + 50}
	tt.MoveTo(end)
	tt.ReleaseButton(end, 0)
	checkPoint(t, center("图中角色 小石"), end)
	checkPoint(t, center("图中角色 阿青"), focus)
	if !tt.HasExactText("从阿青新建关系") {
		t.Fatal("drag changed selection")
	}

	// Drag the selected card from its avatar, off center.
	from := ui.Point{X: focus.X, Y: focus.Y - 24}
	tt.Drag(from, ui.Point{X: from.X - 90, Y: from.Y - 10})
	focus.X -= 90
	focus.Y -= 10
	checkPoint(t, center("图中角色 阿青"), focus)
	click("编辑关系 师徒")
	tt.Type("旧友")
	click("保存")
	checkPoint(t, center("图中角色 阿青"), focus)
	checkPoint(t, center("图中角色 小石"), end)
	click("适应视图")
	fitted := center("图中角色 小石")
	if fitted.X <= original.X {
		t.Fatal("fit discarded the manual layout")
	}
	tt, click = mount(t, build, 1000, 650)
	checkPoint(t, center("图中角色 小石"), fitted)
	click("恢复自动布局")
	click("取消")
	checkPoint(t, center("图中角色 小石"), fitted)
	click("恢复自动布局")
	click("恢复自动布局")
	checkPoint(t, center("图中角色 小石"), original)
	if !tt.HasExactText("编辑关系 旧友") {
		t.Fatal("reset changed relationships")
	}
}

func TestGraphConnectUnselectedCharacters(t *testing.T) {
	b, _ := books(t)
	a, p, q := person{name: "阿青"}, person{name: "小石"}, person{name: "陆山"}
	for _, v := range []*person{&a, &p, &q} {
		check(t, b.savePerson(v))
	}
	tt, click := mount(t, func() { Characters(b.db, b.id, ui.NewSignal(0)) }, 1100, 640)
	center := func(label string) ui.Point { return graphBox(t, tt, label).Center() }
	start := center("拖动连接小石与其他人物")
	tt.Drag(start, center("图中角色 小石"))
	if tt.HasExactText("设置人物关系") {
		t.Fatal("self link opened an editor")
	}
	tt.Drag(start, center("图中角色 陆山"))
	tt.Type("同伴")
	tt.Scroll(center("图中角色 小石"), 30, -16)
	click("放大")
	if !tt.Focused("关系名称") {
		t.Fatal("moving the canvas blurred the editor")
	}
	click("关系详情")
	click("关系说明")
	tt.Type("同行")
	click("保存")
	links, err := b.relationships()
	check(t, err)
	if len(links) != 1 || links[0].source != p.id || links[0].target != q.id || links[0].label != "同伴" || links[0].description != "同行" {
		t.Fatal(links)
	}
	click("编辑关系 同伴")
	if !tt.Focused("关系名称") {
		t.Fatal("new label is obscured", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second / 4)
}

func TestGraphFailedMoveRollsBack(t *testing.T) {
	b, _ := books(t)
	check(t, b.savePerson(&person{name: "阿青"}))
	tt, _ := mount(t, func() { Characters(b.db, b.id, ui.NewSignal(0)) }, 1000, 650)
	_, err := b.db.Execute(t.Context(), "CREATE TRIGGER prevent_move BEFORE INSERT ON graph_positions BEGIN SELECT raise(ABORT,'写入失败'); END")
	check(t, err)
	original := graphBox(t, tt, "图中角色 阿青").Center()
	tt.Drag(original, ui.Point{X: original.X + 120, Y: original.Y})
	tt.Advance(2 * time.Second)
	checkPoint(t, graphBox(t, tt, "图中角色 阿青").Center(), original)
	if tt.HasExactText("恢复自动布局") {
		t.Fatal("failed move persisted")
	}
}

func TestGraphDragRelationshipLabel(t *testing.T) {
	b, _ := books(t)
	a, p, q := person{name: "阿青"}, person{name: "小石"}, person{name: "陆山"}
	for _, v := range []*person{&a, &p, &q} {
		check(t, b.savePerson(v))
	}
	check(t, b.saveRelationship(relationship{source: p.id, target: a.id, label: "师徒", description: "旧识"}))
	before, err := b.relationships()
	check(t, err)
	want := before[0]
	tt, click := mount(t, func() { Characters(b.db, b.id, ui.NewSignal(0)) }, 1100, 640)
	drag := func(name string) {
		t.Helper()
		tt.Drag(graphBox(t, tt, "编辑关系 师徒").Center(), graphBox(t, tt, "图中角色 "+name).Center())
		tt.Advance(time.Second / 4)
	}
	expect := func() {
		t.Helper()
		links, err := b.relationships()
		check(t, err)
		if len(links) != 1 || links[0] != want {
			t.Fatalf("got %v, want %v", links, want)
		}
	}
	drag("阿青")
	drag("小石")
	if tt.HasExactText("关系名称") {
		t.Fatal("dropping on an existing endpoint started an edit")
	}
	drag("陆山")
	if !tt.HasText("陆山 → 阿青") {
		t.Fatal("preview did not identify the new participants", tt.Texts())
	}
	expect()
	click("取消")
	expect()
	drag("陆山")
	click("保存")
	want.source = q.id
	expect()
	click("图中角色 陆山")
	drag("小石")
	click("保存")
	want.target = p.id
	expect()
}
