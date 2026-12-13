package editor

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestVersionChangeCounts(t *testing.T) {
	for _, tc := range []struct {
		before, after  string
		removed, added int
	}{
		{"🌧️\n江上\n风很轻。\n天亮了", "🌧️\n江上\n风轻。\n天快要亮了", 1, 2},
		{"夜色。", "夜色。\n新段。", 0, 4},
		{"风。", "风。\n", 0, 1},
		{"", "明月", 0, 2},
		{"星光", "", 2, 0},
		{"河畔", "河畔", 0, 0},
	} {
		got := compareVersions(richtext.NewText(tc.before), richtext.NewText(tc.after))
		if got.old.count != tc.removed || got.next.count != tc.added {
			t.Errorf("%q to %q: removed %d, added %d", tc.before, tc.after, got.old.count, got.next.count)
		}
	}
}

func TestVersionDiffLongParagraph(t *testing.T) {
	prefix := strings.Repeat("江水滔滔，", 150) + "船夫"
	before, after := prefix+"走过。", prefix+"不紧不慢走过。"
	old, next := richtext.NewText(before), richtext.NewText(after)
	diff := compareVersions(old, next)
	first := utf8.RuneCountInString(prefix)
	if diff.blocks != 1 || diff.old.count != 0 || diff.next.count != 4 || !slices.Equal(diff.next.edits, []match{{first, first + 4}}) {
		t.Fatalf("expected only the added characters to be highlighted, got %v", diff.next.edits)
	}
	tt := ui.NewTester(func() { defaults().versionDiff("v1", old, next) }, 760, 240)
	defer tt.Close()
	tt.Frame()
	node, ok := tt.AccessByRole(ui.RoleTextField, after)
	if !ok || node.Bounds.Y+node.Bounds.H > 241 {
		t.Fatalf("change at end of paragraph out of view: %v", node.Bounds)
	}
}

func TestVersionDiffNavigation(t *testing.T) {
	context := strings.Repeat("桥下的水面漂着几片落叶。\n", 25)
	current := context + "他向北走。\n" + context + "天亮了。"
	past := context + "他向南走。\n" + context + "天黑了。"
	tt := ui.NewTester(func() { defaults().versionDiff("v1", richtext.NewText(current), richtext.NewText(past)) }, 760, 240)
	defer tt.Close()
	check := func(counter, line string) {
		t.Helper()
		change, ok := tt.AccessByRole(ui.RoleInsertion, line)
		if !tt.HasExactText(counter) || !ok || change.Offscreen {
			t.Fatalf("expected %s at %q, got %v", counter, line, tt.Texts())
		}
	}
	check("1/2", "他向南走。")
	click(t, tt, "下一处差异")
	check("2/2", "天黑了。")
	click(t, tt, "上一处差异")
	check("1/2", "他向南走。")
	if issues := tt.Untracked(); len(issues) != 0 {
		t.Errorf("untracked reads: %v", issues)
	}
}

func TestVersionDiffExpansionAndScroll(t *testing.T) {
	common := "第一段。\n第二段。\n" + strings.Repeat("第六段。\n", 15) + "末段。"
	before := richtext.NewText("清晨。\n" + common)
	after := richtext.NewText("傍晚。\n" + common)
	preferencesDir(t)
	session := openSession(t)
	session.doc.SetText(after)
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	session.doc.SetText(before)
	tt := ui.NewTester(session.View, 1200, 800)
	defer tt.Close()
	click(t, tt, "版本历史")
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "对比版本 v1")
	click(t, tt, "展开 16 段未修改的正文")
	if !tt.HasExactText("预览 v1") || !tt.HasText("第六段。") {
		t.Fatal("missing expanded paragraphs", tt.Texts())
	}
	left, ok := tt.AccessByRole(ui.RoleTextField, "清晨。")
	if !ok {
		t.Fatal("missing current paragraph")
	}
	tt.Scroll(left.Bounds.Center(), 0, 40)
	a, leftFound := tt.AccessByRole(ui.RoleTextField, "清晨。")
	b, rightFound := tt.AccessByRole(ui.RoleTextField, "傍晚。")
	if !leftFound || !rightFound || a.Bounds.Y >= left.Bounds.Y || a.Bounds.Y != b.Bounds.Y {
		t.Fatalf("expected synchronized scroll: %v to %v and %v", left.Bounds, a.Bounds, b.Bounds)
	}
}

func TestHistoryDuringSave(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(session.View, 1200, 800)
	defer tt.Close()
	tt.Type("春")
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	tt.Type("风")
	// The database has committed v2, but the UI has not received its
	// completion callback yet.
	if err := session.write(session.snapshot()); err != nil {
		t.Fatal(err)
	}
	session.pending = &saveJob{version: session.doc.Version()}
	click(t, tt, "版本历史")
	if tt.HasExactText("v2") || !tt.HasExactText("v1") {
		t.Fatal("pending save duplicated the current text in history", tt.Texts())
	}
}

func TestHistoryRowActions(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(session.View, 1200, 800)
	defer tt.Close()
	for _, text := range []string{"江南", "春早", "。"} {
		tt.Type(text)
		if err := session.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	session.Select(0, 2)
	tt.Frame()
	click(t, tt, "版本历史")
	if tt.HasExactText("v3") || tt.HasExactText("预览版本 v3") || !tt.HasExactText("v2") || !tt.HasExactText("v1") {
		t.Fatal("expected only older revisions in the list", tt.Texts())
	}
	if tt.HasExactText("对比") || tt.HasExactText("应用") {
		t.Fatal("history actions visible before hovering")
	}
	if err := tt.Hover("预览版本 v2"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("对比版本 v2") || !tt.HasExactText("应用版本 v2") || tt.HasExactText("应用版本 v1") {
		t.Fatal("wrong actions on hover", tt.Texts())
	}
	apply := bounds(t, tt, "应用版本 v2")
	click(t, tt, "对比版本 v2")
	if !tt.HasExactText("−1") || bounds(t, tt, "应用版本 v2") != apply {
		t.Fatal("comparing the previous version moved the row or showed the wrong changes", tt.Texts())
	}
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	if tt.HasExactText("应用版本 v2") || tt.HasExactText("对比版本 v2") || !tt.HasExactText("应用版本 v1") {
		t.Fatal("actions did not follow the pointer", tt.Texts())
	}
	click(t, tt, "对比版本 v1")
	if !tt.HasExactText("−3") || !tt.HasExactText("预览 v1") || tt.HasExactText("文字相同") {
		t.Fatal("comparison did not follow the selected version", tt.Texts())
	}
	click(t, tt, "预览版本 v2")
	if tt.HasExactText("当前正文") || !tt.HasExactText("预览 v2") {
		t.Fatal("clicking a row did not return to preview", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if a, b := session.doc.Selection(); a != 0 || b != 2 || session.Dirty() || session.Revision() != 3 || !session.doc.CanUndo() {
		t.Fatalf("browsing altered the draft, selection or undo history: %d..%d", a, b)
	}
}
