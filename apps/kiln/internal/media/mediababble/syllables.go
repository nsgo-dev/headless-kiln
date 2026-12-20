package mediababble

import (
	"strings"
	"unicode"
)

// Onset classes of a syllable's first consonant, which pick its noise burst.
const (
	OnsetNone      = ""          // a vowel or nasal start: no burst
	OnsetPlosive   = "plosive"   // p t k b d g q c: a short mid-band click
	OnsetSibilant  = "sibilant"  // s z x j: a longer high hiss
	OnsetFricative = "fricative" // f v h and th: a soft broad breath
)

// Syllable is a span of a word's glyphs spoken as one sound.
type Syllable struct {
	// First and Last are the indices of its first and last glyph.
	First, Last int
	// Text is the glyphs' text, lower-cased.
	Text string
	// Vowel is the first vowel of its nucleus (a, e, i, o or u; y counts as i), or 0 when it has none, such as "hmm".
	Vowel byte
	// Onset is the class of its first consonant when it starts with one.
	Onset string
}

// baseLetter folds a Latin letter with a common diacritic to its base letter, lower-cased.
func baseLetter(r rune) rune {
	r = unicode.ToLower(r)
	for base, set := range map[rune]string{'a': "àáâãäåāăą", 'e': "èéêëēėęě", 'i': "ìíîïīį", 'o': "òóôõöøō", 'u': "ùúûüūů", 'y': "ýÿ", 'c': "çćč", 'n': "ñń", 's': "śš", 'z': "źżž"} {
		if strings.ContainsRune(set, r) {
			return base
		}
	}
	return r
}

// isLatin reports whether r is an ASCII letter after folding diacritics, the letters the vowel-group rule splits.
func isLatin(r rune) bool {
	r = baseLetter(r)
	return r >= 'a' && r <= 'z'
}

func isVowelLetter(r rune) bool { return strings.ContainsRune("aeiou", r) }

// SplitWord splits a word of Latin letters (any case, common diacritics folded) into syllables by vowel groups, returning each syllable's first index into letters. A run of vowels is one nucleus; y is a vowel except at the start of a word before a vowel. A final e after a consonant is silent, so it joins the syllable before it, unless the word ends in consonant-le. Between two nuclei one consonant starts the next syllable (ba-na-na), and of two or more the first ends the previous one (hel-lo, mon-ster), except that th, sh, ch, ph, wh and gh start the next syllable together (mo-ther). A word without a vowel is one syllable.
func SplitWord(letters []rune) []int {
	n := len(letters)
	if n == 0 {
		return nil
	}
	l := make([]rune, n)
	for i, r := range letters {
		l[i] = baseLetter(r)
	}
	vowel := func(i int) bool {
		if isVowelLetter(l[i]) {
			return true
		}
		return l[i] == 'y' && !(i == 0 && n > 1 && isVowelLetter(l[1]))
	}
	// Nuclei as [start, end) runs of vowels.
	var nuclei [][2]int
	for i := 0; i < n; {
		if !vowel(i) {
			i++
			continue
		}
		j := i
		for j < n && vowel(j) {
			j++
		}
		nuclei = append(nuclei, [2]int{i, j})
		i = j
	}
	if k := len(nuclei); k >= 2 && n >= 3 && unicode.ToLower(letters[n-1]) == 'e' && nuclei[k-1] == [2]int{n - 1, n} {
		consonantLE := l[n-2] == 'l' && !vowel(n-3)
		if !consonantLE {
			nuclei = nuclei[:k-1]
		}
	}
	starts := []int{0}
	for k := 1; k < len(nuclei); k++ {
		prevEnd, next := nuclei[k-1][1], nuclei[k][0]
		cons := next - prevEnd
		at := prevEnd + 1
		switch {
		case cons <= 1:
			at = prevEnd
		case cons == 2 && strings.Contains("th sh ch ph wh gh", string([]rune{l[prevEnd], l[prevEnd+1]})):
			at = prevEnd
		}
		starts = append(starts, at)
	}
	return starts
}

// onsetClass is the burst class of a syllable that starts with letter r, before its nucleus; second is the letter after it.
func onsetClass(r, second rune) string {
	switch {
	case r == 't' && second == 'h':
		return OnsetFricative
	case strings.ContainsRune("ptkbdgqc", r):
		return OnsetPlosive
	case strings.ContainsRune("szxj", r):
		return OnsetSibilant
	case strings.ContainsRune("fvh", r):
		return OnsetFricative
	}
	return OnsetNone
}

// Syllables groups the glyphs of a line into spoken syllables. Runs of Latin letters, with apostrophes inside them, are words split by SplitWord; every other letter, digit or symbol that is not punctuation or space is a syllable of its own, as a kana or a hanzi is.
func Syllables(glyphs []Glyph) []Syllable {
	var out []Syllable
	for i := 0; i < len(glyphs); {
		g := glyphs[i]
		if g.Icon || !voiced(g.Rune) {
			i++
			continue
		}
		if !isLatin(g.Rune) {
			s := Syllable{First: i, Last: i, Text: strings.ToLower(g.Text)}
			if isVowelLetter(baseLetter(g.Rune)) {
				s.Vowel = byte(baseLetter(g.Rune))
			}
			out = append(out, s)
			i++
			continue
		}
		// A word: Latin letters, keeping an apostrophe between two of them.
		var idx []int
		j := i
		for j < len(glyphs) && !glyphs[j].Icon {
			r := glyphs[j].Rune
			if isLatin(r) {
				idx = append(idx, j)
				j++
				continue
			}
			if (r == '\'' || r == '’') && j+1 < len(glyphs) && !glyphs[j+1].Icon && isLatin(glyphs[j+1].Rune) {
				j++
				continue
			}
			break
		}
		letters := make([]rune, len(idx))
		for k, gi := range idx {
			letters[k] = glyphs[gi].Rune
		}
		starts := SplitWord(letters)
		for k, s := range starts {
			end := len(idx)
			if k+1 < len(starts) {
				end = starts[k+1]
			}
			syl := Syllable{First: idx[s], Last: idx[end-1]}
			var b strings.Builder
			for gi := syl.First; gi <= syl.Last; gi++ {
				b.WriteString(strings.ToLower(glyphs[gi].Text))
			}
			syl.Text = b.String()
			lower := make([]rune, end-s)
			for m := s; m < end; m++ {
				lower[m-s] = baseLetter(letters[m])
			}
			for m, r := range lower {
				if isVowelLetter(r) || (r == 'y' && !(s == 0 && m == 0 && len(letters) > 1 && isVowelLetter(baseLetter(letters[1])))) {
					if r == 'y' {
						r = 'i'
					}
					syl.Vowel = byte(r)
					break
				}
			}
			if !isVowelLetter(lower[0]) {
				second := rune(0)
				if len(lower) > 1 {
					second = lower[1]
				}
				syl.Onset = onsetClass(lower[0], second)
			}
			out = append(out, syl)
		}
		i = j
	}
	return out
}

// voiced reports whether the glyph starting with r makes a sound: anything but space, punctuation and control characters.
func voiced(r rune) bool {
	return r != 0 && !unicode.IsSpace(r) && !unicode.IsPunct(r) && !unicode.IsControl(r)
}
