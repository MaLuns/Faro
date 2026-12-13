package editor

import (
	"fmt"
	"regexp"
	"slices"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

type query struct {
	term                    string
	matchCase, whole, regex bool
}

func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// RE2 reports UTF-8 byte indices, while the editor uses rune offsets.
// Walk from the end of the last match to avoid rescanning a long prefix.
func (q query) search(source string) ([]match, error) {
	if q.term == "" {
		return nil, nil
	}
	pattern := q.term
	if !q.regex {
		pattern = regexp.QuoteMeta(pattern)
	}
	if !q.matchCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	var hits []match
	bytePos, pos := 0, 0
	for _, pair := range re.FindAllStringIndex(source, -1) {
		a, b := pair[0], pair[1]
		if a == b {
			continue
		}
		if q.whole && !q.regex {
			before, _ := utf8.DecodeLastRuneInString(source[:a])
			after, _ := utf8.DecodeRuneInString(source[b:])
			if wordRune(before) || wordRune(after) {
				continue
			}
		}
		start := pos + utf8.RuneCountInString(source[bytePos:a])
		pos = start + utf8.RuneCountInString(source[a:b])
		bytePos = b
		hits = append(hits, match{start, pos})
	}
	return hits, nil
}

func replace(doc *richtext.Document, hits []match, replacement string) {
	doc.Edit(func(e *richtext.Edit) {
		for _, hit := range slices.Backward(hits) {
			attr := e.Text().AttributesAt(hit.start)
			attr.Attachment = nil
			e.ReplaceString(hit.start, hit.end, replacement, attr)
		}
	})
}

func (session *Session) findBar(highlights *annotations, keys ui.Reader[Shortcuts]) {
	doc := session.doc
	term, replacement := ui.NewSignal(""), ui.NewSignal("")
	replaceOpen := ui.NewSignal(false)
	matchCase, whole, regex := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	q := ui.NewMemo(func() query { return query{term.Get(), matchCase.Get(), whole.Get(), regex.Get()} })
	version := ui.NewMemo(doc.Version)
	hits := ui.NewSignalFunc[[]match](nil, slices.Equal)
	invalid := ui.NewSignal(false)
	selectHit := func(i int) {
		h := hits.Peek()
		if len(h) == 0 {
			return
		}
		m := h[(i+len(h))%len(h)]
		doc.SetSelection(m.start, m.end)
	}
	type request struct {
		query
		v uint64
	}
	ui.Watch(func() request { return request{q.Get(), version.Get()} }, func(v, prev request) {
		source := ""
		if v.term != "" {
			source = doc.Text().String()
		}
		h, err := v.search(source)
		invalid.Set(err != nil)
		hits.Set(h)
		highlights.set(source, h)
		if v.query != prev.query {
			selectHit(0)
		}
	})
	ui.OnCleanup(func() { highlights.set("", nil) })
	current := func() (int, bool) {
		a, b := doc.Selection()
		return slices.BinarySearchFunc(hits.Get(), match{min(a, b), max(a, b)}, func(x, y match) int {
			if x.start != y.start {
				return x.start - y.start
			}
			return x.end - y.end
		})
	}
	next := func() {
		i, selected := current()
		if selected {
			i++
		}
		selectHit(i)
	}
	prev := func() { i, _ := current(); selectHit(i - 1) }
	closeBar := func() { session.searchOpen.Set(false); session.body.Focus() }
	ui.Shortcut(0, ui.KeyEscape, closeBar)
	empty := func() bool { return len(hits.Get()) == 0 }
	replaceCurrent := func() {
		i, selected := current()
		if !selected {
			selectHit(i)
			return
		}
		m := hits.Peek()[i]
		replace(doc, []match{m}, replacement.Peek())
		offset := m.start + utf8.RuneCountInString(replacement.Peek())
		h, _ := q.Peek().search(doc.Text().String())
		idx, _ := slices.BinarySearchFunc(h, offset, func(m match, n int) int { return m.start - n })
		if len(h) > 0 {
			target := h[idx%len(h)]
			doc.SetSelection(target.start, target.end)
		}
	}

	status := func() string {
		if invalid.Get() {
			return locales.EditorInvalidRegex()
		}
		if empty() {
			return locales.EditorNoMatches()
		}
		i, selected := current()
		if !selected {
			i = -1
		}
		return fmt.Sprintf("%d/%d", i+1, len(hits.Get()))
	}
	ui.Row().Label(locales.FindReplace).Material(popoverSurface).Style(editorPopover, entrance(popoverIn),
		s.Position(s.Absolute), s.Right(12), s.Top(6), s.ZIndex(3), s.Align(s.Stretch), s.Gap(4), s.Padding(3, 4, 3, 2),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.Hex("#00000024")}),
		s.Width(func() float32 { return max(0, min(420, session.stageWidth.Get()-24)) }),
	).Children(func() {
		toggle := ui.ButtonBase().Label(locales.EditorReplace).Tooltip(locales.EditorReplace).Expanded(replaceOpen)
		toggle.OnClick(func() {
			replaceOpen.Set(!replaceOpen.Peek())
			session.searchInput.Focus()
		})
		toggle.Style(design.Ghost, s.Width(20), s.Padding(0), s.Radius(4)).Children(func() {
			ui.Icon(design.Icon("chevron-right")).Style(s.FontSize(17), s.When(replaceOpen, s.Rotate(90)))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Width(0), s.Gap(3)).Children(func() {
			ui.Row().Invalid(invalid).Style(findField, s.Invalid(s.BorderColor(design.Danger))).Children(func() {
				session.findTextInput(term, keys, next, prev, closeBar)
				findOption("case-sensitive", locales.EditorMatchCase, matchCase)
				findOption("whole-word", locales.EditorWholeWord, whole).Disabled(regex)
				findOption("regex", locales.EditorRegex, regex)
			})
			ui.Show(replaceOpen, func() {
				ui.Row().Style(findField).Children(func() {
					ui.TextInputBase(replacement).Placeholder(locales.EditorReplace).OnSubmit(replaceCurrent).
						Label(locales.EditorReplaceWith).Style(findInput)
				})
			})
		})
		ui.Column().KeepFocus().Style(s.Gap(3), s.NoShrink(true)).Children(func() {
			ui.Row().Style(findActions).Children(func() {
				message := ui.Text(status).Style(s.MinWidth(84), s.SingleLine(true), s.FontSize(12), s.TextColor(design.Secondary),
					s.When(func() bool { return term.Get() != "" && empty() }, s.TextColor(design.Danger)))
				session.searchInput.Invalid(invalid).ErrorMessage(message)
				design.IconButton("arrow-up", locales.EditorPrevious, prev).Tooltip(shortcutTip(previousResult)).Disabled(empty).Style(findButton)
				design.IconButton("arrow-down", locales.EditorNext, next).Tooltip(shortcutTip(nextResult)).Disabled(empty).Style(findButton)
				design.IconButton("x", locales.EditorCloseFind, closeBar).Style(findButton)
			})
			ui.Show(replaceOpen, func() {
				ui.Row().Style(findActions).Children(func() {
					design.IconButton("replace", locales.EditorReplaceCurrent, replaceCurrent).Disabled(empty).Style(findButton)
					design.IconButton("replace-all", locales.EditorReplaceAll, func() {
						replace(doc, hits.Peek(), replacement.Peek())
					}).Disabled(empty).Style(findButton)
				})
			})
		})
	})
}

const findRowHeight = 26

var (
	findField = s.Of(control, s.Height(findRowHeight), s.Radius(4), s.Padding(0, 2, 0, 6),
		s.Background(design.Text.Alpha(.065)), s.BorderWidth(1), s.BorderColor(design.Border), s.FocusWithin(s.BorderColor(design.Primary.Alpha(.6))))
	findInput   = s.Of(s.Grow(1), s.MinWidth(0), s.Width(0), s.Height(findRowHeight-2), s.MarginRight(4), s.FontSize(13))
	findActions = s.Of(s.Height(findRowHeight), s.Gap(3))
	findButton  = s.Of(s.Width(22), s.Height(22), s.Radius(4))
)

func (session *Session) findTextInput(term *ui.Signal[string], keys ui.Reader[Shortcuts], next, prev, closeBar func()) {
	navigate := func(key ui.KeyShortcut) bool {
		if key.IsZero() {
			return false
		}
		switch key {
		case keys.Peek()[nextResult]:
			next()
		case keys.Peek()[previousResult]:
			prev()
		case ui.KeyShortcut{Key: ui.KeyEscape}:
			closeBar()
		default:
			return false
		}
		return true
	}
	input := ui.TextInputBase(term).Placeholder(locales.EditorFindPlaceholder).OnTextKey(func(k ui.TextKey) bool {
		return navigate(ui.KeyShortcut{Key: k.Key, Mods: k.Mods})
	})
	// MyGo passes unmodified function keys around OnTextKey.
	input.OnKey(func(k ui.KeyEvent) bool {
		if input.Composing() {
			return false
		}
		key := ui.KeyShortcut{Key: k.Key, Mods: k.Mods}
		if k.Repeat && !key.IsZero() && (key == keys.Peek()[previousResult] || key == keys.Peek()[nextResult]) {
			return true
		}
		return k.Key >= ui.KeyF1 && k.Key <= ui.KeyF12 && navigate(key)
	})
	input.Label(locales.EditorFind).Style(findInput)
	session.searchInput = input.Element
	ui.OnCleanup(func() { session.searchInput = ui.Element{} })
	input.Focus()
}

func findOption(icon string, label func() string, value *ui.Signal[bool]) ui.Element {
	return ui.CheckboxBase(value).KeepFocus().Label(label).Tooltip(label).Style(design.Ghost, findButton,
		s.Padding(0), s.Justify(s.Center),
		s.Checked(s.Background(design.Primary.Alpha(.18)), s.TextColor(design.Text)),
	).Children(func() { ui.Icon(design.Icon(icon)).Style(s.FontSize(16)) })
}
