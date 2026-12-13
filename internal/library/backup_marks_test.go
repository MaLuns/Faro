package library_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
)

func TestBackupMarkLinks(t *testing.T) {
	db := open(t, ":memory:")
	book := create(t, db, "远山")
	chapter := nodes(t, db, book.ID)[1]
	ctx := t.Context()
	_, err := db.Execute(ctx, `INSERT INTO marks(id,draft_id,title,note,color,trashed) VALUES
		(13,?, '旧标记','','#60a5fa',1),
		(20,?, '伏笔','第三章呼应','#13889080',0),
		(21,?, '写作计划','','#34d399',0),
		(24,?, '线索','','#f472b6',0)`, chapter.DraftID, chapter.DraftID, chapter.DraftID, chapter.DraftID)
	if err != nil {
		t.Fatal(err)
	}
	text := richtext.NewText("山路").Format(0, 1, func(a *richtext.Attributes) {
		a.Weight = 700
		a.Tag = "mark:24 mark:13 mark:20"
	})
	write(t, db, chapter, text)
	path := filepath.Join(t.TempDir(), "远山.json")
	if err := library.Backup(db, book.ID, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("mark:3 mark:1")) || bytes.Contains(data, []byte("旧标记")) {
		t.Fatalf("backup did not use local mark references: %s, %v", data, err)
	}
	copyBook, err := library.Restore(db, path)
	if err != nil {
		t.Fatal(err)
	}
	copyDraft := nodes(t, db, copyBook.ID)[1].DraftID
	rows, err := db.Query(ctx, "SELECT id,title,note,color FROM marks WHERE draft_id=? ORDER BY id", copyDraft)
	if err != nil || len(rows.Values) != 3 {
		t.Fatal(rows, err)
	}
	m := rows.Values
	if m[0][1] != "伏笔" || m[0][2] != "第三章呼应" || m[0][3] != "#13889080" || m[1][1] != "写作计划" || m[2][1] != "线索" {
		t.Fatal(m)
	}
	got, err := document.Load(db, copyDraft)
	if err != nil {
		t.Fatal(err)
	}
	want := library.MarkTag(m[2][0].(int64)) + " " + library.MarkTag(m[0][0].(int64))
	if a := got.Text.AttributesAt(0); a.Tag != want || !a.Bold() || got.Text.AttributesAt(1).Tag != "" {
		t.Fatalf("restored marks do not point to the new records: %v", got.Text)
	}
}
