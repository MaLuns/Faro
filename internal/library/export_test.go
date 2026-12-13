package library_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/library"
)

func TestExportMarkdown(t *testing.T) {
	db := open(t, ":memory:")
	b := create(t, db, "月夜")
	outline := nodes(t, db, b.ID)
	write(t, db, outline[1], richtext.ParseMarkdown("**雪落**\n\n[远方](https://example.org/)"))
	add(t, db, b.ID, 0, "note", "秘密")
	v := add(t, db, b.ID, 0, "volume", "山海")
	add(t, db, b.ID, v.ID, "chapter", "*相遇*")
	path := filepath.Join(t.TempDir(), "月夜.MD")
	if err := library.Export(db, b.ID, path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	want := "# 第1卷\n\n## 第1章\n\n**雪落**\n\n[远方](https://example.org/)\n\n# 山海\n\n## \\*相遇\\*"
	if err != nil || strings.TrimSpace(string(got)) != want {
		t.Fatalf("markdown: %q, %v", got, err)
	}
}

func TestExportEPUB(t *testing.T) {
	dir := coverDataDir(t)
	db := open(t, ":memory:")
	b, err := library.CreateBook(db, library.Book{Status: "writing", Title: "山 & <海>", Cover: testCover(t, 2)})
	if err != nil {
		t.Fatal(err)
	}
	outline := nodes(t, db, b.ID)
	write(t, db, outline[1], richtext.ParseMarkdown("**晨光**\n\n2 < 3 & 4"))
	write(t, db, add(t, db, b.ID, outline[0].ID, "note", "秘密"), richtext.NewText("不可公开"))
	old := add(t, db, b.ID, outline[0].ID, "chapter", "废稿")
	if err := library.TrashNode(db, b.ID, old.ID, true); err != nil {
		t.Fatal(err)
	}
	v := add(t, db, b.ID, 0, "volume", "终卷 & <夜>")
	write(t, db, add(t, db, b.ID, v.ID, "chapter", "第1章"), richtext.NewText("　　夜色\n\n\x01归来。"))
	path := filepath.Join(dir, "山海.EPUB")
	if err := library.Export(db, b.ID, path); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) == 0 || z.File[0].Name != "mimetype" || z.File[0].Method != zip.Store {
		t.Fatal("EPUB must start with an uncompressed mimetype")
	}
	files := map[string]string{}
	for _, f := range z.File {
		data, err := fs.ReadFile(z, f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name != "mimetype" && !strings.HasSuffix(f.Name, ".png") {
			if err := xml.Unmarshal(data, new(struct{})); err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
			for _, private := range []string{"秘密", "不可公开", "废稿"} {
				if bytes.Contains(data, []byte(private)) {
					t.Errorf("found %q in %s", private, f.Name)
				}
			}
		}
		files[f.Name] = string(data)
	}
	cover, err := b.Cover.Bytes()
	if err != nil || files["cover.png"] != string(cover) {
		t.Fatalf("missing or changed cover: %v", err)
	}
	if files["mimetype"] != "application/epub+zip" || !strings.Contains(files["META-INF/container.xml"], `full-path="book.opf"`) {
		t.Fatal("invalid EPUB container")
	}
	for name, parts := range map[string][]string{
		"book.opf": {`<dc:title>山 &amp; &lt;海&gt;</dc:title>`, `properties="nav"`, `properties="cover-image"`,
			`idref="cover"`, `idref="volume1"`, `idref="volume1-chapter1"`, `idref="volume2"`, `idref="volume2-chapter1"`},
		"nav.xhtml": {`epub:type="toc"`, `href="volume1.xhtml">第1卷</a><ol>`, `href="volume1-chapter1.xhtml">第1章`,
			`href="volume2.xhtml">终卷 &amp; &lt;夜&gt;</a><ol>`, `href="volume2-chapter1.xhtml">第1章`},
		"volume1-chapter1.xhtml": {"<b>晨光</b>", "2 &lt; 3 &amp; 4"},
		"volume2-chapter1.xhtml": {"　　夜色", "<br/>", "\uFFFD归来。"},
	} {
		rest := files[name]
		for _, part := range parts {
			var ok bool
			if _, rest, ok = strings.Cut(rest, part); !ok {
				t.Fatalf("%s missing or out of order %q: %s", name, part, files[name])
			}
		}
	}
}

func TestExportNeedsChapterAndKnownFormat(t *testing.T) {
	db := open(t, ":memory:")
	b := create(t, db, "冬日")
	dir := t.TempDir()
	if err := library.Export(db, b.ID, filepath.Join(dir, "作品.json")); err == nil {
		t.Fatal("backup format accepted for manuscript")
	}
	if err := library.TrashNode(db, b.ID, nodes(t, db, b.ID)[1].ID, true); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".txt", ".md", ".epub"} {
		if err := library.Export(db, b.ID, filepath.Join(dir, "空卷"+ext)); err == nil {
			t.Errorf("exported a book with no chapters as %s", ext)
		}
	}
}

func TestExportFailurePreservesFile(t *testing.T) {
	db := open(t, ":memory:")
	b := create(t, db, "冬日")
	dir := t.TempDir()
	if _, err := db.Execute(t.Context(), "UPDATE drafts SET rich_text = '{}'"); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".md", ".epub"} {
		path := filepath.Join(dir, "书"+ext)
		if err := os.WriteFile(path, []byte("旧文件"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := library.Export(db, b.ID, path); err == nil {
			t.Errorf("unexpected success for %s", ext)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "旧文件" {
			t.Errorf("%s changed: %q, %v", path, data, err)
		}
	}
}
