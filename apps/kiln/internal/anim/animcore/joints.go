package animcore

import "strings"

// SplitJoints splits a -joints or -joints-exclude value at commas into its patterns, dropping blanks.
func SplitJoints(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// MatchAnyJoint reports whether name matches any of patterns under MatchJoint.
func MatchAnyJoint(patterns []string, name string) bool {
	for _, p := range patterns {
		if MatchJoint(p, name) {
			return true
		}
	}
	return false
}

// MatchJoint matches a node name against pattern, the one rule of every -joints and -joints-exclude flag: case-insensitive, '*' matching any run of characters and '?' any one, every other character, brackets and path separators included, literal, so an exact name matches only itself. It runs in O(len(pattern)*len(name)) without backtracking blowup.
func MatchJoint(pattern, name string) bool {
	p := []rune(strings.ToLower(pattern))
	s := []rune(strings.ToLower(name))
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		if pi < len(p) && (p[pi] == '?' || p[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(p) && p[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}
