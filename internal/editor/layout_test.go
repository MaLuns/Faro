package editor

import (
	"bytes"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
)

func TestWritingInsetsFirstFrame(t *testing.T) {
	preferencesDir(t)
	o := defaults()
	o.Width, o.Padding, o.Indent, o.Guides = 640, 48, 0, true
	if err := saveSettings(defaults(), o); err != nil {
		t.Fatal(err)
	}
	doc := richtext.NewText(strings.Repeat("夜幕降临，远处的灯火映在水面上。", 12))
	session := openSessionWithText(t, doc)
	sidebar := ui.NewSignal(float32(200))
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
			ui.Box().Style(s.Width(sidebar.Get))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Show(open, func() { editorView(session) })
			})
		})
	}, 1400, 600)
	defer tt.Close()
	check := func(want float32) {
		t.Helper()
		first := tt.Image()
		caret, ok := session.doc.CaretRect()
		if !ok || caret.X != want {
			t.Errorf("first frame caret %v, want inset %g", caret, want)
		}
		tt.Frame()
		if !bytes.Equal(first.Pix, tt.Image().Pix) {
			next, _ := session.doc.CaretRect()
			t.Errorf("editor changed on second frame, caret %v -> %v", caret, next)
		}
	}
	check(280)
	sidebar.Set(280)
	tt.Frame()
	check(240)
	tt.Resize(1000, 600)
	check(48)
	tt.Resize(800, 600)
	check(20)
	open.Set(false)
	tt.Resize(1400, 600)
	open.Set(true)
	tt.Frame()
	check(240)
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestFindBarLayout(t *testing.T) {
	preferencesDir(t)
	_, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("山前有山")
	tt.Key(ui.Cmd, ui.KeyF)
	for _, width := range []float32{580, 360} {
		tt.Resize(width, 360)
		panel := bounds(t, tt, "检索与替换")
		input := bounds(t, tt, "检索正文")
		if panel.X < 0 || panel.X+panel.W > width || panel.H >= input.H*2 || input.W <= 0 {
			t.Fatalf("expected one row within width %g, got panel %v, input %v", width, panel, input)
		}
		x := panel.X
		for _, name := range []string{"替换", "检索正文", "区分大小写", "全词匹配", "正则表达式", "无结果", "上一处", "下一处", "关闭检索"} {
			r := bounds(t, tt, name)
			if r.X < x || r.X+r.W > panel.X+panel.W || r.Y+r.H/2 != input.Y+input.H/2 {
				t.Fatalf("%s out of line at width %g: %v", name, width, r)
			}
			x = r.X + r.W
		}
		click(t, tt, "替换")
		replacement := bounds(t, tt, "替换为")
		if bounds(t, tt, "检索正文") != input || replacement.X != input.X || replacement.Y < input.Y+input.H {
			t.Fatalf("opening replace moved or misaligned the fields: %v, %v", input, replacement)
		}
		if bounds(t, tt, "替换当前").X != bounds(t, tt, "无结果").X {
			t.Fatal("replace actions should align with the match count")
		}
		click(t, tt, "替换为")
		click(t, tt, "替换")
		if _, ok := tt.Find("替换为"); ok || !tt.Focused("检索正文") || bounds(t, tt, "检索与替换") != panel {
			t.Fatal("collapsing replace did not restore the search row")
		}
	}
	tt.Type("山")
	click(t, tt, "区分大小写")
	click(t, tt, "下一处")
	if !tt.Checked("区分大小写") || !tt.Focused("检索正文") || !tt.HasExactText("2/2") {
		t.Fatal("search controls interrupted typing or navigation", tt.Texts())
	}
}
