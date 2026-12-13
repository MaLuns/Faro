package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/MaLuns/faro/locales"
)

// Open prepares a local library. The caller owns the returned connection.
func Open(path string) (*sqlite.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("%s: %w", locales.DatabaseCreateDir(), err)
	}
	ctx := context.Background()
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.DatabaseOpen(), err)
	}
	_, err = db.Transaction(ctx, []sqlite.Statement{
		{SQL: `CREATE TABLE IF NOT EXISTS drafts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			word_count INTEGER NOT NULL DEFAULT 0,
			added_words INTEGER NOT NULL DEFAULT 0,
			deleted_words INTEGER NOT NULL DEFAULT 0,
			revision INTEGER NOT NULL DEFAULT 0 CHECK (revision >= 0),
			rich_text TEXT NOT NULL,
			plain_text TEXT NOT NULL
		) STRICT`},
		{SQL: `CREATE TABLE IF NOT EXISTS marks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			draft_id INTEGER NOT NULL REFERENCES drafts(id) ON DELETE CASCADE,
			title TEXT NOT NULL, note TEXT NOT NULL, color TEXT NOT NULL,
			trashed INTEGER NOT NULL DEFAULT 0 CHECK (trashed IN (0,1))
		) STRICT`},
		{SQL: `CREATE INDEX IF NOT EXISTS marks_by_draft ON marks(draft_id, trashed)`},
		{SQL: historyTable},
		{SQL: searchTable},
		{SQL: searchInsert},
		{SQL: searchDelete},
		{SQL: searchUpdate},
		{SQL: `CREATE TABLE IF NOT EXISTS books (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			genre TEXT NOT NULL,
			target_words INTEGER NOT NULL CHECK (target_words >= 0),
			status TEXT NOT NULL CHECK (status IN ('writing', 'archived')),
			updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
			summary TEXT NOT NULL,
			trashed INTEGER NOT NULL DEFAULT 0 CHECK (trashed IN (0, 1))
		) STRICT`},
		{SQL: `CREATE TABLE IF NOT EXISTS book_covers (
			book_id INTEGER PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
			filename TEXT NOT NULL
		) STRICT`},
		// Keep one last-write sequence per book, including saves in the same
		// second. The book timestamp remains a Unix time in seconds.
		{SQL: `CREATE TABLE IF NOT EXISTS book_updates (
			sequence INTEGER PRIMARY KEY,
			book_id INTEGER NOT NULL UNIQUE REFERENCES books(id) ON DELETE CASCADE
		) STRICT`},
		{SQL: `CREATE TRIGGER IF NOT EXISTS book_created AFTER INSERT ON books BEGIN
			INSERT OR REPLACE INTO book_updates(book_id) VALUES (NEW.id);
		END`},
		{SQL: `CREATE TRIGGER IF NOT EXISTS book_updated AFTER UPDATE OF updated_at ON books BEGIN
			INSERT OR REPLACE INTO book_updates(book_id) VALUES (NEW.id);
		END`},
		{SQL: `CREATE TABLE IF NOT EXISTS nodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
			volume_id INTEGER,
			draft_id INTEGER UNIQUE REFERENCES drafts(id),
			kind TEXT NOT NULL CHECK (kind IN ('volume', 'chapter', 'note')),
			title TEXT NOT NULL,
			position INTEGER NOT NULL,
			updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
			word_count INTEGER NOT NULL DEFAULT 0,
			trashed INTEGER NOT NULL DEFAULT 0 CHECK (trashed IN (0, 1, 2)),
			UNIQUE (book_id, id),
			FOREIGN KEY (book_id, volume_id) REFERENCES nodes(book_id, id) ON DELETE CASCADE,
			CHECK ((kind = 'volume') = (draft_id IS NULL)),
			CHECK (kind != 'volume' OR volume_id IS NULL),
			CHECK (kind != 'chapter' OR volume_id IS NOT NULL)
		) STRICT`},
		{SQL: `CREATE INDEX IF NOT EXISTS node_order ON nodes(book_id, volume_id, position)`},
		{SQL: `CREATE TRIGGER IF NOT EXISTS draft_saved AFTER UPDATE OF revision ON drafts BEGIN
			UPDATE nodes SET word_count=NEW.word_count WHERE draft_id=NEW.id;
		END`},
		{SQL: `CREATE TRIGGER IF NOT EXISTS node_created AFTER INSERT ON nodes BEGIN
			UPDATE books SET updated_at=unixepoch() WHERE id=NEW.book_id;
		END`},
		{SQL: `CREATE TRIGGER IF NOT EXISTS node_edited AFTER UPDATE OF title, volume_id, word_count, trashed ON nodes BEGIN
			UPDATE nodes SET updated_at=unixepoch() WHERE id=NEW.id;
			UPDATE books SET updated_at=unixepoch() WHERE id=NEW.book_id;
		END`},
		{SQL: `CREATE TRIGGER IF NOT EXISTS node_deleted AFTER DELETE ON nodes BEGIN
			DELETE FROM drafts WHERE id=OLD.draft_id;
		END`},
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", locales.DatabaseInit(), err)
	}
	return db, nil
}
