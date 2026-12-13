package studio

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCharacterFormLayoutAndNaming(t *testing.T) {
	b, _ := books(t)
	tt, click := mount(t, func() { Characters(b.db, b.id, ui.NewSignal(0)) }, 960, 660)
	click("新建角色")
	box := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		return r
	}
	avatar, name, picker := box("选择头像"), box("角色姓名"), box("取名助手")
	role, bio := box("角色定位"), box("角色描述")
	if avatar.X+avatar.W > role.X || name.X+name.W > picker.X || name.Y+name.H/2 != picker.Y+picker.H/2 ||
		bio.X != avatar.X || bio.X+bio.W != role.X+role.W || bio.Y < avatar.Y+avatar.H {
		t.Fatalf("misaligned character form: %v %v %v %v %v", avatar, name, picker, role, bio)
	}
	tt.Type("  林听澜")
	if !tt.HasExactText("林") || box("取名助手") != picker {
		t.Fatal("typing should update the avatar without moving the name picker")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if save, ok := tt.AccessNamed("保存"); !ok || !save.Disabled || tt.HasExactText("林") {
		t.Fatal("clearing the name should reset the avatar and disable saving")
	}
	click("取名助手")
	for _, label := range tt.Texts() {
		if candidate, ok := strings.CutPrefix(label, "使用 "); ok {
			click(label)
			click("保存")
			people, err := b.people()
			check(t, err)
			if len(people) != 1 || people[0].name != candidate {
				t.Fatal("generated name was not saved", people)
			}
			return
		}
	}
	t.Fatal("no name suggestions in the character editor")
}

func TestCharacterFormRemoveAvatar(t *testing.T) {
	b, _ := books(t)
	check(t, b.savePerson(&person{name: "阿青", avatar: "raw"}))
	tt, click := mount(t, func() { Characters(b.db, b.id, ui.NewSignal(0)) }, 960, 660)
	click("更多角色操作：阿青")
	click("编辑角色")
	click("移除")
	if !tt.HasExactText("阿") || tt.HasExactText("移除") {
		t.Fatal("removing the avatar should reveal the initial")
	}
	click("保存")
	people, err := b.people()
	check(t, err)
	if len(people) != 1 || people[0].avatar != "" || people[0].name != "阿青" {
		t.Fatal(people)
	}
}
