package document_test

import (
	"github.com/egoist/mygo/ui/richtext"
	"testing"

	"github.com/MaLuns/faro/internal/document"
)

func TestCountWords(t *testing.T) {
	for input, want := range map[string]int{
		" ！？\n🌱…":                       0,
		"初雪落在𠮷野。":                       6,
		"好久不见，John's 3.14 元。":           7,
		"rock’n’roll, Санкт-Петербург.": 2,
		"x2.3.4Y -- 01..25":             5,
		"你\n我です。":                       2,
	} {
		if got := document.CountWords(input); got != want {
			t.Errorf("CountWords(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestSaveCountsReplacementsOnce(t *testing.T) {
	db := open(t, ":memory:")
	for i, text := range []string{"第一章：旧标题", "第一章：新的标题", "第一章：新的标题"} {
		if err := document.Save(db, document.Draft{ID: 1, Revision: int64(i), Text: richtext.NewText(text)}); err != nil {
			t.Fatal(err)
		}
		rows, err := db.Query(t.Context(), "SELECT word_count,added_words,deleted_words FROM drafts WHERE id=1")
		if err != nil {
			t.Fatal(err)
		}
		want := [][3]int64{{6, 6, 0}, {7, 2, 1}, {7, 0, 0}}[i]
		for j, n := range want {
			if rows.Values[0][j] != n {
				t.Errorf("%q metrics %v want %v", text, rows.Values, want)
			}
		}
	}
}
