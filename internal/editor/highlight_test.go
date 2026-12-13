package editor

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func pickHighlight(t *testing.T, tt *ui.Tester, hex string) {
	t.Helper()
	click(t, tt, "高亮颜色")
	click(t, tt, "十六进制")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(hex)
}

func TestCustomHighlight(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(session.View, 900, 720)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	defer tt.SetLocale("")
	tt.Type("春风十里")
	session.Select(1, 2)
	tt.Frame()
	click(t, tt, "粗体")
	session.Select(3, 1)
	tt.Frame()
	click(t, tt, "高亮")
	before := session.doc.Text()
	if before.AttributesAt(1).Background != s.Hex("#fbbf24").Alpha(.42) {
		t.Fatal("expected the default yellow highlight")
	}

	pickHighlight(t, tt, "#3e9acf")
	click(t, tt, "应用")
	want := s.Hex("#3e9acf").Alpha(.42)
	colored := session.doc.Text()
	if a, b := session.doc.Selection(); a != 3 || b != 1 || !tt.Focused("正文") || !tt.Checked("高亮") {
		t.Fatalf("lost selection, focus or highlight state after applying color: %d..%d", a, b)
	}
	if colored.AttributesAt(1).Background != want || colored.AttributesAt(2).Background != want ||
		!colored.AttributesAt(1).Bold() || colored.AttributesAt(2).Bold() ||
		colored.AttributesAt(0).Background.IsSet() || colored.AttributesAt(3).Background.IsSet() {
		t.Fatal("recoloring changed other marks or the wrong range", colored.Paragraphs())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !session.doc.Text().Equal(before) {
		t.Fatal("one undo should restore the previous highlight")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	version := session.doc.Version()
	pickHighlight(t, tt, "#b487dc")
	tt.Key(0, ui.KeyEscape)
	if !tt.Focused("正文") || session.doc.Version() != version || !session.doc.Text().Equal(colored) {
		t.Fatal("cancelling the picker changed the document or lost focus")
	}
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	reopened := reopenSession(t, session)
	if !reopened.doc.Text().Equal(colored) {
		t.Fatal("custom highlight did not survive reopening")
	}
	window := ui.NewTester(reopened.View, 900, 720)
	defer window.Close()
	reopened.Select(1, 3)
	window.Frame()
	click(t, window, "高亮颜色")
	click(t, window, "移除高亮")
	if attr := reopened.doc.Text().AttributesAt(1); attr.Background.IsSet() || !attr.Bold() || window.Checked("高亮") {
		t.Fatal("removal should clear only the highlight", attr)
	}
	window.Key(ui.Cmd|ui.Shift, ui.KeyH)
	if !reopened.doc.Text().Equal(colored) {
		t.Fatal("shortcut did not reuse the last applied color")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestMixedHighlightAndOpacity(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(session.View, 800, 720)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	defer tt.SetLocale("")
	tt.Type("春风\n细雨")
	session.Select(0, 2)
	tt.Frame()
	pickHighlight(t, tt, "#60a5fa80")
	click(t, tt, "应用")
	click(t, tt, "高亮颜色")
	if hex, ok := tt.AccessNamed("十六进制"); !ok || hex.Value != "#60a5fa80" {
		t.Fatal("reopening changed the chosen opacity", hex.Value)
	}
	tt.Key(0, ui.KeyEscape)
	session.Select(0, 5)
	tt.Frame()
	if tt.Checked("高亮") {
		t.Fatal("only the first line is highlighted")
	}
	click(t, tt, "高亮")
	want := s.Hex("#60a5fa80").Alpha(.42)
	if !tt.Checked("高亮") || session.doc.Text().AttributesAt(0).Background != want || session.doc.Text().AttributesAt(4).Background != want {
		t.Fatal("mixed selection did not take the chosen color and opacity")
	}
	click(t, tt, "高亮")
	if session.doc.Text().AttributesAt(0).Background.IsSet() || session.doc.Text().AttributesAt(4).Background.IsSet() {
		t.Fatal("toggle did not clear the whole selection")
	}
}
