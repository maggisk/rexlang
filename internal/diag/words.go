package diag

import (
	"fmt"
	"slices"
	"strings"
)

// DidYouMean suggests the known name that looks most like a wrong one, or
// returns "" if there is none.
func DidYouMean(name string, known []string) string {
	best, distance := "", max(1, len(name)/3)+1 // at most a third wrong, but allow one typo in short names
	known = slices.Clone(known)
	slices.Sort(known)
	for _, k := range known {
		if d := editDistance(strings.ToLower(name), strings.ToLower(k)); d < distance && d < len(k) {
			best, distance = k, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(". Did you mean '%s'?", best)
}

// editDistance counts the letters to insert, remove, replace or swap with their
// neighbour to turn one word into another.
func editDistance(a, b string) int {
	rows := make([][]int, len(a)+1)
	for i := range rows {
		rows[i] = make([]int, len(b)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			replace := rows[i-1][j-1]
			if a[i-1] != b[j-1] {
				replace++
			}
			rows[i][j] = min(replace, rows[i-1][j]+1, rows[i][j-1]+1)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(a)][len(b)]
}
