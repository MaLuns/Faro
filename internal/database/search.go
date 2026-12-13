package database

// FTS5 stores the trigram index, with drafts as its external content. Triggers
// keep search consistent with normal saves and with transactional book restore.
const searchTable = `CREATE VIRTUAL TABLE IF NOT EXISTS draft_search USING fts5(
	plain_text, content='drafts', content_rowid='id', tokenize='trigram case_sensitive 1'
)`

const searchInsert = `CREATE TRIGGER IF NOT EXISTS index_draft AFTER INSERT ON drafts BEGIN
	INSERT INTO draft_search(rowid, plain_text) VALUES (NEW.id, NEW.plain_text);
END`

const searchDelete = `CREATE TRIGGER IF NOT EXISTS unindex_draft AFTER DELETE ON drafts BEGIN
	INSERT INTO draft_search(draft_search, rowid, plain_text) VALUES ('delete', OLD.id, OLD.plain_text);
END`

const searchUpdate = `CREATE TRIGGER IF NOT EXISTS reindex_draft
AFTER UPDATE OF plain_text ON drafts WHEN NEW.plain_text != OLD.plain_text BEGIN
	INSERT INTO draft_search(draft_search, rowid, plain_text) VALUES ('delete', OLD.id, OLD.plain_text);
	INSERT INTO draft_search(rowid, plain_text) VALUES (NEW.id, NEW.plain_text);
END`
