package library_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"github.com/MaLuns/faro/internal/library"
)

func coverDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	return dir
}

func testCover(t *testing.T, width int) library.Cover {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, width, 3))); err != nil {
		t.Fatal(err)
	}
	photo, err := library.NewCover(encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return photo
}

func TestCoverFilesFollowBooks(t *testing.T) {
	dir := coverDataDir(t)
	path := filepath.Join(dir, "library.db")
	db := open(t, path)
	photo := testCover(t, 2)
	checkFiles := func(count int) {
		t.Helper()
		files, err := os.ReadDir(filepath.Join(dir, "covers"))
		if err != nil && !(count == 0 && os.IsNotExist(err)) {
			t.Fatal(err)
		}
		if len(files) != count {
			t.Fatalf("expected %d cover files, got %v", count, files)
		}
	}
	checkFiles(0)
	a, err := library.CreateBook(db, library.Book{Status: "writing", Title: "初雪", Cover: photo})
	if err != nil {
		t.Fatal(err)
	}
	b, err := library.CreateBook(db, library.Book{Status: "writing", Title: "夜雨", Cover: photo})
	if err != nil {
		t.Fatal(err)
	}
	checkFiles(1)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open(t, path)
	rows, err := db.Query(t.Context(), "SELECT filename FROM book_covers WHERE book_id=?", a.ID)
	if err != nil || len(rows.Values) != 1 {
		t.Fatalf("missing cover reference: %+v, %v", rows, err)
	}
	name := rows.Values[0][0].(string)
	if filepath.Base(name) != name || filepath.Ext(name) != ".png" {
		t.Fatalf("unexpected filename %q", name)
	}
	original, err := os.ReadFile(filepath.Join(dir, "covers", name))
	want, _ := photo.Bytes()
	if err != nil || !bytes.Equal(original, want) {
		t.Fatalf("stored cover differs from source: %v", err)
	}

	if err := library.Trash(db, b.ID, true); err != nil {
		t.Fatal(err)
	}
	a.Cover = testCover(t, 4)
	if err := library.UpdateBook(db, a); err != nil {
		t.Fatal(err)
	}
	checkFiles(2)
	item := library.Recycled{Kind: "book", ID: b.ID}
	if err := library.RecycleAction(db, item, false); err != nil {
		t.Fatal(err)
	}
	restored, err := library.BookByID(db, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := restored.Cover.Bytes(); err != nil || !bytes.Equal(data, want) {
		t.Fatalf("replacing one cover lost the recycled book's image: %v", err)
	}
	if err := library.Trash(db, b.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := library.RecycleAction(db, item, true); err != nil {
		t.Fatal(err)
	}
	checkFiles(1)
	a.Cover = library.Cover{}
	if err := library.UpdateBook(db, a); err != nil {
		t.Fatal(err)
	}
	checkFiles(0)
}

func TestEditingMetadataKeepsCurrentCover(t *testing.T) {
	coverDataDir(t)
	db := open(t, ":memory:")
	old := create(t, db, "旧书名")
	for _, width := range []int{2, 4} {
		next := old
		next.Cover = testCover(t, width)
		if err := library.UpdateBook(db, next); err != nil {
			t.Fatal(err)
		}
		// A form opened before the new image was chosen saves only a title.
		old.Title += "改"
		if err := library.UpdateBook(db, old); err != nil {
			t.Fatal(err)
		}
		current, err := library.BookByID(db, old.ID)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := next.Cover.Bytes()
		if data, err := current.Cover.Bytes(); err != nil || !bytes.Equal(data, want) || current.Title != old.Title {
			t.Fatalf("metadata edit lost the current cover or title: %v", err)
		}
		old = current
	}
}

func TestCoverWriteFailureRollsBackBook(t *testing.T) {
	dir := coverDataDir(t)
	db := open(t, ":memory:")
	book, err := library.CreateBook(db, library.Book{Status: "writing", Title: "旧书名", Cover: testCover(t, 2)})
	if err != nil {
		t.Fatal(err)
	}
	// A regular file in place of the data directory blocks the image write.
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, blocked)
	next := book
	next.Title, next.Cover = "新书名", testCover(t, 4)
	if err := library.UpdateBook(db, next); err == nil {
		t.Fatal("saved changes despite the failed cover write")
	}
	if _, err := library.CreateBook(db, next); err == nil {
		t.Fatal("created a book despite the failed cover write")
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	books, err := library.Books(db, false)
	if err != nil || len(books) != 1 || books[0] != book {
		t.Fatalf("book changed after failed save: %v, %v", books, err)
	}
	if _, err := book.Cover.Bytes(); err != nil {
		t.Fatalf("lost the original cover: %v", err)
	}
}
