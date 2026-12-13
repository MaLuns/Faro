package books

import (
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

// Outline is also used in the editor. Its owner is responsible for flushing
// live sessions before changing the library.
func Outline(nodes []library.Node, notes bool, selected *ui.Signal[int64], expanded *ui.Set[int64],
	selectNode func(library.Node), add func(string, int64), rename func(library.Node, string),
	trash func(library.Node), move func(library.Node, int64, int64)) ui.Element {
	volumes, chapters, count := 0, 0, 0
	for _, n := range nodes {
		switch n.Kind {
		case "volume":
			volumes++
		case "chapter":
			chapters++
		case "note":
			count++
		}
	}
	create := func() { add("volume", 0) }
	if notes {
		create = func() { add("note", 0) }
		d.DetailHeader(locales.BooksNotes(), fmt.Sprint(count), locales.NewNote(), create)
	} else {
		d.DetailHeader(locales.BooksOutline(), locales.BooksOutlineCount(volumes, chapters), locales.NewVolume(), create)
	}
	if notes && count == 0 || !notes && volumes == 0 {
		icon, heading, verb := "book", locales.BooksNoChapters, locales.BooksFirstVolume
		if notes {
			icon, heading, verb = "file", locales.BooksNoNotes, locales.BooksFirstNote
		}
		ui.Column().Style(s.Height(144), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(d.Icon(icon)).Style(s.FontSize(20), s.TextColor(d.Muted), s.MarginBottom(4))
			ui.Text(heading).Style(caption, s.TextColor(d.Muted))
			ui.Button(verb).Style(d.Ghost, s.Padding(0), s.FontSize(13), s.TextColor(d.Primary), s.FontWeight(500)).OnClick(create)
		})
		return ui.Element{}
	}
	return outlineRows(nodes, notes, selected, expanded, selectNode, add, rename, trash, move)
}

func noteList(nodes []library.Node, current *ui.Signal[int64], selectNode func(library.Node), add func(string, int64), rename func(library.Node, string), trash func(library.Node)) ui.Element {
	count := 0
	for _, n := range nodes {
		if n.Kind == "note" {
			count++
		}
	}
	create := func() { add("note", 0) }
	d.DetailHeader(locales.BooksNoteList(), locales.BooksNoteCount(count), locales.NewNote(), create)
	if count == 0 {
		empty("file-text", locales.BooksNoNotes(), locales.BooksNoteHint(), func() { button("plus", locales.NewNote(), d.Button, create) })
		return ui.Element{}
	}
	return outlineRows(nodes, true, current, nil, selectNode, add, rename, trash, nil)
}

func outlineRows(nodes []library.Node, notes bool, selected *ui.Signal[int64], expanded *ui.Set[int64],
	selectNode func(library.Node), add func(string, int64), rename func(library.Node, string),
	trash func(library.Node), move func(library.Node, int64, int64)) ui.Element {
	visible := ui.NewMemoFunc(func() []library.Node {
		items := make([]library.Node, 0, len(nodes))
		for _, n := range nodes {
			if notes == (n.Kind == "note") && (notes || n.Kind == "volume" || expanded.Has(n.VolumeID)) {
				items = append(items, n)
			}
		}
		return items
	}, nil)
	label := locales.BooksChapterList
	if notes {
		label = locales.BooksNoteList
	}
	list := ui.List(visible, func(n library.Node) int64 { return n.ID }, func(n library.Node, r ui.ListRow) {
		editing, hover, dragging := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
		over := ui.NewSignal(0)
		active := func() bool { return n.Kind != "volume" && selected.Get() == n.ID }
		createChapter := func() { expanded.Add(n.ID); add("chapter", n.ID) }
		startRename := func() { editing.Set(true) }
		choose := func() {
			if n.Kind == "volume" {
				expanded.Toggle(n.ID)
			} else {
				selectNode(n)
			}
		}
		menu := func(m *ui.Menu) {
			d.Menu(m)
			if n.Kind == "volume" {
				m.Item(locales.NewChapter()).Icon(menuIcon("plus")).OnClick(createChapter)
			}
			m.Item(locales.Rename()).Icon(menuIcon("edit")).OnClick(startRename)
			if n.Kind == "chapter" {
				m.Submenu(locales.BooksMoveTo(), func(sub *ui.Menu) {
					for _, v := range nodes {
						if v.Kind == "volume" {
							sub.Item(v.Title).OnClick(func() { move(n, v.ID, 0) })
						}
					}
				})
			}
			m.Separator()
			m.Item(locales.MoveToTrash()).Icon(menuIcon("trash")).Danger().OnClick(func() { trash(n) })
		}
		icon, left := "book", float32(12)
		switch n.Kind {
		case "volume":
			icon = "folder"
		case "chapter":
			left = 32
		case "note":
			icon = "file"
		}
		row := ui.Row().Group().OnHover(hover.Set).PopoverMenu(menu).Style(d.Colors, s.Height(32), s.NoShrink(true), s.Width(s.Fill), s.Gap(4), s.Radius(8), s.Padding(0, 8, 0, left), s.Opacity(func() float32 {
			if dragging.Get() {
				return .4
			}
			return 1
		}), s.Background(func() s.Color {
			if active() || n.Kind == "volume" && over.Get() != 0 {
				return d.Primary.Alpha(.1)
			}
			if hover.Get() {
				return d.Raised.Alpha(.7)
			}
			return s.Transparent
		}))
		if !notes {
			chapterDrop(row, over, nodes, n, move)
		}
		if n.Kind == "chapter" {
			// The whole row, including its indentation, can be dragged. Inline
			// editing uses ordinary text selection instead.
			row.DragFrom(func() any {
				if editing.Peek() {
					return nil
				}
				return n
			}).OnDragging(dragging.Set).Style(s.Cursor(s.CursorGrab), s.Pressed(s.Cursor(s.CursorGrabbing)))
		}
		row.Children(func() {
			if !notes {
				ui.DynamicOn(over.Get, func(pos int) {
					if pos == 0 {
						return
					}
					if n.Kind == "volume" {
						ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.BorderWidth(1), s.BorderColor(d.Primary), s.Radius(8))
						return
					}
					edge := s.Top(0)
					if pos > 0 {
						edge = s.Bottom(0)
					}
					ui.Box().Style(s.Position(s.Absolute), edge, s.Left(0), s.Right(0), s.Height(2), s.Background(d.Primary))
				})
			}
			ui.DynamicOn(editing.Get, func(edit bool) {
				iconInk := s.Dynamic(func() s.Attr {
					if active() {
						return s.TextColor(d.Primary)
					}
					return s.TextColor(d.Muted)
				})
				ink := s.Dynamic(func() s.Attr {
					if active() {
						return s.Of(s.TextColor(d.Primary), s.FontWeight(500))
					}
					if hover.Get() {
						return s.TextColor(d.Text)
					}
					return s.TextColor(d.Secondary)
				})
				if edit {
					if n.Kind == "volume" {
						ui.Box().Style(s.Width(16))
					}
					ui.Icon(d.Icon(icon)).Style(s.FontSize(16), iconInk)
					renameField(n, editing, rename)
					return
				}
				selectButton := ui.ButtonBase().Label(n.Title).OnClick(choose).Style(d.Colors, s.Gap(8), s.Justify(s.Start), s.MinWidth(0), s.Grow(1), s.Height(32), s.FontWeight(445), ink)
				if n.Kind == "volume" {
					selectButton.Expanded(func() bool { return expanded.Has(n.ID) })
				} else {
					selectButton.Checked(active)
				}
				selectButton.Children(func() {
					if n.Kind == "volume" {
						// The list changes immediately. Keep the chevron mounted so a
						// second click can reverse its turn from the current angle.
						ui.Icon(d.Icon("chevron-right")).Style(d.Motion, s.FontSize(12), s.TextColor(d.Muted), s.Rotate(func() float32 {
							if expanded.Has(n.ID) {
								return 90
							}
							return 0
						}))
					}
					ui.Icon(d.Icon(icon)).Style(s.FontSize(16), s.NoShrink(true), iconInk)
					ui.Text(n.Title).Style(s.FontSize(13), s.FixedLineHeight(17), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
				})
				// Reserve the action slots so hovering cannot move the title or
				// change the target under the pointer. Keyboard focus reveals them too.
				if n.Kind == "volume" {
					iconButton("plus", locales.BooksAddChapter(n.Title), 24, createChapter).Style(reveal)
				}
				iconButton("edit", locales.BooksRename(n.Title), 24, startRename).Style(reveal)
				iconButton("trash", locales.BooksTrashNode(n.Title), 24, func() { trash(n) }).Style(reveal)
			})
		})
	}).RowHeight(34).RowStyle(s.Of(s.Direction(s.Vertical), s.Align(s.Stretch), s.Padding(0), s.Background(s.Transparent))).Label(label).Style(s.Grow(1), s.MinHeight(0), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent))
	return list.Element
}

func renameField(n library.Node, editing *ui.Signal[bool], rename func(library.Node, string)) {
	name := ui.NewSignal(n.Title)
	close := func() {
		if !editing.Peek() {
			return
		}
		editing.Set(false)
		if title := strings.TrimSpace(name.Peek()); title != "" && title != n.Title {
			rename(n, title)
		}
	}
	field := ui.TextInput(name).OnSubmit(close).SetTextSelection(0, utf8.RuneCountInString(n.Title))
	field.Label(locales.BooksRenameField(n.Kind)).
		Style(s.Grow(1), s.MinWidth(0), s.Height(24), s.FontSize(13), s.Padding(0, 4), s.Background(d.Surface), s.BorderColor(d.Primary), s.Radius(4)).
		OnFocus(func(in bool) {
			if !in {
				close()
			}
		}).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEscape {
			editing.Set(false)
			return true
		}
		return false
	}).Focus()
}

func chapterDrop(row ui.Element, over *ui.Signal[int], nodes []library.Node, n library.Node, move func(library.Node, int64, int64)) {
	position := func(from library.Node, pt ui.Point) int {
		if from.BookID != n.BookID || from.ID == n.ID || from.Kind != "chapter" {
			return 0
		}
		b := row.Bounds()
		if pt.Y < b.Y+b.H/2 {
			return -1
		}
		return 1
	}
	row.OnDragMove(func(from library.Node, pt ui.Point) { over.Set(position(from, pt)) }).
		OnDragOver(func(_ library.Node, in bool) {
			if !in {
				over.Set(0)
			}
		}).
		OnDrop(func(from library.Node, pt ui.Point) {
			over.Set(0)
			pos := position(from, pt)
			if pos == 0 {
				return
			}
			parent, before := n.VolumeID, n.ID
			if n.Kind == "volume" {
				parent, before = n.ID, 0
			} else if pos > 0 {
				before = nextChapter(nodes, n, from.ID)
			}
			if parent == from.VolumeID && before == nextChapter(nodes, from, 0) {
				return
			}
			move(from, parent, before)
		})
}

// Use the next chapter as a stable insertion point, excluding the one being
// dragged. This makes dropping onto the current position a no-op.
func nextChapter(nodes []library.Node, n library.Node, skip int64) int64 {
	found := false
	for _, other := range nodes {
		if found && other.VolumeID == n.VolumeID && other.Kind == "chapter" && other.ID != skip {
			return other.ID
		}
		if other.ID == n.ID {
			found = true
		}
	}
	return 0
}
