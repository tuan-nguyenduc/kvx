package ui

import (
	"sort"
	"strings"
	"unicode"
)

// Match is one item that survived a fuzzy filter.
type Match struct {
	Index     int   // index into the original slice
	Positions []int // rune offsets in the item that matched, for highlighting
	score     int
}

// fuzzyMatch reports whether pattern appears in s as a subsequence,
// case-insensitively, returning the matched rune offsets and a score where
// higher is better. Consecutive and word-start matches score higher.
func fuzzyMatch(pattern, s string) ([]int, int, bool) {
	if pattern == "" {
		return nil, 0, true
	}
	pat := []rune(strings.ToLower(pattern))
	src := []rune(s)

	positions := make([]int, 0, len(pat))
	score, pi, prev := 0, 0, -2
	for si := 0; si < len(src) && pi < len(pat); si++ {
		if unicode.ToLower(src[si]) != pat[pi] {
			continue
		}
		switch {
		case si == prev+1:
			score += 8 // consecutive
		case si == 0 || isBoundary(src[si-1]):
			score += 6 // start of a word
		default:
			score++
		}
		positions = append(positions, si)
		prev = si
		pi++
	}
	if pi < len(pat) {
		return nil, 0, false
	}
	// Prefer shorter items: a full-name match beats a scattered one.
	score -= len(src) / 8
	return positions, score, true
}

func isBoundary(r rune) bool {
	return r == '-' || r == '_' || r == '.' || r == '/' || unicode.IsSpace(r)
}

// Filter ranks names against pattern, best first. An empty pattern keeps the
// original order.
func Filter(pattern string, names []string) []Match {
	out := make([]Match, 0, len(names))
	for i, n := range names {
		pos, score, ok := fuzzyMatch(pattern, n)
		if !ok {
			continue
		}
		out = append(out, Match{Index: i, Positions: pos, score: score})
	}
	if pattern == "" {
		return out
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	return out
}

// Highlight renders s with the matched positions styled.
func Highlight(s string, positions []int, style func(string) string) string {
	if len(positions) == 0 {
		return s
	}
	hit := make(map[int]bool, len(positions))
	for _, p := range positions {
		hit[p] = true
	}
	var b strings.Builder
	for i, r := range []rune(s) {
		if hit[i] {
			b.WriteString(style(string(r)))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
