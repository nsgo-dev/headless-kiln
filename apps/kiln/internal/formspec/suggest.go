package formspec

import (
	"fmt"
	"slices"
	"strings"
)

// keyAliases maps a key other tools use to the keys a Kiln format writes instead, as alternatives in order of preference; the first alternative whose keys all exist in the mapping is the one suggested.
var keyAliases = map[string][][]string{
	"position":    {{"pos"}, {"x", "y", "posZ"}},
	"location":    {{"pos"}, {"x", "y", "posZ"}},
	"translation": {{"pos"}, {"x", "y", "posZ"}},
	"z":           {{"posZ"}},
	"rotation":    {{"rot"}, {"rotX", "rotY", "rotZ"}},
	"scale":       {{"scaleX", "scaleY", "scaleZ"}},
	"colour":      {{"color"}},
}

// UnknownKeyFix is the fix for key, which the mapping does not accept: the keys it is an alias of, the known key it is a likely misspelling of, or else where to look up the keys, `kiln spec <format>` when format has a spec and the known keys themselves when it does not.
func UnknownKeyFix(key string, known []string, format string) string {
	for _, alt := range keyAliases[strings.ToLower(key)] {
		if !slices.ContainsFunc(alt, func(k string) bool { return !slices.Contains(known, k) }) {
			return "write " + strings.Join(alt, ", ") + " instead"
		}
	}
	if near := Nearest(key, known); near != "" {
		return fmt.Sprintf("did you mean %q?", near)
	}
	if format != "" {
		return "kiln spec " + format + " lists the keys"
	}
	return "use one of: " + strings.Join(known, ", ")
}

// Nearest returns the candidate closest to s by case-insensitive edit distance, when it is close enough to be a likely typo, or "".
func Nearest(s string, candidates []string) string {
	best, bestD := "", 0
	for _, c := range candidates {
		d := editDistance(strings.ToLower(s), strings.ToLower(c))
		if best == "" || d < bestD {
			best, bestD = c, d
		}
	}
	if best == "" || bestD > max(2, len(s)/3) {
		return ""
	}
	return best
}

// Typo reports whether s is a small typo of name, ignoring case, and in how many edits: one, or one for every four letters of a longer s. A word of fewer than four letters is too close to others to tell.
func Typo(s, name string) (edits int, ok bool) {
	if len(s) < 4 {
		return 0, false
	}
	edits = editDistance(strings.ToLower(s), strings.ToLower(name))
	return edits, edits <= len(s)/4
}

// editDistance is the Levenshtein distance between a and b, in bytes.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
