package library

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/locales"
)

// VolumeID is zero at the root. Only volumes have no draft.
type Node struct {
	ID, BookID, VolumeID, DraftID int64
	WordCount, UpdatedAt          int64
	Trashed                       bool
	Kind, Title                   string
}

const nodeColumns = `n.id, n.book_id, ifnull(n.volume_id, 0), ifnull(n.draft_id, 0), n.kind, n.title, n.word_count, n.updated_at, n.trashed`
const nodeFrom = ` FROM nodes n LEFT JOIN nodes v ON v.id = n.volume_id `

// Sort root items by their own position, then children by their position inside the volume.
const nodeOrder = ` ORDER BY ifnull(v.position, n.position), n.volume_id IS NOT NULL, n.position`

func readNode(row []any) Node {
	return Node{
		ID: row[0].(int64), BookID: row[1].(int64), VolumeID: row[2].(int64),
		DraftID: row[3].(int64), Kind: row[4].(string), Title: row[5].(string),
		WordCount: row[6].(int64), UpdatedAt: row[7].(int64), Trashed: row[8].(int64) != 0,
	}
}

func Nodes(db *sqlite.DB, bookID int64) ([]Node, error) {
	rows, err := db.Query(context.Background(),
		"SELECT "+nodeColumns+nodeFrom+"JOIN books b ON b.id=n.book_id WHERE n.book_id = ? AND n.trashed=0 AND b.trashed=0"+nodeOrder, bookID)
	if err != nil {
		return nil, err
	}
	nodes := make([]Node, len(rows.Values))
	for i, row := range rows.Values {
		nodes[i] = readNode(row)
	}
	return nodes, nil
}

func checkParent(tx *sqlite.Tx, n Node) error {
	switch n.Kind {
	case "chapter":
		if n.VolumeID == 0 {
			return errors.New(locales.LibraryChooseVolume())
		}
	case "volume":
		if n.VolumeID != 0 {
			return errors.New(locales.LibraryNestedVolume())
		}
	case "note":
	default:
		return errors.New(locales.LibraryUnknownNode())
	}
	rows, err := tx.Query(`SELECT 1 FROM books b WHERE b.id=? AND b.trashed=0
		AND (?=0 OR EXISTS (SELECT 1 FROM nodes WHERE book_id=b.id AND id=? AND kind='volume' AND trashed=0))`,
		n.BookID, n.VolumeID, n.VolumeID)
	if err != nil {
		return err
	}
	if len(rows.Values) == 0 {
		return errors.New(locales.LibraryMissingParent())
	}
	return nil
}

func AddNode(db *sqlite.DB, n Node) (Node, error) {
	err := db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		var err error
		n, err = insertNode(tx, n, richtext.Text{})
		return err
	})
	if err != nil {
		return Node{}, err
	}
	return n, nil
}

func insertNode(tx *sqlite.Tx, n Node, text richtext.Text) (Node, error) {
	n.Title = strings.TrimSpace(n.Title)
	if n.Title == "" {
		return Node{}, errors.New(locales.LibraryEmptyNodeTitle())
	}
	if err := checkParent(tx, n); err != nil {
		return Node{}, err
	}
	n.DraftID, n.WordCount, n.Trashed = 0, 0, false
	if n.Kind != "volume" {
		encoded, err := text.MarshalJSON()
		if err != nil {
			return Node{}, err
		}
		plain := text.PlainText()
		n.WordCount = int64(document.CountWords(plain))
		draft, err := tx.Execute("INSERT INTO drafts (rich_text, plain_text,word_count) VALUES (?, ?, ?)",
			string(encoded), plain, n.WordCount)
		if err != nil {
			return Node{}, err
		}
		n.DraftID = draft.LastInsertID
	}
	result, err := tx.Query(`
		INSERT INTO nodes (book_id, volume_id, draft_id, kind, title,word_count,position)
		SELECT ?, nullif(?, 0), nullif(?, 0), ?, ?, ?, ifnull(max(position), 0) + 1
		FROM nodes WHERE book_id = ? AND volume_id IS nullif(?, 0) RETURNING id, updated_at`,
		n.BookID, n.VolumeID, n.DraftID, n.Kind, n.Title, n.WordCount, n.BookID, n.VolumeID)
	if err != nil {
		return Node{}, err
	}
	n.ID, n.UpdatedAt = result.Values[0][0].(int64), result.Values[0][1].(int64)
	return n, nil
}

func Rename(db *sqlite.DB, bookID, id int64, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return errors.New(locales.LibraryEmptyNodeTitle())
	}
	return changed(db.Execute(context.Background(),
		`UPDATE nodes SET title = ? WHERE book_id = ? AND id = ? AND trashed=0
		 AND EXISTS (SELECT 1 FROM books WHERE id=nodes.book_id AND trashed=0)`, title, bookID, id))
}

// Move places a node before a sibling in the destination group, or last if beforeID is zero.
func Move(db *sqlite.DB, bookID, id, volumeID, beforeID int64) error {
	return db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		rows, err := tx.Query("SELECT kind FROM nodes WHERE book_id = ? AND id = ? AND trashed=0", bookID, id)
		if err != nil {
			return err
		}
		if len(rows.Values) == 0 {
			return errors.New(locales.LibraryMissingNode())
		}
		if err := checkParent(tx, Node{BookID: bookID, VolumeID: volumeID, Kind: rows.Values[0][0].(string)}); err != nil {
			return err
		}
		if beforeID == 0 {
			return changed(tx.Execute(`
				UPDATE nodes SET volume_id = nullif(?, 0), position = (
					SELECT ifnull(max(position), 0) + 1 FROM nodes
					WHERE book_id = ? AND volume_id IS nullif(?, 0)
				) WHERE book_id = ? AND id = ?`, volumeID, bookID, volumeID, bookID, id))
		}
		target, err := tx.Query(`
			SELECT position FROM nodes WHERE book_id = ? AND volume_id IS nullif(?, 0) AND id = ? AND trashed=0`,
			bookID, volumeID, beforeID)
		if err != nil {
			return err
		}
		if len(target.Values) == 0 {
			return errors.New(locales.LibraryInvalidDestination())
		}
		if beforeID == id {
			return nil
		}
		position := target.Values[0][0]
		_, err = tx.Execute(`
			UPDATE nodes SET position = position + 1
			WHERE book_id = ? AND volume_id IS nullif(?, 0) AND position >= ?`, bookID, volumeID, position)
		if err != nil {
			return err
		}
		return changed(tx.Execute("UPDATE nodes SET volume_id = nullif(?, 0), position = ? WHERE book_id = ? AND id = ?",
			volumeID, position, bookID, id))
	})
}

// A book may contain titles created in either language. Continue the
// sequence without rewriting any existing titles when the language changes.
var (
	volumeNumber  = regexp.MustCompile(`^(?:第([0-9]+)卷|Volume ([0-9]+))`)
	chapterNumber = regexp.MustCompile(`^(?:第([0-9]+)章|Chapter ([0-9]+))`)
)

func DefaultNodeTitle(kind string, nodes []Node, volumeID int64) string {
	if kind == "note" {
		return locales.LibraryUntitledNote()
	}
	pattern, title := chapterNumber, locales.LibraryChapterTitle
	if kind == "volume" {
		pattern, title = volumeNumber, locales.LibraryVolumeTitle
	}
	count, largest := 0, 0
	for _, n := range nodes {
		if n.Kind != kind || n.VolumeID != volumeID {
			continue
		}
		count++
		if m := pattern.FindStringSubmatch(n.Title); m != nil {
			number, err := strconv.Atoi(cmp.Or(m[1], m[2]))
			if err == nil {
				largest = max(largest, number)
			}
		}
	}
	if largest == 0 {
		largest = count
	}
	return title(largest + 1)
}
