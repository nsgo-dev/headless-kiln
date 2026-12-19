package localize

import "unicode"

// Basic bidirectional layout: a reduced Unicode Bidirectional Algorithm (UAX #9) for one paragraph without explicit embeddings or isolates. Left-to-right and right-to-left marks are strong letters, and the overrides LRO and RLO (closed by PDF, not nested) force the direction of the runes they enclose, which is how pseudo-localized right-to-left text is written. Letters of right-to-left scripts form right-to-left runs, European and Arabic-Indic numbers (with their separators and terminators) stay left to right inside them, neutrals take the direction of the strong text around them, and mirrored brackets flip in right-to-left runs.

// Directions a paragraph or box can take.
const (
	DirAuto = "auto"
	DirLTR  = "ltr"
	DirRTL  = "rtl"
)

type bidiClass uint8

const (
	bidiL   bidiClass = iota // strong left to right
	bidiR                    // strong right to left (Hebrew, Arabic and other RTL letters)
	bidiEN                   // European number
	bidiAN                   // Arabic number
	bidiES                   // number sign: + -
	bidiCS                   // common number separator: , . : /
	bidiET                   // number terminator: % $ # and currency
	bidiNSM                  // non-spacing mark, takes the class of what it follows
	bidiWS                   // whitespace
	bidiON                   // other neutral
)

// rtlRune reports a rune of a right-to-left script, presentation forms included.
func rtlRune(r rune) bool {
	switch {
	case r >= 0x0590 && r <= 0x08FF: // Hebrew, Arabic, Syriac, Arabic Supplement, Thaana, NKo, Samaritan, Mandaic, Arabic Extended
		return !(r >= 0x0660 && r <= 0x0669) && !(r >= 0x06F0 && r <= 0x06F9) && !arabicTransparent(r) && !(r >= 0x0591 && r <= 0x05C7 && unicode.Is(unicode.Mn, r))
	case r >= 0xFB1D && r <= 0xFDFF, r >= 0xFE70 && r <= 0xFEFE: // Hebrew and Arabic presentation forms
		return true
	case r >= 0x10800 && r <= 0x10FFF, r >= 0x1E800 && r <= 0x1EFFF:
		return true
	}
	return false
}

func classify(r rune) bidiClass {
	switch {
	case r == lrm:
		return bidiL
	case r == rlm, r == 0x061C: // the Arabic letter mark is AL, which is R here
		return bidiR
	case r >= '0' && r <= '9', r >= 0x06F0 && r <= 0x06F9: // Extended Arabic-Indic digits are European numbers in UAX #9
		return bidiEN
	case r >= 0x0660 && r <= 0x0669, r == 0x066B, r == 0x066C:
		return bidiAN
	case r == '+', r == '-', r == 0x2212:
		return bidiES
	case r == ',', r == '.', r == ':', r == '/', r == 0x00A0:
		return bidiCS
	case r == '%', r == '#', r == 0x066A, r == 0x2030, unicode.Is(unicode.Sc, r):
		return bidiET
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), arabicTransparent(r):
		return bidiNSM
	case rtlRune(r):
		return bidiR
	case r == ' ', r == '\t', unicode.Is(unicode.Zs, r):
		return bidiWS
	case unicode.IsLetter(r), unicode.Is(unicode.Mc, r), unicode.IsNumber(r):
		return bidiL
	}
	return bidiON
}

// ParagraphDirection returns the direction of the first strong letter of s, or DirLTR when it has none.
func ParagraphDirection(s []rune) string {
	for _, r := range s {
		switch classify(r) {
		case bidiL:
			return DirLTR
		case bidiR:
			return DirRTL
		}
	}
	return DirLTR
}

// BidiLevels resolves the embedding level of every rune of one paragraph in logical order: even levels run left to right, odd right to left. dir is DirLTR or DirRTL.
func BidiLevels(s []rune, dir string) []uint8 {
	base := uint8(0)
	if dir == DirRTL {
		base = 1
	}
	n := len(s)
	cls := make([]bidiClass, n)
	override := bidiON // none
	for i, r := range s {
		switch {
		case r == lro:
			override = bidiL
		case r == rlo:
			override = bidiR
		case r == pdf:
			override = bidiON
		case override != bidiON && !invisible(r):
			cls[i] = override
			continue
		}
		cls[i] = classify(r)
	}
	sos := bidiL
	if base == 1 {
		sos = bidiR
	}
	// W1: marks take the class of what they follow.
	for i := range cls {
		if cls[i] == bidiNSM {
			if i == 0 {
				cls[i] = sos
			} else {
				cls[i] = cls[i-1]
			}
		}
	}
	// W2: European numbers after Arabic letters are Arabic numbers. Arabic letters are R here, so this keys on the script of the last strong rune.
	lastStrongArabic := false
	for i, c := range cls {
		switch c {
		case bidiL:
			lastStrongArabic = false
		case bidiR:
			lastStrongArabic = s[i] >= 0x0600 && s[i] != rlm
		case bidiEN:
			if lastStrongArabic {
				cls[i] = bidiAN
			}
		}
	}
	// W4: one separator between two numbers of the same kind joins them.
	for i := 1; i+1 < n; i++ {
		switch {
		case cls[i] == bidiES && cls[i-1] == bidiEN && cls[i+1] == bidiEN:
			cls[i] = bidiEN
		case cls[i] == bidiCS && cls[i-1] == cls[i+1] && (cls[i-1] == bidiEN || cls[i-1] == bidiAN):
			cls[i] = cls[i-1]
		}
	}
	// W5: terminators next to European numbers become European numbers.
	for i := 0; i < n; i++ {
		if cls[i] != bidiET {
			continue
		}
		j := i
		for j < n && cls[j] == bidiET {
			j++
		}
		if (i > 0 && cls[i-1] == bidiEN) || (j < n && cls[j] == bidiEN) {
			for k := i; k < j; k++ {
				cls[k] = bidiEN
			}
		}
		i = j - 1
	}
	// W6: remaining separators and terminators are neutral.
	for i, c := range cls {
		if c == bidiES || c == bidiCS || c == bidiET {
			cls[i] = bidiON
		}
	}
	// W7: European numbers after left-to-right text are left to right.
	prev := sos
	for i, c := range cls {
		switch c {
		case bidiL, bidiR:
			prev = c
		case bidiEN:
			if prev == bidiL {
				cls[i] = bidiL
			}
		}
	}
	// N1, N2: a run of neutrals between two strong directions that agree takes it (numbers count as right to left), else the paragraph's direction.
	strong := func(c bidiClass) (bidiClass, bool) {
		switch c {
		case bidiL:
			return bidiL, true
		case bidiR, bidiEN, bidiAN:
			return bidiR, true
		}
		return 0, false
	}
	for i := 0; i < n; i++ {
		if cls[i] != bidiWS && cls[i] != bidiON {
			continue
		}
		j := i
		for j < n && (cls[j] == bidiWS || cls[j] == bidiON) {
			j++
		}
		before, after := sos, sos
		if i > 0 {
			before, _ = strong(cls[i-1])
		}
		if j < n {
			after, _ = strong(cls[j])
		}
		fill := bidiL
		if base == 1 {
			fill = bidiR
		}
		if before == after {
			fill = before
		}
		for k := i; k < j; k++ {
			cls[k] = fill
		}
		i = j - 1
	}
	// I1, I2: implicit levels.
	levels := make([]uint8, n)
	for i, c := range cls {
		switch {
		case base == 0 && c == bidiR:
			levels[i] = 1
		case base == 0 && (c == bidiEN || c == bidiAN):
			levels[i] = 2
		case base == 1 && (c == bidiL || c == bidiEN || c == bidiAN):
			levels[i] = 2
		default:
			levels[i] = base
		}
	}
	// L1: trailing whitespace returns to the paragraph level.
	for i := n - 1; i >= 0 && unicode.IsSpace(s[i]); i-- {
		levels[i] = base
	}
	return levels
}

// VisualOrder reorders one line of runes from logical to visual (left to right) order by their levels (rule L2) and mirrors brackets at odd levels (rule L4).
func VisualOrder(s []rune, levels []uint8) []rune {
	out := make([]rune, len(s))
	for i, j := range visualIndices(levels) {
		out[i] = s[j]
		if levels[j]%2 == 1 {
			if m, ok := mirrored[s[j]]; ok {
				out[i] = m
			}
		}
	}
	return out
}

// visualIndices returns, for each visual position of a line, the logical index shown there.
func visualIndices(levels []uint8) []int {
	idx := make([]int, len(levels))
	lv := make([]uint8, len(levels))
	var hi uint8
	for i, l := range levels {
		idx[i], lv[i] = i, l
		hi = max(hi, l)
	}
	// Levels here are 0, 1 and 2, so the lowest odd level is always 1.
	for level := hi; level >= 1; level-- {
		for i := 0; i < len(idx); i++ {
			if lv[i] < level {
				continue
			}
			j := i
			for j < len(idx) && lv[j] >= level {
				j++
			}
			for a, b := i, j-1; a < b; a, b = a+1, b-1 {
				idx[a], idx[b] = idx[b], idx[a]
				lv[a], lv[b] = lv[b], lv[a]
			}
			i = j
		}
	}
	return idx
}

var mirrored = map[rune]rune{
	'(': ')', ')': '(', '[': ']', ']': '[', '{': '}', '}': '{', '<': '>', '>': '<',
	'«': '»', '»': '«', '‹': '›', '›': '‹',
}
