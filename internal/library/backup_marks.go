package library

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/locales"
)

// MarkTag identifies a mark in rich text. In a backup its ID is the
// one-based position in the entry's marks, local to that draft.
func MarkTag(id int64) string { return "mark:" + strconv.FormatInt(id, 10) }

type backupMark struct {
	id    int64
	Title string `json:"title"`
	Note  string `json:"note"`
	Color string `json:"color"`
}

func (m backupMark) validate(title string) error {
	if strings.TrimSpace(m.Title) == "" {
		return errors.New(locales.EditorEnterBookmarkTitle())
	}
	if _, err := style.ParseHex(m.Color); err != nil {
		return errors.New(locales.LibraryReadText(title))
	}
	return nil
}

func backupMarks(tx *sqlite.Tx, bookID int64) (map[int64][]backupMark, error) {
	rows, err := tx.Query(`SELECT m.draft_id,m.id,m.title,m.note,m.color
		FROM marks m JOIN nodes n ON n.draft_id=m.draft_id
		WHERE n.book_id=? AND n.trashed=0 AND m.trashed=0 ORDER BY m.id`, bookID)
	if err != nil {
		return nil, err
	}
	marks := make(map[int64][]backupMark)
	for _, row := range rows.Values {
		id := row[0].(int64)
		marks[id] = append(marks[id], backupMark{row[1].(int64), row[2].(string), row[3].(string), row[4].(string)})
	}
	return marks, nil
}

func (e entry) restoreMarks(tx *sqlite.Tx, draftID int64, text richtext.Text) error {
	tags := make(map[string]string, len(e.Marks))
	for i, m := range e.Marks {
		if err := m.validate(e.Title); err != nil {
			return err
		}
		row, err := tx.Execute("INSERT INTO marks(draft_id,title,note,color) VALUES(?,?,?,?)", draftID, strings.TrimSpace(m.Title), m.Note, m.Color)
		if err != nil {
			return err
		}
		tags[MarkTag(int64(i+1))] = MarkTag(row.LastInsertID)
	}
	updated, err := remapMarkTags(text, tags)
	if err != nil || updated == nil {
		return err
	}
	_, err = tx.Execute("UPDATE drafts SET rich_text=? WHERE id=?", string(updated), draftID)
	return err
}

var markToken = regexp.MustCompile(`^mark:[0-9]+$`)

// Drop references to deleted or foreign marks even when the draft has no
// marks of its own. Keep the order of overlapping marks and other tags.
func remapMarkTags(text richtext.Text, tags map[string]string) ([]byte, error) {
	updated := text.Format(0, text.Len(), func(a *richtext.Attributes) {
		if !strings.Contains(a.Tag, "mark:") {
			return
		}
		parts := strings.Fields(a.Tag)
		kept := parts[:0]
		for _, token := range parts {
			if markToken.MatchString(token) {
				token = tags[token]
			}
			if token != "" {
				kept = append(kept, token)
			}
		}
		a.Tag = strings.Join(kept, " ")
	})
	if updated.Same(text) {
		return nil, nil
	}
	return updated.MarshalJSON()
}
