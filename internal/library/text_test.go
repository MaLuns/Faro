package library_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

type section struct {
	kind, title, body string
}

func checkManuscript(t *testing.T, db *sqlite.DB, book library.Book, want []section) {
	t.Helper()
	outline := nodes(t, db, book.ID)
	if len(outline) != len(want) {
		t.Fatalf("got %d nodes, want %d: %+v", len(outline), len(want), outline)
	}
	var volumeID, words int64
	for i, n := range outline {
		if n.Kind != want[i].kind || n.Title != want[i].title {
			t.Fatalf("node %d: got %s %q, want %s %q", i, n.Kind, n.Title, want[i].kind, want[i].title)
		}
		if n.Kind == "volume" {
			volumeID = n.ID
			continue
		}
		if volumeID == 0 || n.VolumeID != volumeID {
			t.Fatalf("node %d is not a chapter of volume %d: %+v", i, volumeID, n)
		}
		draft, err := document.Load(db, n.DraftID)
		if err != nil {
			t.Fatal(err)
		}
		if got := draft.Text.PlainText(); got != want[i].body {
			t.Fatalf("chapter %q: got %q, want %q", n.Title, got, want[i].body)
		}
		words += int64(document.CountWords(want[i].body))
	}
	if book.WordCount != words {
		t.Fatalf("got %d words, want %d", book.WordCount, words)
	}
}

func TestImportTextOutline(t *testing.T) {
	db := open(t, ":memory:")
	path := filepath.Join(t.TempDir(), "雨季.TXT")
	raw := "第一卷\n\n第2章\n　　晨雾\n散去。\n\n第3章\n\n\n第1章\n月出。\n\n" +
		"第二卷 归途\n\n第十章：重逢\n第一章提到过的信。\n\n第二段。\n\n尾声\n完。\n\n"
	if err := os.WriteFile(path, []byte("\ufeff"+strings.ReplaceAll(raw, "\n", "\r\n")), 0600); err != nil {
		t.Fatal(err)
	}
	book, err := library.Import(db, path)
	if err != nil {
		t.Fatal(err)
	}
	checkManuscript(t, db, book, []section{
		{"volume", "第一卷", ""},
		{"chapter", "第2章", "　　晨雾\n散去。"},
		{"chapter", "第3章", ""},
		{"chapter", "第1章", "月出。"},
		{"volume", "第二卷 归途", ""},
		{"chapter", "第十章：重逢", "第一章提到过的信。\n\n第二段。"},
		{"chapter", "尾声", "完。"},
	})
}

func TestImportTextWithoutVolume(t *testing.T) {
	db := open(t, ":memory:")
	path := filepath.Join(t.TempDir(), "来信.txt")
	raw := "写在开头的话。\n\nChapter 2: Home\n\\\\server\\share\nChapter 3\nVolume 2\nChapter 1\n完。"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	book, err := library.Import(db, path)
	if err != nil {
		t.Fatal(err)
	}
	checkManuscript(t, db, book, []section{
		{"volume", "第1卷", ""},
		{"chapter", "第1章", "写在开头的话。"},
		{"chapter", "Chapter 2: Home", "\\\\server\\share"},
		{"chapter", "Chapter 3", ""},
		{"volume", "Volume 2", ""},
		{"chapter", "Chapter 1", "完。"},
	})
}

func TestImportTextRollback(t *testing.T) {
	db := open(t, ":memory:")
	path := filepath.Join(t.TempDir(), "未完.txt")
	if err := os.WriteFile(path, []byte("第1章\n开头\n第2章\n结尾"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Execute(t.Context(), `CREATE TRIGGER reject_second BEFORE INSERT ON nodes
		WHEN NEW.title = '第2章' BEGIN SELECT RAISE(ABORT, 'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := library.Import(db, path); err == nil {
		t.Fatal("expected second chapter insertion to fail")
	}
	rows, err := db.Query(t.Context(),
		"SELECT (SELECT count(*) FROM books) + (SELECT count(*) FROM nodes) + (SELECT count(*) FROM drafts)")
	if err != nil || rows.Values[0][0] != int64(0) {
		t.Fatalf("import left partial data: %+v, %v", rows, err)
	}
}

func TestTextRoundTrip(t *testing.T) {
	db := open(t, ":memory:")
	id := create(t, db, "雨季").ID
	initial := nodes(t, db, id)
	body := "\n　　雨落。\n\n第2章\n# 标题\n## 标题\n\\第1章\n\n"
	write(t, db, initial[1], richtext.NewText(body))
	add(t, db, id, initial[0].ID, "note", "内部笔记")
	add(t, db, id, initial[0].ID, "chapter", "归舟")
	add(t, db, id, 0, "volume", "空卷")
	v := add(t, db, id, 0, "volume", "雨季来信")
	last := add(t, db, id, v.ID, "chapter", "归舟")
	write(t, db, last, richtext.NewText("再会。"))
	path := filepath.Join(t.TempDir(), "雨季.txt")
	if err := library.Export(db, id, path); err != nil {
		t.Fatal(err)
	}
	book, err := library.Import(db, path)
	if err != nil {
		t.Fatal(err)
	}
	if book.ID == id || book.Title != "雨季" {
		t.Fatalf("not an independent copy: %+v", book)
	}
	checkManuscript(t, db, book, []section{
		{"volume", "第1卷", ""},
		{"chapter", "第1章", body},
		{"chapter", "归舟", ""},
		{"volume", "空卷", ""},
		{"volume", "雨季来信", ""},
		{"chapter", "归舟", "再会。"},
	})
}
