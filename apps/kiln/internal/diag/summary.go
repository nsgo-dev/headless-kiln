package diag

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// FullFlag is the flag every kiln command takes that turns Write's summary into one line per finding.
const FullFlag = "-full"

const (
	// maxPlaces is how many places after the first Write lists of one kind of finding before it counts the rest.
	maxPlaces = 8
	// placeSlack is how many places past maxPlaces are listed all the same, since a line that counts them says less than they do.
	placeSlack = 2
	// sameKind is the share of its words a finding has in common with one of its code to be another place of it rather than a finding of its own.
	sameKind = 0.6
	// maxKinds is how many kinds of one code a finding is compared with, the latest first, so a long list of unlike findings stays quick to write.
	maxKinds = 6
	// fewErrors is how many errors of one kind are each written in full: every one has to be fixed, and a few cost less to read than to piece together.
	fewErrors = 4
	// noteCodes is how many codes the line that counts the notes names.
	noteCodes = 6
)

// IsNote reports whether d asks for nothing: an info, or a warning whose fix is nothing. Write counts the notes and leaves them out.
func IsNote(d Diagnostic) bool {
	return d.Severity == Info || d.Severity == Warning && strings.HasPrefix(strings.ToLower(d.Fix), "nothing")
}

// Write writes ds to w as every kiln command prints its findings: errors first, then warnings, then one line that counts the notes (IsNote) by code. Findings of one code whose text differs only in names and numbers are one kind: the first is written in full, as String gives it, and the others follow as short lines of their position and what differs, up to maxPlaces of them and a count of the rest. With full it writes every finding as String gives it, notes included, errors first.
func Write(w io.Writer, ds []Diagnostic, full bool) {
	if full {
		sorted := slices.Clone(ds)
		slices.SortStableFunc(sorted, func(a, b Diagnostic) int { return severityRank(a.Severity) - severityRank(b.Severity) })
		for _, d := range sorted {
			fmt.Fprintln(w, d.String())
		}
		return
	}
	var shown, notes []Diagnostic
	for _, d := range ds {
		if IsNote(d) {
			notes = append(notes, d)
		} else {
			shown = append(shown, d)
		}
	}
	for _, k := range kindsOf(shown) {
		k.write(w)
	}
	writeNoteCount(w, notes)
}

// writeNoteCount writes the line that says how many notes there are of which codes, and the flag that shows them; nothing when there are none.
func writeNoteCount(w io.Writer, notes []Diagnostic) {
	if len(notes) == 0 {
		return
	}
	var codes []string
	count := map[string]int{}
	for _, d := range notes {
		if count[d.Code] == 0 {
			codes = append(codes, d.Code)
		}
		count[d.Code]++
	}
	slices.SortStableFunc(codes, func(a, b string) int { return count[b] - count[a] })
	parts := make([]string, 0, noteCodes)
	for _, c := range codes[:min(len(codes), noteCodes)] {
		if count[c] > 1 {
			c = strconv.Itoa(count[c]) + " " + c
		}
		parts = append(parts, c)
	}
	if n := len(codes) - len(parts); n > 0 {
		parts = append(parts, fmt.Sprintf("%d more codes", n))
	}
	noun := "notes"
	if len(notes) == 1 {
		noun = "note"
	}
	fmt.Fprintf(w, "%d %s not shown: %s (%s shows them)\n", len(notes), noun, strings.Join(parts, ", "), FullFlag)
}

// kind is the findings of one severity and code whose text differs only in names and numbers.
type kind struct {
	findings []Diagnostic
	// words is the first finding's text split into words.
	words []string
	// match holds, for every finding, the index in its own words of each of words, or -1 for one it does not have.
	match [][]int
	own   [][]string
}

// kindsOf groups ds, errors before warnings, each kind where its first finding is.
func kindsOf(ds []Diagnostic) []*kind {
	var out []*kind
	byCode := map[[2]string][]*kind{}
	for _, d := range ds {
		key := [2]string{d.Severity, d.Code}
		words := splitWords(d.text())
		added := false
		kinds := byCode[key]
		for i := len(kinds) - 1; i >= max(0, len(kinds)-maxKinds) && !added; i-- {
			added = kinds[i].add(d, words)
		}
		if added {
			continue
		}
		k := &kind{words: words}
		k.add(d, words)
		byCode[key] = append(kinds, k)
		out = append(out, k)
	}
	slices.SortStableFunc(out, func(a, b *kind) int {
		return severityRank(a.findings[0].Severity) - severityRank(b.findings[0].Severity)
	})
	return out
}

// splitWords splits text at its spaces, a list such as [1, 0, 0] staying one word.
func splitWords(text string) []string {
	var out []string
	open := 0
	for _, w := range strings.Fields(text) {
		if open > 0 {
			out[len(out)-1] += " " + w
		} else {
			out = append(out, w)
		}
		open = max(0, open+strings.Count(w, "[")-strings.Count(w, "]"))
	}
	return out
}

// add adds d, whose text is words, to k when enough of its words are k's, and reports whether it did.
func (k *kind) add(d Diagnostic, words []string) bool {
	match := matchWords(k.words, words)
	same := 0
	for _, m := range match {
		if m >= 0 {
			same++
		}
	}
	if float64(same) < sameKind*float64(max(len(k.words), len(words))) {
		return false
	}
	k.findings = append(k.findings, d)
	k.match = append(k.match, match)
	k.own = append(k.own, words)
	return true
}

// write writes k: its first finding in full, then where the others are and what differs there.
func (k *kind) write(w io.Writer) {
	if k.findings[0].Severity == Error && len(k.findings) <= fewErrors {
		for _, d := range k.findings {
			fmt.Fprintln(w, d.String())
		}
		return
	}
	fmt.Fprintln(w, k.findings[0].String())
	rest := len(k.findings) - 1
	if rest == 0 {
		return
	}
	fmt.Fprintf(w, "  %d more like it:\n", rest)
	places := k.places()
	shown := places
	if len(places) > maxPlaces+placeSlack {
		shown = places[:maxPlaces]
	}
	listed := 0
	for _, p := range shown {
		fmt.Fprintf(w, "    %s\n", p.line)
		listed += p.count
	}
	if n := rest - listed; n > 0 {
		fmt.Fprintf(w, "    and %d more (%s lists them)\n", n, FullFlag)
	}
}

// place is a line of a kind's list and how many findings read the same there.
type place struct {
	line  string
	count int
}

// places returns a line for each finding of k after the first, those that read the same as one.
func (k *kind) places() []place {
	// common marks the words every finding has; the others are what differs.
	common := make([]bool, len(k.words))
	for i := range common {
		common[i] = !slices.ContainsFunc(k.match, func(m []int) bool { return m[i] < 0 })
	}
	var out []place
	at := map[string]int{}
	for i := 1; i < len(k.findings); i++ {
		line := k.differing(i, common)
		if pos := k.position(i); pos != "" {
			line = strings.TrimSpace(pos + " " + line)
		}
		if line == "" {
			line = "the same again"
		}
		if j, ok := at[line]; ok {
			out[j].count++
			continue
		}
		at[line] = len(out)
		out = append(out, place{line, 1})
	}
	for i := range out {
		if out[i].count > 1 {
			out[i].line += fmt.Sprintf(" (%d times)", out[i].count)
		}
	}
	return out
}

// position returns where finding i of k is: line:column, after the file when it is not the first finding's.
func (k *kind) position(i int) string {
	d := k.findings[i]
	var parts []string
	if d.File != k.findings[0].File {
		parts = append(parts, d.File)
	}
	if d.Line > 0 {
		parts = append(parts, strconv.Itoa(d.Line))
		if d.Column > 0 {
			parts = append(parts, strconv.Itoa(d.Column))
		}
	}
	return strings.Join(parts, ":")
}

// differing returns the words of finding i of k between those every finding has, a bare number with the words around it that say what it is, and those of the fix after "fix:". Once one of the names a message quotes differs, all of them are given, since a pair of parts is not told by one of the two.
func (k *kind) differing(i int, common []bool) string {
	words, match := k.own[i], k.match[i]
	shared := make([]bool, len(words))
	for j, m := range match {
		if common[j] {
			shared[m] = true
		}
	}
	fixAt := slices.Index(words, "fix:")
	message := words
	if fixAt >= 0 {
		message = words[:fixAt]
	}
	named := false
	for j, w := range message {
		named = named || isQuoted(w) && !shared[j]
	}
	if named {
		for j, w := range message {
			shared[j] = shared[j] && !isQuoted(w)
		}
	}
	var out, fix []string
	for a := 0; a < len(words); {
		if shared[a] {
			a++
			continue
		}
		b := a
		for b < len(words) && !shared[b] && (b == a || b != fixAt) {
			b++
		}
		run := strings.Join(words[a:b], " ")
		if isNumber(run) {
			run = numberContext(words, a, b, run)
		}
		run = dropUnmatched(strings.TrimRight(run, ",;:."))
		switch {
		case run == "" || small[run]:
		case fixAt >= 0 && a > fixAt:
			if !slices.Contains(out, run) && !slices.Contains(fix, run) {
				fix = append(fix, run)
			}
		case isQuoted(run) || !slices.Contains(out, run):
			out = append(out, run)
		}
		a = b
	}
	line := strings.Join(out, ", ")
	if len(fix) > 0 {
		line = strings.TrimPrefix(line+"; fix: ", "; ") + strings.Join(fix, ", ")
	}
	return line
}

// numberContext returns run, the number words[a:b], with the words beside it that say what it is: the one before, as in resolution 48 or voxels of 0.009, its unit, and without a word before it the one after, as in 0.3 mm thick or 3 octaves.
func numberContext(words []string, a, b int, run string) string {
	before := ""
	if a > 0 && isLabel(words[a-1]) {
		if !small[words[a-1]] {
			before = words[a-1] + " "
		} else if a > 1 && isLabel(words[a-2]) && !small[words[a-2]] {
			before = words[a-2] + " " + words[a-1] + " "
		}
	}
	bare := func(i int) string {
		if i >= len(words) {
			return ""
		}
		return strings.TrimRight(words[i], ",;.)")
	}
	if strings.ContainsAny(run[len(run)-1:], ",;)") {
		return before + run
	}
	next, open := b, true
	if unit := bare(b); len(unit) <= 3 && isWord(unit) && !small[unit] {
		run += " " + unit
		// A unit that closes its clause has nothing to say about what comes after.
		next, open = b+1, unit == words[b]
	}
	if after := bare(next); before == "" && open && isWord(after) && !small[after] {
		run += " " + after
	}
	return before + run
}

// dropUnmatched returns s without the parentheses that have no partner in it.
func dropUnmatched(s string) string {
	drop := map[int]bool{}
	var open []int
	for i := range len(s) {
		switch s[i] {
		case '(':
			open = append(open, i)
		case ')':
			if len(open) == 0 {
				drop[i] = true
			} else {
				open = open[:len(open)-1]
			}
		}
	}
	for _, i := range open {
		drop[i] = true
	}
	var b strings.Builder
	for i := range len(s) {
		if !drop[i] {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// small are the words that say nothing about the number beside them.
var small = map[string]bool{"a": true, "an": true, "and": true, "at": true, "below": true, "between": true, "but": true, "by": true, "from": true, "in": true, "is": true, "it": true, "of": true, "on": true, "or": true, "over": true, "so": true, "than": true, "the": true, "to": true, "under": true, "with": true}

// isNumber reports whether s holds digits and no letters.
func isNumber(s string) bool {
	return strings.ContainsAny(s, "0123456789") && !strings.ContainsFunc(s, unicode.IsLetter)
}

// isQuoted reports whether s starts with a quoted name.
func isQuoted(s string) bool { return strings.HasPrefix(strings.TrimLeft(s, "("), `"`) }

// isLabel reports whether s is letters and hyphens, as near-gap is.
func isLabel(s string) bool { return isWord(strings.ReplaceAll(s, "-", "")) }

// isWord reports whether s is only letters.
func isWord(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
}

// matchWords returns, for each word of a, the index of the same word of b in their longest common subsequence, or -1.
func matchWords(a, b []string) []int {
	match := make([]int, len(a))
	if slices.Equal(a, b) {
		for i := range match {
			match[i] = i
		}
		return match
	}
	n := len(b) + 1
	length := make([]int, (len(a)+1)*n)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				length[i*n+j] = length[(i+1)*n+j+1] + 1
			} else {
				length[i*n+j] = max(length[(i+1)*n+j], length[i*n+j+1])
			}
		}
	}
	for i := range match {
		match[i] = -1
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] == b[j]:
			match[i] = j
			i++
			j++
		case length[(i+1)*n+j] >= length[i*n+j+1]:
			i++
		default:
			j++
		}
	}
	return match
}
