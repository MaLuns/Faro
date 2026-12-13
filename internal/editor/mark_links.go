package editor

import (
	"iter"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

func (m mark) tag() string { return library.MarkTag(m.id) }

// Resolve only on navigation. Rich text carries the IDs through edits and undo.
// Paragraph breaks can lose attributes when serialized. Join adjacent marked
// paragraphs, but stop before unrelated text if a passage has been copied.
func (m mark) textRange(text richtext.Text) (start, end int) {
	tag := m.tag()
	for pos, run := range text.Runs(0, text.Len()) {
		line := strings.TrimSuffix(run.Text, "\n")
		if line == "" {
			continue
		}
		if !slices.Contains(strings.Fields(run.Attributes.Tag), tag) {
			if end > start {
				break
			}
			continue
		}
		if start == end {
			start = pos
		}
		end = pos + utf8.RuneCountInString(line)
	}
	return start, end
}

// Resolve tags only against live marks in this draft. Recycling a mark hides
// its decoration without touching the underlying text or manual highlights.
type markIndex map[string]mark

func (session *Session) activeMarks() markIndex {
	index := make(markIndex)
	ui.Watch(markVersion.Get, func(int, int) {
		marks, err := session.marks()
		if err != nil {
			design.Error(ui.Current(), err.Error())
			return
		}
		clear(index)
		for _, m := range marks {
			index[m.tag()] = m
		}
	})
	return index
}

func (index markIndex) matching(tags string) iter.Seq[mark] {
	return func(yield func(mark) bool) {
		for tag := range strings.FieldsSeq(tags) {
			if m, ok := index[tag]; ok && !yield(m) {
				return
			}
		}
	}
}

func (index markIndex) style(tags string) s.Attr {
	for m := range index.matching(tags) {
		return s.Of(s.Background(s.Hex(m.color).Alpha(highlightOpacity)), s.Radius(3))
	}
	return s.Of()
}

// MyGo places the caret at the nearest edge of the clicked character on
// press. Resolve the side of that edge on release, after selection dragging.
func (session *Session) markDetails(body ui.Element, index markIndex) {
	doc := session.doc
	open := ui.NewSignal(false)
	at := ui.NewSignal(ui.Rect{})
	var hits []mark
	var press ui.Point
	var click bool
	body.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			click = ev.Button == 0 && ev.Mods == 0 && ev.Clicks == 1
			press = ev.Window
			return
		}
		dx, dy := ev.Window.X-press.X, ev.Window.Y-press.Y
		if ev.Kind == ui.PointerCancel || dx*dx+dy*dy >= 16 {
			click = false
		}
		if ev.Kind != ui.PointerRelease || !click || len(index) == 0 {
			return
		}
		a, b := doc.Selection()
		if a != b {
			return
		}
		r, visible := doc.CaretRect()
		if !visible || ev.Y < r.Y || ev.Y >= r.Y+r.H || ev.X < r.X-r.H || ev.X > r.X+r.H {
			return
		}
		text := doc.Text()
		start, end := text.ParagraphRange(b)
		if ev.X < r.X {
			b--
		}
		if b < start || b >= end {
			return
		}
		attr := text.AttributesAt(b)
		if attr.Link != "" {
			return
		}
		hits = slices.Collect(index.matching(attr.Tag))
		if len(hits) > 0 {
			at.Set(r)
			open.Set(true)
		}
	})

	anchor := ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Width(1),
		s.Left(func() float32 { return at.Get().X }), s.Top(func() float32 { return at.Get().Y }),
		s.Height(func() float32 { return at.Get().H }))
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Style(editorPopover, s.Width(274), s.MaxHeight(240), s.Overflow(s.Scroll), s.Padding(12), s.Gap(8))
		for i, m := range hits {
			if i > 0 {
				ui.Divider().Style(design.Line)
			}
			ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Hex(m.color)))
				ui.Text(m.title).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(600), s.FontSize(14))
				design.IconButton("edit", locales.EditorEditBookmark(), func() {
					open.Set(false)
					session.markDraft.Set(&m)
				}).Style(s.Width(24), s.Height(24))
			})
			if m.note != "" {
				ui.Text(m.note).Style(s.TextColor(design.Secondary), s.FontSize(13), s.NoShrink(true))
			}
		}
	}, ui.Placement{Align: s.Center, Offset: 6, EdgeMargin: 8})
	ui.Watch(doc.Version, func(uint64, uint64) { open.Set(false) })
	ui.Watch(session.scroll.Y, func(float32, float32) { open.Set(false) })
	body.OnKey(func(key ui.KeyEvent) bool {
		if !open.Peek() {
			return false
		}
		open.Set(false)
		return key.Key == ui.KeyEscape
	})
}
