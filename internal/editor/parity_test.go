package editor

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
)

func TestTypographyKeepsIDsAndMarks(t *testing.T) {
	text := richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "title", Heading: 1}, Runs: []richtext.Run{
			{Text: "书"}, {Text: "Qwrite2版,  一", Attributes: richtext.Attributes{Weight: 700}}, {Text: "! \"你好\""},
		}},
		richtext.Paragraph{}, richtext.Paragraph{},
		richtext.Paragraph{Style: richtext.ParagraphStyle{ID: "code", CodeBlock: true}, Runs: []richtext.Run{{Text: "你word,   好!"}}},
		richtext.Paragraph{}, richtext.Paragraph{},
	)
	doc := richtext.NewDocument(text)
	rules := defaults().Formatting
	rules.SpaceLatin, rules.ChinesePunctuation = true, true
	if n := formatText(doc, rules); n == 0 {
		t.Fatal("no formatting changes")
	}
	got := doc.Text()
	if got.String() != "书 Qwrite2 版， 一! “你好”\n\n你word,   好!\n" || !got.AttributesAt(2).Bold() || got.ParagraphStyleAt(0).ID != "title" || got.ParagraphStyleAt(got.Len()-1).ID != "code" {
		t.Fatalf("bad formatting: %q, %v", got.String(), got.ParagraphStyleAt(got.Len()-1))
	}
	if n := formatText(doc, rules); n != 0 {
		t.Fatalf("formatting is not idempotent, %d", n)
	}
	doc.Undo()
	if !doc.Text().Equal(text) {
		t.Fatal("expected one undo")
	}
	rules.EmptyLines = "remove"
	doc.SetText(richtext.NewText("\n\n"))
	formatText(doc, rules)
	if doc.Text().Len() != 0 || doc.Text().ParagraphCount() != 1 {
		t.Fatal("must keep one paragraph")
	}
}

func TestInputAids(t *testing.T) {
	preferencesDir(t)
	opt := defaults()
	opt.Formatting.QuoteAfterColon = true
	opt.Formatting.PeriodOnEnter = true
	if err := preferences.Set("editor", opt); err != nil {
		t.Fatal(err)
	}
	session, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("她说")
	tt.Type(":")
	if got := session.doc.Text().String(); got != "她说：“”" {
		t.Fatalf("colon pair: %q", got)
	}
	tt.Type("《")
	tt.Type("山")
	tt.Type("》")
	tt.Type("”")
	if got := session.doc.Text().String(); got != "她说：“《山》”" {
		t.Fatalf("paired quotes: %q", got)
	}
	tt.Type("后来")
	tt.Key(0, ui.KeyEnter)
	tt.Type("续")
	if got := session.doc.Text().String(); got != "她说：“《山》”后来。\n续" {
		t.Fatalf("period on enter: %q", got)
	}
	tt.Compose("han", 3)
	if got := session.doc.Text().String(); got != "她说：“《山》”后来。\n续" {
		t.Fatalf("composition changed text: %q", got)
	}
}

func TestChapterEnter(t *testing.T) {
	preferencesDir(t)
	o := defaults()
	o.Formatting.Threshold = 2
	o.Formatting.PeriodOnEnter = true
	if err := preferences.Set("editor", o); err != nil {
		t.Fatal(err)
	}
	session := openSession(t)
	chapters := 0
	session.OnNextChapter = func() { chapters++ }
	tt := ui.NewTester(session.View, 900, 600)
	defer tt.Close()

	tt.Type("初雪")
	if !tt.HasText("已达分章阈值") {
		t.Fatalf("missing chapter threshold: %v", tt.Texts())
	}
	session.Select(1, 1)
	tt.Key(0, ui.KeyEnter)
	if got := session.doc.Text().String(); got != "初。\n雪" || chapters != 0 {
		t.Fatalf("Enter inside a chapter: %q, splits=%d", got, chapters)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyEnter)
	if chapters != 0 || tt.HasText("已达分章阈值") {
		t.Fatal("replacing a selection should clear the threshold notice")
	}
	tt.Type("风起")
	tt.Compose("le", 2)
	tt.Key(0, ui.KeyEnter)
	if chapters != 0 {
		t.Fatal("confirming IME composition started a new chapter")
	}
	tt.Type("了")
	tt.Key(0, ui.KeyEnter)
	if got := session.doc.Text().String(); got != "\n风起了。" || chapters != 1 {
		t.Fatalf("expected only a final period before splitting: %q, splits=%d", got, chapters)
	}
}

func TestFindModes(t *testing.T) {
	for _, tc := range []struct {
		q    query
		want []match
	}{
		{query{term: "cat"}, []match{{1, 4}, {5, 8}, {10, 13}}},
		{query{term: "cat", whole: true}, []match{{1, 4}, {10, 13}}},
		{query{term: "cat", whole: true, matchCase: true}, []match{{10, 13}}},
		{query{term: "[cC]atS?", regex: true}, []match{{1, 4}, {5, 9}, {10, 13}}},
		{query{term: "江", whole: true}, []match{{17, 18}}},
		{query{term: "a*", regex: true}, []match{{2, 3}, {6, 7}, {11, 12}}},
	} {
		got, err := tc.q.search("🌱Cat cats cat 江南 江")
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("query %+v: %v, %v", tc.q, got, err)
		}
	}
	session, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("山1山23")
	tt.Key(ui.Cmd, ui.KeyF)
	click(t, tt, "正则表达式")
	if err := tt.Focus("检索正文"); err != nil {
		t.Fatal(err)
	}
	tt.Type("[")
	if !tt.HasText("正则表达式无效") {
		t.Fatal(tt.Texts())
	}
	tt.Type("0-9]+")
	if !tt.HasText("1/2") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Shift, ui.KeyEnter)
	if a, b := session.doc.Selection(); a != 3 || b != 5 {
		t.Fatalf("previous result: %d:%d", a, b)
	}
	click(t, tt, "替换")
	if err := tt.Focus("替换为"); err != nil {
		t.Fatal(err)
	}
	tt.Type("星")
	click(t, tt, "替换当前")
	if a, b := session.doc.Selection(); a != 1 || b != 2 {
		t.Fatalf("next result: %d:%d", a, b)
	}
	click(t, tt, "全部替换")
	click(t, tt, "关闭检索")
	if got := session.doc.Text().String(); got != "山星山星" {
		t.Fatal(got)
	}
}

func TestSelectionActions(t *testing.T) {
	session, tt := setup(t, func(document.Draft) error { return nil })
	tt.Type("链接")
	tt.Key(ui.Cmd, ui.KeyA)
	if _, ok := tt.Find("行内代码"); ok {
		t.Error("unexpected inline code action")
	}
	for _, label := range []string{"粗体", "斜体", "下划线", "删除线", "高亮", "链接"} {
		click(t, tt, label)
	}
	tt.Type("javascript:bad")
	click(t, tt, "应用")
	if !tt.HasText("仅支持") {
		t.Fatal("unsafe link accepted")
	}
	if err := tt.Focus("输入链接地址"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("example.org")
	click(t, tt, "应用")
	attr := session.doc.Text().AttributesAt(0)
	if !attr.Bold() || !attr.Italic || !attr.Underline || !attr.Strikethrough || attr.Code || attr.Background == (s.Color{}) || attr.Link != "https://example.org" {
		t.Fatalf("format: %+v", attr)
	}
	click(t, tt, "清除格式")
	if session.doc.Text().AttributesAt(0) != (richtext.Attributes{}) {
		t.Fatal("stale formatting")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if session.doc.Text().AttributesAt(0) != attr {
		t.Fatal("bad undo")
	}
}

func TestMarkLifecycle(t *testing.T) {
	session := openSession(t)
	db := session.db
	selected := ui.NewSignal(session)
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(225)).Children(func() { Marks(selected.Get) })
			editorView(session)
		})
	}, 1280, 650)
	defer tt.Close()
	tt.Type("隐秘的峡谷")
	tt.Key(ui.Cmd, ui.KeyA)
	click(t, tt, "添加标记")
	tt.Type("伏笔")
	click(t, tt, "颜色 #60a5fa")
	if err := tt.Focus("标记备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("末章呼应")
	click(t, tt, "保存")
	if !tt.HasText("末章呼应") || session.doc.Text().AttributesAt(0).Tag == "" {
		t.Fatalf("mark not created: %v", tt.Texts())
	}
	// Inspect the painted line above the glyphs, away from the caret.
	markPixel := func() color.RGBA {
		t.Helper()
		session.Select(2, 2)
		tt.Advance(300 * time.Millisecond)
		body := bounds(t, tt, "正文")
		r, ok := session.doc.CaretRect()
		if !ok {
			t.Fatal("marked passage not visible")
		}
		return tt.Image().RGBAAt(int(body.X+r.X)+6, int(body.Y+r.Y)+3)
	}
	if c := markPixel(); c.B <= c.R {
		t.Fatalf("missing blue mark: %v", c)
	}
	click(t, tt, "伏笔")
	if a, b := session.doc.Selection(); a != 0 || b != 5 || !tt.Focused("正文") {
		t.Fatalf("mark did not select its passage: %d..%d", a, b)
	}
	click(t, tt, "编辑标记")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("线索")
	click(t, tt, "颜色 #f472b6")
	click(t, tt, "保存")
	if !tt.HasText("线索") {
		t.Fatal(tt.Texts())
	}
	pink := markPixel()
	if pink.R <= pink.B {
		t.Fatalf("mark did not change to pink: %v", pink)
	}
	click(t, tt, "删除标记")
	if markPixel() == pink {
		t.Fatal("removed mark still painted")
	}
	if !tt.HasText("暂无标记") {
		t.Fatal(tt.Texts())
	}
	trash, err := Recycled(db)
	if err != nil || len(trash) != 1 || trash[0].Title != "线索" || trash[0].Meta != "末章呼应" || trash[0].MarkerColor != "#f472b6" {
		t.Fatalf("trash %v, %v", trash, err)
	}
	if err := RecycleAction(db, trash[0], false); err != nil {
		t.Fatal(err)
	}
	if c := markPixel(); c != pink {
		t.Fatalf("restoring the mark did not restore its decoration: pink=%v, got %v", pink, c)
	}
	if marks, err := session.marks(); err != nil || len(marks) != 1 || marks[0].note != "末章呼应" {
		t.Fatalf("restored marks: %v, %v", marks, err)
	}
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("本次 +5") || !tt.HasText("今日 5") {
		t.Fatal(tt.Texts())
	}
	if issues := tt.Untracked(); len(issues) > 0 {
		t.Fatal(issues)
	}
}

func TestBackgroundImportAndPaint(t *testing.T) {
	preferencesDir(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "原图.png")
	data := image.NewRGBA(image.Rect(0, 0, 48, 48))
	draw.Draw(data, data.Bounds(), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	f, err := os.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, data); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	imported, err := importBackground(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(input); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("not an image"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := importBackground(input); err == nil {
		t.Fatal("invalid image was accepted")
	}
	o := defaults()
	o.Image = imported.path
	o.ImageOpacity = .8
	o.Guides = true
	o.Fit = "tile"
	if err := preferences.Set("editor", o); err != nil {
		t.Fatal(err)
	}
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 1000, 760)
	defer tt.Close()
	tt.Type("初雪")
	for deadline := time.Now().Add(3 * time.Second); currentBackground.path != imported.path; {
		if time.Now().After(deadline) {
			t.Fatal("saved background did not load")
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if pixel := tt.Image().RGBAAt(88, 166); pixel.R <= pixel.G+100 {
		t.Fatalf("background not visible: %v", pixel)
	}
	session.Select(1, 1)
	tt.Frame()
	at, ok := session.doc.CaretRect()
	if !ok || at.X < 40 || session.doc.Text().String() != "初雪" {
		t.Fatalf("opening paragraph indent: %v %v", at, ok)
	}
	o.Indent = 0
	o.GuideStyle = "wavy"
	o.Fit = "contain"
	if err := preferences.Set("editor", o); err != nil {
		t.Fatal(err)
	}
	preferenceChanges.Set(preferenceChanges.Peek() + 1)
	tt.Frame()
	left, ok := session.doc.CaretRect()
	if !ok || left.X+30 > at.X {
		t.Fatalf("indent adjustment: %v to %v", at, left)
	}
	if pixel := tt.Image().RGBAAt(88, 166); int(pixel.R) > int(pixel.G)+100 {
		t.Fatalf("new fit not applied: %v", pixel)
	}
	body := session.body.ID()
	click(t, tt, "编辑器自定义")
	click(t, tt, "背景与辅助线")
	if !tt.Checked("居中") {
		t.Fatal("image should start centered")
	}
	click(t, tt, "左上角")
	if pixel := tt.Image().RGBAAt(88, 166); int(pixel.R) <= int(pixel.G)+100 {
		t.Fatalf("image did not move to the left edge: %v", pixel)
	}
	tt.Key(0, ui.KeyDown)
	if !tt.Checked("左侧居中") || readSettings().ImagePosition != 3 {
		t.Fatal("down did not move the image position by one row")
	}
	click(t, tt, "重置图片对齐")
	if !tt.Checked("居中") || readSettings().ImagePosition != defaults().ImagePosition || session.body.ID() != body {
		t.Fatal("resetting image position failed or remounted the editor")
	}
	click(t, tt, "移除")
	if readSettings().Image != "" || currentBackground.bitmap != nil || !tt.HasText("导入") {
		t.Fatal("removing the background should release the image and restore the import button")
	}
}
