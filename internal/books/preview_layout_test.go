package books

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func TestPreviewParagraphIndent(t *testing.T) {
	body := "山\n\n山\u2028山\n　　山\n 山\n" + strings.Repeat("山", 20)
	spans := previewSpans(body)
	var text strings.Builder
	for _, span := range spans {
		text.WriteString(span.Text)
	}
	if text.String() != richtext.NewText(body).PlainText() {
		t.Fatalf("preview changed the selectable text: %q", text.String())
	}
	lines := ui.ShapeRichText(spans, s.FontSize(previewFontSize), 120).Lines
	if len(lines) < 8 || len(lines[1].Glyphs) != 0 {
		t.Fatal("expected a blank line and a wrapped final paragraph")
	}
	const indent = 2 * previewFontSize
	for _, pos := range []struct {
		line, glyph int
		x           float32
	}{
		{0, 0, indent}, {2, 0, indent}, {3, 0, 0}, // Opening, after a blank, soft break.
		{4, 2, indent}, {5, 1, indent}, // Full-width and regular spaces.
		{6, 0, indent}, {7, 0, 0}, // Wrapped paragraph.
	} {
		glyphs := lines[pos.line].Glyphs
		if len(glyphs) <= pos.glyph || glyphs[pos.glyph].X != pos.x {
			t.Errorf("line %d: expected text to start at %g", pos.line, pos.x)
		}
	}
}

func TestPreviewScrollbarAtWindowEdge(t *testing.T) {
	db := setup(t)
	book, err := library.CreateBook(db, library.NewBook("北方"))
	check(t, err)
	nodes, err := library.Nodes(db, book.ID)
	check(t, err)
	body := strings.Repeat("天色将暮，远处一片灯火。\n", 60)
	check(t, document.Save(db, document.Draft{ID: nodes[1].DraftID, Text: richtext.NewText(body)}))
	tt := ui.NewTester(func() { Detail(db, ui.NewSignal(0), book.ID, func(string) {}, func(library.Book, int64) {}) }, 1200, 800)
	t.Cleanup(tt.Close)
	for _, width := range []float32{1200, 880, 1800} {
		tt.Resize(width, 800)
		tt.Advance(300 * time.Millisecond)
		start := controlBox(t, tt, body)
		from := ui.Point{X: width - 1, Y: start.Y}
		tt.Drag(from, ui.Point{X: from.X, Y: from.Y + 65})
		tt.Advance(300 * time.Millisecond)
		if after := controlBox(t, tt, body); after.Y >= start.Y {
			t.Errorf("scrollbar could not be dragged at width %g", width)
		}
		tt.Scroll(ui.Point{X: width / 2, Y: start.Y}, 0, -start.H)
		tt.Advance(300 * time.Millisecond)
	}
}
