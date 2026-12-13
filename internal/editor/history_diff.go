package editor

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	diffui "github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/sergi/go-diff/diffmatchpatch"
)

// Keep the original paragraphs for display. Text offsets and decorations
// use runes, including soft breaks and attachment placeholders.
type versionSide struct {
	paragraphs []richtext.Paragraph
	starts     []int
	text       []rune
	edits      []match
	count      int
}

func (v *versionSide) read(t richtext.Text) *diffui.Buffer {
	source := t.String()
	if source != "" {
		for start, p := range t.Paragraphs() {
			v.starts = append(v.starts, start)
			v.paragraphs = append(v.paragraphs, p)
		}
		// Include a terminator on every paragraph so appending a new one
		// doesn't make the preceding paragraph appear modified.
		source += "\n"
	}
	v.text = []rune(source)
	v.starts = append(v.starts, len(v.text))
	return diffui.NewBuffer(source)
}

type comparisonRow struct {
	diffui.DiffHunk
	changed, folded bool
}

type versionComparison struct {
	old, next versionSide
	rows      []comparisonRow
	blocks    int
}

func compareVersions(current, past richtext.Text) *versionComparison {
	c := &versionComparison{}
	diff := diffui.DiffState{Old: c.old.read(current), New: c.next.read(past)}
	dmp := diffmatchpatch.New()
	deadline := time.Now().Add(100 * time.Millisecond)
	i, j := 0, 0
	unchanged := func(end int) {
		for i < end {
			a, b := c.old.paragraphs[i], c.next.paragraphs[j]
			// Paragraph IDs identify bookmarks, not formatting.
			a.Style.ID, b.Style.ID = "", ""
			c.appendRow(i, i+1, j, j+1, a.Style != b.Style || !slices.Equal(a.Runs, b.Runs))
			i++
			j++
		}
	}
	for _, h := range ui.Untrack(diff.Hunks) {
		unchanged(h.OldStart)
		a, b := c.old.starts[i], c.next.starts[j]
		before, after := c.old.text[a:c.old.starts[h.OldEnd]], c.next.text[b:c.next.starts[h.NewEnd]]
		dmp.DiffTimeout = max(time.Nanosecond, time.Until(deadline))
		for _, edit := range dmp.DiffMainRunes(before, after, true) {
			n := utf8.RuneCountInString(edit.Text)
			switch edit.Type {
			case diffmatchpatch.DiffDelete:
				c.old.edits = append(c.old.edits, match{a, a + n})
				c.old.count += n
				a += n
			case diffmatchpatch.DiffInsert:
				c.next.edits = append(c.next.edits, match{b, b + n})
				c.next.count += n
				b += n
			default:
				a += n
				b += n
			}
		}
		for i < h.OldEnd || j < h.NewEnd {
			x, y := min(i+1, h.OldEnd), min(j+1, h.NewEnd)
			c.appendRow(i, x, j, y, true)
			i, j = x, y
		}
	}
	unchanged(len(c.old.paragraphs))
	// An empty document has no matching final terminator.
	if len(c.old.text) == 0 && c.next.count > 0 {
		c.next.count--
	}
	if len(c.next.text) == 0 && c.old.count > 0 {
		c.old.count--
	}
	c.foldContext()
	return c
}

// Keep related paragraphs in one rich text document so numbering, table
// columns, code backgrounds and quotation bars are continuous.
func (v *versionSide) continues(i int) bool {
	if i == 0 || i == len(v.paragraphs) {
		return false
	}
	a, b := v.paragraphs[i-1].Style, v.paragraphs[i].Style
	return a.List != richtext.NoList && b.List != richtext.NoList ||
		a.Row != richtext.NoRow && b.Row == richtext.BodyRow ||
		a.CodeBlock && b.CodeBlock || a.Quote && b.Quote
}

func (c *versionComparison) appendRow(a, b, x, y int, changed bool) {
	if c.old.continues(a) || c.next.continues(x) {
		prev := &c.rows[len(c.rows)-1]
		prev.OldEnd, prev.NewEnd = b, y
		prev.changed = prev.changed || changed
		return
	}
	c.rows = append(c.rows, comparisonRow{DiffHunk: diffui.DiffHunk{OldStart: a, OldEnd: b, NewStart: x, NewEnd: y}, changed: changed})
}

// Keep two rows of context around each group of changes. A folded range
// opens as one pair of documents, even when it contains many paragraphs.
func (c *versionComparison) foldContext() {
	rows := c.rows
	c.rows = nil
	for i := 0; i < len(rows); {
		r := rows[i]
		if r.changed {
			if i == 0 || !rows[i-1].changed {
				c.blocks++
			}
			c.rows = append(c.rows, r)
			i++
			continue
		}
		start := i
		for i < len(rows) && !rows[i].changed {
			i++
		}
		a, b := start, i
		if start > 0 {
			a += 2
		}
		if i < len(rows) {
			b -= 2
		}
		if a >= b {
			c.rows = append(c.rows, rows[start:i]...)
			continue
		}
		group := rows[a]
		group.OldEnd, group.NewEnd = rows[b-1].OldEnd, rows[b-1].NewEnd
		group.folded = start > 0 || i < len(rows)
		c.rows = append(c.rows, rows[start:a]...)
		c.rows = append(c.rows, group)
		c.rows = append(c.rows, rows[b:i]...)
	}
}
