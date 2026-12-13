package library_test

import (
	"testing"

	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func TestRecyclingNestedContents(t *testing.T) {
	db := open(t, ":memory:")
	id := create(t, db, "归途").ID
	initial := nodes(t, db, id)
	volume, first := initial[0], initial[1]
	second := add(t, db, id, volume.ID, "chapter", "下篇")
	note := add(t, db, id, 0, "note", "人物")
	write(t, db, first, richtext.NewText("春风又绿江南岸"))
	write(t, db, second, richtext.NewText("春风拂面"))
	write(t, db, note, richtext.NewText("私密资料"))

	check := func(words int64, hits int) {
		t.Helper()
		b, err := library.BookByID(db, id)
		if err != nil || b.WordCount != words {
			t.Fatalf("got %d words, want %d: %v", b.WordCount, words, err)
		}
		for _, q := range []string{"春", "春风又"} {
			results, err := library.Search(db, id, q)
			want := hits
			if q == "春风又" {
				want = max(0, hits-1)
			}
			if err != nil || len(results) != want {
				t.Fatalf("search %q: got %+v, want %d results: %v", q, results, want, err)
			}
		}
	}
	item := func(kind string, itemID int64) library.Recycled {
		t.Helper()
		list, err := library.RecycleBin(db)
		if err != nil || len(list) != 1 || list[0].Kind != kind || list[0].ID != itemID {
			t.Fatalf("expected one %s, got %+v: %v", kind, list, err)
		}
		return list[0]
	}
	check(11, 2)
	if err := library.TrashNode(db, id, first.ID, true); err != nil {
		t.Fatal(err)
	}
	check(4, 1)
	deleted := item("node", first.ID)
	if err := library.TrashNode(db, id, volume.ID, true); err != nil {
		t.Fatal(err)
	}
	check(0, 0)
	root := item("node", volume.ID)
	if err := library.RecycleAction(db, deleted, true); err == nil {
		t.Fatal("permanently deleted a hidden child")
	}
	if err := library.Trash(db, id, true); err != nil {
		t.Fatal(err)
	}
	if err := library.Rename(db, id, note.ID, "误改"); err == nil {
		t.Fatal("renamed a note in a recycled book")
	}
	if _, err := library.AddNode(db, library.Node{BookID: id, Kind: "volume", Title: "错卷"}); err == nil {
		t.Fatal("added a volume to a recycled book")
	}
	if err := library.RecycleAction(db, item("book", id), false); err != nil {
		t.Fatal(err)
	}
	if err := library.RecycleAction(db, root, false); err != nil {
		t.Fatal(err)
	}
	check(4, 1)
	if err := library.RecycleAction(db, item("node", first.ID), false); err != nil {
		t.Fatal(err)
	}
	check(11, 2)
	got := nodes(t, db, id)
	if len(got) != 4 || got[1].ID != first.ID || got[2].ID != second.ID || got[3].ID != note.ID {
		t.Fatalf("reordering after restore: %+v", got)
	}
}

func TestPermanentRemovalCleansContent(t *testing.T) {
	db := open(t, ":memory:")
	id := create(t, db, "书").ID
	all := nodes(t, db, id)
	note := add(t, db, id, 0, "note", "备忘")
	write(t, db, all[1], richtext.NewText("暮色苍茫"))
	write(t, db, note, richtext.NewText("江南雨"))
	if err := library.TrashNode(db, id, all[0].ID, true); err != nil {
		t.Fatal(err)
	}
	for _, n := range []library.Node{all[1], note} {
		if n.ID == note.ID {
			if _, err := document.Load(db, note.DraftID); err != nil {
				t.Fatalf("deleting a volume lost an unrelated note: %v", err)
			}
			if err := library.Trash(db, id, true); err != nil {
				t.Fatal(err)
			}
		}
		items, err := library.RecycleBin(db)
		if err != nil || len(items) != 1 {
			t.Fatalf("bin: %+v %v", items, err)
		}
		if err := library.RecycleAction(db, items[0], true); err != nil {
			t.Fatal(err)
		}
		if _, err := document.Load(db, n.DraftID); err == nil {
			t.Fatal("draft survived permanent deletion")
		}
	}
	rows, err := db.Query(t.Context(), `SELECT (SELECT count(*) FROM books) + (SELECT count(*) FROM nodes)
		+ (SELECT count(*) FROM drafts) + (SELECT count(*) FROM draft_history)
		+ (SELECT count(*) FROM draft_search WHERE draft_search MATCH '暮色苍 OR 江南雨')`)
	if err != nil || rows.Values[0][0] != int64(0) {
		t.Fatalf("permanent removal left records: %+v, %v", rows, err)
	}
}
