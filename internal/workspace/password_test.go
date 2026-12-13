package workspace

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

func TestMatchPassword(t *testing.T) {
	for _, password := range []string{"4567", "写作🌙"} {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		n := utf8.RuneCountInString(password)
		for _, known := range []int{0, n} {
			for _, text := range []string{password, "前" + password, password + "后", "前" + password + "后", strings.Repeat("0", 16) + password} {
				if got := matchPassword(t.Context(), hash, text, known); got != n {
					t.Fatalf("continuous password missed with known size %d, got %d", known, got)
				}
			}
			runes := []rune(password)
			for _, text := range []string{"", string(runes[1:]), string(runes[:1]) + "-" + string(runes[1:]), strings.Repeat("0", 17) + password} {
				if matchPassword(t.Context(), hash, text, known) != 0 {
					t.Fatalf("accepted incomplete, non-contiguous or overlong input with known size %d", known)
				}
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if matchPassword(ctx, hash, password, 0) != 0 {
			t.Fatal("accepted canceled input")
		}
	}
}
