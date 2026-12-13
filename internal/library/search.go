package library

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/document"
)

type Hit struct {
	Node       Node
	Start, End int // half-open rune range in the saved rich-text document
	Snippet    string
}

// Search finds literal, non-overlapping matches in reading order.
func Search(db *sqlite.DB, bookID int64, query string) ([]Hit, error) {
	if query == "" {
		return nil, nil
	}
	width := utf8.RuneCountInString(query)
	from := nodeFrom + "JOIN drafts d ON d.id = n.draft_id JOIN books b ON b.id = n.book_id "
	// The trigram tokenizer cannot match shorter queries. Quote the entire
	// phrase so punctuation, quotes and FTS operators keep their literal meaning.
	filter, needle := "instr(d.plain_text, ?) > 0", query
	if width >= 3 && !strings.ContainsRune(query, 0) {
		from += "JOIN draft_search ON draft_search.rowid = d.id "
		filter, needle = "draft_search MATCH ?", `"`+strings.ReplaceAll(query, `"`, `""`)+`"`
	}
	// PlainText strips attachment placeholders. Only those documents need
	// decoding to preserve native rune offsets and avoid matching across images.
	rows, err := db.Query(context.Background(), "SELECT "+nodeColumns+`,
		d.plain_text, CASE WHEN instr(d.rich_text, ?) THEN d.rich_text END`+from+
		"WHERE b.id = ? AND b.trashed = 0 AND n.trashed=0 AND "+filter+nodeOrder,
		string(richtext.ObjectReplacement), bookID, needle)
	if err != nil {
		return nil, err
	}
	var hits []Hit
	for _, row := range rows.Values {
		node := readNode(row)
		body := row[9].(string)
		if encoded, ok := row[10].(string); ok {
			text, err := decodeText(node.Title, []byte(encoded))
			if err != nil {
				return nil, err
			}
			body = strings.ReplaceAll(text.String(), string(richtext.LineSeparator), "\n")
		}
		offsets := document.Occurrences(body, query)
		hits = slices.Grow(hits, len(offsets))
		runes := []rune(body)
		for _, start := range offsets {
			end := start + width
			snippet := string(runes[max(0, start-12):min(len(runes), end+12)])
			hits = append(hits, Hit{Node: node, Start: start, End: end, Snippet: strings.ReplaceAll(snippet, "\n", " ")})
		}
	}
	return hits, nil
}
