package naming

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPick(t *testing.T) {
	names, ok := people(" 欧阳 ", 2, "木 火")
	if !ok || len(names) != 12 {
		t.Fatal("expected twelve names for a valid pattern")
	}
	for _, n := range names {
		if n.parts[0].element != "木" || n.parts[1].element != "火" || n.name != "欧阳"+n.parts[0].char+n.parts[1].char {
			t.Fatal(n)
		}
	}
	names, _ = people("  ", 1, "")
	for _, n := range names {
		if !slices.Contains(surnames, strings.TrimSuffix(n.name, n.parts[0].char)) {
			t.Fatalf("blank surname did not use the dictionary: %q", n.name)
		}
	}
	if _, ok = people("", 2, "山"); ok {
		t.Fatal("accepted incorrect pattern")
	}
	for i := 1; i < len(categories); i++ {
		names = fantasyNames(i, "阁")
		if len(names) != 12 || !strings.HasSuffix(names[0].name, "阁") {
			t.Fatalf("invalid custom suffix results for category %d", i)
		}
	}
}

func suggestionsShown(tt *ui.Tester) []string {
	var names []string
	for _, label := range tt.Texts() {
		if name, ok := strings.CutPrefix(label, "复制 "); ok {
			names = append(names, name)
		}
	}
	return names
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func TestCategorySwitchKeepsLayout(t *testing.T) {
	tt := ui.NewTester(func() { View(ui.NewSignal(true), nil) }, 1200, 800)
	defer tt.Close()
	tt.Advance(250 * time.Millisecond)
	box := func(label string) ui.Rect {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r
	}
	click(t, tt, "姓氏")
	tt.Type("李")
	tt.Key(0, ui.KeyEnter)
	for _, size := range [][2]float32{{1200, 800}, {720, 550}} {
		tt.Resize(size[0], size[1])
		layout := func() [4]ui.Rect {
			return [4]ui.Rect{box("取名助手"), box("人名"), box("换一批"), box("候选名称")}
		}
		before := layout()
		for _, tab := range []string{"地名", "秘籍", "灵药", "法宝", "武功", "人名"} {
			click(t, tt, tab)
			if after := layout(); before != after {
				t.Fatalf("switching to %s moved controls: %v -> %v", tab, before, after)
			}
			if !tt.Checked(tab) || tt.HasExactText("自定义后缀（可选）") != (tab != "人名") || len(suggestionsShown(tt)) != 12 {
				t.Fatal(tab, tt.Texts())
			}
		}
		for _, name := range suggestionsShown(tt) {
			if !strings.HasPrefix(name, "李") {
				t.Fatalf("lost custom surname after switching categories: %s", name)
			}
		}
	}
}

func TestCharacterNamePicker(t *testing.T) {
	open := ui.NewSignal(true)
	var used string
	tt := ui.NewTester(func() { View(open, func(name string) { used = name }) }, 1000, 700)
	defer tt.Close()
	defer tt.SetLocale("")
	click(t, tt, "姓氏")
	tt.Type("欧阳")
	click(t, tt, "名字字数")
	click(t, tt, "双字名")
	click(t, tt, "五行组合")
	tt.Type("木火")
	click(t, tt, "换一批")
	names := suggestionsShown(tt)
	if len(names) != 12 || !tt.HasExactText("五行属木") || !tt.HasExactText("五行属火") {
		t.Fatal(tt.Texts())
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "欧阳") || len([]rune(name)) != 4 {
			t.Fatal(name)
		}
	}
	name := names[1]
	click(t, tt, name)
	tt.SetLocale("en")
	if !tt.Checked("Show the meaning of "+name) || !tt.HasExactText("Element 火") {
		t.Fatal("lost the selected name or its details on language change")
	}
	click(t, tt, "Copy "+name)
	if tt.Clipboard() != name || !open.Peek() {
		t.Fatal("copy should keep the picker open")
	}
	click(t, tt, "Use "+name)
	if open.Peek() || used != name {
		t.Fatal("did not apply the full name")
	}
}

func TestInvalidPatternKeepsNamesAndClearsOnEdit(t *testing.T) {
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() { View(open, nil) }, 1200, 800)
	defer tt.Close()
	defer tt.SetLocale("")
	before := suggestionsShown(tt)
	if len(before) != 12 {
		t.Fatal(before)
	}
	if err := tt.Focus("五行组合"); err != nil {
		t.Fatal(err)
	}
	tt.Type("山")
	for _, button := range []string{"换一批", "人名"} {
		click(t, tt, button)
		if !tt.HasText("五行组合只能") || !slices.Equal(before, suggestionsShown(tt)) {
			t.Fatal("invalid filter discarded the previous candidates")
		}
	}
	tt.SetLocale("en")
	if !tt.HasText("Enter one or two") || !tt.HasExactText("Copy "+before[0]) {
		t.Fatal("language change did not preserve validation and suggestions", tt.Texts())
	}
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("五行组合"); err != nil {
		t.Fatal(err)
	}
	tt.Type("火")
	tt.Frame()
	if tt.HasText("五行组合只能") {
		t.Fatal("error stayed visible while editing")
	}
	click(t, tt, "地名")
	click(t, tt, "人名")
	if len(suggestionsShown(tt)) != 0 || !tt.HasText("五行组合只能") {
		t.Fatal("wrong category after invalid name filter")
	}
}
