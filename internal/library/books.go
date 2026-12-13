// Package library owns books, their ordered contents and book-level operations.
package library

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/locales"
)

type Book struct {
	ID                                int64
	Title, Genre, Summary, Status     string
	Cover                             Cover
	WordCount, TargetWords, UpdatedAt int64
	Trashed                           bool
}

// NewBook supplies the initial values for a new work or manuscript import.
func NewBook(title string) Book {
	return Book{Title: title, Status: "writing", TargetWords: 100_000}
}

const selectBook = `SELECT b.id,b.title,b.genre,b.summary,b.status,ifnull(c.filename,''),b.target_words,b.updated_at,b.trashed,
	(SELECT ifnull(sum(n.word_count),0) FROM nodes n WHERE n.book_id=b.id AND n.trashed=0 AND n.kind='chapter')
	FROM books b LEFT JOIN book_covers c ON c.book_id=b.id `

const bookOrder = ` ORDER BY b.updated_at DESC,(SELECT sequence FROM book_updates WHERE book_id=b.id) DESC`

func readBook(r []any) Book {
	id := r[0].(int64)
	return Book{
		ID: id, Title: r[1].(string), Genre: r[2].(string), Summary: r[3].(string),
		Status: r[4].(string), Cover: Cover{bookID: id, name: r[5].(string)}, TargetWords: r[6].(int64),
		UpdatedAt: r[7].(int64), Trashed: r[8].(int64) != 0, WordCount: r[9].(int64),
	}
}

func Books(db *sqlite.DB, trashed bool) ([]Book, error) {
	rows, err := db.Query(context.Background(), selectBook+"WHERE b.trashed = ?"+bookOrder, trashed)
	if err != nil {
		return nil, err
	}
	books := make([]Book, len(rows.Values))
	for i, r := range rows.Values {
		books[i] = readBook(r)
	}
	return books, nil
}

func BookByID(db *sqlite.DB, id int64) (Book, error) {
	rows, err := db.Query(context.Background(), selectBook+"WHERE b.id=? AND b.trashed=0", id)
	if err != nil {
		return Book{}, err
	}
	if len(rows.Values) == 0 {
		return Book{}, errors.New(locales.LibraryMissingBook())
	}
	return readBook(rows.Values[0]), nil
}

func (b *Book) validate() error {
	b.Title = strings.TrimSpace(b.Title)
	b.Genre = strings.TrimSpace(b.Genre)
	if b.Title == "" {
		return errors.New(locales.LibraryEmptyTitle())
	}
	if b.TargetWords < 0 {
		return errors.New(locales.LibraryNegativeGoal())
	}
	if b.Status != "writing" && b.Status != "archived" {
		return errors.New(locales.LibraryUnknownStatus())
	}
	return nil
}

func insertBook(db *sqlite.DB, b Book, contents func(*sqlite.Tx, int64) error) (Book, error) {
	if err := b.validate(); err != nil {
		return Book{}, err
	}
	b.ID = 0
	err := writeBook(db, &b, func(tx *sqlite.Tx) error {
		result, err := tx.Execute("INSERT INTO books (title,genre,summary,status,target_words) VALUES (?,?,?,?,?)",
			b.Title, b.Genre, b.Summary, b.Status, b.TargetWords)
		if err != nil {
			return err
		}
		b.ID = result.LastInsertID
		return contents(tx, b.ID)
	})
	if err != nil {
		return Book{}, err
	}
	return BookByID(db, b.ID)
}

// CreateBook includes the first volume and its first chapter in the same commit.
func CreateBook(db *sqlite.DB, b Book) (Book, error) {
	return insertManuscript(db, b, singleChapter(richtext.Text{}))
}

type volume struct {
	title    string
	chapters []chapter
}

type chapter struct {
	title string
	text  richtext.Text
}

func singleChapter(body richtext.Text) []volume {
	return []volume{{
		title:    locales.LibraryVolumeTitle(1),
		chapters: []chapter{{title: locales.LibraryChapterTitle(1), text: body}},
	}}
}

func insertManuscript(db *sqlite.DB, b Book, volumes []volume) (Book, error) {
	return insertBook(db, b, func(tx *sqlite.Tx, id int64) error {
		for _, v := range volumes {
			parent, err := insertNode(tx, Node{BookID: id, Kind: "volume", Title: v.title}, richtext.Text{})
			if err != nil {
				return err
			}
			for _, c := range v.chapters {
				_, err := insertNode(tx, Node{BookID: id, VolumeID: parent.ID, Kind: "chapter", Title: c.title}, c.text)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func UpdateBook(db *sqlite.DB, b Book) error {
	if err := b.validate(); err != nil {
		return err
	}
	return writeBook(db, &b, func(tx *sqlite.Tx) error {
		return changed(tx.Execute(
			"UPDATE books SET title=?,genre=?,summary=?,status=?,target_words=?,updated_at=unixepoch() WHERE id=? AND trashed=0",
			b.Title, b.Genre, b.Summary, b.Status, b.TargetWords, b.ID))
	})
}

func Trash(db *sqlite.DB, bookID int64, trashed bool) error {
	return changed(db.Execute(context.Background(), "UPDATE books SET trashed=?,updated_at=unixepoch() WHERE id=?", trashed, bookID))
}

func changed(result sqlite.Result, err error) error {
	if err != nil {
		return err
	}
	if result.Changes != 1 {
		return errors.New(locales.LibraryMissingItem())
	}
	return nil
}
