package main

import (
	"regexp"
	"strings"
)

var (
	parens = regexp.MustCompile(`\([^)]*\)`)
	// Umlauts may be typed as ae, oe, ue, ss; both sides are folded this way.
	fold = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "’", "'")
)

func normalize(s string) string {
	s = strings.TrimRight(strings.TrimSpace(strings.ToLower(s)), ".!?")
	return fold.Replace(strings.Join(strings.Fields(s), " "))
}

func normalizeEnglish(s string) string {
	s = normalize(parens.ReplaceAllString(s, ""))
	for _, p := range []string{"to ", "the ", "a ", "an "} {
		if rest, ok := strings.CutPrefix(s, p); ok {
			return rest
		}
	}
	return s
}

// match compares an answer with the accepted ones, already normalized. close
// means it is one typo away, which earns a second try.
func match(got string, accepted []string) (right, close bool) {
	for _, a := range accepted {
		if got == a {
			return true, false
		}
		if len(a) > 3 && oneTypo(got, a) {
			close = true
		}
	}
	return false, close
}

// oneTypo reports whether a and b differ by one insertion, deletion,
// substitution or swap of neighbouring letters.
func oneTypo(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(y)-len(x) > 1 {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if len(x) != len(y) {
		return string(x[i:]) == string(y[i+1:])
	}
	if i == len(x) {
		return false
	}
	if string(x[i+1:]) == string(y[i+1:]) {
		return true
	}
	return i+1 < len(x) && x[i] == y[i+1] && x[i+1] == y[i] && string(x[i+2:]) == string(y[i+2:])
}
