package library

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/locales"
)

// Export takes one snapshot of the public manuscript in reading order.
// TXT can use the stored plain text directly, even for very large books.
func Export(db *sqlite.DB, bookID int64, path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".txt" && ext != ".md" && ext != ".epub" {
		return errors.New(locales.LibraryExportType())
	}
	var book Book
	var cover []byte
	var rows sqlite.Rows
	err := db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		if ext == ".epub" {
			meta, err := tx.Query(selectBook+"WHERE b.id=? AND b.trashed=0", bookID)
			if err != nil {
				return err
			}
			if len(meta.Values) == 0 {
				return errors.New(locales.LibraryMissingBook())
			}
			book = readBook(meta.Values[0])
			cover, err = book.Cover.Bytes()
			if err != nil {
				return err
			}
		}
		var err error
		rows, err = tx.Query(`SELECT n.kind, n.title, d.plain_text, CASE WHEN ? THEN d.rich_text END`+nodeFrom+`
			JOIN books b ON b.id=n.book_id LEFT JOIN drafts d ON d.id=n.draft_id
			WHERE b.id=? AND b.trashed=0 AND n.trashed=0 AND n.kind IN ('volume','chapter')`+nodeOrder, ext != ".txt", bookID)
		return err
	})
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(rows.Values, func(row []any) bool { return row[0] == "chapter" }) {
		return errors.New(locales.LibraryNoChapters())
	}
	return writeFile(db, path, func(f *os.File) error {
		if ext == ".txt" {
			return writeText(f, rows)
		}
		volumes, err := manuscriptVolumes(rows)
		if err != nil {
			return err
		}
		if ext == ".md" {
			return writeMarkdown(f, volumes)
		}
		return writeEPUB(f, book, cover, volumes)
	})
}

func manuscriptVolumes(rows sqlite.Rows) ([]volume, error) {
	var volumes []volume
	for _, row := range rows.Values {
		title := row[1].(string)
		if row[0] == "volume" {
			volumes = append(volumes, volume{title: title})
			continue
		}
		if len(volumes) == 0 {
			return nil, errors.New(locales.LibraryIncompleteOutline())
		}
		raw, ok := row[3].(string)
		if !ok {
			return nil, errors.New(locales.LibraryUnlinkedText(title))
		}
		text, err := decodeText(title, []byte(raw))
		if err != nil {
			return nil, err
		}
		if text.PlainText() != row[2] {
			return nil, errors.New(locales.LibraryTextMismatch(title))
		}
		v := &volumes[len(volumes)-1]
		v.chapters = append(v.chapters, chapter{title: title, text: text})
	}
	return volumes, nil
}

func writeMarkdown(dst io.Writer, volumes []volume) error {
	w := bufio.NewWriter(dst)
	heading := func(level int, title string) {
		h := richtext.TextOf(richtext.Paragraph{
			Style: richtext.ParagraphStyle{Heading: level},
			Runs:  []richtext.Run{{Text: title}},
		})
		w.WriteString(h.Markdown())
		w.WriteString("\n\n")
	}
	for _, v := range volumes {
		heading(1, v.title)
		for _, c := range v.chapters {
			heading(2, c.title)
			w.WriteString(c.text.Markdown())
			w.WriteString("\n\n")
		}
	}
	return w.Flush()
}
