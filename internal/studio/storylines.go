package studio

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/locales"
)

type storyLine struct {
	book
	lineID       int64
	name         string
	main, active bool
}

const lineNameLimit = 40

func lineName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > lineNameLimit {
		return "", errors.New(locales.StudioTimelineNameRequired())
	}
	return name, nil
}

func (b book) lines() ([]storyLine, error) {
	ctx := context.Background()
	const query = "SELECT id,name,is_main,active FROM timeline_lines WHERE book_id=? ORDER BY is_main DESC,id"
	rows, err := b.db.Query(ctx, query, b.id)
	if err == nil && len(rows.Values) == 0 {
		// The initial title becomes editable book data. It must not make
		// the timeline reload (and lose its draft) on a language change.
		_, err = b.db.Execute(ctx, `INSERT INTO timeline_lines(book_id,name,is_main,active)
			VALUES (?,?,1,1) ON CONFLICT DO NOTHING`, b.id, ui.Untrack(locales.StudioStoryTimeline))
		if err != nil {
			return nil, err
		}
		rows, err = b.db.Query(ctx, query, b.id)
	}
	if err != nil {
		return nil, err
	}
	var lines []storyLine
	for _, r := range rows.Values {
		lines = append(lines, storyLine{b, r[0].(int64), r[1].(string), r[2].(int64) == 1, r[3].(int64) == 1})
	}
	return lines, nil
}

func (l storyLine) createLine(name string) error {
	name, err := lineName(name)
	if err != nil {
		return err
	}
	return l.db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		res, err := tx.Execute(`INSERT INTO timeline_lines(book_id,name) VALUES (?,?)
			ON CONFLICT(book_id,name) DO NOTHING`, l.id, name)
		if err != nil {
			return err
		}
		if res.Changes != 1 {
			return errors.New(locales.StudioDuplicateTimeline())
		}
		_, err = tx.Execute("UPDATE timeline_lines SET active=(id=?) WHERE book_id=?", res.LastInsertID, l.id)
		return err
	})
}

func (l storyLine) selectLine() error {
	res, err := l.db.Execute(context.Background(), `UPDATE timeline_lines SET active=(id=?) WHERE book_id=?
		AND EXISTS (SELECT 1 FROM timeline_lines WHERE book_id=? AND id=?)`, l.lineID, l.id, l.id, l.lineID)
	if err == nil && res.Changes == 0 {
		return errMissing
	}
	return err
}

func (l storyLine) rename(name string) error {
	name, err := lineName(name)
	if err != nil {
		return err
	}
	res, err := l.db.Execute(context.Background(), "UPDATE OR IGNORE timeline_lines SET name=? WHERE book_id=? AND id=?", name, l.id, l.lineID)
	if err == nil && res.Changes != 1 {
		return errors.New(locales.StudioDuplicateTimeline())
	}
	return err
}

func (l storyLine) deleteLine() error {
	return l.db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		// Keep both orders intact when the branch rejoins the main line.
		_, err := tx.Execute(`WITH moved AS MATERIALIZED (
			SELECT id, row_number() OVER (ORDER BY position,id) AS pos
			FROM timeline WHERE book_id=? AND id IN (SELECT event_id FROM timeline_members WHERE line_id=?)
		) UPDATE timeline SET position=moved.pos+(SELECT coalesce(max(position),-1) FROM timeline WHERE book_id=?)
			FROM moved WHERE timeline.id=moved.id`, l.id, l.lineID, l.id)
		if err != nil {
			return err
		}
		res, err := tx.Execute("DELETE FROM timeline_lines WHERE book_id=? AND id=? AND is_main=0", l.id, l.lineID)
		if err != nil {
			return err
		}
		if res.Changes != 1 {
			return errMissing
		}
		_, err = tx.Execute(`UPDATE timeline_lines SET active=1 WHERE book_id=? AND is_main=1
			AND NOT EXISTS (SELECT 1 FROM timeline_lines WHERE book_id=? AND active=1)`, l.id, l.id)
		return err
	})
}

type event struct {
	id                  int64
	moment, title, body string
}

func (v event) empty() bool {
	return strings.TrimSpace(v.title) == "" && strings.TrimSpace(v.moment) == "" && strings.TrimSpace(v.body) == ""
}

// All reads and writes check the event's current line, including stale
// editors trying to update an event after it has moved.
const inLine = `book_id=? AND coalesce(
	(SELECT line_id FROM timeline_members WHERE event_id=timeline.id),
	(SELECT id FROM timeline_lines WHERE book_id=timeline.book_id AND is_main=1)
)=?`

func (l storyLine) events() ([]event, error) {
	rows, err := l.db.Query(context.Background(), "SELECT id,moment,title,description FROM timeline WHERE "+inLine+" ORDER BY position,id", l.id, l.lineID)
	if err != nil {
		return nil, err
	}
	var events []event
	for _, r := range rows.Values {
		events = append(events, event{r[0].(int64), r[1].(string), r[2].(string), r[3].(string)})
	}
	return events, nil
}

func (l storyLine) assign(tx *sqlite.Tx, id int64) error {
	if l.main {
		_, err := tx.Execute("DELETE FROM timeline_members WHERE book_id=? AND event_id=?", l.id, id)
		return err
	}
	_, err := tx.Execute(`INSERT INTO timeline_members(book_id,event_id,line_id) VALUES (?,?,?)
		ON CONFLICT(event_id) DO UPDATE SET line_id=excluded.line_id`, l.id, id, l.lineID)
	return err
}

func (l storyLine) saveEvent(v *event) error {
	if v.empty() || utf8.RuneCountInString(v.title) > 200 || utf8.RuneCountInString(v.moment) > 120 || utf8.RuneCountInString(v.body) > 20000 {
		return errors.New(locales.StudioEventRequired())
	}
	title, moment := strings.TrimSpace(v.title), strings.TrimSpace(v.moment)
	if v.id > 0 {
		return change(l.db, "UPDATE timeline SET moment=?,title=?,description=? WHERE id=? AND "+inLine, moment, title, v.body, v.id, l.id, l.lineID)
	}
	var id int64
	err := l.db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		res, err := tx.Execute(`INSERT INTO timeline(book_id,moment,title,description,position)
			SELECT ?,?,?,?,ifnull(max(position)+1,0) FROM timeline WHERE book_id=?`, l.id, moment, title, v.body, l.id)
		if err != nil {
			return err
		}
		id = res.LastInsertID
		if l.main {
			return nil
		}
		return l.assign(tx, id)
	})
	if err == nil {
		v.id = id
	}
	return err
}

func (l storyLine) deleteEvent(id int64) error {
	return change(l.db, "DELETE FROM timeline WHERE id=? AND "+inLine, id, l.id, l.lineID)
}

func (l storyLine) moveEvent(id int64, to storyLine) error {
	if l.book != to.book || l.lineID == to.lineID {
		return errMissing
	}
	return l.db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		res, err := tx.Execute(`UPDATE timeline SET position=(SELECT ifnull(max(position)+1,0) FROM timeline WHERE book_id=?)
			WHERE id=? AND `+inLine, l.id, id, l.id, l.lineID)
		if err != nil {
			return err
		}
		if res.Changes != 1 {
			return errMissing
		}
		return to.assign(tx, id)
	})
}

// Moving a time point persists its events together. A card move changes
// only the order within its own time point.
func (l storyLine) reorder(groups []eventGroup) error {
	return l.db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		at := 0
		for _, g := range groups {
			for _, item := range g.items {
				res, err := tx.Execute("UPDATE timeline SET position=? WHERE id=? AND "+inLine, at, item.id, l.id, l.lineID)
				if err != nil {
					return err
				}
				if res.Changes != 1 {
					return errMissing
				}
				at++
			}
		}
		return nil
	})
}
