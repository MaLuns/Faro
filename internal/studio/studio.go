// Package studio owns the character library, story timeline and writing statistics.
package studio

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

type book struct {
	db *sqlite.DB
	id int64
}

func Init(db *sqlite.DB) error {
	_, err := db.Transaction(context.Background(), []sqlite.Statement{
		{SQL: `CREATE TABLE IF NOT EXISTS characters (
			id INTEGER PRIMARY KEY AUTOINCREMENT, book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
			name TEXT NOT NULL, role TEXT NOT NULL, description TEXT NOT NULL,
			avatar BLOB NOT NULL, trashed INTEGER NOT NULL DEFAULT 0,
			UNIQUE(book_id,id)
		) STRICT`},
		{SQL: `CREATE TABLE IF NOT EXISTS graph_positions (
			book_id INTEGER NOT NULL, character_id INTEGER NOT NULL, x REAL NOT NULL, y REAL NOT NULL,
			PRIMARY KEY(book_id,character_id),
			FOREIGN KEY(book_id,character_id) REFERENCES characters(book_id,id) ON DELETE CASCADE
		) STRICT`},
		{SQL: `CREATE TABLE IF NOT EXISTS relationships (
			id INTEGER PRIMARY KEY AUTOINCREMENT, book_id INTEGER NOT NULL,
			source INTEGER NOT NULL,target INTEGER NOT NULL,label TEXT NOT NULL,description TEXT NOT NULL,
			CHECK (source != target),
			FOREIGN KEY(book_id,source) REFERENCES characters(book_id,id) ON DELETE CASCADE,
			FOREIGN KEY(book_id,target) REFERENCES characters(book_id,id) ON DELETE CASCADE
		) STRICT`},
		{SQL: `CREATE TABLE IF NOT EXISTS timeline (
			id INTEGER PRIMARY KEY AUTOINCREMENT,book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
			moment TEXT NOT NULL,title TEXT NOT NULL,description TEXT NOT NULL,position INTEGER NOT NULL
		) STRICT`},
		{SQL: `CREATE UNIQUE INDEX IF NOT EXISTS timeline_book_event ON timeline(book_id,id)`},
		{SQL: `CREATE TABLE IF NOT EXISTS timeline_lines (
			id INTEGER PRIMARY KEY AUTOINCREMENT, book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
			name TEXT NOT NULL, is_main INTEGER NOT NULL DEFAULT 0, active INTEGER NOT NULL DEFAULT 0,
			UNIQUE(book_id,id), UNIQUE(book_id,name)
		) STRICT`},
		{SQL: `CREATE UNIQUE INDEX IF NOT EXISTS timeline_main ON timeline_lines(book_id) WHERE is_main=1`},
		// Events belong to the book. Assigning one to a branch takes it off
		// the main line. Removing the branch only clears those assignments.
		{SQL: `CREATE TABLE IF NOT EXISTS timeline_members (
			event_id INTEGER PRIMARY KEY, book_id INTEGER NOT NULL, line_id INTEGER NOT NULL,
			FOREIGN KEY(book_id,event_id) REFERENCES timeline(book_id,id) ON DELETE CASCADE,
			FOREIGN KEY(book_id,line_id) REFERENCES timeline_lines(book_id,id) ON DELETE CASCADE
		) STRICT`},
		{SQL: activityTable},
		{SQL: chapterChanged},
	})
	return err
}

type person struct {
	id                      int64
	name, role, bio, avatar string
}
type relationship struct {
	id, source, target int64
	label, description string
}

func CharacterCount(db *sqlite.DB, bookID int64) (int, error) {
	rows, err := db.Query(context.Background(), "SELECT count(*) FROM characters WHERE book_id=? AND trashed=0", bookID)
	if err != nil {
		return 0, err
	}
	return int(rows.Values[0][0].(int64)), nil
}

func (b book) people() ([]person, error) {
	rows, err := b.db.Query(context.Background(), "SELECT id,name,role,description,avatar FROM characters WHERE book_id=? AND trashed=0 ORDER BY id", b.id)
	if err != nil {
		return nil, err
	}
	var people []person
	for _, r := range rows.Values {
		people = append(people, person{r[0].(int64), r[1].(string), r[2].(string), r[3].(string), string(r[4].([]byte))})
	}
	return people, nil
}

func (b book) savePerson(p *person) error {
	p.name = strings.TrimSpace(p.name)
	if p.name == "" {
		return errors.New(locales.StudioNameRequired())
	}
	if p.id == 0 {
		result, err := b.db.Execute(context.Background(), "INSERT INTO characters(book_id,name,role,description,avatar) VALUES (?,?,?,?,?)", b.id, p.name, p.role, p.bio, []byte(p.avatar))
		if err == nil {
			p.id = result.LastInsertID
		}
		return err
	}
	return change(b.db, "UPDATE characters SET name=?,role=?,description=?,avatar=? WHERE book_id=? AND id=? AND trashed=0", p.name, p.role, p.bio, []byte(p.avatar), b.id, p.id)
}

func (b book) relationships() ([]relationship, error) {
	rows, err := b.db.Query(context.Background(), `SELECT r.id,r.source,r.target,r.label,r.description FROM relationships r
		JOIN characters a ON a.id=r.source JOIN characters b ON b.id=r.target
		WHERE r.book_id=? AND a.trashed=0 AND b.trashed=0 ORDER BY r.id`, b.id)
	if err != nil {
		return nil, err
	}
	var result []relationship
	for _, r := range rows.Values {
		result = append(result, relationship{r[0].(int64), r[1].(int64), r[2].(int64), r[3].(string), r[4].(string)})
	}
	return result, nil
}

func (b book) saveRelationship(r relationship) error {
	r.label = strings.TrimSpace(r.label)
	if r.source == r.target {
		return errors.New(locales.StudioSameCharacter())
	}
	if r.label == "" {
		return errors.New(locales.StudioRelationRequired())
	}
	if r.id == 0 {
		return change(b.db, "INSERT INTO relationships(book_id,source,target,label,description) VALUES (?,?,?,?,?)", b.id, r.source, r.target, r.label, r.description)
	}
	return change(b.db, "UPDATE relationships SET source=?,target=?,label=?,description=? WHERE book_id=? AND id=?", r.source, r.target, r.label, r.description, b.id, r.id)
}

type missingItem struct{}

func (missingItem) Error() string { return locales.StudioMissing() }

var errMissing = missingItem{}

func change(db *sqlite.DB, sql string, args ...any) error {
	r, err := db.Execute(context.Background(), sql, args...)
	if err != nil {
		return err
	}
	if r.Changes != 1 {
		return errMissing
	}
	return nil
}

func Recycled(db *sqlite.DB) ([]library.Recycled, error) {
	rows, err := db.Query(context.Background(), `
		SELECT c.id,c.book_id,c.name,c.role
		FROM characters c JOIN books b ON c.book_id=b.id
		WHERE c.trashed=1 AND b.trashed=0`)
	if err != nil {
		return nil, err
	}
	var list []library.Recycled
	for _, v := range rows.Values {
		role := v[3].(string)
		if role == "" {
			role = locales.StudioNoRole()
		}
		list = append(list, library.Recycled{ID: v[0].(int64), BookID: v[1].(int64), Kind: "character",
			Title: v[2].(string), Meta: role, Icon: "users"})
	}
	return list, nil
}

func RecycleAction(db *sqlite.DB, item library.Recycled, permanent bool) error {
	if item.Kind != "character" {
		return errors.New(locales.StudioSelectCharacter())
	}
	if permanent {
		return change(db, "DELETE FROM characters WHERE id=? AND book_id=? AND trashed=1", item.ID, item.BookID)
	}
	return change(db, "UPDATE characters SET trashed=0 WHERE id=? AND book_id=? AND trashed=1", item.ID, item.BookID)
}
