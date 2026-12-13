package library_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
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
	return db
}

func create(t *testing.T, db *sqlite.DB, title string) library.Book {
	t.Helper()
	b, err := library.CreateBook(db, library.Book{Status: "writing", Title: title, Genre: "奇幻", Summary: "初稿"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func nodes(t *testing.T, db *sqlite.DB, bookID int64) []library.Node {
	t.Helper()
	items, err := library.Nodes(db, bookID)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func add(t *testing.T, db *sqlite.DB, bookID, volumeID int64, kind, title string) library.Node {
	t.Helper()
	n, err := library.AddNode(db, library.Node{BookID: bookID, VolumeID: volumeID, Kind: kind, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBookLifecycle(t *testing.T) {
	db := open(t, ":memory:")
	book := create(t, db, "  初雪  ")
	initial := nodes(t, db, book.ID)
	if len(initial) != 2 || initial[0].Kind != "volume" || initial[0].DraftID != 0 ||
		initial[1].Kind != "chapter" || initial[1].VolumeID != initial[0].ID || book.Title != "初雪" {
		t.Fatalf("unexpected initial contents: %+v, %+v", book, initial)
	}
	if _, err := document.Load(db, initial[1].DraftID); err != nil {
		t.Fatal(err)
	}
	book.Title, book.Genre, book.Summary = "改名", "悬疑", "新简介"
	if err := library.UpdateBook(db, book); err != nil {
		t.Fatal(err)
	}
	for _, trashed := range []bool{true, false} {
		if err := library.Trash(db, book.ID, trashed); err != nil {
			t.Fatal(err)
		}
		book.Trashed = trashed
		got, err := library.Books(db, trashed)
		if err != nil || len(got) != 1 || got[0].UpdatedAt < book.UpdatedAt {
			t.Fatalf("got %+v, %v", got, err)
		}
		book.UpdatedAt = got[0].UpdatedAt
		if got[0] != book {
			t.Fatalf("got %+v, %v", got, err)
		}
		other, err := library.Books(db, !trashed)
		if err != nil || len(other) != 0 {
			t.Fatalf("unexpected book in other shelf: %+v, %v", other, err)
		}
	}
	if !slices.Equal(initial, nodes(t, db, book.ID)) {
		t.Fatal("trashing and restoring changed the book contents")
	}
}

func TestBookRequiresStatus(t *testing.T) {
	db := open(t, ":memory:")
	if _, err := library.CreateBook(db, library.Book{Title: "未指定状态"}); err == nil {
		t.Fatal("creation accepted a missing status")
	}
	b := create(t, db, "北风")
	b.Status = ""
	if err := library.UpdateBook(db, b); err == nil {
		t.Fatal("update accepted a missing status")
	}
}

func TestDefaultNodeTitle(t *testing.T) {
	items := []library.Node{
		{ID: 1, Kind: "volume", Title: "第9卷 风起"},
		{VolumeID: 1, Kind: "chapter", Title: "第17章 归途"},
		{VolumeID: 1, Kind: "note", Title: "第20章提纲"},
		{ID: 2, Kind: "volume", Title: "尾声"},
		{VolumeID: 2, Kind: "chapter", Title: "第1章"},
	}
	if got := library.DefaultNodeTitle("volume", items, 0); got != "第10卷" {
		t.Errorf("next volume = %q", got)
	}
	if got := library.DefaultNodeTitle("chapter", items, 1); got != "第18章" {
		t.Errorf("next chapter in first volume = %q", got)
	}
	if got := library.DefaultNodeTitle("chapter", items, 2); got != "第2章" {
		t.Errorf("next chapter in second volume = %q", got)
	}
	items = append(items,
		library.Node{Kind: "volume", Title: "Volume 11"},
		library.Node{Kind: "chapter", VolumeID: 1, Title: "Chapter 999: 雪夜"},
	)
	if got := library.DefaultNodeTitle("volume", items, 0); got != "第12卷" {
		t.Errorf("next volume after an English title = %q", got)
	}
	if got := library.DefaultNodeTitle("chapter", items, 1); got != "第1000章" {
		t.Errorf("next chapter after an English title = %q", got)
	}
}

func TestCreateRollback(t *testing.T) {
	db := open(t, ":memory:")
	if _, err := db.Execute(t.Context(), `CREATE TRIGGER reject_chapter BEFORE INSERT ON nodes
		WHEN NEW.kind = 'chapter' BEGIN SELECT RAISE(ABORT, 'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := library.CreateBook(db, library.NewBook("中断")); err == nil {
		t.Fatal("creation succeeded despite failed chapter insertion")
	}
	rows, err := db.Query(t.Context(),
		"SELECT (SELECT count(*) FROM books) + (SELECT count(*) FROM nodes) + (SELECT count(*) FROM drafts)")
	if err != nil || rows.Values[0][0] != int64(0) {
		t.Fatalf("creation left partial data: %+v, %v", rows, err)
	}
}

func TestMovePersistsInDisplayOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	db := open(t, path)
	id := create(t, db, "小城").ID
	initial := nodes(t, db, id)
	one, a := initial[0], initial[1]
	two := add(t, db, id, 0, "volume", "第二卷")
	b := add(t, db, id, two.ID, "chapter", "乙")
	c := add(t, db, id, two.ID, "chapter", "丙")
	note := add(t, db, id, 0, "note", "笔记")
	if err := library.Rename(db, id, a.ID, "甲"); err != nil {
		t.Fatal(err)
	}
	a.Title = "甲"
	for _, move := range [][3]int64{
		{two.ID, 0, one.ID}, {c.ID, two.ID, b.ID}, {a.ID, two.ID, b.ID}, {note.ID, one.ID, 0},
	} {
		if err := library.Move(db, id, move[0], move[1], move[2]); err != nil {
			t.Fatal(err)
		}
	}
	a.VolumeID, note.VolumeID = two.ID, one.ID
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	got := nodes(t, open(t, path), id)
	if !slices.EqualFunc(got, []library.Node{two, c, a, b, one, note}, func(got, want library.Node) bool {
		want.UpdatedAt = got.UpdatedAt
		return got == want
	}) {
		t.Fatalf("unexpected positions after reopen: %+v", got)
	}
}

func TestInvalidDestinationsAndBookIsolation(t *testing.T) {
	db := open(t, ":memory:")
	x, y := create(t, db, "甲").ID, create(t, db, "乙").ID
	left, right := nodes(t, db, x), nodes(t, db, y)
	volume, chapter := left[0].ID, left[1].ID
	for _, move := range [][3]int64{
		{chapter, right[0].ID, 0}, {chapter, volume, right[1].ID}, {right[1].ID, volume, 0},
		{chapter, chapter, 0}, {volume, volume, 0}, {chapter, 0, 0},
	} {
		if err := library.Move(db, x, move[0], move[1], move[2]); err == nil {
			t.Fatalf("invalid move accepted: %v", move)
		}
	}
	if err := library.Rename(db, x, right[1].ID, "错书"); err == nil {
		t.Fatal("renamed a node from another book")
	}
	if _, err := library.AddNode(db, library.Node{BookID: y, VolumeID: volume, Kind: "note", Title: "错卷"}); err == nil {
		t.Fatal("inserted note into another book")
	}
	if !slices.Equal(left, nodes(t, db, x)) || !slices.Equal(right, nodes(t, db, y)) {
		t.Fatal("failed changes affected a book")
	}
}

func TestSaveTouchesNodeOnceEvenWhenWordCountIsUnchanged(t *testing.T) {
	db := open(t, ":memory:")
	n := nodes(t, db, create(t, db, "江岸").ID)[1]
	if _, err := db.Execute(t.Context(), "UPDATE nodes SET updated_at=0 WHERE id=?", n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Execute(t.Context(), `CREATE TRIGGER reject_second_touch AFTER UPDATE OF updated_at ON nodes
		WHEN OLD.updated_at != 0 BEGIN SELECT RAISE(ABORT,'duplicate timestamp update'); END`); err != nil {
		t.Fatal(err)
	}
	write(t, db, n, richtext.NewText("。"))
	got := nodes(t, db, n.BookID)[1]
	if got.UpdatedAt == 0 || got.WordCount != 0 {
		t.Fatalf("unexpected node after save: %+v", got)
	}
}

func TestSameSecondBookOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	db := open(t, path)
	a, b := create(t, db, "雨季"), create(t, db, "潮汐")
	// Keep the test deterministic even across a wall-clock second boundary.
	// Updating a draft must still propagate through the production triggers.
	if _, err := db.Execute(t.Context(), `CREATE TRIGGER freeze_time AFTER UPDATE OF updated_at ON books
		WHEN NEW.updated_at != 1800000000 BEGIN
			UPDATE books SET updated_at=1800000000 WHERE id=NEW.id;
		END`); err != nil {
		t.Fatal(err)
	}
	for _, book := range []library.Book{b, a} {
		n := nodes(t, db, book.ID)[1]
		draft, err := document.Load(db, n.DraftID)
		if err != nil {
			t.Fatal(err)
		}
		draft.Text = richtext.NewText(book.Title)
		if err := document.Save(db, draft); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open(t, path)
	first := func(id int64) {
		t.Helper()
		books, err := library.Books(db, false)
		if err != nil || len(books) != 2 || books[0].UpdatedAt != books[1].UpdatedAt || books[0].ID != id {
			t.Fatalf("wanted latest book %d, got %+v, %v", id, books, err)
		}
	}
	first(a.ID)
	if err := library.UpdateBook(db, b); err != nil {
		t.Fatal(err)
	}
	first(b.ID)
	if err := library.Rename(db, a.ID, nodes(t, db, a.ID)[1].ID, "序章"); err != nil {
		t.Fatal(err)
	}
	first(a.ID)
	if err := library.Trash(db, a.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := library.RecycleAction(db, library.Recycled{Kind: "book", ID: a.ID}, true); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(t.Context(), "SELECT count(*) FROM book_updates WHERE book_id=?", a.ID)
	if err != nil || rows.Values[0][0] != int64(0) {
		t.Fatalf("sequence not deleted: %v, %v", rows, err)
	}
}
