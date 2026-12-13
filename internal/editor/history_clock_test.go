package editor

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/document"
)

func historyTester(t *testing.T) (*Session, *ui.Tester) {
	t.Helper()
	preferencesDir(t)
	s := openSession(t)
	tt := ui.NewTester(s.View, 760, 540)
	t.Cleanup(tt.Close)
	return s, tt
}

func advanceHistoryClock(tt *ui.Tester, delay time.Duration) {
	tt.Advance(delay)
	synctest.Wait()
	tt.Frame()
}

func checkSavedHistory(t *testing.T, s *Session, revision int64, count int) {
	t.Helper()
	draft, err := document.Load(s.db, s.ID())
	if err != nil {
		t.Fatal(err)
	}
	if s.Dirty() || s.Revision() != revision || draft.Revision != revision || !draft.Text.Equal(s.Document().Text()) {
		t.Fatalf("expected saved revision %d, got session %d, dirty %t, draft %d %q", revision, s.Revision(), s.Dirty(), draft.Revision, draft.Text.String())
	}
	history, err := document.History(s.db, s.ID())
	if err != nil || len(history) != count || count > 0 && history[0].Revision != revision {
		t.Fatalf("expected %d snapshots through revision %d, got %v, %v", count, revision, history, err)
	}
}

func TestHistoryAfterIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tt := historyTester(t)
		tt.Type("春")
		advanceHistoryClock(tt, 700*time.Millisecond)
		if !s.Dirty() || s.Revision() != 0 {
			t.Fatal("draft saved before the debounce elapsed")
		}
		advanceHistoryClock(tt, 100*time.Millisecond)
		checkSavedHistory(t, s, 1, 0)

		tt.Advance(2 * time.Minute)
		tt.Type("风")
		advanceHistoryClock(tt, 3*time.Minute-time.Second)
		checkSavedHistory(t, s, 2, 0)
		advanceHistoryClock(tt, time.Second)
		checkSavedHistory(t, s, 2, 1)
		advanceHistoryClock(tt, 10*time.Minute)
		checkSavedHistory(t, s, 2, 1)
	})
}

func TestHistoryDuringContinuousEdits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tt := historyTester(t)
		for range 4 {
			tt.Type("风")
			advanceHistoryClock(tt, 2*time.Minute)
		}
		tt.Type("雪")
		advanceHistoryClock(tt, 2*time.Minute-time.Second)
		checkSavedHistory(t, s, 5, 0)
		advanceHistoryClock(tt, time.Second)
		checkSavedHistory(t, s, 5, 1)
	})
}

func TestHistoryOnManualSaveAndFlush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tt := historyTester(t)
		tt.Type("春风")
		advanceHistoryClock(tt, time.Second)
		checkSavedHistory(t, s, 1, 0)
		tt.Key(ui.Cmd, ui.KeyS)
		advanceHistoryClock(tt, 0)
		checkSavedHistory(t, s, 1, 1)

		tt.Type("十里")
		advanceHistoryClock(tt, time.Second)
		for range 2 {
			if err := s.Flush(); err != nil {
				t.Fatal(err)
			}
			checkSavedHistory(t, s, 2, 2)
		}
	})
}

func TestHistoryManualSaveDuringAutosave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tt := historyTester(t)
		write := s.write
		release := make(chan struct{})
		s.write = func(draft document.Draft) error {
			<-release
			return write(draft)
		}
		tt.Type("风起")
		tt.Advance(saveDelay)
		tt.Key(ui.Cmd, ui.KeyS)
		close(release)
		// Process the draft write, then the queued history request.
		advanceHistoryClock(tt, 0)
		advanceHistoryClock(tt, 0)
		checkSavedHistory(t, s, 1, 1)
		advanceHistoryClock(tt, historyInterval)
		checkSavedHistory(t, s, 1, 1)
	})
}

func TestHistoryRestoreAfterInterruptedAutosave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tt := historyTester(t)
		tt.Type("春")
		if err := s.Flush(); err != nil {
			t.Fatal(err)
		}
		tt.Type("风")
		advanceHistoryClock(tt, time.Second)
		// Reopen without a final Flush, as after a forced quit.
		reopened := reopenSession(t, s)
		first, err := document.LoadVersion(s.db, s.id, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := reopened.restore(first); err != nil {
			t.Fatal(err)
		}
		checkSavedHistory(t, reopened, 3, 3)
		previous, err := document.LoadVersion(s.db, s.id, 2)
		if err != nil || !previous.Text.Equal(s.doc.Text()) {
			t.Fatalf("lost the recovered autosave: %v, %v", previous, err)
		}
	})
}
