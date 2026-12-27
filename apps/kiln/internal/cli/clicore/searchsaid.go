package clicore

import (
	_ "embed"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// searchSaidText is how people who do not know kiln's words ask for each command and generator: a line for each with its name, English phrases and Chinese phrases, separated by tabs, the phrases by commas. Only search reads it; no help shows it. Give a new command or generator its line, with words its summary lacks and that set it apart from its neighbours.
//
//go:embed searchsaid.tsv
var searchSaidText string

// said is a line of searchSaidText.
type said struct {
	english [][]string // the stems of each phrase, without stop words
	chinese []string
}

// searchSaid is searchSaidText by name.
var searchSaid = sync.OnceValue(func() map[string]said {
	all := map[string]said{}
	for line := range strings.Lines(searchSaidText) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) != 3 {
			panic("clicore: searchsaid.tsv: want a name, English and Chinese, got " + line)
		}
		var s said
		for p := range strings.SplitSeq(f[1], ",") {
			if stems := tellingStems(replacePhrases(helpWords(p), true)); len(stems) > 0 {
				s.english = append(s.english, stems)
			}
		}
		for p := range strings.SplitSeq(f[2], ",") {
			if p = hanOnly(p); p != "" {
				s.chinese = append(s.chinese, p)
			}
		}
		all[f[0]] = s
	}
	return all
})

// SaidNames returns the names searchsaid.tsv has a line for.
func SaidNames() []string {
	return slices.Sorted(maps.Keys(searchSaid()))
}

// tellingStems returns the stems of the words that say something, each once.
func tellingStems(words []string) []string {
	var stems []string
	for _, w := range words {
		if s := helpStem(w); !helpStopWords[w] && !slices.Contains(stems, s) {
			stems = append(stems, s)
		}
	}
	return stems
}

// hanOnly returns the Chinese characters of s.
func hanOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Han, r) {
			return r
		}
		return -1
	}, s)
}

// saidPairs are the pairs of characters of every Chinese phrase of searchSaid.
var saidPairs = sync.OnceValue(func() map[string]bool {
	pairs := map[string]bool{}
	for _, s := range searchSaid() {
		for _, p := range s.chinese {
			for _, b := range bigrams(p) {
				pairs[b] = true
			}
		}
	}
	return pairs
})

// saysChinese reports whether query has a pair of characters of a Chinese phrase of searchSaid.
func saysChinese(query string) bool {
	return slices.ContainsFunc(bigrams(hanOnly(query)), func(b string) bool { return saidPairs()[b] })
}

// bigrams returns every two characters in a row of s, each once, and s itself when it is one character.
func bigrams(s string) []string {
	r := []rune(s)
	if len(r) == 1 {
		return []string{s}
	}
	var out []string
	for i := range max(len(r)-1, 0) {
		if b := string(r[i : i+2]); !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out
}

// Weights of the phrases of searchsaid.tsv.
const (
	saidWord    = 0.8 // the share of its IDF a word of the query counts that a phrase of the topic holds
	saidPhrase  = 0.8 // the share of the IDF of its words a phrase counts the query holds all of
	saidChinese = 1.0 // the same for a phrase in Chinese, by the IDF of its pairs of characters
	saidPair    = 1.5 // the share of its IDF a pair of Chinese characters counts
)

// SaidIndex scores names by their lines in searchsaid.tsv.
type SaidIndex struct {
	said  []said
	words []map[string]bool // the stems of the English phrases of each name
	pairs []map[string]bool // the pairs of characters of its Chinese ones
	df    map[string]int    // how many names hold a stem or a pair
}

// NewSaidIndex reads the phrases of names, such as "bevel" or "gen mesh barrel".
func NewSaidIndex(names []string) *SaidIndex {
	x := &SaidIndex{df: map[string]int{}}
	for _, name := range names {
		s := searchSaid()[name]
		words, pairs := map[string]bool{}, map[string]bool{}
		for _, p := range s.english {
			for _, w := range p {
				words[w] = true
			}
		}
		for _, p := range s.chinese {
			for _, b := range bigrams(p) {
				pairs[b] = true
			}
		}
		for w := range words {
			x.df[w]++
		}
		for b := range pairs {
			x.df[b]++
		}
		x.said, x.words, x.pairs = append(x.said, s), append(x.words, words), append(x.pairs, pairs)
	}
	return x
}

// idf weighs a stem or a pair of characters by how few names hold it.
func (x *SaidIndex) idf(s string) float64 {
	n, f := float64(len(x.said)), float64(x.df[s])
	return math.Log(1 + (n-f+0.5)/(f+0.5))
}

// Holds reports whether a phrase of any of the names holds part, the stem of an English word, a pair of Chinese characters or a phrase of one.
func (x *SaidIndex) Holds(part string) bool { return x.df[part] > 0 }

// HoldsAt is Holds for the name at i alone, with word a word or a pair of Chinese characters as a query has it.
func (x *SaidIndex) HoldsAt(i int, word string) bool {
	return x.words[i][helpStem(word)] || x.pairs[i][word]
}

// weigh returns the sum of the IDF of parts.
func (x *SaidIndex) weigh(parts []string) float64 {
	sum := 0.0
	for _, p := range parts {
		sum += x.idf(p)
	}
	return sum
}

// Named reports whether a phrase of the name at i is the word alone, which makes it another word for the name, as house is for gen mesh cabin.
func (x *SaidIndex) Named(i int, word string) bool {
	s := helpStem(word)
	return slices.ContainsFunc(x.said[i].english, func(p []string) bool { return len(p) == 1 && p[0] == s })
}

// Scorer returns how well query matches the phrases of the name at an index, 0 when it holds none of their words: what its words and pairs of Chinese characters count, and once more for the weightiest phrase in each language it holds whole.
func (x *SaidIndex) Scorer(query string) func(i int) float64 {
	stems := tellingStems(ReadSearchQuery(query).Words)
	han := hanOnly(query)
	pairs := bigrams(han)
	return func(i int) float64 {
		words, chinese := 0.0, 0.0
		for _, s := range stems {
			if x.words[i][s] {
				words += saidWord * x.idf(s)
			}
		}
		for _, b := range pairs {
			if x.pairs[i][b] {
				chinese += saidPair * x.idf(b)
			}
		}
		english, whole := 0.0, 0.0
		for _, p := range x.said[i].english {
			if !slices.ContainsFunc(p, func(w string) bool { return !slices.Contains(stems, w) }) {
				english = max(english, x.weigh(p))
			}
		}
		for _, p := range x.said[i].chinese {
			if strings.Contains(han, p) {
				whole = max(whole, x.weigh(bigrams(p)))
			}
		}
		return words + saidPhrase*english + chinese + saidChinese*whole
	}
}
