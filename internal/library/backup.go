package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/locales"
)

// A portable copy contains no database IDs. Slice order is the reading order.
type bookFile struct {
	Title       string  `json:"title"`
	Genre       string  `json:"genre"`
	Status      string  `json:"status"`
	TargetWords *int64  `json:"targetWords"`
	Cover       []byte  `json:"cover,omitempty"`
	Summary     string  `json:"summary"`
	Contents    []entry `json:"contents"`
}

type entry struct {
	Kind     string          `json:"kind"`
	Title    string          `json:"title"`
	Text     json.RawMessage `json:"text,omitempty"`
	Marks    []backupMark    `json:"marks,omitempty"`
	Children []entry         `json:"children,omitempty"`
}

// Read the cover while the transaction still protects its reference. Rename
// only after the complete JSON has reached disk, preserving any earlier backup.
func Backup(db *sqlite.DB, bookID int64, path string) error {
	var rows sqlite.Rows
	var marks map[int64][]backupMark
	var file bookFile
	err := db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		meta, err := tx.Query(selectBook+"WHERE b.id=? AND b.trashed=0", bookID)
		if err != nil {
			return err
		}
		if len(meta.Values) == 0 {
			return errors.New(locales.LibraryBookToBackup())
		}
		b := readBook(meta.Values[0])
		cover, err := b.Cover.Bytes()
		if err != nil {
			return err
		}
		file = bookFile{Title: b.Title, Genre: b.Genre, TargetWords: &b.TargetWords, Status: b.Status, Cover: cover, Summary: b.Summary, Contents: []entry{}}
		marks, err = backupMarks(tx, bookID)
		if err != nil {
			return err
		}
		rows, err = tx.Query("SELECT n.kind, n.title, n.volume_id, d.rich_text, d.plain_text, d.id"+nodeFrom+
			"LEFT JOIN drafts d ON d.id = n.draft_id WHERE n.book_id = ? AND n.trashed=0"+nodeOrder, bookID)
		return err
	})
	if err != nil {
		return err
	}
	for _, row := range rows.Values {
		item := entry{Kind: row[0].(string), Title: row[1].(string)}
		if item.Kind != "volume" {
			encoded, ok := row[3].(string)
			if !ok {
				return errors.New(locales.LibraryUnlinkedText(item.Title))
			}
			item.Text = json.RawMessage(encoded)
			text, err := decodeText(item.Title, item.Text)
			if err != nil {
				return err
			}
			if text.PlainText() != row[4] {
				return errors.New(locales.LibraryTextMismatch(item.Title))
			}
			item.Marks = marks[row[5].(int64)]
			tags := make(map[string]string, len(item.Marks))
			for i, m := range item.Marks {
				if err := m.validate(item.Title); err != nil {
					return err
				}
				tags[MarkTag(m.id)] = MarkTag(int64(i + 1))
			}
			updated, err := remapMarkTags(text, tags)
			if err != nil {
				return err
			}
			if updated != nil {
				item.Text = updated
			}
		}
		if row[2] == nil {
			file.Contents = append(file.Contents, item)
		} else {
			if len(file.Contents) == 0 || file.Contents[len(file.Contents)-1].Kind != "volume" {
				return errors.New(locales.LibraryIncompleteOutline())
			}
			volume := &file.Contents[len(file.Contents)-1]
			volume.Children = append(volume.Children, item)
		}
	}
	return writeFile(db, path, func(tmp *os.File) error { return json.NewEncoder(tmp).Encode(file) })
}

func writeFile(db *sqlite.DB, path string, write func(*os.File) error) error {
	if dest, err := os.Stat(path); err == nil {
		files, err := db.Query(context.Background(), "PRAGMA database_list")
		if err != nil {
			return err
		}
		for _, row := range files.Values {
			if src, err := os.Stat(row[2].(string)); err == nil && os.SameFile(src, dest) {
				return errors.New(locales.LibraryDatabaseOverwrite())
			}
		}
	}
	return writeAtomic(path, write)
}

func writeAtomic(path string, write func(*os.File) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".faro-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = write(tmp); err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Restore always creates a new book. Any invalid entry rolls back the entire copy.
func Restore(db *sqlite.DB, path string) (Book, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Book{}, err
	}
	var file bookFile
	if err := json.Unmarshal(data, &file); err != nil {
		return Book{}, fmt.Errorf("%s: %w", locales.LibraryReadBackup(), err)
	}
	if file.TargetWords == nil {
		return Book{}, errors.New(locales.BooksInvalidTarget())
	}
	if file.Contents == nil {
		return Book{}, errors.New(locales.LibraryMissingOutline())
	}
	b := Book{Title: file.Title, Genre: file.Genre, TargetWords: *file.TargetWords, Status: file.Status, Summary: file.Summary}
	if len(file.Cover) != 0 {
		b.Cover, err = NewCover(file.Cover)
		if err != nil {
			return Book{}, err
		}
	}
	return insertBook(db, b, func(tx *sqlite.Tx, id int64) error {
		for _, root := range file.Contents {
			n, err := root.restore(tx, id, 0)
			if err != nil {
				return err
			}
			for _, child := range root.Children {
				if _, err := child.restore(tx, id, n.ID); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (e entry) restore(tx *sqlite.Tx, bookID, volumeID int64) (Node, error) {
	node := Node{BookID: bookID, VolumeID: volumeID, Kind: e.Kind, Title: e.Title}
	if e.Kind == "volume" {
		if len(e.Text) != 0 || len(e.Marks) != 0 {
			return Node{}, errors.New(locales.LibraryVolumeWithText())
		}
		return insertNode(tx, node, richtext.Text{})
	}
	if len(e.Children) != 0 {
		return Node{}, errors.New(locales.LibraryChildren())
	}
	text, err := decodeText(e.Title, e.Text)
	if err != nil {
		return Node{}, err
	}
	node, err = insertNode(tx, node, text)
	if err != nil {
		return Node{}, err
	}
	return node, e.restoreMarks(tx, node.DraftID, text)
}

func decodeText(title string, data []byte) (richtext.Text, error) {
	text, err := document.DecodeText(data)
	if errors.Is(err, document.ErrMissingParagraph) {
		return text, errors.New(locales.LibraryMissingParagraph(title))
	}
	if err != nil {
		return text, fmt.Errorf("%s: %w", locales.LibraryReadText(title), err)
	}
	return text, nil
}
