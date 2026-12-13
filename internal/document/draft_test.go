package document_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/document"
)

func open(t *testing.T, path string) *sqlite.DB {
	t.Helper()
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	empty, err := richtext.NewText("").MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Execute(t.Context(), `
		INSERT INTO drafts (id, rich_text, plain_text) VALUES (1, ?, '')
		ON CONFLICT (id) DO NOTHING`, string(empty))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDraftReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "写作", "draft.db")
	db := open(t, path)
	draft, err := document.Load(db, 1)
	if err != nil {
		t.Fatal(err)
	}
	if draft.ID != 1 || draft.Revision != 0 || draft.Text.Len() != 0 {
		t.Fatalf("unexpected initial draft: %+v", draft)
	}
	draft.Text = richtext.TextOf(
		richtext.Paragraph{
			Style: richtext.ParagraphStyle{ID: "title", Heading: 1},
			Runs:  []richtext.Run{{Text: "初雪 ❄️"}},
		},
		richtext.Paragraph{Runs: []richtext.Run{
			{Text: "她写下了"},
			{Text: "“O'Neil”", Attributes: richtext.Attributes{Weight: 700}},
		}},
	)
	if err := document.Save(db, draft); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := document.Load(open(t, path), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != 1 || !got.Text.Equal(draft.Text) {
		t.Fatalf("reopened revision %d, text %q", got.Revision, got.Text.String())
	}
}

func TestStaleSaveKeepsNewerDraft(t *testing.T) {
	db := open(t, ":memory:")
	draft := document.Draft{ID: 1, Text: richtext.NewText("新稿")}
	if err := document.Save(db, draft); err != nil {
		t.Fatal(err)
	}
	draft.Text = richtext.NewText("旧稿")
	if err := document.Save(db, draft); !errors.Is(err, document.ErrConflict) {
		t.Fatalf("stale save returned %v", err)
	}
	got, err := document.Load(db, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != 1 || got.Text.String() != "新稿" {
		t.Fatalf("stale save changed revision or content: %+v", got)
	}
}

func TestMillionCharacterDraft(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "novel.db"))
	paragraph := strings.Repeat("春天的雨水落在窗台上", 10)
	text := richtext.NewText(strings.Repeat(paragraph+"\n", 10_000))
	if err := document.Save(db, document.Draft{ID: 1, Text: text}); err != nil {
		t.Fatal(err)
	}
	got, err := document.Load(db, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Text.Equal(text) {
		t.Fatal("long draft changed during round trip")
	}
}

func TestCorruptDraftDoesNotOpenAsEmpty(t *testing.T) {
	db := open(t, ":memory:")
	for _, input := range []struct{ rich, plain string }{
		{"{", "原稿"},
		{`{"paragraphs":[{"style":{}}]}`, "原稿"},
		{"{}", ""},
		{"null", ""},
		{`{"paragraphs":[]}`, ""},
		{`{"paragraphs":[null]}`, ""},
		{`{"paragraphs":[{}]}`, ""},
	} {
		_, err := db.Execute(t.Context(),
			"UPDATE drafts SET rich_text = ?, plain_text = ? WHERE id = 1", input.rich, input.plain)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := document.Load(db, 1); err == nil {
			t.Errorf("accepted corrupt rich text %q with plain text %q", input.rich, input.plain)
		}
	}
}
