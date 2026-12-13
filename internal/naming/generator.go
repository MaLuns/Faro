// Package naming implements the local name picker using Qwrite's dictionaries.
package naming

import (
	_ "embed"
	"math/rand/v2"
	"slices"
	"strings"
)

var (
	//go:embed surnames.txt
	familyText string
	//go:embed characters.tsv
	characters string
	//go:embed words.txt
	words string
)

type meaning struct{ element, char, text string }
type candidate struct {
	name  string
	parts []meaning
}

var (
	elements  = []rune("金木水火土")
	byElement = map[rune][]meaning{}
	surnames  = strings.Fields(familyText)
	fantasy   [][]string
)

func init() {
	for line := range strings.Lines(characters) {
		fields := strings.SplitN(strings.TrimSpace(line), "\t", 3)
		item := meaning{fields[0], fields[1], fields[2]}
		element := []rune(item.element)[0]
		byElement[element] = append(byElement[element], item)
	}
	for line := range strings.Lines(words) {
		fantasy = append(fantasy, strings.Fields(line))
	}
}

func randomSurname() string {
	// Qwrite assigns 1440 units to the first family name, 1439 to the next, etc.
	n := len(surnames)
	weight := rand.IntN(n * (2881 - n) / 2)
	for i, name := range surnames {
		weight -= 1440 - i
		if weight < 0 {
			return name
		}
	}
	panic("invalid surname weights")
}

func person(surname string, length int, pattern []rune) candidate {
	if surname == "" {
		surname = randomSurname()
	}
	if length == 0 {
		length = 1 + rand.IntN(2)
	}
	var pair [2]rune
	if len(pattern) == 0 {
		first := rand.IntN(5)
		// Weights per second character are 100 for the same element, 50 for
		// each neighbour and 20 for each of the two remaining elements.
		offset := rand.IntN(24)
		delta := 0
		switch {
		case offset < 10:
		case offset < 15:
			delta = 1
		case offset < 20:
			delta = 4
		case offset < 22:
			delta = 2
		default:
			delta = 3
		}
		pair = [2]rune{elements[first], elements[(first+delta)%5]}
	} else {
		copy(pair[:], pattern)
		if length == 2 && len(pattern) == 1 {
			i := slices.Index(elements, pattern[0])
			pair[1] = elements[(i+1+rand.IntN(4))%5]
		}
	}
	out := candidate{name: surname}
	for _, element := range pair[:length] {
		options := byElement[element]
		char := options[rand.IntN(len(options))]
		out.name += char.char
		out.parts = append(out.parts, char)
	}
	return out
}

const batchSize = 12

func people(surname string, length int, pattern string) ([]candidate, bool) {
	surname = strings.TrimSpace(surname)
	props := []rune(strings.Join(strings.Fields(pattern), ""))
	for _, e := range props {
		if len(props) > 2 || len(byElement[e]) == 0 {
			return nil, false
		}
	}
	names := make([]candidate, batchSize)
	for i := range names {
		names[i] = person(surname, length, props)
	}
	return names, true
}

func fantasyNames(category int, suffix string) []candidate {
	suffix = strings.TrimSpace(suffix)
	names := make([]candidate, batchSize)
	for i := range names {
		var name string
		for range 1 + rand.IntN(3) {
			name += fantasy[0][rand.IntN(len(fantasy[0]))]
		}
		last := suffix
		if last == "" {
			last = fantasy[category][rand.IntN(len(fantasy[category]))]
		}
		names[i].name = name + last
	}
	return names
}
