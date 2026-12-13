package editor

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/document"
)

func setup(t *testing.T, write func(document.Draft) error) (*Session, *ui.Tester) {
	t.Helper()
	session := openSession(t)
	session.revision = 7
	session.write = write
	tt := ui.NewTester(session.View, 580, 360)
	t.Cleanup(tt.Close)
	if !tt.Focused("正文") {
		t.Fatal("editor should accept input on launch")
	}
	return session, tt
}

func TestChineseEditing(t *testing.T) {
	var draft document.Draft
	session, tt := setup(t, func(d document.Draft) error { draft = d; return nil })
	tt.Compose("chuxue", 6)
	tt.Advance(time.Second)
	if session.doc.Text().Len() != 0 || session.pending != nil {
		t.Fatal("uncommitted input entered the document")
	}
	tt.Type("初雪")
	tt.Key(ui.Cmd, ui.KeyZ)
	if session.doc.Text().Len() != 0 {
		t.Fatal("undo failed")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyA)
	if err := tt.Click("粗体"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("正文") || !tt.HasText("2 字") {
		t.Fatalf("lost focus or character count after formatting: %q", tt.Texts())
	}
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	if draft.Text.String() != "初雪" || !draft.Text.AttributesAt(0).Bold() || draft.Text.ParagraphStyleAt(0).ID == "" {
		t.Fatalf("incorrect snapshot: %+v", draft.Text.Paragraphs())
	}
	if issues := tt.Untracked(); len(issues) != 0 {
		t.Errorf("untracked reads: %v", issues)
	}
}

func TestDebounceAndEditsDuringSave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writes := make(chan document.Draft, 2)
		release := make(chan struct{})
		session, tt := setup(t, func(d document.Draft) error {
			writes <- d
			<-release
			return nil
		})
		tt.Type("春")
		tt.Advance(500 * time.Millisecond)
		tt.Type("风")
		tt.Advance(500 * time.Millisecond)
		if session.pending != nil || !tt.HasText("未保存") {
			t.Fatal("typing did not reset debounce")
		}
		tt.Advance(saveDelay)
		first := <-writes
		tt.Type("又绿")
		tt.Advance(time.Second)
		if len(writes) != 0 || first.Text.String() != "春风" || first.Revision != 7 {
			t.Fatal("overlapping saves or incorrect first snapshot")
		}
		release <- struct{}{}
		synctest.Wait()
		tt.Frame()
		second := <-writes
		if tt.HasText("已保存") || second.Text.String() != "春风又绿" || second.Revision != 8 {
			t.Fatal("stale completion acknowledged newer changes")
		}
		close(release)
		synctest.Wait()
		tt.Frame()
		if !tt.HasText("已保存") || session.revision != 9 {
			t.Fatal("latest version not acknowledged")
		}
	})
}

func TestFlushDuringSave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var writes []document.Draft
		release := make(chan struct{})
		session, tt := setup(t, func(d document.Draft) error {
			<-release
			writes = append(writes, d)
			return nil
		})
		tt.Type("一")
		tt.Key(ui.Cmd, ui.KeyS)
		if session.pending == nil {
			t.Fatal("shortcut did not start save")
		}
		// No posted result can run between the edit and the close handler.
		session.doc.InsertText("二")
		close(release)
		if err := session.Flush(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		tt.Advance(time.Second)
		if len(writes) != 2 || writes[1].Text.String() != "一二" || writes[1].Revision != 8 || session.revision != 9 {
			t.Fatalf("wrong writes after close: %+v", writes)
		}
	})
}

func TestContinuousTyping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session, tt := setup(t, func(document.Draft) error { return nil })
		for range 10 {
			tt.Type("风")
			tt.Advance(500 * time.Millisecond)
		}
		synctest.Wait()
		tt.Frame()
		if session.revision != 8 || !tt.HasText("已保存") {
			t.Fatal("continuous typing postponed saving for over five seconds")
		}
	})
}

func TestSaveFailureAndRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errWrite := errors.New("disk full")
		session, tt := setup(t, func(document.Draft) error { return errWrite })
		tt.Type("保留正文")
		tt.Advance(time.Second)
		synctest.Wait()
		tt.Frame()
		if !tt.HasText("保存失败") || session.doc.Text().String() != "保留正文" || session.revision != 7 {
			t.Fatal("failed save lost data or was reported successful")
		}
		if err := session.Flush(); !errors.Is(err, errWrite) {
			t.Fatalf("close should report write failure, got %v", err)
		}
		errWrite = nil
		if err := tt.Click("保存"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		tt.Frame()
		if !tt.HasText("已保存") || session.revision != 8 {
			t.Fatal("retry failed")
		}
	})
}

func TestFailedCloseDoesNotRetryBehindDialog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errWrite := errors.New("database busy")
		session, tt := setup(t, func(document.Draft) error { return errWrite })
		tt.Type("未确认的修改")
		if err := session.Flush(); !errors.Is(err, errWrite) {
			t.Fatalf("close error = %v", err)
		}
		errWrite = nil
		tt.Advance(6 * time.Second)
		synctest.Wait()
		tt.Frame()
		if session.revision != 7 || !tt.HasText("保存失败") {
			t.Fatal("timer retried save while waiting for a close decision")
		}
	})
}

func TestConflictPreservesLocalChanges(t *testing.T) {
	session, tt := setup(t, func(document.Draft) error { return document.ErrConflict })
	tt.Type("本地修改")
	if err := session.Flush(); !errors.Is(err, document.ErrConflict) {
		t.Fatalf("close error = %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Advance(time.Second)
	if !tt.HasText("本地草稿已变更") || session.pending != nil || session.doc.Text().String() != "本地修改" {
		t.Fatal("conflicted content must remain available to copy")
	}
}
