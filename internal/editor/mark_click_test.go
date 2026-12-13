package editor

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestClickMarkedText(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 900, 640)
	defer tt.Close()
	tt.Type("春风拂面")
	session.Select(0, 2)
	session.setHighlight(s.Hex("#60a5fa"))
	session.Select(2, 4)
	if err := session.saveMark(mark{title: "伏笔", note: "末章呼应", color: "#60a5fa"}); err != nil {
		t.Fatal(err)
	}
	session.Select(0, 0)
	tt.Type("🌱")

	body := bounds(t, tt, "正文")
	at := func(i int, dx float32) ui.Point {
		t.Helper()
		session.Select(i, i)
		tt.Frame()
		r, ok := session.doc.CaretRect()
		if !ok {
			t.Fatalf("caret %d is not visible", i)
		}
		return ui.Point{X: body.X + r.X + dx, Y: body.Y + r.Y + r.H/2}
	}
	// The last half of 风 and first half of 拂 share a caret position.
	first, last := at(3, 3), at(5, -3)
	for _, p := range []ui.Point{at(3, -3), at(5, 40)} {
		tt.ClickAt(p)
		if tt.HasText("伏笔") {
			t.Fatalf("plain highlight or blank space at %v opened the mark", p)
		}
	}
	tt.Drag(first, last)
	if a, b := session.doc.Selection(); a != 3 || b != 5 || tt.HasText("伏笔") {
		t.Fatalf("drag should only select the text: %d..%d, %v", a, b, tt.Texts())
	}

	tt.ClickAt(first)
	if !tt.HasText("伏笔") || !tt.HasText("末章呼应") || !tt.Focused("正文") {
		t.Fatal("mark details missing or stole focus", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("伏笔") || !tt.Focused("正文") {
		t.Fatalf("Escape should return to writing: focused=%t, %v", tt.Focused("正文"), tt.Texts())
	}
	tt.ClickAt(last)
	click(t, tt, "编辑标记")
	if field, ok := tt.AccessNamed("标记备注"); !ok || field.Value != "末章呼应" {
		t.Fatal("editor did not load the clicked mark", field.Value)
	}
	click(t, tt, "标记备注")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("改在下章")
	click(t, tt, "保存")
	tt.ClickAt(last)
	if !tt.HasText("改在下章") || tt.HasText("末章呼应") {
		t.Fatal("details did not refresh after editing", tt.Texts())
	}
	tt.Type("。")
	if tt.HasText("伏笔") || session.doc.Text().String() != "🌱春风拂面。" {
		t.Fatal("typing should dismiss the details and continue at the clicked caret")
	}
}
