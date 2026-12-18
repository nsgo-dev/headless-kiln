package localize

// Arabic contextual shaping by the Unicode Arabic Presentation Forms-B table: each basic letter U+0621-U+064A takes its isolated, final, initial or medial form from whether it joins its neighbours, and lam followed by an alef becomes one lam-alef ligature. This is what a font without OpenType shaping can show; full OpenType shaping (GSUB lookups, mark positioning with GPOS, Persian and Urdu letters, other joining scripts) is out of scope.

// arabicFormCount is how many presentation forms each letter from U+0621 has in U+FE80 onward, in order: 1 isolated only (hamza), 2 isolated and final (right-joining), 4 isolated, final, initial and medial (dual-joining). U+063B-U+0640 have none.
var arabicFormCount = [...]int{
	1,          // 0621 hamza
	2, 2, 2, 2, // 0622-0625 alef madda, alef hamza above, waw hamza, alef hamza below
	4,             // 0626 yeh hamza
	2,             // 0627 alef
	4,             // 0628 beh
	2,             // 0629 teh marbuta
	4, 4, 4, 4, 4, // 062A-062E teh, theh, jeem, hah, khah
	2, 2, 2, 2, // 062F-0632 dal, thal, reh, zain
	4, 4, 4, 4, 4, 4, 4, 4, // 0633-063A seen, sheen, sad, dad, tah, zah, ain, ghain
	0, 0, 0, 0, 0, 0, // 063B-0640
	4, 4, 4, 4, 4, 4, 4, 2, 2, // 0641-0649 feh, qaf, kaf, lam, meem, noon, heh, waw, alef maksura
	4, // 064A yeh
}

// arabicForms maps a letter to its presentation forms: isolated, final, initial, medial; zero where it has none.
var arabicForms = func() map[rune][4]rune {
	m := map[rune][4]rune{}
	next := rune(0xFE80)
	for i, n := range arabicFormCount {
		var f [4]rune
		for j := range n {
			f[j] = next
			next++
		}
		if n > 0 {
			m[0x0621+rune(i)] = f
		}
	}
	return m
}()

const (
	arabicLam     = 0x0644
	arabicTatweel = 0x0640
)

// lamAlef maps an alef that follows lam to the ligature's isolated form; its final form is the next code point.
var lamAlef = map[rune]rune{0x0622: 0xFEF5, 0x0623: 0xFEF7, 0x0625: 0xFEF9, 0x0627: 0xFEFB}

// arabicTransparent reports the combining marks shaping looks through: harakat, superscript alef and the other marks of the basic Arabic block.
func arabicTransparent(r rune) bool {
	return (r >= 0x0610 && r <= 0x061A) || (r >= 0x064B && r <= 0x065F) || r == 0x0670 || (r >= 0x06D6 && r <= 0x06ED && r != 0x06DD && r != 0x06DE && r != 0x06E5 && r != 0x06E6 && r != 0x06E9)
}

// joinsLeft reports whether r connects to the letter after it in logical order.
func joinsLeft(r rune) bool {
	if r == arabicTatweel {
		return true
	}
	f, ok := arabicForms[r]
	return ok && f[2] != 0
}

// joinsRight reports whether r connects to the letter before it in logical order.
func joinsRight(r rune) bool {
	if r == arabicTatweel {
		return true
	}
	f, ok := arabicForms[r]
	return ok && f[1] != 0
}

// ShapeArabic replaces the basic Arabic letters of s, in logical order, with their contextual presentation forms and lam-alef ligatures. Every other rune, marks included, passes through.
func ShapeArabic(s []rune) []rune {
	out := make([]rune, 0, len(s))
	neighbour := func(i, step int) rune {
		for j := i + step; j >= 0 && j < len(s); j += step {
			if !arabicTransparent(s[j]) {
				return s[j]
			}
		}
		return 0
	}
	for i := 0; i < len(s); i++ {
		r := s[i]
		forms, ok := arabicForms[r]
		if !ok {
			out = append(out, r)
			continue
		}
		prevJoins := joinsLeft(neighbour(i, -1)) && forms[1] != 0
		if r == arabicLam {
			// The alef may follow marks on the lam; they move after the ligature.
			j := i + 1
			for j < len(s) && arabicTransparent(s[j]) {
				j++
			}
			if j < len(s) {
				if lig, ok := lamAlef[s[j]]; ok {
					if prevJoins {
						lig++
					}
					out = append(out, lig)
					out = append(out, s[i+1:j]...)
					i = j
					continue
				}
			}
		}
		nextJoins := forms[2] != 0 && joinsRight(neighbour(i, 1))
		switch {
		case prevJoins && nextJoins:
			out = append(out, forms[3])
		case prevJoins:
			out = append(out, forms[1])
		case nextJoins:
			out = append(out, forms[2])
		default:
			out = append(out, forms[0])
		}
	}
	return out
}
