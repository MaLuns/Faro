package document_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func TestHistory(t *testing.T) {
	db := open(t, ":memory:")
	d := document.Draft{ID: 1}
	for i := range 53 {
		d.Text = richtext.NewText(strconv.Itoa(i + 1))
		if err := document.Save(db, d); err != nil {
			t.Fatal(err)
		}
		d.Revision++
	}
	d.Revision--
	if err := document.Save(db, d); !errors.Is(err, document.ErrConflict) {
		t.Fatalf("stale save = %v", err)
	}
	history, err := document.History(db, 1)
	if err != nil || len(history) != 53 || history[0].Revision != 53 || history[52].Revision != 1 {
		t.Fatalf("history = %v, %v", history, err)
	}
	snapshot, err := document.LoadVersion(db, 1, 52)
	if err != nil || snapshot.Text.String() != "52" {
		t.Fatalf("snapshot = %v, %v", snapshot, err)
	}
	if _, err := document.LoadVersion(db, 1, 1); err != nil {
		t.Fatal("first revision disappeared")
	}
	if _, err := document.LoadVersion(db, 2, 52); err == nil {
		t.Fatal("history leaked across drafts")
	}
	if _, err := db.Execute(t.Context(), "UPDATE draft_history SET snapshot = x'01' WHERE revision = 52"); err != nil {
		t.Fatal(err)
	}
	if _, err := document.LoadVersion(db, 1, 52); err == nil {
		t.Fatal("corrupt history loaded")
	}
}

func TestHistoryDistinguishesEmptyAndMissingText(t *testing.T) {
	db := open(t, ":memory:")
	if err := document.Save(db, document.Draft{ID: 1}); err != nil {
		t.Fatal(err)
	}
	blank, err := document.LoadVersion(db, 1, 1)
	if err != nil || blank.Text.Len() != 0 {
		t.Fatalf("cannot load blank version: %v, %v", blank, err)
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Execute(t.Context(), "UPDATE draft_history SET snapshot=?", buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := document.LoadVersion(db, 1, 1); err == nil {
		t.Fatal("loaded missing paragraphs as a blank version")
	}
}

func TestArchiveAutosavedRevision(t *testing.T) {
	db := open(t, ":memory:")
	text := richtext.NewText("停笔").Format(0, 1, func(a *richtext.Attributes) { a.Weight = 700 })
	if err := document.Save(db, document.Draft{ID: 1, Mode: document.Autosave, Text: text}); err != nil {
		t.Fatal(err)
	}
	if versions, err := document.History(db, 1); err != nil || len(versions) != 0 {
		t.Fatalf("autosave added history: %v, %v", versions, err)
	}
	// A history-only save must not touch the draft or rerun statistics triggers.
	if _, err := db.Execute(t.Context(), `CREATE TRIGGER no_draft_update BEFORE UPDATE ON drafts
		BEGIN SELECT RAISE(ABORT,'second write'); END`); err != nil {
		t.Fatal(err)
	}
	request := document.Draft{ID: 1, Mode: document.HistoryOnly}
	if err := document.Save(db, request); !errors.Is(err, document.ErrConflict) {
		t.Fatalf("stale archive = %v", err)
	}
	request.Revision = 1
	for range 2 {
		if err := document.Save(db, request); err != nil {
			t.Fatal(err)
		}
	}
	versions, err := document.History(db, 1)
	if err != nil || len(versions) != 1 || versions[0].Revision != 1 {
		t.Fatalf("archive = %v, %v", versions, err)
	}
	saved, err := document.LoadVersion(db, 1, 1)
	if err != nil || !saved.Text.Equal(text) {
		t.Fatalf("archived text lost formatting: %v, %v", saved, err)
	}
}

func TestClearHistoryScope(t *testing.T) {
	db := open(t, ":memory:")
	if _, err := db.Execute(t.Context(), "INSERT INTO drafts (id,rich_text,plain_text) SELECT 2,rich_text,plain_text FROM drafts WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2} {
		for i, text := range []string{"初稿", "修改", "最新"} {
			if err := document.Save(db, document.Draft{ID: id, Revision: int64(i), Text: richtext.NewText(text)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := document.ClearHistory(db, 1, 2); err != nil {
		t.Fatal(err)
	}
	versions, err := document.History(db, 1)
	if err != nil || len(versions) != 1 || versions[0].Revision != 3 {
		t.Fatalf("newer version affected: %v, %v", versions, err)
	}
	other, err := document.History(db, 2)
	if err != nil || len(other) != 3 {
		t.Fatalf("other draft affected: %v, %v", other, err)
	}
	current, err := document.Load(db, 1)
	if err != nil || current.Revision != 3 || current.Text.String() != "最新" {
		t.Fatalf("current draft affected: %v, %v", current, err)
	}
}

func TestImportedHistoryAndRollback(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	book, err := library.CreateBook(db, library.NewBook("万里春"))
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := library.Nodes(db, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	text := richtext.NewText("原稿").Format(0, 2, func(a *richtext.Attributes) { a.Weight = 700 })
	if err := document.Save(db, document.Draft{ID: nodes[1].DraftID, Text: text}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "万里春.json")
	if err := library.Backup(db, book.ID, path); err != nil {
		t.Fatal(err)
	}
	copy, err := library.Restore(db, path)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := library.Nodes(db, copy.ID)
	if err != nil {
		t.Fatal(err)
	}
	id := restored[1].DraftID
	draft := document.Draft{ID: id, Mode: document.Autosave, Text: richtext.NewText("改稿")}
	if err := document.Save(db, draft); err != nil {
		t.Fatal(err)
	}
	initial, err := document.LoadVersion(db, id, 0)
	if err != nil || !initial.Text.Equal(text) {
		t.Fatalf("lost source after first edit: %v %v", initial, err)
	}
	if _, err := db.Execute(t.Context(), `CREATE TRIGGER archive_readonly BEFORE INSERT ON draft_history
		BEGIN SELECT RAISE(ABORT,'history unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	draft.Text = richtext.NewText("不能写入")
	draft.Revision++
	draft.Mode = document.SaveWithHistory
	if err := document.Save(db, draft); err == nil {
		t.Fatal("revision committed without history")
	}
	current, err := document.Load(db, id)
	if err != nil || current.Revision != 1 || current.Text.String() != "改稿" {
		t.Fatalf("history rollback lost current text: %v %v", current, err)
	}
}
