package library_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func write(t *testing.T, db *sqlite.DB, n library.Node, text richtext.Text) {
	t.Helper()
	if err := document.Save(db, document.Draft{ID: n.DraftID, Text: text}); err != nil {
		t.Fatal(err)
	}
}

func TestSearchLiteralMatchesInBookOrder(t *testing.T) {
	db := open(t, ":memory:")
	id := create(t, db, "冬日").ID
	chapter := nodes(t, db, id)[1]
	note := add(t, db, id, 0, "note", "人物")
	foreign := nodes(t, db, create(t, db, "秋日").ID)[1]
	write(t, db, chapter, richtext.NewText("🌿\uFFFC江雪。\n江雪%_"))
	write(t, db, note, richtext.NewText("江雪走了。"))
	write(t, db, foreign, richtext.NewText("江雪还在。"))

	hits, err := library.Search(db, id, "江雪")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 3 || hits[0].Node.ID != chapter.ID || hits[1].Node.ID != chapter.ID || hits[2].Node.ID != note.ID {
		t.Fatalf("unexpected matches: %+v", hits)
	}
	for i, start := range []int{2, 6, 0} {
		h := hits[i]
		if h.Start != start || h.End != start+2 || !strings.Contains(h.Snippet, "江雪") {
			t.Fatalf("incorrect rune range or snippet: %+v", h)
		}
	}
	for query, count := range map[string]int{"%_": 1, "雪": 3, "雪走了": 1, "雪还在": 0, "": 0} {
		got, err := library.Search(db, id, query)
		if err != nil || len(got) != count {
			t.Errorf("search %q: got %v, %v", query, got, err)
		}
	}
}

func TestBackupRestoreAsIndependentCopy(t *testing.T) {
	dir := coverDataDir(t)
	db := open(t, ":memory:")
	book := create(t, db, "初雪")
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 120, 180))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "初雪.png")
	if err := os.WriteFile(path, cover.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	photo, err := library.OpenCoverImage(path)
	if err != nil {
		t.Fatal(err)
	}
	book.Cover, err = photo.Crop(image.Rect(0, 0, 120, 180))
	if err != nil {
		t.Fatal(err)
	}
	wantCover, err := book.Cover.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	book.Status, book.TargetWords = "archived", 330000
	if err := library.UpdateBook(db, book); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	book, err = library.BookByID(db, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	chapter := nodes(t, db, book.ID)[1]
	add(t, db, book.ID, 0, "note", "未填笔记")
	volume := add(t, db, book.ID, 0, "volume", "末卷")
	note := add(t, db, book.ID, volume.ID, "note", "随想")
	title := richtext.TextOf(richtext.Paragraph{
		Style: richtext.ParagraphStyle{ID: "first", Heading: 1},
		Runs:  []richtext.Run{{Text: "雪停了", Attributes: richtext.Attributes{Italic: true}}},
	})
	write(t, db, chapter, title)
	write(t, db, note, richtext.NewText("夜色渐浓。"))
	path = filepath.Join(t.TempDir(), "备份.json")
	if err := library.Backup(db, book.ID, path); err != nil {
		t.Fatal(err)
	}
	// Losing part or all of the file must not overwrite a complete backup.
	files, err := os.ReadDir(filepath.Join(dir, "covers"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one cover, got %v, %v", files, err)
	}
	imagePath := filepath.Join(dir, "covers", files[0].Name())
	if err := os.Truncate(imagePath, int64(len(wantCover)-1)); err != nil {
		t.Fatal(err)
	}
	if err := library.Backup(db, book.ID, path); err == nil {
		t.Fatal("backed up a truncated cover")
	}
	if err := os.Remove(imagePath); err != nil {
		t.Fatal(err)
	}
	if err := library.Backup(db, book.ID, path); err == nil {
		t.Fatal("replaced a complete backup with a missing cover")
	}
	copyBook, err := library.Restore(db, path)
	if err != nil {
		t.Fatal(err)
	}
	if copyBook.ID == book.ID {
		t.Fatal("restore reused the source book")
	}
	if got, err := copyBook.Cover.Bytes(); err != nil || !bytes.Equal(got, wantCover) {
		t.Fatalf("restore did not recover the saved cover: %v", err)
	}
	book.Cover = copyBook.Cover
	original, copied := nodes(t, db, book.ID), nodes(t, db, copyBook.ID)
	book.ID, book.UpdatedAt, book.WordCount = copyBook.ID, copyBook.UpdatedAt, int64(document.CountWords(title.PlainText()))
	if copyBook != book || len(copied) != len(original) {
		t.Fatalf("incorrect copy: %+v, %+v", copyBook, copied)
	}
	ids := map[int64]int64{}
	for i, src := range original {
		dst := copied[i]
		if dst.ID == src.ID || dst.BookID != copyBook.ID || dst.Title != src.Title ||
			dst.Kind != src.Kind || dst.VolumeID != ids[src.VolumeID] {
			t.Fatalf("incorrect structure: %+v -> %+v", src, dst)
		}
		ids[src.ID] = dst.ID
		if src.DraftID == 0 {
			continue
		}
		want, err := document.Load(db, src.DraftID)
		if err != nil {
			t.Fatal(err)
		}
		got, err := document.Load(db, dst.DraftID)
		if err != nil || got.ID == want.ID || !got.Text.Equal(want.Text) {
			t.Fatalf("corrupt or shared copy of %q: %+v, %v", src.Title, got, err)
		}
	}
}

func TestRestoreRequiresStatusAndGoal(t *testing.T) {
	db := open(t, ":memory:")
	path := filepath.Join(t.TempDir(), "备份.json")
	restore := func(fields string) (library.Book, error) {
		t.Helper()
		input := `{"title":"春雨","genre":"","summary":"","contents":[],` + fields + `}`
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		return library.Restore(db, path)
	}
	for _, fields := range []string{
		`"targetWords":0`,
		`"status":"","targetWords":0`,
		`"status":"writing"`,
		`"status":"writing","targetWords":null`,
	} {
		if _, err := restore(fields); err == nil {
			t.Errorf("restored invalid metadata %s", fields)
		}
	}
	b, err := restore(`"status":"archived","targetWords":0`)
	if err != nil || b.Status != "archived" || b.TargetWords != 0 {
		t.Fatalf("lost status or explicit zero goal: %+v, %v", b, err)
	}
}

func TestBadRestoreRollsBack(t *testing.T) {
	db := open(t, ":memory:")
	create(t, db, "保留")
	path := filepath.Join(t.TempDir(), "坏备份.json")
	input := `{"title":"导入失败","status":"writing","targetWords":0,"contents":[{"kind":"volume","title":"第一卷","children":[
		{"kind":"chapter","title":"首章","text":{"paragraphs":[{"style":{}}]}},
		{"kind":"note","title":"损坏的笔记","text":{}}
	]}]}`
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := library.Restore(db, path); err == nil {
		t.Fatal("accepted invalid backup")
	}
	rows, err := db.Query(t.Context(),
		"SELECT (SELECT count(*) FROM books), (SELECT count(*) FROM nodes), (SELECT count(*) FROM drafts)")
	if err != nil {
		t.Fatal(err)
	}
	counts := rows.Values[0]
	if counts[0] != int64(1) || counts[1] != int64(2) || counts[2] != int64(1) {
		t.Fatalf("unexpected rows after failed restore: %+v", counts)
	}
}

func TestBackupProtectsDatabaseAndPreviousCopy(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "working.db")
	db := open(t, dbPath)
	b := create(t, db, "晴天")
	if err := library.Backup(db, b.ID, dbPath); err == nil {
		t.Fatal("replaced the active database")
	}
	path := filepath.Join(dir, "copy.json")
	for range 2 {
		if err := library.Backup(db, b.ID, path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Execute(t.Context(), "UPDATE drafts SET rich_text = '{}'"); err != nil {
		t.Fatal(err)
	}
	if err := library.Backup(db, b.ID, path); err == nil {
		t.Fatal("backed up a corrupted draft")
	}
	if _, err := library.Restore(db, path); err != nil {
		t.Fatalf("previous backup lost: %v", err)
	}
}

func TestImportAndExportManuscript(t *testing.T) {
	db := open(t, ":memory:")
	dir := t.TempDir()
	path := filepath.Join(dir, "山城.TXT")
	if err := os.WriteFile(path, []byte("\ufeff晨雾\r\n散去。"), 0600); err != nil {
		t.Fatal(err)
	}
	book, err := library.Import(db, path)
	if err != nil || book.Title != "山城" || book.WordCount != 4 || book.Status != "writing" || book.TargetWords != 100_000 {
		t.Fatalf("import: %+v, %v", book, err)
	}
	volume := nodes(t, db, book.ID)[0]
	write(t, db, add(t, db, book.ID, 0, "note", "资料"), richtext.NewText("私密设定"))
	removed := add(t, db, book.ID, volume.ID, "chapter", "旧章")
	if err := library.TrashNode(db, book.ID, removed.ID, true); err != nil {
		t.Fatal(err)
	}
	write(t, db, add(t, db, book.ID, volume.ID, "chapter", "尾声"), richtext.NewText("月出。"))
	out := filepath.Join(dir, "正文.txt")
	if err := library.Export(db, book.ID, out); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(out)
	if err != nil || string(body) != "第1卷\n\n第1章\n晨雾\n散去。\n\n尾声\n月出。\n\n" {
		t.Fatalf("unexpected export: %q, %v", body, err)
	}

	path = filepath.Join(dir, "拾遗.md")
	if err := os.WriteFile(path, []byte("# 岁末\n\n**冬至**"), 0600); err != nil {
		t.Fatal(err)
	}
	md, err := library.Import(db, path)
	if err != nil || md.Status != "writing" || md.TargetWords != 100_000 {
		t.Fatalf("markdown import: %+v, %v", md, err)
	}
	draft, err := document.Load(db, nodes(t, db, md.ID)[1].DraftID)
	if err != nil || !draft.Text.Equal(richtext.ParseMarkdown("# 岁末\n\n**冬至**")) {
		t.Fatalf("markdown: %+v %v", draft, err)
	}
}
