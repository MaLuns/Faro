package library

import (
	"archive/zip"
	"cmp"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui/richtext"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/MaLuns/faro/locales"
)

const epubContainer = `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`

const epubPackage = `<?xml version="1.0" encoding="UTF-8"?>
<package version="3.0" unique-identifier="id" xmlns="http://www.idpf.org/2007/opf">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="id">urn:uuid:%s</dc:identifier>
    <dc:title>%s</dc:title>
    <dc:language>%s</dc:language>
    <meta property="dcterms:modified">%s</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    %s
  </manifest>
  <spine>%s</spine>
</package>`

const epubPage = `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="%[1]s" lang="%[1]s">
<head><title>%[2]s</title><style>p {white-space: pre-wrap} img {max-width: 100%%; height: auto}</style></head>
<body>%[3]s</body>
</html>`

// Write each page straight to the destination archive. The same IDs drive
// the reading order and the links, including when two chapters share a name.
func writeEPUB(dst io.Writer, book Book, cover []byte, volumes []volume) error {
	z := zip.NewWriter(dst)
	store := func(name string, data []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	addXML := func(name, body string) error {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		// Imported plain text can contain control characters illegal in XML.
		_, err = io.WriteString(w, strings.Map(func(r rune) rune {
			if r < ' ' && r != '\n' && r != '\t' && r != '\r' || r == 0xfffe || r == 0xffff {
				return '\uFFFD'
			}
			return r
		}, body))
		return err
	}
	if err := store("mimetype", []byte("application/epub+zip")); err != nil {
		return err
	}
	if err := addXML("META-INF/container.xml", epubContainer); err != nil {
		return err
	}

	lang := cmp.Or(i18n.Locale(), locales.Catalog.Source())
	var manifest, spine, toc strings.Builder
	page := func(id, title, body string) error {
		fmt.Fprintf(&manifest, `<item id="%[1]s" href="%[1]s.xhtml" media-type="application/xhtml+xml"/>`, id)
		fmt.Fprintf(&spine, `<itemref idref="%s"/>`, id)
		return addXML(id+".xhtml", fmt.Sprintf(epubPage, lang, title, body))
	}
	title := html.EscapeString(book.Title)
	if len(cover) > 0 {
		// Cover.Bytes verified the hash and format of this file.
		_, format, _ := strings.Cut(book.Cover.name, ".")
		if err := store("cover."+format, cover); err != nil {
			return err
		}
		fmt.Fprintf(&manifest, `<item id="image" href="cover.%[1]s" media-type="image/%[1]s" properties="cover-image"/>`, format)
		if err := page("cover", title, fmt.Sprintf(`<img src="cover.%s" alt="%s"/>`, format, title)); err != nil {
			return err
		}
	}

	outline := html.EscapeString(locales.BooksOutline())
	fmt.Fprintf(&toc, `<nav epub:type="toc"><h1>%s</h1><ol>`, outline)
	for i, v := range volumes {
		id := fmt.Sprintf("volume%d", i+1)
		name := html.EscapeString(v.title)
		if err := page(id, name, "<h1>"+name+"</h1>"); err != nil {
			return err
		}
		fmt.Fprintf(&toc, `<li><a href="%s.xhtml">%s</a>`, id, name)
		if len(v.chapters) > 0 {
			toc.WriteString("<ol>")
			for j, c := range v.chapters {
				chapterID := fmt.Sprintf("%s-chapter%d", id, j+1)
				heading := html.EscapeString(c.title)
				body, err := chapterXHTML(c.text)
				if err != nil {
					return err
				}
				if err := page(chapterID, heading, "<h1>"+heading+"</h1>"+body); err != nil {
					return err
				}
				fmt.Fprintf(&toc, `<li><a href="%s.xhtml">%s</a></li>`, chapterID, heading)
			}
			toc.WriteString("</ol>")
		}
		toc.WriteString("</li>")
	}
	toc.WriteString("</ol></nav>")
	if err := addXML("nav.xhtml", fmt.Sprintf(epubPage, lang, outline, toc.String())); err != nil {
		return err
	}
	modified := time.Now().UTC().Format(time.RFC3339)
	if err := addXML("book.opf", fmt.Sprintf(epubPackage, uuid.New(), title, lang, modified, manifest.String(), spine.String())); err != nil {
		return err
	}
	return z.Close()
}

// MyGo emits HTML for the clipboard. XHTML needs explicit closing tags,
// and external or local image references aren't resources in the book.
func chapterXHTML(text richtext.Text) (string, error) {
	tokens := html.NewTokenizer(strings.NewReader(text.HTML()))
	var body strings.Builder
	for tokens.Next() != html.ErrorToken {
		t := tokens.Token()
		switch t.DataAtom {
		case atom.Meta:
			continue
		case atom.Br, atom.Input:
			t.Type = html.SelfClosingTagToken
		case atom.Img:
			for _, a := range t.Attr {
				if a.Key == "alt" {
					body.WriteString(html.EscapeString(a.Val))
				}
			}
			continue
		case atom.A:
			for _, a := range t.Attr {
				u, err := url.Parse(a.Val)
				if err != nil || !u.IsAbs() || u.Scheme == "file" {
					t.Attr = nil
				}
			}
		}
		body.WriteString(t.String())
	}
	if err := tokens.Err(); err != io.EOF {
		return "", err
	}
	return body.String(), nil
}
