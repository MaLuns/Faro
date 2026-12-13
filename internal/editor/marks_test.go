package editor

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMarkColorInteraction(t *testing.T) {
	selected := ui.NewSignal(defaultHighlightColor)
	tt := ui.NewTesterWith(func() { markColorPicker(selected) }, 300, 64, ui.TesterOptions{ReduceMotion: true})
	defer tt.Close()

	const pink = "颜色 #f472b6"
	r := bounds(t, tt, pink)
	p := r.Center()
	checkPink := func() {
		t.Helper()
		got := tt.Image().RGBAAt(int(p.X), int(p.Y))
		if got.R != 0xf4 || got.G != 0x72 || got.B != 0xb6 {
			t.Errorf("pink swatch changed color under pointer: %v", got)
		}
	}
	tt.MoveTo(p)
	checkPink()
	tt.Press(p, 0)
	checkPink()
	tt.Release(p)
	if r.W != r.H || !tt.Checked(pink) || tt.Checked("颜色 #fbbf24") {
		t.Fatalf("wrong shape or selection after click: %v", r)
	}
	tt.Key(0, ui.KeyLeft)
	if !tt.Checked("颜色 #34d399") || tt.Checked(pink) {
		t.Fatal("left arrow did not move the selection")
	}
}

func TestCustomMarkColor(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 900, 640)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	defer tt.SetLocale("")
	tt.Type("春风")
	tt.Key(ui.Cmd, ui.KeyA)
	click(t, tt, "添加标记")
	tt.Type("伏笔")
	typeColor := func(hex string) {
		t.Helper()
		click(t, tt, "十六进制")
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(hex)
	}
	const custom = "#bc452080"
	click(t, tt, "自定义颜色")
	typeColor(custom)
	click(t, tt, "应用")
	if !tt.Checked("自定义颜色") || tt.Checked("颜色 #fbbf24") {
		t.Fatal("custom and preset colors should be mutually exclusive")
	}
	click(t, tt, "保存")
	marks, err := session.marks()
	if err != nil || len(marks) != 1 || marks[0].color != custom || session.doc.Text().AttributesAt(0).Tag != marks[0].tag() {
		t.Fatalf("custom mark or highlight not saved: %v, %v", marks, err)
	}
	session.markDraft.Set(&marks[0])
	tt.Frame()
	click(t, tt, "自定义颜色")
	if hex, ok := tt.AccessNamed("十六进制"); !ok || hex.Value != custom {
		t.Fatalf("reopening changed the custom color: %q", hex.Value)
	}
	typeColor("#60a5fa")
	tt.Key(0, ui.KeyEscape)
	if !tt.Checked("自定义颜色") {
		t.Fatal("dismissing the picker changed the mark")
	}
	click(t, tt, "自定义颜色")
	typeColor("#60A5FA")
	click(t, tt, "应用")
	if !tt.Checked("颜色 #60a5fa") || tt.Checked("自定义颜色") {
		t.Fatal("switching back to a preset did not clear the custom selection")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestMarkFollowsPassage(t *testing.T) {
	session := openSession(t)
	doc := session.doc
	doc.InsertText("春风\n春风\n又绿江南岸")
	doc.SetSelection(8, 3)
	if err := session.saveMark(mark{title: "第二处", color: "#60a5fa"}); err != nil {
		t.Fatal(err)
	}
	marks, err := session.marks()
	if err != nil || len(marks) != 1 {
		t.Fatal(marks, err)
	}
	m := marks[0]
	check := func(want string) {
		t.Helper()
		text := doc.Text()
		a, b := m.textRange(text)
		if got := text.Slice(a, b).String(); got != want {
			t.Fatalf("linked %d..%d = %q, want %q in %q", a, b, got, want, text.String())
		}
	}
	check("春风\n又绿")
	doc.SetSelection(0, 0)
	doc.InsertText("🍃序\n")
	doc.SetSelection(7, 7)
	doc.InsertText("日")
	doc.SetSelection(6, 7)
	doc.ToggleBold()
	check("春日风\n又绿")
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	reopened := reopenSession(t, session)
	doc = reopened.doc
	check("春日风\n又绿")
	doc.SetSelection(6, 6)
	doc.InsertText("前")
	doc.SetSelection(13, 13)
	doc.InsertText("后")
	check("春日风\n又绿")
	doc.SetSelection(7, 13)
	clearFormatting(doc)
	check("春日风\n又绿")
	doc.InsertText("")
	check("")
	doc.Undo()
	check("春日风\n又绿")
}

func TestOverlappingMarksPreserveHighlight(t *testing.T) {
	session := openSession(t)
	doc := session.doc
	doc.InsertText("春风十里")
	doc.SetSelection(0, 3)
	ink := s.Hex("#a78bfa")
	session.setHighlight(ink)
	if err := session.saveMark(mark{title: "开篇", color: "#60a5fa"}); err != nil {
		t.Fatal(err)
	}
	doc.SetSelection(2, 4)
	if err := session.saveMark(mark{title: "呼应", color: "#34d399"}); err != nil {
		t.Fatal(err)
	}
	marks, err := session.marks()
	if err != nil || len(marks) != 2 {
		t.Fatal(marks, err)
	}
	attr := doc.Text().AttributesAt(2)
	if attr.Background != ink.Alpha(highlightOpacity) {
		t.Fatal("a bookmark overwrote the manual highlight")
	}
	for i, want := range []string{"十里", "春风十"} {
		start, end := marks[i].textRange(doc.Text())
		if got := doc.Text().Slice(start, end).String(); got != want {
			t.Fatalf("overlap changed %q to %q", want, got)
		}
	}
}
