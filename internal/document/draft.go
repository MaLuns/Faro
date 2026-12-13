package document

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/locales"
)

// SaveMode selects which part of a save is due. An already autosaved
// revision can be archived without advancing the revision or statistics.
type SaveMode uint8

const (
	SaveWithHistory SaveMode = iota
	Autosave
	HistoryOnly
)

type Draft struct {
	Mode         SaveMode
	ID           int64
	Revision     int64
	Text         richtext.Text
	RestoredFrom *int64
}

type conflictError struct{}

func (conflictError) Error() string { return locales.DraftChanged() }

var ErrConflict = conflictError{}

var ErrMissingParagraph = errors.New("missing document paragraph")

// DecodeText validates persisted MyGo text. MyGo also decodes null and
// unrelated objects as empty, but a saved blank page has a styled paragraph.
func DecodeText(data []byte) (richtext.Text, error) {
	var text richtext.Text
	if err := text.UnmarshalJSON(data); err != nil {
		return text, err
	}
	if text.Len() == 0 {
		var body struct {
			Paragraphs []struct {
				Style *struct{} `json:"style"`
			} `json:"paragraphs"`
		}
		if err := json.Unmarshal(data, &body); err != nil || len(body.Paragraphs) == 0 || body.Paragraphs[0].Style == nil {
			return text, ErrMissingParagraph
		}
	}
	return text, nil
}

func decodeDraft(id, revision int64, data []byte) (Draft, error) {
	text, err := DecodeText(data)
	if errors.Is(err, ErrMissingParagraph) {
		return Draft{}, errors.New(locales.DraftInvalid(int(id)))
	}
	if err != nil {
		return Draft{}, fmt.Errorf("%s: %w", locales.DraftDecode(int(id)), err)
	}
	return Draft{ID: id, Revision: revision, Text: text}, nil
}

func Load(db *sqlite.DB, id int64) (Draft, error) {
	rows, err := db.Query(context.Background(), "SELECT revision, rich_text, plain_text FROM drafts WHERE id = ?", id)
	if err != nil {
		return Draft{}, fmt.Errorf("%s: %w", locales.DraftLoad(int(id)), err)
	}
	if len(rows.Values) == 0 {
		return Draft{}, errors.New(locales.DraftMissing(int(id)))
	}
	row := rows.Values[0]
	revision, revOK := row[0].(int64)
	encoded, textOK := row[1].(string)
	if !revOK || !textOK {
		return Draft{}, errors.New(locales.DraftInvalid(int(id)))
	}
	draft, err := decodeDraft(id, revision, []byte(encoded))
	if err != nil {
		return Draft{}, err
	}
	if draft.Text.PlainText() != row[2] {
		return Draft{}, errors.New(locales.DraftMismatch(int(id)))
	}
	return draft, nil
}

// Save checks the expected revision for both writes and snapshots.
func Save(db *sqlite.DB, draft Draft) error {
	if draft.Mode == HistoryOnly {
		return archiveSaved(db, draft.ID, draft.Revision)
	}
	encoded, err := draft.Text.MarshalJSON()
	if err != nil {
		return fmt.Errorf("%s: %w", locales.DraftEncode(int(draft.ID)), err)
	}
	plain := draft.Text.PlainText()
	ctx := context.Background()
	// Keep the imported original on its first edit. Before restoring an
	// older version also protect an autosave recovered after an interruption.
	previous, err := db.Query(ctx, `SELECT plain_text, word_count, CASE
		WHEN ((revision=0 AND plain_text<>'') OR ?) AND NOT EXISTS (
			SELECT 1 FROM draft_history WHERE draft_id=drafts.id AND revision=drafts.revision
		) THEN rich_text END FROM drafts WHERE id=? AND revision=?`,
		draft.RestoredFrom != nil, draft.ID, draft.Revision)
	if err != nil {
		return err
	}
	if len(previous.Values) == 0 {
		return ErrConflict
	}
	row := previous.Values[0]
	added, deleted := changes(row[0].(string), plain)
	count := CountWords(plain)
	var current, summary []byte
	if draft.Mode == SaveWithHistory {
		current, summary, err = historyEntry(encoded, versionSummary{Words: count, RestoredFrom: draft.RestoredFrom})
		if err != nil {
			return err
		}
	}
	var original, originalSummary []byte
	if text, ok := row[2].(string); ok {
		original, originalSummary, err = historyEntry([]byte(text), versionSummary{Words: int(row[1].(int64))})
		if err != nil {
			return err
		}
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		result, err := tx.Execute(`UPDATE drafts SET rich_text=?,plain_text=?,word_count=?,added_words=?,deleted_words=?,revision=revision+1
			WHERE id=? AND revision=?`, string(encoded), plain, count, added, deleted, draft.ID, draft.Revision)
		if err != nil {
			return fmt.Errorf("%s: %w", locales.DraftSave(int(draft.ID)), err)
		}
		if result.Changes == 0 {
			return ErrConflict
		}
		if original != nil {
			if _, err := tx.Execute(insertHistory, draft.ID, draft.Revision, string(originalSummary), original); err != nil {
				return err
			}
		}
		if current != nil {
			_, err = tx.Execute(insertHistory, draft.ID, draft.Revision+1, string(summary), current)
		}
		return err
	})
}
