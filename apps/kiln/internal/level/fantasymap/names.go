package fantasymap

import (
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// culture is a syllable inventory that makes a kingdom's names sound alike.
type culture struct {
	onsets, nuclei, codas []string
	suffixes              []string // settlement endings such as -holm
	forms                 []string // kingdom names, %s the root
}

var cultures = []culture{
	{ // northern
		onsets:   []string{"b", "d", "f", "g", "h", "k", "s", "sk", "st", "t", "th", "v", "br", "gr", "kr", "tr"},
		nuclei:   []string{"a", "e", "i", "o", "u", "y", "ei", "au"},
		codas:    []string{"", "", "n", "r", "rd", "ld", "nd", "k", "rn", "st"},
		suffixes: []string{"holm", "vik", "heim", "stad", "fjord", "by", "gard", ""},
		forms:    []string{"Kingdom of %s", "%s Jarldom", "%sland", "Realm of %s"},
	},
	{ // elven
		onsets:   []string{"l", "s", "th", "f", "n", "m", "dr", "h", "gl", "v", "c", "r"},
		nuclei:   []string{"a", "e", "i", "ae", "ia", "ie", "o", "ea"},
		codas:    []string{"", "", "", "l", "n", "r", "s", "th", "nd"},
		suffixes: []string{"wen", "dor", "las", "ion", "iel", "ithil", "lond", ""},
		forms:    []string{"%s", "Realm of %s", "%s Vale", "Woodland of %s"},
	},
	{ // imperial
		onsets:   []string{"c", "v", "m", "t", "r", "p", "l", "n", "s", "qu", "d", "val"},
		nuclei:   []string{"a", "e", "i", "o", "u", "ae", "io"},
		codas:    []string{"", "", "r", "s", "n", "m", "x", "l"},
		suffixes: []string{"ia", "um", "ona", "ica", "ium", "anum", "a", ""},
		forms:    []string{"%s Empire", "Republic of %s", "Imperium of %s", "%s Dominion"},
	},
	{ // desert
		onsets:   []string{"k", "q", "z", "s", "sh", "kh", "j", "m", "n", "d", "r", "h"},
		nuclei:   []string{"a", "aa", "i", "u", "e", "ai", "ou"},
		codas:    []string{"", "", "r", "d", "m", "b", "sh", "z", "n"},
		suffixes: []string{"abad", "ar", "an", "esh", "ira", "kand", "um", ""},
		forms:    []string{"Sultanate of %s", "%s Caliphate", "Emirate of %s", "%s"},
	},
	{ // highland
		onsets:   []string{"b", "c", "d", "g", "l", "m", "dr", "gl", "br", "cr", "kil", "dun"},
		nuclei:   []string{"a", "o", "ai", "ou", "ea", "i", "e"},
		codas:    []string{"", "n", "r", "ch", "gh", "ll", "rn", "ck"},
		suffixes: []string{"more", "bury", "ton", "wick", "ford", "mouth", "dale", ""},
		forms:    []string{"Duchy of %s", "%s March", "Kingdom of %s", "%sshire"},
	},
}

// namer draws unique names from seeded syllables.
type namer struct {
	rng  *random.Stream
	used map[string]bool
}

func newNamer(rng *random.Stream) *namer { return &namer{rng: rng, used: map[string]bool{}} }

func (n *namer) pick(s []string) string { return s[n.rng.Intn(len(s))] }

// root is a two- or three-syllable word in culture c.
func (n *namer) root(c int) string {
	cu := cultures[c]
	syl := 2
	if n.rng.Chance(0.3) {
		syl = 3
	}
	var b strings.Builder
	closed := true // the word so far ends in a consonant, so the next syllable may start with its vowel
	for k := range syl {
		if k == 0 || !closed || n.rng.Chance(0.75) {
			b.WriteString(n.pick(cu.onsets))
		}
		b.WriteString(n.pick(cu.nuclei))
		closed = false
		if k == syl-1 || n.rng.Chance(0.35) {
			if c := n.pick(cu.codas); c != "" {
				b.WriteString(c)
				closed = true
			}
		}
	}
	return capitalize(b.String())
}

// unique returns gen's first result not used yet, adding a numeral after many tries.
func (n *namer) unique(gen func() string) string {
	var s string
	for range 40 {
		s = gen()
		if len(s) >= 3 && len(s) <= 14 && !n.used[s] {
			n.used[s] = true
			return s
		}
	}
	for k := 2; ; k++ {
		t := s + " " + roman(k)
		if !n.used[t] {
			n.used[t] = true
			return t
		}
	}
}

// settlement names a settlement of culture c.
func (n *namer) settlement(c int) string {
	return n.unique(func() string {
		r := n.root(c)
		if suf := n.pick(cultures[c].suffixes); suf != "" && len(r) <= 7 {
			r = strings.TrimRight(r, "aeiouy") + suf
			if len(r) < 3 {
				r += suf
			}
		}
		return capitalize(r)
	})
}

// kingdom names a kingdom of culture c, returning its formal and short names.
func (n *namer) kingdom(c int) (formal, short string) {
	short = n.unique(func() string { return n.root(c) })
	form := n.pick(cultures[c].forms)
	return strings.ReplaceAll(form, "%s", short), short
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func roman(k int) string {
	vals := []int{10, 9, 5, 4, 1}
	syms := []string{"X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for k >= v {
			b.WriteString(syms[i])
			k -= v
		}
	}
	return b.String()
}
