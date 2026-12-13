package books

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/sqlite"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/internal/studio"
	"github.com/MaLuns/faro/locales"
)

type bookContents struct {
	book  library.Book
	nodes []library.Node
	err   error
}

func detailInsets(width float32) (left, right float32) {
	left = min(48, max(16, width*.03))
	return left, left + 6
}

func Detail(db *sqlite.DB, refresh *ui.Signal[int], bookID int64, titleBar func(string), open func(library.Book, int64)) {
	version := changes(db, refresh)
	content := ui.NewMemo(func() *bookContents {
		version.Get()
		var data bookContents
		data.book, data.err = library.BookByID(db, bookID)
		if data.err == nil {
			data.nodes, data.err = library.Nodes(db, bookID)
		}
		return &data
	})
	ui.DynamicOn(func() string {
		data := content.Get()
		if data.err != nil {
			return data.err.Error()
		}
		return locales.BookDetailsTitle(data.book.Title)
	}, titleBar)
	ui.Show(func() bool { return content.Get().err == nil }, func() {
		detailBody(db, refresh, content, open)
	})
}

func detailBody(db *sqlite.DB, refresh *ui.Signal[int], content *ui.Memo[*bookContents], open func(library.Book, int64)) {
	bookID := content.Peek().book.ID
	tab, collapsed := ui.NewSignal(0), ui.NewSignal(false)
	peopleVersion := ui.NewSignal(0)
	reload := func(err error) {
		if notify(err, "") {
			refresh.Update(func(v int) int { return v + 1 })
		}
	}
	view := detailOutline{db: db, open: open, reload: reload, remove: ui.NewSignal[*library.Node](nil),
		scroll: [2]*ui.ScrollState{ui.NewScrollState(), ui.NewScrollState()}}
	c := ui.Current()
	size := c.Size()
	page := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Dynamic(func() s.Attr {
		if tab.Get() == 3 {
			return s.Overflow(s.Clip)
		}
		return s.Overflow(s.Scroll)
	}))
	pageSize := page.Size()
	inset := func() float32 { return min(32, max(16, size.Get().Width*.02)) }
	page.Children(func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			left, right := detailInsets(size.Get().Width)
			padding := s.Padding(4, right, inset(), left)
			if tab.Get() == 3 {
				return s.Of(padding, s.Height(pageSize.Get().Height))
			}
			return s.Of(padding, s.MinHeight(pageSize.Get().Height))
		})).Children(func() {
			// Keep the header mounted. Collapse clips its natural height, including
			// the surrounding space, and can reverse without remounting the panel.
			fold := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: d.Standard.Ease}, Opacity: true})
			header := ui.Column().IgnoreInput(collapsed).AccessHidden(collapsed).Style(s.NoShrink(true), s.Collapse(collapsed),
				s.Dynamic(func() s.Attr { return s.Padding(inset()-4, 0, 28, 0) }),
				s.When(func() bool { return !c.Preferences().ReduceMotion }, fold), s.When(collapsed, s.Opacity(0)))
			header.Children(func() {
				ui.Dynamic(func() {
					peopleVersion.Get() // Update the header without replacing the active panel.
					data := content.Get()
					info(db, data.book, data.nodes, func(next library.Book) { reload(library.UpdateBook(db, next)) }, func() { open(data.book, 0) })
				})
			})
			detailTabs(tab, collapsed)
			// Keep the studio panels mounted while a detached writer saves. Their
			// own focus handlers refresh data without discarding open forms.
			ui.DynamicOn(tab.Get, func(i int) {
				switch i {
				case 2:
					studio.Characters(db, bookID, peopleVersion)
				case 3:
					studio.Timeline(db, bookID, editor.AutosaveDelay())
				default:
					ui.DynamicOn(content.Get, func(data *bookContents) {
						view.render(data, i, pageSize)
					})
				}
			})
		})
	})
	ui.DialogFor(view.remove, func(n *library.Node, panel ui.Element) {
		confirm(panel, locales.MoveToTrash, func() string { return locales.BooksTrashNodeQuestion(n.Title) }, locales.MoveToTrash, func() { view.remove.Set(nil) }, func() {
			reload(library.TrashNode(db, bookID, n.ID, true))
		})
	})
}

type detailOutline struct {
	db       *sqlite.DB
	open     func(library.Book, int64)
	reload   func(error)
	remove   *ui.Signal[*library.Node]
	scroll   [2]*ui.ScrollState
	body     [2]*ui.ScrollState
	selected [2]int64
	expanded *ui.Set[int64]
	known    map[int64]library.Node
}

func (v *detailOutline) render(data *bookContents, i int, pageSize ui.Reader[ui.Size]) {
	notes := i == 1
	nodes, book := data.nodes, data.book
	items := make(map[int64]library.Node, len(nodes))
	var first int64
	var volumes []int64
	for _, n := range nodes {
		items[n.ID] = n
		if n.Kind == "volume" {
			// New volumes from another window start expanded. Retain all other
			// user choices even when that window renamed or reordered chapters.
			if v.known[n.ID].ID == 0 || v.expanded.PeekHas(n.ID) {
				volumes = append(volumes, n.ID)
			}
		} else if first == 0 && notes == (n.Kind == "note") {
			first = n.ID
		}
	}
	v.known, v.expanded = items, ui.NewSet(volumes...)
	// A detached editor can change this chapter, or a sibling, without
	// moving the reader. Only a new selection starts at the top.
	selectPreview := func(id int64) {
		if v.selected[i] != id {
			v.selected[i], v.body[i] = id, ui.NewScrollState()
		}
	}
	if items[v.selected[i]].ID == 0 {
		selectPreview(first)
	}
	current := ui.NewSignal(v.selected[i])
	selectNode := func(n library.Node) { selectPreview(n.ID); current.Set(n.ID) }
	add := func(kind string, parent int64) {
		node, err := library.AddNode(v.db, library.Node{Kind: kind, BookID: book.ID, VolumeID: parent, Title: library.DefaultNodeTitle(kind, nodes, parent)})
		if err == nil && kind != "volume" {
			selectPreview(node.ID)
		}
		v.reload(err)
	}
	rename := func(n library.Node, title string) { v.reload(library.Rename(v.db, book.ID, n.ID, title)) }
	trash := func(n library.Node) {
		if n.Kind == "note" {
			v.remove.Set(&n)
			return
		}
		v.reload(library.TrashNode(v.db, book.ID, n.ID, true))
	}
	move := func(n library.Node, parent, before int64) {
		err := library.Move(v.db, book.ID, n.ID, parent, before)
		if err == nil {
			v.expanded.Add(parent)
		}
		v.reload(err)
	}
	ui.Row().Style(s.Grow(1), s.Height(0), s.Dynamic(func() s.Attr { return s.MinHeight(min(420, max(256, pageSize.Get().Height-340))) }), s.Align(s.Stretch), s.Gap(20), s.Padding(0, 0, 16, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Percent(25)), s.MarginRight(-5), s.Padding(4, 5, 0, 0), s.MinWidth(220), s.MinHeight(0)).Children(func() {
			if notes {
				noteList(nodes, current, selectNode, add, rename, trash).TrackScroll(v.scroll[i])
			} else {
				Outline(nodes, false, current, v.expanded, selectNode, add, rename, trash, move).TrackScroll(v.scroll[i])
			}
		})
		ui.Box().Style(s.Width(1), d.Line)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(current.Get, func(id int64) {
				n := items[id]
				if n.ID == 0 {
					if notes {
						empty("file-text", locales.BooksSelectNote(), locales.BooksSelectNoteHint(), nil)
					} else {
						empty("book", locales.BooksSelectChapter(), locales.BooksSelectChapterHint(), nil)
					}
					return
				}
				preview(v.db, n, items[n.VolumeID].Title, v.body[i], func() { v.open(book, id) })
			})
		})
	})
}

func detailTabs(tab *ui.Signal[int], collapsed *ui.Signal[bool]) {
	ui.Row().Style(s.Height(38), s.NoShrink(true)).Children(func() {
		tabs := ui.TabsBase(tab)
		indicator := ui.Animate(&ui.Transition{Animation: d.Standard, Match: tab})
		tabs.List.Label(locales.BooksInfo()).Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Stretch), s.Height(s.Fill)).Children(func() {
			for i, title := range []string{locales.BooksChapters(), locales.BooksNotes(), locales.BooksCharacterLibrary(), locales.BooksTimeline()} {
				tabs.Tab().Label(title).Style(d.Colors, s.Padding(0, 12), s.Align(s.Center), s.Justify(s.Center), s.FontSize(15), s.FontWeight(500),
					s.TextColor(d.Secondary), s.Hover(s.TextColor(d.Text)), s.Checked(s.TextColor(d.Text))).Children(func() {
					ui.Text(title)
					ui.Show(func() bool { return tab.Get() == i }, func() {
						ui.Box().Style(indicator, s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(2), s.Radius(1), s.Background(d.Text))
					})
				})
			}
		})
		ui.Spacer()
		ui.DynamicOn(collapsed.Get, func(hidden bool) {
			if hidden {
				iconButton("layout-navbar-expand", locales.BooksExpandInfo(), 28, func() { collapsed.Set(false) }).Expanded(false)
			} else {
				iconButton("layout-navbar-collapse", locales.BooksCollapseInfo(), 28, func() { collapsed.Set(true) }).Expanded(true)
			}
		})
	})
	ui.Divider().Style(d.Line)
}

func detailCover(photo library.Cover, save func(library.Cover)) {
	size := ui.Current().Size()
	coverPicker(photo, "book", locales.BooksAddCover, save).Style(s.Dynamic(func() s.Attr {
		w := min(168, max(112, size.Get().Width*.1))
		return s.Of(s.Width(w), s.Height(w*1.5))
	}))
}

func info(db *sqlite.DB, b library.Book, nodes []library.Node, save func(library.Book), open func()) {
	chapters, notes := 0, 0
	for _, n := range nodes {
		switch n.Kind {
		case "chapter":
			chapters++
		case "note":
			notes++
		}
	}
	people, err := studio.CharacterCount(db, b.ID)
	if err != nil {
		ui.Text(err.Error())
		return
	}
	ui.Row().Style(s.Gap(24), s.NoShrink(true), s.Align(s.Start)).Children(func() {
		detailCover(b.Cover, func(photo library.Cover) { next := b; next.Cover = photo; save(next) })
		ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(20)).Children(func() {
			verb, icon, color := locales.BooksArchive, "archive", d.Primary
			if b.Status == "archived" {
				verb, icon, color = locales.BooksResume, "restore", d.Muted
			}
			ui.Row().Style(s.Align(s.Start), s.Gap(16)).Children(func() {
				ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(8)).Children(func() {
					ui.Text(b.Title).Style(s.FontSize(25.7), s.Height(34), s.FixedLineHeight(34), s.FontWeight(600), s.SingleLine(true))
					ui.Row().Style(s.Gap(6), s.Height(17)).Children(func() {
						ui.Box().Style(s.Background(color), s.Radius(3), s.Width(6), s.Height(6))
						ui.Text(func() string { return locales.BooksMeta(b.Status, genre(b), time.Unix(b.UpdatedAt, 0)) }).Style(caption, s.SingleLine(true), s.MinWidth(0))
					})
					summary := b.Summary
					if summary == "" {
						summary = locales.BooksNoSummaryYet()
					}
					ui.Text(summary).Style(s.TextColor(d.Secondary), s.FontSize(15), s.FixedLineHeight(24), s.MaxWidth(718))
				})
				ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
					button(icon, verb(), d.Button, func() {
						next := b
						if b.Status == "archived" {
							next.Status = "writing"
						} else {
							next.Status = "archived"
						}
						save(next)
					})
					button("writing", locales.ContinueWriting(), d.PrimaryButton, open)
				})
			})
			ui.Row().Style(s.Gap(32), s.Wrap(true)).Children(func() {
				for _, stat := range []struct{ label, value string }{
					{locales.BooksWordsWritten(), locales.WordCount(int(b.WordCount))}, {locales.BooksChapters(), locales.BooksChapterCount(chapters)},
					{locales.BooksNotesAndLore(), locales.BooksNoteCount(notes)}, {locales.BooksCharacters(), locales.CharacterCount(people)},
				} {
					ui.Column().Style(s.MinWidth(80), s.Gap(2)).Children(func() {
						ui.Text(stat.label).Style(caption, s.Height(17))
						ui.Text(stat.value).Style(s.FontSize(15), s.Height(22), s.FixedLineHeight(22), s.FontWeight(600))
					})
				}
			})
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Row().Style(s.Height(17)).Children(func() {
					remaining := fmt.Sprintf("%.0f%%", math.Round(float64(progress(b))))
					if b.TargetWords > 0 {
						ui.Text(locales.BooksGoal(int(b.TargetWords))).Style(caption)
						remaining = locales.BooksRemaining(int(max(0, b.TargetWords-b.WordCount)), remaining)
					} else {
						ui.Text(locales.BooksNoGoal).Style(caption)
					}
					ui.Spacer()
					ui.Text(remaining).Style(caption)
				})
				bar(b)
			})
		})
	})
}

const previewFontSize = 15

func previewSpans(body string) []ui.Span {
	var spans []ui.Span
	for line := range strings.Lines(body) {
		// Convert soft breaks only after splitting paragraphs.
		line = strings.ReplaceAll(line, string(richtext.LineSeparator), "\n")
		indent := float32(2 * previewFontSize)
		if n := len(line) - len(strings.TrimLeft(line, " \t\u3000")); n > 0 {
			// Count leading spaces from imported text toward the indent.
			indent -= ui.ShapeRichText([]ui.Span{{Text: line[:n]}}, s.FontSize(previewFontSize), 0).Width
		}
		if first, n := utf8.DecodeRuneInString(line); first != '\n' && indent > 0 {
			spans = append(spans, ui.Span{Text: line[:n], Style: s.Padding(0, 0, 0, indent)})
			line = line[n:]
		}
		if line != "" {
			spans = append(spans, ui.Span{Text: line})
		}
	}
	return spans
}

func preview(db *sqlite.DB, n library.Node, volume string, scroll *ui.ScrollState, open func()) {
	draft, err := document.Load(db, n.DraftID)
	if err != nil {
		ui.Text(err.Error()).Style(s.TextColor(d.Danger))
		return
	}
	icon, emptyTitle := "book", locales.BooksNoChapterText
	if n.Kind == "note" {
		icon, emptyTitle = "file-text", locales.BooksNoNoteText
	}
	hover := ui.NewSignal(false)
	pane := ui.Column().Role(ui.RoleRegion).Label(locales.BooksPreview(n.Title)).OnHover(hover.Set).Style(s.Grow(1), s.MinHeight(0))
	pane.Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Height(72), s.Padding(12, 0), s.Gap(4), s.NoShrink(true)).Children(func() {
			ui.Text(n.Title).Style(s.FontSize(17.15), s.FixedLineHeight(24), s.FontWeight(600), s.SingleLine(true), s.Padding(0, 36))
			ui.Text(func() string {
				parent := volume
				if n.Kind == "note" {
					parent = locales.Note()
				}
				return locales.BooksPreviewMeta(parent, time.Unix(n.UpdatedAt, 0), int(n.WordCount))
			}).Style(caption, s.FixedLineHeight(20), s.SingleLine(true))
			iconButton("edit", locales.BooksOpenEditor(), 28, open).Style(s.Position(s.Absolute), s.Right(0), s.Top(10), s.Dynamic(func() s.Attr {
				if hover.Get() || pane.FocusWithin() {
					return s.Opacity(1)
				}
				return s.Opacity(0)
			}))
		})
		body := strings.ReplaceAll(draft.Text.String(), string(richtext.ObjectReplacement), "")
		if strings.TrimSpace(body) == "" {
			empty(icon, emptyTitle(), locales.BooksPreviewHint(), nil)
			return
		}
		size := ui.Current().Size()
		view := ui.ScrollView().TrackScroll(scroll).
			ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 6, ThumbWidth: 6, Flush: true}).
			Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Dynamic(func() s.Attr {
				width := size.Get().Width
				_, right := detailInsets(width)
				p := min(32, max(4, width*.02))
				// Extend only the scroll viewport into the page's right inset.
				return s.Of(s.MarginRight(-right), s.Padding(16, p+6+right, 16, p))
			}))
		view.Children(func() {
			ui.Spans(previewSpans(body)).Selectable().Style(s.Width(s.Fill), s.MaxWidth(747), s.NoShrink(true), s.FontSize(previewFontSize), s.FixedLineHeight(28))
		})
	})
}
