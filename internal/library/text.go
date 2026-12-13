package library

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/locales"
)

// Import creates an independent work from a manuscript or a Faro backup.
func Import(db *sqlite.DB, path string) (Book, error) {
	ext := filepath.Ext(path)
	if strings.EqualFold(ext, ".json") {
		return Restore(db, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Book{}, err
	}
	if !utf8.Valid(data) {
		return Book{}, errors.New(locales.LibraryEncoding())
	}
	raw := strings.TrimPrefix(string(data), "\ufeff")
	raw = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(raw)
	book := NewBook(strings.TrimSuffix(filepath.Base(path), ext))
	switch strings.ToLower(ext) {
	case ".txt":
		return insertManuscript(db, book, parseText(raw))
	case ".md":
		return insertManuscript(db, book, singleChapter(richtext.ParseMarkdown(raw)))
	default:
		return Book{}, errors.New(locales.LibraryFileType())
	}
}

// Require a separator before a subtitle so prose like "第一章提到过" stays in the body.
const (
	ordinal  = "[0-9０-９零〇一二三四五六七八九十百千万两]+"
	subtitle = "($|[ \t　:：、·.－—-])"
)

var (
	volumeHeading  = regexp.MustCompile("(?i)^(第" + ordinal + "卷|卷" + ordinal + "|Volume +[0-9]+)" + subtitle)
	chapterHeading = regexp.MustCompile("(?i)^(第" + ordinal + "[章回]|Chapter +[0-9]+|序章|前言|序言|楔子|引子|终章|尾声|后记|番外|Prologue|Epilogue)" + subtitle)
)

func textHeading(line string) (kind, title string) {
	line = strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(line, "# "):
		return "volume", strings.TrimSpace(line[2:])
	case strings.HasPrefix(line, "## "):
		return "chapter", strings.TrimSpace(line[3:])
	case volumeHeading.MatchString(line):
		return "volume", line
	case chapterHeading.MatchString(line):
		return "chapter", line
	}
	return "", ""
}

func parseText(raw string) []volume {
	var volumes []volume
	var title string
	var body strings.Builder
	finishChapter := func() {
		text := body.String()
		body.Reset()
		if title == "" && strings.TrimSpace(text) == "" {
			return
		}
		if len(volumes) == 0 {
			volumes = append(volumes, volume{title: locales.LibraryVolumeTitle(1)})
		}
		if title == "" {
			title = locales.LibraryChapterTitle(1)
		}
		// Only remove the line ending and separator added by Export.
		text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\n")
		v := &volumes[len(volumes)-1]
		v.chapters = append(v.chapters, chapter{title: title, text: richtext.NewText(text)})
	}
	for line := range strings.Lines(raw) {
		kind, heading := textHeading(line)
		if kind == "" {
			if rest, ok := strings.CutPrefix(line, "\\"); ok && needsHeadingEscape(rest) {
				line = rest
			}
			body.WriteString(line)
			continue
		}
		finishChapter()
		if kind == "volume" {
			volumes = append(volumes, volume{title: heading})
			title = ""
		} else {
			title = heading
		}
	}
	if len(volumes) == 0 && title == "" {
		return singleChapter(richtext.NewText(raw))
	}
	finishChapter()
	return volumes
}

// A literal heading in the body gets one extra backslash, even if already escaped.
func needsHeadingEscape(line string) bool {
	kind, _ := textHeading(strings.TrimLeft(line, "\\"))
	return kind != ""
}

func writeText(dst io.Writer, rows sqlite.Rows) error {
	w := bufio.NewWriter(dst)
	for _, row := range rows.Values {
		kind, title := row[0].(string), row[1].(string)
		// Mark only custom headings that would lose their name or level.
		if k, name := textHeading(title); k != kind || name != title {
			if kind == "volume" {
				title = "# " + title
			} else {
				title = "## " + title
			}
		}
		fmt.Fprintln(w, title)
		if body, ok := row[2].(string); ok {
			for line := range strings.Lines(body) {
				if needsHeadingEscape(line) {
					w.WriteByte('\\')
				}
				w.WriteString(line)
			}
			w.WriteByte('\n')
		}
		w.WriteByte('\n')
	}
	return w.Flush()
}
