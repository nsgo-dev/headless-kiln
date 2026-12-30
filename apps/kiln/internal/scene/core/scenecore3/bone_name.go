package scenecore3

import "strings"

// MirrorBoneName returns the opposite-side bone name for common L/R naming conventions (.L/.R, _L/_R, -L/-R, L_/R_, L./R., L-/R-, and word-bounded Left/Right in any case). It reports false when name has no recognizable left/right token.
func MirrorBoneName(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	// Suffix pairs: .L/.R, .l/.r, _L/_R, _l/_r, -L/-R, -l/-r.
	suffixPairs := [][2]string{
		{".L", ".R"}, {".R", ".L"},
		{".l", ".r"}, {".r", ".l"},
		{"_L", "_R"}, {"_R", "_L"},
		{"_l", "_r"}, {"_r", "_l"},
		{"-L", "-R"}, {"-R", "-L"},
		{"-l", "-r"}, {"-r", "-l"},
	}
	for _, pair := range suffixPairs {
		if strings.HasSuffix(name, pair[0]) {
			return name[:len(name)-len(pair[0])] + pair[1], true
		}
	}
	// Prefix pairs: L_/R_, l_/r_, L./R., l./r., L-/R-, l-/r-.
	prefixPairs := [][2]string{
		{"L_", "R_"}, {"R_", "L_"},
		{"l_", "r_"}, {"r_", "l_"},
		{"L.", "R."}, {"R.", "L."},
		{"l.", "r."}, {"r.", "l."},
		{"L-", "R-"}, {"R-", "L-"},
		{"l-", "r-"}, {"r-", "l-"},
	}
	for _, pair := range prefixPairs {
		if strings.HasPrefix(name, pair[0]) {
			return pair[1] + name[len(pair[0]):], true
		}
	}
	// Word-bounded Left/Right tokens (CamelCase, delimiter-separated, or whole word).
	wordPairs := [][2]string{
		{"Left", "Right"}, {"Right", "Left"},
		{"LEFT", "RIGHT"}, {"RIGHT", "LEFT"},
		{"left", "right"}, {"right", "left"},
	}
	for _, pair := range wordPairs {
		if swapped, ok := ReplaceSideWord(name, pair[0], pair[1]); ok {
			return swapped, true
		}
	}
	return "", false
}

// ReplaceSideWord replaces a word-bounded occurrence of from with to in s.
func ReplaceSideWord(s, from, to string) (string, bool) {
	start := 0
	for {
		idx := strings.Index(s[start:], from)
		if idx < 0 {
			return "", false
		}
		pos := start + idx
		end := pos + len(from)
		leftOK := pos == 0 || !isASCIIAlpha(s[pos-1]) || (isASCIILower(s[pos-1]) && isASCIIUpper(from[0]))
		rightOK := end == len(s) || !isASCIIAlpha(s[end]) || isASCIIUpper(s[end])
		if leftOK && rightOK {
			return s[:pos] + to + s[end:], true
		}
		start = pos + 1
	}
}

func isASCIIAlpha(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func isASCIILower(c byte) bool { return c >= 'a' && c <= 'z' }

func isASCIIUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
