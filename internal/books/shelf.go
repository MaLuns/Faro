// Package books presents the native shelf, book details and recycle bin.
package books

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/filedialog"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

func genre(b library.Book) string {
	if b.Genre == "" {
		return locales.BooksUncategorized()
	}
	return b.Genre
}
func progress(b library.Book) float32 {
	if b.TargetWords <= 0 {
		return 0
	}
	return min(100, 100*float32(b.WordCount)/float32(b.TargetWords))
}
func bar(b library.Book) {
	ui.Box().Role(ui.RoleProgress).Label(locales.BooksProgress()).Range(0, 100, math.Round(float64(progress(b)))).Style(s.Height(4), s.Width(s.Fill), s.Radius(2), s.Background(d.Raised)).Children(func() {
		ui.Box().Style(s.Height(4), s.Width(s.Percent(progress(b))), s.Background(d.Primary), s.Radius(2))
	})
}

func notify(err error, success string) bool {
	if err != nil {
		d.Error(ui.Current(), err.Error())
		return false
	}
	if success != "" {
		d.NotifySuccess(ui.Current(), success)
	}
	return true
}

// The main window and detached editors share one SQLite connection. Regaining
// focus (including after a file picker) only redraws pages if data changed.
func changes(db *sqlite.DB, refresh *ui.Signal[int]) *ui.Memo[int64] {
	return ui.NewMemo(func() int64 {
		refresh.Get()
		rows, err := db.Query(context.Background(), "SELECT total_changes()")
		if err != nil {
			return -1
		}
		return rows.Values[0][0].(int64)
	})
}

func Shelf(db *sqlite.DB, refresh *ui.Signal[int], open func(library.Book), detail func(library.Book)) {
	edit, remove := ui.NewSignal[*library.Book](nil), ui.NewSignal[*library.Book](nil)
	scroll := ui.NewScrollState()
	reload := func() { refresh.Update(func(v int) int { return v + 1 }) }
	create := func() {
		b := library.NewBook("")
		edit.Set(&b)
	}
	importFile := func() {
		filedialog.Open(locales.BooksImport(), locales.BooksImportTypes(), []string{"txt", "md", "json"}, func(path string, err error) {
			if !notify(err, "") {
				return
			}
			b, err := library.Import(db, path)
			if notify(err, locales.BooksImported()) {
				reload()
				detail(b)
			}
		})
	}
	info := shelfActions{db: db, open: open, detail: detail, edit: edit, remove: remove, importFile: importFile, reload: reload}
	ui.DynamicOn(changes(db, refresh).Get, func(int64) {
		list, err := library.Books(db, false)
		d.PageBar(locales.Books(), func() {
			add := button("plus", locales.NewBook(), d.PrimaryButton, create)
			// Element shortcuts stay with the shelf when the detail page covers it.
			add.OverlayShortcut(ui.Cmd, ui.KeyN, create).OverlayShortcut(ui.Cmd, ui.KeyO, importFile)
			add.PopoverMenu(func(m *ui.Menu) {
				d.Menu(m)
				m.Item(locales.BooksImport()).Icon(menuIcon("restore")).OnClick(importFile)
			})
		}, locales.BooksCount(len(list)))
		if err != nil {
			ui.Text(err.Error()).Style(s.Padding(20), s.TextColor(d.Danger))
			return
		}
		menu := func(m *ui.Menu) {
			d.Menu(m)
			m.Item(locales.NewBook()).Icon(menuIcon("plus")).OnClick(create)
			m.Item(locales.BooksImport()).Icon(menuIcon("restore")).Shortcut(ui.Cmd, ui.KeyO).OnClick(importFile)
		}
		if len(list) == 0 {
			ui.Column().PopoverMenu(menu).Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				empty("book", locales.BooksEmpty(), locales.BooksEmptyHint(), func() { button("plus", locales.NewBook(), d.PrimaryButton, create).Style(medium) })
			})
			return
		}
		grid := ui.GridView(list, func(b library.Book) int64 { return b.ID }, func(b library.Book, row ui.ListRow) {
			row.Element().Style(s.Padding(0), s.Align(s.Stretch), s.Radius(8))
			info.card(b)
		}).CellSize(320, 229).Label(locales.BooksList()).Style(s.Grow(1), s.MinHeight(0), s.Gap(16), s.Padding(24, 22, 24, 16), s.Background(s.Transparent))
		grid.TrackScroll(scroll).PopoverMenu(menu)
	})
	ui.DialogFor(edit, func(b *library.Book, panel ui.Element) {
		bookForm(panel, *b, func() { edit.Set(nil) }, func(next library.Book) error {
			isNew := next.ID == 0
			var err error
			if isNew {
				next, err = library.CreateBook(db, next)
			} else {
				err = library.UpdateBook(db, next)
			}
			if err != nil {
				return err
			}
			edit.Set(nil)
			reload()
			if isNew {
				detail(next)
				open(next)
			} else {
				notify(nil, locales.BooksSaved())
			}
			return nil
		})
	})
	ui.DialogFor(remove, func(b *library.Book, panel ui.Element) {
		confirm(panel, locales.BooksTrashBook, func() string { return locales.BooksTrashBookQuestion(b.Title) }, locales.MoveToTrash,
			func() { remove.Set(nil) }, func() {
				if notify(library.Trash(db, b.ID, true), locales.BooksTrashed()) {
					reload()
				}
			})
	})
}

type shelfActions struct {
	db                 *sqlite.DB
	open, detail       func(library.Book)
	edit, remove       *ui.Signal[*library.Book]
	importFile, reload func()
}

func (a shelfActions) card(b library.Book) {
	update := func(next library.Book, msg string) {
		if notify(library.UpdateBook(a.db, next), msg) {
			a.reload()
		}
	}
	choose := coverChooser(func(photo library.Cover) {
		next := b
		next.Cover = photo
		update(next, locales.BooksCoverUpdated())
	})
	menu := func(m *ui.Menu) {
		d.Menu(m)
		m.Item(locales.BooksDetails()).Icon(menuIcon("eye")).OnClick(func() { a.detail(b) })
		m.Item(locales.BooksContinue()).Icon(menuIcon("writing")).OnClick(func() { a.open(b) })
		m.Item(locales.BooksChangeCover()).Icon(menuIcon("photo")).OnClick(choose)
		m.Item(locales.BooksEdit()).Icon(menuIcon("edit")).OnClick(func() { a.edit.Set(&b) })
		action, icon := locales.BooksArchiveBook(), "archive"
		if b.Status == "archived" {
			action, icon = locales.BooksResume(), "restore"
		}
		m.Item(action).Icon(menuIcon(icon)).OnClick(func() {
			next := b
			next.Status = "archived"
			message := locales.BooksBookArchived()
			if b.Status == "archived" {
				next.Status = "writing"
				message = locales.BooksBookResumed()
			}
			update(next, message)
		})
		m.Separator()
		m.Submenu(locales.BooksExport(), func(sub *ui.Menu) {
			add := func(label, icon, ext string) {
				sub.Item(label).Icon(menuIcon(icon)).OnClick(func() {
					saveFile(a.db, b, locales.BooksExportAs(label), ext)
				})
			}
			add(locales.BooksExportTXT(), "file-text", "txt")
			add(locales.BooksExportEPUB(), "book", "epub")
			add(locales.BooksExportMarkdown(), "code", "md")
		}).Icon(menuIcon("file-text"))
		m.Item(locales.BooksBackup()).Icon(menuIcon("archive")).OnClick(func() { saveFile(a.db, b, locales.BooksBackup(), "json") })
		m.Item(locales.BooksImport()).Icon(menuIcon("restore")).OnClick(a.importFile)
		m.Separator()
		m.Item(locales.MoveToTrash()).Icon(menuIcon("trash")).Danger().OnClick(func() { a.remove.Set(&b) })
	}
	ui.Column().PopoverMenu(menu).Style(d.Card, s.Radius(8), s.Padding(0), s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.ButtonBase().Label(b.Title).OnClick(func() { a.detail(b) }).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start), s.Padding(16), s.Grow(1), s.FontWeight(445), s.TextColor(d.Text)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Height(54), s.Align(s.Center)).Children(func() {
				cover(b.Cover, 36, 54, "book", "")
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(b.Title).Style(s.FontSize(15), s.FixedLineHeight(21), s.FontWeight(600), s.SingleLine(true))
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Text(genre(b)).Style(caption, s.TextColor(d.Muted), s.SingleLine(true), s.MinWidth(0))
						ui.Text(locales.BooksStatus(b.Status)).Style(caption, s.TextColor(d.Muted), s.FontSize(9.65), s.FixedLineHeight(13), s.NoShrink(true), s.Radius(10), s.Padding(2, 6), s.Background(d.Raised))
					})
				})
			})
			summary := b.Summary
			if summary == "" {
				summary = locales.BooksNoSummary()
			}
			ui.Text(summary).Style(s.FontSize(15), s.TextColor(d.Muted), s.Height(40), s.FixedLineHeight(20), s.MaxLines(2), s.Margin(16, 0))
			bar(b)
			ui.Row().Style(s.Margin(8, 0, 0, 0)).Children(func() {
				ui.Text(locales.WordCount(int(b.WordCount))).Style(caption, s.TextColor(d.Muted))
				ui.Spacer()
				ui.Text(fmt.Sprintf("%.0f%%", math.Round(float64(progress(b))))).Style(caption, s.TextColor(d.Muted))
			})
		})
		ui.Divider().Style(d.Line, s.Opacity(.6))
		ui.Row().Style(s.Height(39), s.Padding(0, 12), s.Gap(8)).Children(func() {
			ui.Text(locales.BooksUpdated(time.Unix(b.UpdatedAt, 0))).Style(caption, s.TextColor(d.Muted), s.SingleLine(true), s.Grow(1))
			iconButton("edit", locales.BooksOpenEditor(), 28, func() { a.open(b) })
			d.MenuButton(locales.BooksMore(b.Title), menu).Style(s.Width(28)).Children(func() { ui.Icon(d.Icon("dots-vertical")).Style(s.FontSize(17)) })
		})
	})
}

func defaultSavePath(b library.Book, ext string) (string, error) {
	desktop, err := mygo.App.Path(mygo.PathDesktop)
	if err != nil {
		return "", err
	}
	if ext == "json" {
		return filepath.Join(desktop, fmt.Sprintf("Faro-%d.json", b.ID)), nil
	}
	name := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, b.Title)
	switch suffix := filepath.Ext(name); strings.ToLower(suffix) {
	case ".txt", ".epub", ".md":
		name = strings.TrimSuffix(name, suffix)
	}
	return filepath.Join(desktop, name+"."+ext), nil
}

func selectedSavePath(path, ext string) (string, error) {
	suffix := filepath.Ext(path)
	if suffix == "" {
		return path + "." + ext, nil
	}
	if !strings.EqualFold(suffix, "."+ext) {
		return "", errors.New(locales.BooksSaveExtension(ext))
	}
	return path, nil
}

func saveFile(db *sqlite.DB, b library.Book, label, ext string) {
	defaultPath, err := defaultSavePath(b, ext)
	if !notify(err, "") {
		return
	}
	save, success := library.Export, locales.BooksExported
	if ext == "json" {
		save, success = library.Backup, locales.BooksBackedUp
	}
	filedialog.Save(label, defaultPath, ext, func(path string, err error) {
		if err == nil {
			path, err = selectedSavePath(path, ext)
		}
		if !notify(err, "") {
			return
		}
		// Formatting and compressing a long manuscript can take multiple
		// frames. Finish the write before shutdown closes the shared database.
		view := ui.Current()
		done := make(chan struct{})
		off := mygo.App.OnWillQuit(func(*mygo.QuitEvent) { <-done })
		go func() {
			err := save(db, b.ID, path)
			close(done)
			off()
			view.Post(func() { notify(err, success()) })
		}()
	})
}

func decodeCover(photo library.Cover, maxSide int) (ui.ImageSource, error) {
	data, err := photo.Bytes()
	if err != nil {
		return nil, err
	}
	return ui.DecodeBitmapScaled(data, maxSide)
}

// Some formats decode at full resolution before scaling. Limit peak memory
// when the shelf requests a whole screen of thumbnails at once.
var coverLoads = make(chan struct{}, 2)

func cover(photo library.Cover, w, h float32, icon, label string) {
	attrs := s.Of(s.Width(w), s.Height(h), s.NoShrink(true), s.Radius(4), s.Overflow(s.Clip))
	if w == 0 {
		attrs = s.Of(s.Width(s.Fill), s.Height(s.Fill))
		h = 252
	}
	if photo.Empty() {
		coverPlaceholder(attrs, icon, label)
		return
	}
	ui.Errored(func(error, func()) { coverPlaceholder(attrs, icon, label) }, func() {
		bitmap := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (ui.ImageSource, error) {
			select {
			case coverLoads <- struct{}{}:
				defer func() { <-coverLoads }()
				return decodeCover(photo, int(h*2))
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
		ui.Image(bitmap).Fit(ui.Cover).Style(attrs)
	})
}

func coverPlaceholder(attrs s.Attr, icon, label string) {
	color, bg := d.Primary, d.Primary.Alpha(.10)
	size := float32(20)
	if label != "" {
		color, bg = d.Secondary, d.Raised
		size = 28
	}
	if icon == "photo" {
		size = 24
	}
	ui.Column().Style(attrs, s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		ui.Icon(d.Icon(icon)).Style(s.FontSize(size), s.TextColor(color))
		if label != "" {
			ui.Text(label).Style(caption)
		}
	})
}
