package studio

import (
	"context"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

const activityTable = `CREATE TABLE IF NOT EXISTS writing_days (
	book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
	day TEXT NOT NULL, added INTEGER NOT NULL DEFAULT 0,
	deleted INTEGER NOT NULL DEFAULT 0, words INTEGER NOT NULL DEFAULT 0, millis INTEGER NOT NULL DEFAULT 0,
	saves INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (book_id, day)
) STRICT`

// Count once per committed save, using the same word count as the outline.
// Failed revision checks never reach the trigger.
const chapterChanged = `CREATE TRIGGER IF NOT EXISTS chapter_changed
AFTER UPDATE OF revision ON drafts
BEGIN
	INSERT INTO writing_days(book_id,day,words,added,deleted,saves)
	SELECT n.book_id,date('now','localtime'),NEW.word_count-OLD.word_count,NEW.added_words,NEW.deleted_words,1
	FROM nodes n JOIN books b ON n.book_id=b.id
	WHERE n.draft_id=NEW.id AND n.kind='chapter' AND n.trashed=0 AND b.trashed=0
	ON CONFLICT(book_id,day) DO UPDATE SET
		words=words+excluded.words,added=added+excluded.added,deleted=deleted+excluded.deleted,saves=saves+1;
END`

type Day struct {
	Date                                  time.Time
	Words, Added, Deleted, Seconds, Saves int64
}

func (d Day) active() bool {
	return d.Seconds > 0 || d.Saves > 0 || d.Words != 0 || d.Added > 0 || d.Deleted > 0
}

func Today(db *sqlite.DB, bookID int64) (Day, error) {
	days, err := writingDays(db, bookID, 1, time.Now())
	if err != nil {
		return Day{}, err
	}
	return days[0], nil
}

// Keep empty calendar dates, and aggregate books before calculating averages.
func writingDays(db *sqlite.DB, bookID int64, count int, now time.Time) ([]Day, error) {
	days := make([]Day, count)
	index := make(map[string]*Day, count)
	for i := range days {
		days[i].Date = now.AddDate(0, 0, i-count+1)
		index[days[i].Date.Format(time.DateOnly)] = &days[i]
	}
	rows, err := db.Query(context.Background(), `
		SELECT day,sum(added),sum(deleted),sum(millis)/1000,sum(saves),sum(words)
		FROM writing_days JOIN books ON books.id=book_id WHERE books.trashed=0
		AND (?=0 OR book_id=?) AND day BETWEEN ? AND ? GROUP BY day`,
		bookID, bookID, days[0].Date.Format(time.DateOnly), now.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	for _, r := range rows.Values {
		if d := index[r[0].(string)]; d != nil {
			d.Added, d.Deleted, d.Seconds, d.Saves = r[1].(int64), r[2].(int64), r[3].(int64), r[4].(int64)
			d.Words = r[5].(int64)
		}
	}
	return days, nil
}

// Track an editor mount, counting only focused intervals after a text edit.
// The signal is local elapsed time. Persist batches on pause, disposal and
// periodically while typing, independently of the document save worker.
func Track(db *sqlite.DB, draftID int64, version func() uint64) *ui.Signal[int64] {
	c := ui.Current()
	total := ui.NewSignal(int64(0))
	active := c.WindowActive()
	var start, last time.Time
	var elapsed time.Duration
	pending := map[string]int64{}
	var cancel func()
	flush := func() {
		for date, ms := range pending {
			_, err := db.Execute(context.Background(), `INSERT INTO writing_days(book_id,day,millis)
				SELECT n.book_id,?,? FROM nodes n JOIN books b ON b.id=n.book_id
				WHERE n.draft_id=? AND n.kind='chapter' AND n.trashed=0 AND b.trashed=0
				ON CONFLICT(book_id,day) DO UPDATE SET millis=millis+excluded.millis`, date, ms, draftID)
			if err != nil {
				d.Error(c, locales.StudioTimeNotSaved(err.Error()))
				return
			}
			delete(pending, date)
		}
	}
	accrue := func() {
		now := c.Now()
		end := last.Add(30 * time.Second)
		until := now
		if until.After(end) {
			until = end
		}
		for start.Before(until) {
			next := time.Date(start.Year(), start.Month(), start.Day()+1, 0, 0, 0, 0, start.Location())
			if next.After(until) {
				next = until
			}
			elapsed += next.Sub(start)
			pending[start.Format(time.DateOnly)] += next.Sub(start).Milliseconds()
			start = next
		}
		total.Set(int64(elapsed / time.Second))
	}
	var tick func()
	tick = func() {
		accrue()
		if c.Now().Sub(last) >= 30*time.Second {
			cancel = nil
			flush()
			return
		}
		if len(pending) > 1 || pending[start.Format(time.DateOnly)] >= 15000 {
			flush()
		}
		cancel = c.After(time.Second, tick)
	}
	pause := func() {
		if cancel != nil {
			cancel()
			cancel = nil
			accrue()
		}
		flush()
	}
	ui.Watch(active.Get, func(on, _ bool) {
		if !on {
			pause()
		}
	})
	initial := true
	ui.Watch(version, func(v, prev uint64) {
		if initial {
			initial = false
			return
		}
		if v == prev || !active.Peek() {
			return
		}
		if cancel != nil && c.Now().Sub(last) >= 30*time.Second {
			pause()
		}
		last = c.Now()
		if cancel == nil {
			start = last
			cancel = c.After(time.Second, tick)
		}
	})
	ui.OnCleanup(pause)
	return total
}

func duration(seconds int64) string {
	if seconds > 0 && seconds < 60 {
		return locales.StudioUnderMinute()
	}
	minutes := int(seconds / 60)
	if minutes < 60 {
		return locales.StudioMinutes(minutes)
	}
	if minutes%60 == 0 {
		return locales.StudioHours(minutes / 60)
	}
	return locales.StudioHoursMinutes(minutes/60, minutes%60)
}
