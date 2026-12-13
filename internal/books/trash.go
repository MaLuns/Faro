package books

import (
	"fmt"

	"github.com/egoist/mygo/plugins/sqlite"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/internal/studio"
	"github.com/MaLuns/faro/locales"
)

type group struct {
	title func() string
	items []library.Recycled
}

func groups(db *sqlite.DB) ([]group, error) {
	contents, err := library.RecycleBin(db)
	if err != nil {
		return nil, err
	}
	characters, err := studio.Recycled(db)
	if err != nil {
		return nil, err
	}
	marks, err := editor.Recycled(db)
	if err != nil {
		return nil, err
	}
	all := append(append(contents, characters...), marks...)
	var result []group
	for _, section := range []struct {
		kind  string
		title func() string
	}{
		{"book", locales.Books}, {"node", locales.BooksChapterNotes}, {"character", locales.BooksCharacters}, {"mark", locales.Bookmarks},
	} {
		g := group{title: section.title}
		for _, item := range all {
			if item.Kind == section.kind {
				g.items = append(g.items, item)
			}
		}
		if len(g.items) > 0 {
			result = append(result, g)
		}
	}
	return result, nil
}

func mutate(db *sqlite.DB, item library.Recycled, permanent bool) error {
	switch item.Kind {
	case "character":
		return studio.RecycleAction(db, item, permanent)
	case "mark":
		return editor.RecycleAction(db, item, permanent)
	default:
		return library.RecycleAction(db, item, permanent)
	}
}

func Trash(db *sqlite.DB, refresh *ui.Signal[int]) {
	version := changes(db, refresh)
	scroll := ui.NewScrollState()
	reload := func() { refresh.Update(func(n int) int { return n + 1 }) }
	// A confirmation applies to the IDs shown when it was opened. Never
	// sweep in new items deleted by another window during the prompt.
	remove := ui.NewSignal[*group](nil)
	ui.Dynamic(func() {
		version.Get()
		sections, err := groups(db)
		count := 0
		for _, sec := range sections {
			count += len(sec.items)
		}
		d.PageBar(locales.RecycleBin(), func() {
			if count == 0 {
				return
			}
			d.MenuButton(locales.BooksCleanTrash(), func(menu *ui.Menu) {
				d.Menu(menu)
				for _, g := range sections {
					menu.Item(locales.BooksEmptySection(g.title())).Icon(menuIcon("trash")).Danger().OnClick(func() { remove.Set(&g) })
				}
			}).Style(s.BorderWidth(1), s.BorderColor(d.Border), s.Background(d.Surface), s.FontSize(13), s.TextColor(d.Text), s.Padding(0, 8), s.Gap(5)).Children(func() { ui.Text(locales.BooksCleanTrash()); ui.Icon(d.Icon("chevron-down")).Style(s.FontSize(13)) })
		}, locales.BooksTrashCount(count))
		if err != nil {
			ui.Text(err.Error()).Style(s.Padding(20), s.TextColor(d.Danger))
			return
		}
		if count == 0 {
			ui.Column().Style(s.Grow(1), s.Padding(0, 6, 0, 0)).Children(func() { empty("trash", locales.BooksTrashEmpty(), locales.BooksTrashEmptyHint(), nil) })
			return
		}
		ui.ScrollView().TrackScroll(scroll).Style(s.Grow(1), s.MinHeight(0), s.Padding(24, 22, 24, 16), s.Gap(20)).Children(func() {
			for _, g := range sections {
				ui.Column().Label(locales.BooksSectionCount(g.title(), len(g.items))).Style(d.Card, s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#000000").Alpha(.04)}), s.Radius(8), s.Padding(0), s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
					ui.Row().Style(s.Padding(10, 14), s.Gap(8), s.Background(d.Raised.Alpha(.35))).Children(func() {
						ui.Text(g.title).Style(caption, s.FontWeight(600))
						ui.Text(fmt.Sprint(len(g.items))).Style(d.Caption, s.FontSize(10.7), s.FixedLineHeight(15), s.TextColor(d.Muted), s.Background(d.Surface), s.Padding(2, 8), s.Radius(12))
					})
					for _, item := range g.items {
						ui.Divider().Style(d.Line, s.Opacity(.6))
						restore := func() {
							if notify(mutate(db, item, false), locales.BooksRestored()) {
								reload()
							}
						}
						ask := func() { remove.Set(&group{items: []library.Recycled{item}}) }
						trashRow(item, restore, ask)
					}
				})
			}
		})
	})
	ui.DialogFor(remove, func(g *group, panel ui.Element) {
		var title, question, action func() string
		if g.title != nil {
			title = func() string { return locales.BooksEmptySection(g.title()) }
			question = func() string { return locales.BooksEmptyQuestion(g.title(), len(g.items)) }
			action = locales.BooksEmptyPermanently
		} else {
			title = locales.BooksDeletePermanently
			question = func() string { return locales.BooksDeleteQuestion(g.items[0].Title) }
			action = title
		}
		confirm(panel, title, question, action, func() { remove.Set(nil) }, func() {
			for _, item := range g.items {
				if err := mutate(db, item, true); err != nil {
					notify(err, "")
					reload()
					return
				}
			}
			if g.title == nil {
				notify(nil, locales.BooksDeleted())
			} else {
				notify(nil, locales.BooksSectionEmptied(g.title()))
			}
			reload()
		})
	})
}

func trashRow(item library.Recycled, restore, remove func()) {
	shade := s.Background(d.Raised.Alpha(.35))
	row := ui.Row().Group().Style(d.Colors, s.Height(64), s.NoShrink(true), s.Padding(10, 12), s.Gap(12), s.Hover(shade), s.FocusWithin(shade)).PopoverMenu(func(m *ui.Menu) {
		d.Menu(m)
		m.Item(locales.Restore()).Icon(menuIcon("restore")).OnClick(restore)
		m.Separator()
		m.Item(locales.BooksDeletePermanently()).Icon(menuIcon("trash")).Danger().OnClick(remove)
	})
	row.Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(8), s.Background(d.Raised), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(d.Icon(item.Icon)).Style(s.FontSize(18), s.TextColor(d.Secondary))
			if color, err := s.ParseHex(item.MarkerColor); err == nil {
				ui.Box().Style(s.Position(s.Absolute), s.Right(4), s.Bottom(4), s.Width(10), s.Height(10), s.Radius(5), s.Background(color), s.BorderWidth(2), s.BorderColor(d.Surface))
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(item.Title).Style(s.FontSize(15), s.FontWeight(500), s.FixedLineHeight(21), s.SingleLine(true))
			ui.Text(item.Meta).Style(caption, s.TextColor(d.Muted), s.SingleLine(true))
		})
		ui.Row().Style(s.Gap(2), s.NoShrink(true), d.Motion, s.Opacity(.7), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
			iconButton("restore", locales.BooksRestore(item.Title), 28, restore).Tooltip(locales.Restore())
			iconButton("trash", locales.BooksPermanentlyRemove(item.Title), 28, remove).Tooltip(locales.BooksDeletePermanently()).Style(s.Hover(s.TextColor(d.Danger)))
		})
	})
}
