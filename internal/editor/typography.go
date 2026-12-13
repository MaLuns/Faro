package editor

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type formatting struct {
	EmptyLines                                 string
	TrimSpaces, SpaceLatin, ChinesePunctuation bool
	PeriodOnEnter, AutoPair, QuoteAfterColon   bool
	Threshold                                  float64
}

var (
	extraSpaces = regexp.MustCompile(`[ \t]{2,}`)
	quotedHan   = regexp.MustCompile(`"([^"\n]*\p{Han}[^"\n]*)"`)
	punctuation = map[rune]rune{',': '，', ';': '；', ':': '：', '!': '！', '?': '？'}
	pairs       = map[string]string{"(": "()", "（": "（）", "[": "[]", "【": "【】", "{": "{}", "“": "“”", "‘": "‘’", "《": "《》", "「": "「」", "『": "『』", "\"": "“”"}
)

func latin(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' }
func needsSpace(a, b rune) bool {
	return latin(a) && unicode.Is(unicode.Han, b) || latin(b) && unicode.Is(unicode.Han, a)
}

func normalize(text string, f formatting) string {
	if f.TrimSpaces {
		text = extraSpaces.ReplaceAllString(text, " ")
	}
	if !f.SpaceLatin && !f.ChinesePunctuation {
		return text
	}
	var out strings.Builder
	var last rune
	for _, r := range text {
		if f.SpaceLatin && needsSpace(last, r) {
			out.WriteByte(' ')
		}
		if f.ChinesePunctuation {
			if p, ok := punctuation[r]; ok && (unicode.Is(unicode.Han, last) || (r == '?' || r == '!') && (last == '”' || last == '’')) {
				r = p
			}
		}
		out.WriteRune(r)
		last = r
	}
	if f.ChinesePunctuation {
		return quotedHan.ReplaceAllString(out.String(), "“$1”")
	}
	return out.String()
}

// Normalise each run separately to retain its attributes. A space crossing
// two runs is independent of either format. Process the original coordinates
// in reverse so the whole operation can be undone as a single edit.
func formatText(doc *richtext.Document, f formatting) int {
	type change struct {
		start, end int
		text       string
		attr       richtext.Attributes
	}
	var changes []change
	previousEmpty := false
	t := doc.Text()
	for pos, paragraph := range t.Paragraphs() {
		style := paragraph.Style
		empty := len(paragraph.Runs) == 0 && style.Heading == 0 && style.List == 0 && !style.Quote && !style.CodeBlock && style.Row == 0
		if empty && (f.EmptyLines == "remove" || f.EmptyLines == "collapse" && previousEmpty) {
			changes = append(changes, change{start: pos, end: pos + 1})
		}
		previousEmpty = empty
		if style.CodeBlock || style.Row != 0 {
			continue
		}
		var last rune
		for _, run := range paragraph.Runs {
			first, _ := utf8.DecodeRuneInString(run.Text)
			if f.SpaceLatin && needsSpace(last, first) {
				changes = append(changes, change{start: pos, end: pos, text: " "})
			}
			end := pos + utf8.RuneCountInString(run.Text)
			if next := normalize(run.Text, f); next != run.Text {
				changes = append(changes, change{pos, end, next, run.Attributes})
			}
			pos = end
			last, _ = utf8.DecodeLastRuneInString(run.Text)
		}
	}
	if len(changes) == 0 {
		return 0
	}
	count := 0
	doc.Edit(func(e *richtext.Edit) {
		for _, c := range slices.Backward(changes) {
			if c.end > e.Text().Len() {
				if c.start == 0 {
					continue
				}
				c.start--
				c.end--
			}
			e.ReplaceString(c.start, c.end, c.text, c.attr)
			count++
		}
	})
	return count
}

func (s *Session) enter(f formatting) bool {
	a, b := s.doc.Selection()
	if a != b {
		return false
	}
	t := s.doc.Text()
	period := f.PeriodOnEnter && needsPeriod(t, a)
	if a == t.Len() && s.chapterLimitReached() {
		if period {
			s.doc.InsertText("。")
		}
		s.OnNextChapter()
		return true
	}
	if period {
		s.doc.InsertText("。\n")
	}
	return period
}

func needsPeriod(t richtext.Text, a int) bool {
	style := t.ParagraphStyleAt(a)
	if style.CodeBlock || style.Quote || style.List != 0 || style.Row != 0 {
		return false
	}
	start, _ := t.ParagraphRange(a)
	line := strings.TrimRightFunc(t.Slice(start, a).String(), unicode.IsSpace)
	last, _ := utf8.DecodeLastRuneInString(line)
	return line != "" && !strings.ContainsRune("。！？!?…；;：:,，.", last)
}

// The rich-text editor reports committed changes. Compare against the
// previous selection so multi-character commits, deletion and undo pass
// through unchanged. Neither IME pre-edit nor a cursor move edits the text.
func punctuationInput(doc *richtext.Document, f formatting) func() {
	if !f.AutoPair && !f.QuoteAfterColon {
		return nil
	}
	type state struct{ a, b, n int }
	previous := state{}
	ui.Watch(func() state {
		a, b := doc.Selection()
		return state{min(a, b), max(a, b), doc.Text().Len()}
	}, func(v, _ state) { previous = v })
	return func() {
		a, b := doc.Selection()
		text := doc.Text()
		if a == 0 || a != b || a != previous.a+1 || text.Len() != previous.n-(previous.b-previous.a)+1 || doc.CanRedo() || text.ParagraphStyleAt(a).CodeBlock {
			return
		}
		typed := text.Slice(a-1, a).String()
		insert := ""
		caret := a
		if f.QuoteAfterColon && (typed == ":" || typed == "：") && a >= 2 {
			prev, _ := utf8.DecodeRuneInString(text.Slice(a-2, a-1).String())
			if unicode.Is(unicode.Han, prev) {
				insert = "：“”"
				caret++
			}
		}
		if insert == "" && f.AutoPair {
			insert = pairs[typed]
			if insert == "" && a < text.Len() && strings.Contains(")）]】}”’》」』", typed) && text.Slice(a, a+1).String() == typed {
				doc.Edit(func(e *richtext.Edit) { e.ReplaceString(a-1, a, "", richtext.Attributes{}); e.Select(a, a) })
				return
			}
		}
		if insert != "" {
			doc.Edit(func(e *richtext.Edit) {
				e.ReplaceString(a-1, a, insert, text.AttributesAt(a-1))
				e.Select(caret, caret)
			})
		}
	}
}
