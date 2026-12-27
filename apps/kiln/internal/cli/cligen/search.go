package cligen

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Match is a generator Search found, with its score: higher matches the query better.
type Match struct {
	Generator
	Score int
}

// searchLimit is how many matches Search returns at most.
const searchLimit = 20

// maxSuggestions is how many names an unknown one is answered with at most.
const maxSuggestions = 3

// OfKind returns the names of the generators of exactly kind, such as gen mesh barrel, one of each family that has it.
func OfKind(kind string) []string {
	var names []string
	for _, family := range Families {
		if g := Lookup(family, strings.ToLower(kind)); g != nil {
			names = append(names, g.Name())
		}
	}
	return names
}

// Near returns the names name is a small typo of, closest first and at most three: those of commands, then the generators of family, or of every family when it is "", by their kind or their old command name. Names as close as each other go by how many letters they start with in common.
func Near(name, family string, commands []string) []string {
	type near struct {
		name          string
		edits, common int
	}
	var found []near
	add := func(label string, spellings ...string) {
		best := near{name: label, edits: -1}
		for _, s := range spellings {
			if edits, ok := formspec.Typo(name, s); ok && (best.edits < 0 || edits < best.edits) {
				best.edits, best.common = edits, commonPrefix(name, s)
			}
		}
		if best.edits >= 0 {
			found = append(found, best)
		}
	}
	for _, c := range commands {
		add(c, c)
	}
	for _, g := range Catalog {
		if family == "" || g.Family == family {
			add(g.Name(), g.Kind, g.OldName())
		}
	}
	slices.SortStableFunc(found, func(a, b near) int {
		return cmp.Or(cmp.Compare(a.edits, b.edits), cmp.Compare(b.common, a.common))
	})
	var names []string
	for _, f := range found[:min(len(found), maxSuggestions)] {
		names = append(names, f.name)
	}
	return names
}

// commonPrefix returns how many bytes a and b start with in common, ignoring case.
func commonPrefix(a, b string) int {
	a, b = strings.ToLower(a), strings.ToLower(b)
	n := 0
	for n < min(len(a), len(b)) && a[n] == b[n] {
		n++
	}
	return n
}

// stopWords carry no meaning in a query.
var stopWords = map[string]bool{"a": true, "an": true, "and": true, "for": true, "in": true, "of": true, "on": true, "or": true, "the": true, "to": true, "with": true, "make": true, "create": true, "generate": true, "some": true, "my": true}

// familyWords name a family in a query, such as "a wooden barrel mesh", "a dungeon kit" or "rusty metal texture": they favour that family's generators without having to match a kind.
var familyWords = map[string]string{
	"mesh": Mesh, "meshes": Mesh, "model": Mesh, "models": Mesh, "glb": Mesh, "prop": Mesh, "props": Mesh, "3d": Mesh,
	"kit": Kit, "kits": Kit,
	"tex": Tex, "texture": Tex, "textures": Tex, "material": Tex, "materials": Tex, "pbr": Tex,
}

// words splits s into lower-case words of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// stem drops a plural ending, so barrels matches barrel and boxes box.
func stem(w string) string {
	switch {
	case len(w) > 4 && strings.HasSuffix(w, "ies"):
		return w[:len(w)-3] + "y"
	case len(w) > 4 && (strings.HasSuffix(w, "xes") || strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes") || strings.HasSuffix(w, "sses")):
		return w[:len(w)-2]
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		return w[:len(w)-1]
	}
	return w
}

// all returns what Search ranks, and saidIndex the everyday phrases of each.
func all() []Generator { return slices.Concat(Catalog, Makers) }

var saidIndex = sync.OnceValue(func() *clicore.SaidIndex {
	var names []string
	for _, g := range all() {
		names = append(names, g.Name())
	}
	return clicore.NewSaidIndex(names)
})

// saidScale is what a point of clicore's phrase score counts in Search's, so that two or three of a kind's everyday words outweigh a word its kind starts with, and none its kind itself.
const saidScale = 5

// Search ranks the generators of family, or of every family and Makers when it is "", by how well their kind and summary match query, best first, and returns at most 20 that match at all. A word that is the kind, or two words in a row that are it together, scores most, one that searchsaid.tsv has as another word for the kind next, such as house for cabin, then one the kind starts or ends with, such as house in doghouse, a whole word of the summary next, and a word found only inside the kind or a summary word, or holding the kind, least; a match of every word scores more, and so does a command clicore's helpTasks names for the query, and the everyday phrases of clicore's searchsaid.tsv it holds. The query is read by clicore.ReadSearchQuery, so Chinese terms count as their English. Ties go to the shorter kind, then to catalog order, so the ranking is the same on every run.
func Search(query, family string) []Match {
	var terms, families []string
	favour := ""
	read := clicore.ReadSearchQuery(query).Words
	pairs := map[string]bool{}
	for i, w := range read {
		if i > 0 {
			pairs[stem(read[i-1]+w)] = true
		}
		if f, ok := familyWords[w]; ok {
			favour = f
			families = append(families, stem(w))
			continue
		}
		if !stopWords[w] {
			terms = append(terms, stem(w))
		}
	}
	if len(terms) == 0 {
		// A query of nothing but such words, such as prop or texture, is about them.
		terms = families
	}
	tasks := clicore.HelpTaskNames(read)
	merged := mergedNames(read)
	var matches []Match
	said := saidIndex().Scorer(query)
	for i, g := range all() {
		if family != "" && g.Family != family {
			continue
		}
		score := scoreGenerator(g, terms, func(t string) bool { return saidIndex().Named(i, t) })
		if pairs[stem(g.Kind)] {
			score += 100
		}
		if slices.Contains(tasks, g.Name()) {
			score += 60
		}
		if slices.Contains(merged, g.Name()) {
			score += 40
		}
		score += int(saidScale * said(i))
		if score == 0 {
			continue
		}
		if g.Family == favour {
			score += 3
		}
		matches = append(matches, Match{Generator: g, Score: score})
	}
	slices.SortStableFunc(matches, func(a, b Match) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(len(a.Kind), len(b.Kind)))
	})
	return matches[:min(len(matches), searchLimit)]
}

// insideScore is what a term scores that is only inside a kind, or holds it, and what one adds that only starts a word of a summary: too little to say it was understood.
const insideScore = 4

// Unmatched returns what of query matched none of the generators Search ranks for family: its words, and for Chinese the longest runs of characters. A word that is only inside a kind, such as rug in corrugated, or only starts a longer word of a summary counts as matching none.
func Unmatched(query, family string) []string {
	gens := all()
	ranked := func(match func(i int) bool) bool {
		for i, g := range gens {
			if (family == "" || g.Family == family) && match(i) {
				return true
			}
		}
		return false
	}
	return clicore.UnmatchedWords(query, func(words []string, i int) bool {
		t := stem(words[i])
		named := []string{}
		for _, w := range [][]string{words[max(i-1, 0) : i+1], words[i:min(i+2, len(words))]} {
			named = append(named, append(clicore.HelpTaskNames(w), mergedNames(w)...)...)
		}
		return ranked(func(j int) bool {
			g := gens[j]
			return scoreGenerator(g, []string{t}, func(t string) bool { return saidIndex().Named(j, t) }) > insideScore || saidIndex().HoldsAt(j, words[i]) || slices.Contains(named, g.Name()) ||
				i > 0 && stem(g.Kind) == stem(words[i-1]+words[i]) || i+1 < len(words) && stem(g.Kind) == stem(words[i]+words[i+1])
		})
	}, func(pair string) bool {
		return ranked(func(j int) bool { return saidIndex().HoldsAt(j, pair) })
	})
}

// mergedNames returns the generators that took over the removed kinds the words of a query name, one word or two in a row for each, such as gen mesh chest for treasurechest.
func mergedNames(words []string) []string {
	var names []string
	for i, w := range words {
		kinds := []string{w, stem(w)}
		if i > 0 {
			kinds = append(kinds, words[i-1]+w, words[i-1]+stem(w))
		}
		for _, kind := range kinds {
			for _, name := range []string{Mesh + kind, Tex + kind, kind} {
				if m, ok := clicore.MergedInto(name); ok && strings.HasPrefix(m.Into, clikit.GenCommand+" ") {
					names = append(names, m.Into)
				}
			}
		}
	}
	return names
}

// scoreGenerator scores g against the stemmed query terms, of which named reports those that are another word for the kind; 0 means no term matched.
func scoreGenerator(g Generator, terms []string, named func(string) bool) int {
	summary := map[string]bool{}
	for _, w := range words(g.Command.Summary) {
		summary[stem(w)] = true
	}
	score, matched := 0, 0
	for _, t := range terms {
		s := 0
		switch {
		case stem(g.Kind) == t:
			s = 100
		case named(t):
			// Another word for the kind, such as house for cabin, says more than one the kind only holds, such as doghouse.
			s = 50
		case len(t) >= 3 && (strings.HasPrefix(g.Kind, t) || strings.HasSuffix(g.Kind, t)):
			// A kind joins words, so a word it starts or ends with is one of them, such as barrel in barrelstack.
			s = 40
		case len(t) >= 3 && strings.Contains(g.Kind, t), len(g.Kind) >= 3 && strings.Contains(t, g.Kind):
			// Inside a word, or a word inside the term, is no whole word: rug in corrugated, car in carpet. It scores below a whole word of the summary.
			s = insideScore
		}
		if summary[t] {
			s += 10
		} else if len(t) >= 4 {
			for w := range summary {
				if strings.HasPrefix(w, t) {
					s += insideScore
					break
				}
			}
		}
		if s > 0 {
			matched++
		}
		score += s
	}
	if score > 0 && matched == len(terms) && len(terms) > 1 {
		score += 20
	}
	return score
}
