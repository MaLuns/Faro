package editor

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

func (session *Session) showVersion(choice *versionPreview) {
	p := session.options.Peek().textOptions
	name := fmt.Sprintf("v%d", choice.draft.Revision)
	ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Background(design.Background)).Children(func() {
		if choice.compare {
			current := ui.Untrack(session.doc.Text)
			p.versionDiff(name, current, choice.draft.Text)
			return
		}
		versionHeader().Children(func() { ui.Text(locales.EditorPreviewTitle(name)) })
		ui.Divider().Style(design.Line)
		doc := richtext.NewDocument(choice.draft.Text)
		doc.SetSelection(0, 0)
		opts := p.editorOptions(locales.EditorVersionBody(name), nil)
		opts.ReadOnly = true
		richtext.EditorBase(doc, opts).Style(s.Grow(1), s.MinHeight(0), s.Margin(12, 16))
	})
	ui.Box().Style(s.Width(1), s.NoShrink(true), design.Line)
}

func versionHeader() ui.Element {
	return ui.Row().Style(s.Height(40), s.Padding(0, 14), s.Gap(8), s.Background(design.Surface),
		s.FontSize(13), s.FontWeight(500), s.TextColor(design.Text), s.SingleLine(true))
}

func (p textOptions) versionDiff(name string, current, past richtext.Text) {
	changes := compareVersions(current, past)
	old := newAnnotations(s.Background(design.Danger.Alpha(.26)))
	next := newAnnotations(s.Background(design.Success.Alpha(.28)))
	old.set(current.String(), changes.old.edits)
	next.set(past.String(), changes.next.edits)
	var targets []changeTarget
	jump := func(i int) { targets[i].reveal() }
	versionHeader().Children(func() { diffHeader(changes, name, jump) })
	ui.Divider().Style(design.Line)
	body := ui.ScrollView().Label(locales.EditorVersionDiff(name)).Role(ui.RoleRegion).Focusable().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(6, 0))
	body.Children(func() {
		render := func(r comparisonRow) changeTarget {
			var left, right changeTarget
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.NoShrink(true)).Children(func() {
				left = p.versionCell(&changes.old, r.OldStart, r.OldEnd, r.changed, old, true)
				ui.Box().Style(s.Width(1), s.NoShrink(true), design.Line)
				right = p.versionCell(&changes.next, r.NewStart, r.NewEnd, r.changed, next, false)
			})
			if left.doc == nil || right.marked {
				return right
			}
			return left
		}
		for i, r := range changes.rows {
			if r.folded {
				expanded := ui.NewSignal(false)
				ui.DynamicOn(expanded.Get, func(open bool) {
					if open {
						render(r)
						return
					}
					ui.Button(locales.EditorExpandUnchanged(r.OldEnd-r.OldStart)).
						Style(design.Ghost, s.TextColor(design.Muted), s.FontSize(12), s.Height(26), s.Margin(2, 6), s.Background(design.Raised)).
						OnClick(func() { body.Focus(ui.FocusOptions{PreventScroll: true}); expanded.Set(true) })
				})
				continue
			}
			target := render(r)
			if r.changed && (i == 0 || !changes.rows[i-1].changed) {
				targets = append(targets, target)
			}
		}
	})
	if len(targets) > 0 {
		ui.Watch(body.Size().Get, func(size, prev ui.Size) {
			if prev.Height == 0 && size.Height > 0 {
				jump(0)
			}
		})
	}
}

type changeTarget struct {
	el     ui.Element
	doc    *richtext.Document
	marked bool
}

func (target changeTarget) reveal() {
	if r, ok := target.doc.CaretRect(); ok {
		target.el.Reveal(r)
	} else {
		target.el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
	}
}

func (p textOptions) versionCell(side *versionSide, start, end int, changed bool, marks *annotations, old bool) changeTarget {
	var target changeTarget
	cell := ui.Row().Style(s.Width(0), s.MinWidth(0), s.Grow(1), s.Align(s.Start), s.Padding(0, 10, 0, 4))
	if start == end {
		cell.Style(s.Background(design.Text.Alpha(.035)))
		return target
	}
	text := richtext.TextOf(side.paragraphs[start:end]...)
	label := text.String()
	color, sign := design.Muted, ""
	if changed {
		role := ui.RoleInsertion
		color, sign = design.Success, "+"
		if old {
			role, color, sign = ui.RoleDeletion, design.Danger, "−"
		}
		cell.Role(role).Label(label).Style(s.Background(color.Alpha(.09)))
	}
	cell.Children(func() {
		highlights := *marks
		highlights.first = start
		opts := p.editorOptions(label, &highlights)
		opts.ReadOnly, opts.NoScrollbar = true, true
		gap := paragraphGap(opts, side.paragraphs, start)
		top := gap + max(0, (opts.FontSize*opts.LineHeight-16)/2)
		ui.Text(fmt.Sprint(start+1)).Style(s.Width(30), s.FontSize(12), s.TextColor(color), s.TextAlign(s.End), s.MarginTop(top))
		ui.Text(sign).Style(s.Width(20), s.FontSize(13), s.FontWeight(600), s.TextColor(color), s.TextAlign(s.Center), s.MarginTop(top))
		doc := richtext.NewDocument(text)
		at := 0
		for i := start; i < end; i++ {
			if edits := marks.byParagraph[i]; len(edits) > 0 {
				target.marked = true
				at = side.starts[i] - side.starts[start] + edits[0].start
				break
			}
		}
		doc.SetSelection(at, at)
		target.doc = doc
		target.el = richtext.EditorBase(doc, opts).Style(s.MinHeight(0), s.Width(0), s.MinWidth(0), s.Grow(1), s.MarginTop(gap))
	})
	return target
}

// Each row starts a document. Restore the space the editor normally
// derives from the paragraph before it.
func paragraphGap(opts richtext.EditorOptions, paragraphs []richtext.Paragraph, start int) float32 {
	if start == 0 {
		return 0
	}
	st := paragraphs[start].Style
	if st.Heading > 0 {
		h := opts.Theme.Headings[st.Heading-1]
		return opts.FontSize * h.Size * h.Top
	}
	body := func(p richtext.ParagraphStyle) bool {
		return p.Heading == 0 && p.List == richtext.NoList && !p.CodeBlock && p.Row == richtext.NoRow
	}
	if body(st) && body(paragraphs[start-1].Style) {
		return opts.FontSize * opts.Theme.ParagraphSpacing
	}
	return 0
}

func diffHeader(changes *versionComparison, name string, jump func(int)) {
	badge := func(label string, color s.Color) {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(color), s.Background(color.Alpha(.1)), s.Radius(5), s.Padding(2, 6))
	}
	ui.Text(locales.EditorCurrentBody)
	if changes.old.count > 0 {
		badge(fmt.Sprintf("−%d", changes.old.count), design.Danger)
	}
	ui.Spacer()
	if changes.blocks == 0 {
		ui.Text(locales.EditorSameText).Style(design.Caption)
	} else if changes.old.count == 0 && changes.next.count == 0 {
		ui.Text(locales.EditorFormatOnly).Style(design.Caption)
	}
	if changes.blocks > 1 {
		index := ui.NewSignal(0)
		move := func(step int) {
			n := changes.blocks
			index.Set((index.Peek() + step + n) % n)
			jump(index.Peek())
		}
		design.IconButton("chevron-up", locales.EditorPreviousChange(), func() { move(-1) }).Style(s.Width(24), s.Height(24))
		ui.Text(func() string { return fmt.Sprintf("%d/%d", index.Get()+1, changes.blocks) }).Style(design.Caption)
		design.IconButton("chevron-down", locales.EditorNextChange(), func() { move(1) }).Style(s.Width(24), s.Height(24))
	}
	ui.Spacer()
	ui.Text(locales.EditorPreviewTitle(name))
	if changes.next.count > 0 {
		badge(fmt.Sprintf("+%d", changes.next.count), design.Success)
	}
}
