package document

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/MaLuns/faro/locales"
)

type Version struct {
	Revision   int64
	ArchivedAt time.Time
	summary    *versionSummary
}

// Store the facts of a save so an open history can follow the interface language.
type versionSummary struct {
	Words        int    `json:"words"`
	RestoredFrom *int64 `json:"restoredFrom,omitempty"`
}

func (v Version) Summary() string {
	if v.Revision == 0 {
		return locales.HistoryOriginal()
	}
	if v.summary == nil {
		return ""
	}
	if source := v.summary.RestoredFrom; source != nil {
		return locales.HistoryRestored(int(*source))
	}
	return locales.HistoryDraft(v.summary.Words)
}

func snapshot(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(data); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const insertHistory = "INSERT INTO draft_history(draft_id,revision,summary,snapshot) VALUES(?,?,?,?)"

func historyEntry(data []byte, info versionSummary) (compressed, summary []byte, err error) {
	summary, err = json.Marshal(info)
	if err != nil {
		return nil, nil, err
	}
	compressed, err = snapshot(data)
	return compressed, summary, err
}

// Snapshot the committed rich text without a second UPDATE to drafts.
// The guarded insert also checks for edits made during compression.
func archiveSaved(db *sqlite.DB, id, revision int64) error {
	ctx := context.Background()
	rows, err := db.Query(ctx, "SELECT rich_text,word_count FROM drafts WHERE id=? AND revision=?", id, revision)
	if err != nil {
		return err
	}
	if len(rows.Values) == 0 {
		return ErrConflict
	}
	row := rows.Values[0]
	data, summary, err := historyEntry([]byte(row[0].(string)), versionSummary{Words: int(row[1].(int64))})
	if err != nil {
		return err
	}
	result, err := db.Execute(ctx, `INSERT INTO draft_history(draft_id,revision,summary,snapshot)
		SELECT id,revision,?,? FROM drafts WHERE id=? AND revision=?
		ON CONFLICT(draft_id,revision) DO NOTHING`, string(summary), data, id, revision)
	if err != nil {
		return err
	}
	if result.Changes != 0 {
		return nil
	}
	// A repeated request for the same revision is harmless. Preserve the
	// original timestamp and any restore information.
	rows, err = db.Query(ctx, "SELECT 1 FROM drafts WHERE id=? AND revision=?", id, revision)
	if err != nil {
		return err
	}
	if len(rows.Values) == 0 {
		return ErrConflict
	}
	return nil
}

// History lists snapshots. Read the compressed text only when selected.
func History(db *sqlite.DB, id int64) ([]Version, error) {
	rows, err := db.Query(context.Background(),
		"SELECT revision, recorded_at, summary FROM draft_history WHERE draft_id = ? ORDER BY revision DESC", id)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.DraftHistory(int(id)), err)
	}
	versions := make([]Version, 0, len(rows.Values))
	for _, row := range rows.Values {
		v := Version{Revision: row[0].(int64), ArchivedAt: time.Unix(row[1].(int64), 0)}
		// A damaged label must not block access to a valid snapshot.
		if err := json.Unmarshal([]byte(row[2].(string)), &v.summary); err != nil {
			v.summary = nil
		}
		versions = append(versions, v)
	}
	return versions, nil
}

// ClearHistory removes only versions covered by the confirmation. A save
// completed while the panel was open belongs to a later revision.
func ClearHistory(db *sqlite.DB, id, through int64) error {
	_, err := db.Execute(context.Background(),
		"DELETE FROM draft_history WHERE draft_id = ? AND revision <= ?", id, through)
	return err
}

func LoadVersion(db *sqlite.DB, id, revision int64) (Draft, error) {
	rows, err := db.Query(context.Background(), "SELECT snapshot FROM draft_history WHERE draft_id = ? AND revision = ?", id, revision)
	if err != nil {
		return Draft{}, err
	}
	if len(rows.Values) == 0 {
		return Draft{}, errors.New(locales.DraftMissingVersion(int(id), int(revision)))
	}
	reader, err := gzip.NewReader(bytes.NewReader(rows.Values[0][0].([]byte)))
	if err != nil {
		return Draft{}, err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return Draft{}, err
	}
	return decodeDraft(id, revision, data)
}
