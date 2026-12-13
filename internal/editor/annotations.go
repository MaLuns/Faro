package editor

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type match struct{ start, end int }

// These decorations only affect layout. They never enter the saved text,
// overwrite user highlights or create a formatting undo step.
type annotations struct {
	byParagraph map[int][]match
	first       int
	style       s.Attr
	version     *ui.Signal[int]
}

func newAnnotations(style s.Attr) *annotations {
	return &annotations{style: style, version: ui.NewSignal(0)}
}

func (a *annotations) set(source string, hits []match) {
	a.byParagraph = make(map[int][]match)
	at, index := 0, 0
	for line := range strings.SplitSeq(source, "\n") {
		if len(hits) == 0 {
			break
		}
		end := at + utf8.RuneCountInString(line)
		for len(hits) > 0 && hits[0].start < end {
			m := hits[0]
			if m.end > at {
				a.byParagraph[index] = append(a.byParagraph[index], match{max(0, m.start-at), min(m.end, end) - at})
			}
			if m.end > end {
				break
			}
			hits = hits[1:]
		}
		at = end + 1
		index++
	}
	a.version.Set(a.version.Peek() + 1)
}

func (a *annotations) paint(index int, spans []ui.Span) []ui.Span {
	hits := a.byParagraph[a.first+index]
	if len(hits) == 0 {
		return spans
	}
	var out []ui.Span
	pos := 0
	for _, span := range spans {
		start := 0
		marked := false
		for bytePos := range span.Text {
			for len(hits) > 0 && pos >= hits[0].end {
				hits = hits[1:]
			}
			on := len(hits) > 0 && pos >= hits[0].start
			if marked != on {
				if bytePos > start {
					part := span
					part.Text = span.Text[start:bytePos]
					if marked {
						part.Style = s.Of(part.Style, a.style)
					}
					out = append(out, part)
				}
				start, marked = bytePos, on
			}
			pos++
		}
		span.Text = span.Text[start:]
		if marked {
			span.Style = s.Of(span.Style, a.style)
		}
		out = append(out, span)
	}
	return out
}
