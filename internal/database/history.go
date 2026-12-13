package database

// A history entry is a self-contained snapshot of a saved revision.
// Listing history reads metadata only, even for very long chapters.
const historyTable = `CREATE TABLE IF NOT EXISTS draft_history (
	draft_id INTEGER NOT NULL REFERENCES drafts(id) ON DELETE CASCADE,
	revision INTEGER NOT NULL,
	recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
	summary TEXT NOT NULL,
	snapshot BLOB NOT NULL,
	PRIMARY KEY (draft_id, revision)
) STRICT`
