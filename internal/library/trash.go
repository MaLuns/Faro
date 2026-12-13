package library

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/MaLuns/faro/locales"
)

// Recycled describes one visible item, not the children that follow its parent.
type Recycled struct {
	ID, BookID              int64
	Kind, Title, Meta, Icon string
	MarkerColor             string
}

// An explicit deletion (1) survives deleting and restoring its volume. The
// remaining children follow the volume (2), including their original order.
func TrashNode(db *sqlite.DB, bookID, id int64, trashed bool) error {
	return db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		if err := changed(tx.Execute(`
			UPDATE nodes SET trashed = ? WHERE book_id = ? AND id = ? AND trashed = ?
			AND EXISTS (SELECT 1 FROM books WHERE id = ? AND trashed = 0)
			AND (volume_id IS NULL OR volume_id IN (SELECT id FROM nodes WHERE trashed = 0))`,
			trashed, bookID, id, !trashed, bookID)); err != nil {
			return err
		}
		from, to := 2, 0
		if trashed {
			from, to = 0, 2
		}
		_, err := tx.Execute("UPDATE nodes SET trashed = ? WHERE book_id = ? AND volume_id = ? AND trashed = ?", to, bookID, id, from)
		return err
	})
}

func RecycleBin(db *sqlite.DB) ([]Recycled, error) {
	books, err := Books(db, true)
	if err != nil {
		return nil, err
	}
	var items []Recycled
	for _, b := range books {
		genre := b.Genre
		if genre == "" {
			genre = locales.LibraryNoGenre()
		}
		items = append(items, Recycled{ID: b.ID, BookID: b.ID, Kind: "book", Title: b.Title,
			Meta: locales.LibraryTrashMeta(genre, time.Unix(b.UpdatedAt, 0)), Icon: "book"})
	}
	rows, err := db.Query(context.Background(), `
		SELECT n.id,n.book_id,n.title,n.kind,b.title FROM nodes n
		JOIN books b ON b.id=n.book_id LEFT JOIN nodes v ON v.id=n.volume_id
		WHERE n.trashed=1 AND b.trashed=0 AND ifnull(v.trashed,0)=0`+bookOrder+`,n.volume_id,n.position,n.id`)
	if err != nil {
		return nil, err
	}
	for _, r := range rows.Values {
		items = append(items, Recycled{ID: r[0].(int64), BookID: r[1].(int64), Kind: "node", Title: r[2].(string),
			Meta: locales.LibraryTrashNodeMeta(r[3].(string), r[4].(string)), Icon: "file-text"})
	}
	return items, nil
}

func RecycleAction(db *sqlite.DB, item Recycled, permanent bool) error {
	switch item.Kind {
	case "book":
		if !permanent {
			return Trash(db, item.ID, false)
		}
		return writeBook(db, &Book{ID: item.ID}, func(tx *sqlite.Tx) error {
			return changed(tx.Execute("DELETE FROM books WHERE id = ? AND trashed = 1", item.ID))
		})
	case "node":
		if !permanent {
			return TrashNode(db, item.BookID, item.ID, false)
		}
		return changed(db.Execute(context.Background(), `DELETE FROM nodes WHERE book_id = ? AND id = ? AND trashed = 1
			AND EXISTS (SELECT 1 FROM books WHERE id=nodes.book_id AND trashed=0)
			AND (volume_id IS NULL OR volume_id IN (SELECT id FROM nodes WHERE trashed=0))`, item.BookID, item.ID))
	default:
		return errors.New(locales.LibraryUnknownTrash())
	}
}
