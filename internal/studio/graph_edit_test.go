package studio

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestGraphRelationshipEditing(t *testing.T) {
	b, _ := books(t)
	first, second, third := person{name: "阿青"}, person{name: "小石"}, person{name: "陆山"}
	for _, p := range []*person{&first, &second, &third} {
		check(t, b.savePerson(p))
	}
	check(t, b.saveRelationship(relationship{source: first.id, target: second.id, label: "师徒"}))
	links, err := b.relationships()
	check(t, err)
	if len(links) != 1 {
		t.Fatal(links)
	}
	want := links[0]
	expectLink := func() {
		t.Helper()
		links, err := b.relationships()
		check(t, err)
		if len(links) != 1 || links[0] != want {
			t.Fatalf("got %v, want only %v", links, want)
		}
	}
	tt, click := mount(t, func() { Characters(b.db, b.id, ui.NewSignal(0)) }, 1000, 650)
	check(t, tt.RightClick("编辑关系 师徒"))
	tt.Advance(150 * time.Millisecond)
	click("编辑关系")
	click("起始角色")
	click(third.name)
	click("目标角色")
	click(first.name)
	click("关系说明")
	tt.Type("同门多年")
	click("保存")
	want.source, want.target, want.description = third.id, first.id, "同门多年"
	expectLink()

	// The selected character is the target. A rename must keep the direction.
	click("编辑关系 师徒")
	if !tt.Focused("关系名称") || tt.HasExactText("编辑角色关系") {
		t.Fatal("expected a focused inline editor", tt.Texts())
	}
	tt.Type("故交")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second / 4)
	expectLink()
	click("编辑关系 师徒")
	tt.Type("旧友")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second / 4)
	want.label = "旧友"
	expectLink()
	if tt.HasExactText("关系名称") || !tt.HasExactText("编辑关系 旧友") {
		t.Fatal(tt.Texts())
	}
}

func TestGraphDoubleClickCharacter(t *testing.T) {
	b, _ := books(t)
	for _, name := range []string{"阿青", "小石", "陆山"} {
		check(t, b.savePerson(&person{name: name}))
	}
	tt, click := mount(t, func() { Characters(b.db, b.id, ui.NewSignal(0)) }, 1000, 650)
	center := func(name string) ui.Point {
		t.Helper()
		box, ok := tt.Find("图中角色 " + name)
		if !ok {
			t.Fatalf("missing %s in %v", name, tt.Texts())
		}
		return box.Center()
	}
	before := center("陆山")
	tt.ClickCount(before, 1)
	tt.ClickCount(before, 2)
	tt.Advance(time.Second / 4)
	if !tt.HasExactText("编辑角色") || !tt.Focused("角色姓名") {
		t.Fatal("double-click did not open the character editor", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("陆川")
	click("保存")
	if after := center("陆川"); abs32(after.X-before.X) > 1 || abs32(after.Y-before.Y) > 1 {
		t.Fatalf("editing a character moved it from %v to %v", before, after)
	}
}
