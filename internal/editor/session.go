// Package editor manages one writable session per open document.
package editor

import (
	"crypto/rand"
	"errors"
	"log"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/locales"
)

const (
	saveDelay       = 800 * time.Millisecond
	historyIdle     = 3 * time.Minute
	historyInterval = 10 * time.Minute
)

type saveState int

const (
	saved saveState = iota
	changed
	saving
	failed
	conflict
)

// All fields belong to the UI thread. Only immutable Text snapshots cross
// to the writer. A document version counts edits, a revision counts commits.
type Session struct {
	// Only chapter tabs supply an action to save and continue in a new chapter.
	OnNextChapter func()
	OnAppShortcut func(ui.KeyShortcut) bool
	HideStatus    func() bool

	db                       *sqlite.DB
	doc                      *richtext.Document
	id, bookID, revision     int64
	savedVersion             *ui.Signal[uint64]
	archivedVersion          *ui.Signal[uint64]
	write                    func(document.Draft) error
	status                   *ui.Signal[saveState]
	pending                  *saveJob
	body, searchInput        ui.Element
	scroll                   *ui.ScrollState
	stageWidth               *ui.Signal[float32]
	formatChanges            *ui.Signal[int] // -1 hides the formatting notice
	startWords, words        int
	counted                  uint64
	seconds                  int64
	searchOpen, settingsOpen *ui.Signal[bool]
	markDraft                *ui.Signal[*mark]
	options                  *ui.Signal[settings]
}

type saveJob struct {
	version      uint64
	draft        document.Draft
	archiveAfter bool
	done         chan error
}

func Open(db *sqlite.DB, bookID, draftID int64) (*Session, error) {
	draft, err := document.Load(db, draftID)
	if err != nil {
		return nil, err
	}
	doc := richtext.NewDocument(draft.Text)
	doc.SetSelection(0, 0)
	doc.IdentifyParagraphs(rand.Text)
	words := document.CountWords(draft.Text.PlainText())
	version := ui.Untrack(doc.Version)
	return &Session{
		db: db, bookID: bookID, doc: doc, id: draft.ID, revision: draft.Revision,
		startWords: words, words: words, counted: version,
		searchOpen: ui.NewSignal(false), settingsOpen: ui.NewSignal(false),
		markDraft:     ui.NewSignal[*mark](nil),
		scroll:        ui.NewScrollState(),
		stageWidth:    ui.NewSignal(float32(0)),
		formatChanges: ui.NewSignal(-1),
		options:       ui.NewSignal(readSettings()),
		savedVersion:  ui.NewSignal(version), archivedVersion: ui.NewSignal(version),
		status: ui.NewSignal(saved),
		write:  func(d document.Draft) error { return document.Save(db, d) },
	}, nil
}

func (s *Session) Document() *richtext.Document { return s.doc }
func (s *Session) Revision() int64              { return s.revision }
func (s *Session) ID() int64                    { return s.id }

func (s *Session) WordCount() int {
	if v := s.doc.Version(); v != s.counted {
		s.words = document.CountWords(s.doc.Text().PlainText())
		s.counted = v
	}
	return s.words
}

func (s *Session) chapterLimitReached() bool {
	limit := int(s.options.Get().Formatting.Threshold)
	return s.OnNextChapter != nil && limit > 0 && s.WordCount() >= limit
}

func (s *Session) Dirty() bool {
	return s.doc.Version() != s.savedVersion.Get()
}

func (s *Session) Focus() {
	s.searchOpen.Set(false)
	s.settingsOpen.Set(false)
	if s.body.Valid() {
		s.body.Focus()
	}
}

// Select uses the same rune offsets as the editor and whole-book search.
func (s *Session) Select(start, end int) {
	if !s.body.Valid() {
		// A search target overrides the previous viewport when switching tabs.
		s.scroll = ui.NewScrollState()
	}
	s.doc.SetSelection(start, end)
	s.Focus()
}

func (s *Session) autosave(c *ui.Context) {
	// A manual save or close can finish before the debounce fires. A failed
	// write must stay failed until the user retries or makes another edit.
	save := func() {
		if s.status.Peek() == changed {
			s.save(c, document.Autosave)
		}
	}
	ui.Watch(func() time.Duration { return time.Duration(s.options.Get().SaveDelay) * time.Millisecond }, func(delay, _ time.Duration) {
		ui.Watch(s.doc.Version, func(version, _ uint64) {
			if version == s.savedVersion.Peek() || s.pending != nil || s.status.Peek() == conflict {
				return
			}
			s.status.Set(changed)
			ui.OnCleanup(c.After(delay, save))
		})
		// Continuous typing must not postpone the first write indefinitely.
		ui.Watch(s.status.Get, func(state, _ saveState) {
			if state == changed {
				ui.OnCleanup(c.After(max(delay, 5*time.Second), save))
			}
		})
	})
	s.scheduleHistory(c)
}

// Autosaving the draft does not reset either history timer. Typing resets
// the idle timer, while continuous writing keeps the original deadline.
func (s *Session) scheduleHistory(c *ui.Context) {
	archive := func() {
		if s.status.Peek() != failed {
			s.save(c, document.SaveWithHistory)
		}
	}
	ui.Watch(s.archivedVersion.Get, func(base, _ uint64) {
		ui.Watch(s.doc.Version, func(version, _ uint64) {
			if version != base {
				ui.OnCleanup(c.After(historyIdle, archive))
			}
		})
		ui.Watch(func() bool { return s.doc.Version() != base }, func(modified, _ bool) {
			if modified {
				ui.OnCleanup(c.After(historyInterval, archive))
			}
		})
	})
}

func (s *Session) snapshot() document.Draft {
	return document.Draft{ID: s.id, Revision: s.revision, Text: s.doc.Text()}
}

func (s *Session) prepareSave(mode document.SaveMode) *saveJob {
	version := s.doc.Version()
	if version == s.savedVersion.Peek() {
		if mode == document.Autosave || version == s.archivedVersion.Peek() {
			return nil
		}
		mode = document.HistoryOnly
	}
	draft := s.snapshot()
	draft.Mode = mode
	return &saveJob{version: version, draft: draft}
}

func (s *Session) save(c *ui.Context, mode document.SaveMode) {
	if s.status.Peek() == conflict {
		return
	}
	if s.pending != nil {
		if mode == document.SaveWithHistory {
			s.pending.archiveAfter = true
		}
		return
	}
	job := s.prepareSave(mode)
	if job == nil {
		return
	}
	job.done = make(chan error, 1)
	s.pending = job
	s.status.Set(saving)
	go func() {
		// Flush may be waiting on the UI thread while this write finishes.
		job.done <- s.write(job.draft)
		c.Post(func() {
			if s.pending == job && s.finish(job, <-job.done) == nil {
				// Edits made during the write still need a commit.
				next := document.Autosave
				if job.archiveAfter {
					next = document.SaveWithHistory
				}
				s.save(c, next)
			}
		})
	}()
}

func (s *Session) finish(job *saveJob, err error) error {
	s.pending = nil
	if err != nil {
		log.Printf("%s: %v", locales.EditorDraftError(), err)
		if errors.Is(err, document.ErrConflict) {
			s.status.Set(conflict)
		} else {
			s.status.Set(failed)
		}
		return err
	}
	if job.draft.Mode != document.HistoryOnly {
		s.revision++
		s.savedVersion.Set(job.version)
	}
	if job.draft.Mode != document.Autosave {
		s.archivedVersion.Set(job.version)
	}
	if job.version == s.doc.Version() {
		s.status.Set(saved)
	} else {
		s.status.Set(changed)
	}
	return nil
}

// Flush joins any in-flight write and archives the latest edits before close.
func (s *Session) Flush() error {
	if job := s.pending; job != nil {
		if err := s.finish(job, <-job.done); err != nil {
			return err
		}
	}
	if job := s.prepareSave(document.SaveWithHistory); job != nil {
		return s.finish(job, s.write(job.draft))
	}
	return nil
}
