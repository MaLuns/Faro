package workspace

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordLength = 4
	maxPasswordLength = 20
)

// Match MyGo's MaxLength, including for pasted text and supplementary runes.
func passwordLength(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}

func validPassword(password string) bool {
	n := passwordLength(password)
	return n >= minPasswordLength && n <= maxPasswordLength && strings.TrimSpace(password) != ""
}

// matchPassword returns the number of runes matched, or zero. After the
// first unlock we know which window size to check for the rest of this
// session, without storing the password or its length on disk.
func matchPassword(ctx context.Context, hash []byte, text string, knownSize int) int {
	if ctx.Err() != nil || !validPassword(text) {
		return 0
	}
	runes := []rune(text)
	if knownSize == 0 || knownSize == len(runes) {
		if bcrypt.CompareHashAndPassword(hash, []byte(text)) == nil {
			return len(runes)
		}
	}

	seen := make(map[string]bool)
	var parts []string
	for size := 1; size < len(runes); size++ {
		if knownSize != 0 && size != knownSize {
			continue
		}
		for start := 0; start+size <= len(runes); start++ {
			part := string(runes[start : start+size])
			if validPassword(part) && !seen[part] {
				seen[part] = true
				parts = append(parts, part)
			}
		}
	}

	// Bound concurrent bcrypt work and stop as soon as the input changes.
	var found atomic.Int32
	var checks sync.WaitGroup
	workers := min(len(parts), runtime.GOMAXPROCS(0), 4)
	for i := range workers {
		checks.Go(func() {
			for j := i; j < len(parts) && found.Load() == 0 && ctx.Err() == nil; j += workers {
				if bcrypt.CompareHashAndPassword(hash, []byte(parts[j])) == nil {
					found.Store(int32(utf8.RuneCountInString(parts[j])))
					return
				}
			}
		})
	}
	checks.Wait()
	return int(found.Load())
}
