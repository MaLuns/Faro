package library_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func TestIndexedLiteralPhrases(t *testing.T) {
	db := open(t, ":memory:")
	id := create(t, db, "石桥").ID
	node := nodes(t, db, id)[1]
	text := richtext.TextOf(richtext.Paragraph{Runs: []richtext.Run{
		{Text: "🌿王"},
		{Text: string(richtext.ObjectReplacement), Attributes: richtext.Attributes{Attachment: &richtext.Attachment{Name: "插图"}}},
		{Text: "小明在桥边\n江雪，A\"B，O'Neil，𠀋江雪，OR * NOT"},
	}})
	write(t, db, node, text)
	for term, want := range map[string]int{
		"王小明": 0, "小明在": 1, "𠀋江雪": 1, "江雪，": 2, "边\n江": 1,
		"A\"B": 1, "a\"b": 0, "O'Neil": 1, "OR * NOT": 1, `" OR "`: 0,
	} {
		hits, err := library.Search(db, id, term)
		if err != nil || len(hits) != want {
			t.Fatalf("search %q: %v, %v", term, hits, err)
		}
		for _, h := range hits {
			if got := text.Slice(h.Start, h.End).String(); got != term {
				t.Fatalf("expected %q at %d, got %q", term, h.Start, got)
			}
		}
	}
}

func TestSearchIndexFollowsBookAndDraftChanges(t *testing.T) {
	db := open(t, ":memory:")
	id := create(t, db, "古城").ID
	n := nodes(t, db, id)
	a := n[1]
	b := add(t, db, id, n[0].ID, "chapter", "灯火")
	write(t, db, a, richtext.NewText("夜幕降临，城门关了"))
	write(t, db, b, richtext.NewText("夜幕降临，灯火亮了"))
	if err := library.Move(db, id, b.ID, n[0].ID, a.ID); err != nil {
		t.Fatal(err)
	}

	match := func(id int64, q string, want ...int64) {
		t.Helper()
		hits, err := library.Search(db, id, q)
		if err != nil || len(hits) != len(want) {
			t.Fatalf("search %q: %v, %v", q, hits, err)
		}
		for i, node := range want {
			if hits[i].Node.ID != node {
				t.Fatalf("search order: %+v", hits)
			}
		}
	}
	match(id, "夜幕降临", b.ID, a.ID)
	abort := errors.New("rollback")
	err := db.TransactionFunc(t.Context(), func(tx *sqlite.Tx) error {
		if _, err := tx.Execute("UPDATE drafts SET plain_text = '天亮了' WHERE id = ?", b.DraftID); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	match(id, "夜幕降临", b.ID, a.ID)
	match(id, "天亮了")

	if err := document.Save(db, document.Draft{ID: a.DraftID, Revision: 1, Text: richtext.NewText("天亮了")}); err != nil {
		t.Fatal(err)
	}
	match(id, "夜幕降临", b.ID)
	match(id, "天亮了", a.ID)
	path := filepath.Join(t.TempDir(), "book.json")
	if err := library.Backup(db, id, path); err != nil {
		t.Fatal(err)
	}
	copyBook, err := library.Restore(db, path)
	if err != nil {
		t.Fatal(err)
	}
	copyNodes := nodes(t, db, copyBook.ID)
	match(copyBook.ID, "夜幕降临", copyNodes[1].ID)
	match(copyBook.ID, "天亮了", copyNodes[2].ID)
	if err := library.Trash(db, id, true); err != nil {
		t.Fatal(err)
	}
	match(id, "夜幕降临")
	match(id, "夜幕")
	match(copyBook.ID, "夜幕降临", copyNodes[1].ID)
	if err := library.Trash(db, id, false); err != nil {
		t.Fatal(err)
	}
	match(id, "夜幕降临", b.ID)
	if _, err := db.Execute(t.Context(), "INSERT INTO draft_search(draft_search, rank) VALUES ('integrity-check', 1)"); err != nil {
		t.Fatal(err)
	}
}

func TestSearchKeepsAllMatches(t *testing.T) {
	db := open(t, ":memory:")
	id := create(t, db, "回声").ID
	n := nodes(t, db, id)[1]
	const count = 10_000
	write(t, db, n, richtext.NewText(strings.Repeat("山谷回声。", count)))
	for _, q := range []string{"山谷", "山谷回声"} {
		hits, err := library.Search(db, id, q)
		if err != nil || len(hits) != count || hits[count-1].Start != 5*(count-1) {
			t.Fatalf("search %q returned %d matches, %v", q, len(hits), err)
		}
	}
}
