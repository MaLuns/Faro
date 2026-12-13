package document

import (
	"time"
	"unicode"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Count insertions and deletions separately. A rewrite can add and
// remove words in the same save, even when the net word count is zero.
func changes(before, after string) (added, deleted int) {
	if before == after {
		return 0, 0
	}
	if before == "" || after == "" {
		return CountWords(after), CountWords(before)
	}
	diff := diffmatchpatch.New()
	diff.DiffTimeout = 200 * time.Millisecond
	for _, part := range diff.DiffMain(before, after, false) {
		switch part.Type {
		case diffmatchpatch.DiffInsert:
			added += CountWords(part.Text)
		case diffmatchpatch.DiffDelete:
			deleted += CountWords(part.Text)
		}
	}
	return added, deleted
}

// CountWords counts Han characters, Latin/Cyrillic words, and decimal
// numbers. Apostrophes and hyphens join words, periods join digit groups.
func CountWords(text string) int {
	const (
		separator = iota
		word
		joinWord
		number
		joinNumber
	)
	count, prev := 0, separator
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			if prev != number && prev != joinNumber {
				count++
			}
			prev = number
		case prev == number && r == '.':
			prev = joinNumber
		case prev == word && (r == '\'' || r == '’' || r == '-'):
			prev = joinWord
		case unicode.Is(unicode.Han, r):
			count++
			prev = separator
		case unicode.Is(unicode.Latin, r) || unicode.Is(unicode.Cyrillic, r):
			if prev != word && prev != joinWord {
				count++
			}
			prev = word
		default:
			prev = separator
		}
	}
	return count
}
