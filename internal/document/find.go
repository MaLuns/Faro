package document

import (
	"strings"
	"unicode/utf8"
)

// Occurrences returns the rune offsets of non-overlapping literal matches.
func Occurrences(text, query string) []int {
	if query == "" {
		return nil
	}
	var hits []int
	pos, length := 0, utf8.RuneCountInString(query)
	for {
		before, rest, ok := strings.Cut(text, query)
		if !ok {
			return hits
		}
		pos += utf8.RuneCountInString(before)
		hits = append(hits, pos)
		pos += length
		text = rest
	}
}
