package clicore

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// searchFillers are the words of a sentence that name no task, besides helpStopWords: search says nothing about one that matched nothing.
var searchFillers = map[string]bool{}

// searchHanFillers are the Chinese words of a sentence that name no task, longest first: they end a run of characters that matched nothing and are never reported.
var searchHanFillers []string

// Chinese characters that name no task by themselves but are part of words that do, such as 把 of 把手.
const (
	searchHanAlone = "一二三四五六七八九十百千万两几半多少个只条张件些点次遍座辆台根把给让使将被叫请帮替我你他她它们这那哪有是在和与或跟同也都就还又再很太更最才刚来去上下里外中内到从向往对为用以能会可要想得地着过不没做成好带打放弄变换改" // a run of nothing else is not reported
	searchHanEdges = "和到把给让请帮我你他她它这那是在很太也就被想"                                                                                      // they are cut from the ends of a run when two characters or more remain
)

func init() {
	for _, w := range strings.Fields("he she him her his hers they them their theirs me mine ours yours who whom whose what which when where why while there here then than if but nor not no yes also just only even still again too very much many more most less least such own same other another both either neither " +
		"am been being has have had having does did done may might must shall cannot let lets like looks look seem seems really quite rather bit little lot lots thing things something anything everything someone way about up down out off over under between through during before because until " +
		"don doesn didn isn aren wasn won ll ve re im id ok hello hi thanks") {
		searchFillers[w] = true
	}
	searchHanFillers = strings.Fields("的 了 吗 呢 吧 啊 呀 嘛 么 什么 怎么 怎样 为什么 自己 我们 你们 他们 它们 时候 以后 之后 然后 以前 之前 因为 所以 但是 如果 还是 或者 而且 " +
		"不要 不会 不能 不是 不用 没有 会不会 能不能 可不可以 是不是 可以 能够 应该 需要 想要 希望 帮我 帮忙 请问 老是 总是 一直 已经 正在 慢慢 很快 有点 太厉害 非常 特别 比较好 方便 反过来 换成 改成 变成 做成 弄成 切成 当成 " +
		"这个 这些 这种 这样 这根 这把 这张 这只 这条 这段 那个 那些 那种 那样 那根 那把 那张 那只 那条 那段 " +
		"一个 一些 一种 一样 一点 一下 一次 一起 一边 一层 一张 一把 一只 一条 一片 一座 一辆 一台 一根 一块 一套 一组 一段 一整段 一整个 一堆 一排 一圈 一半")
	slices.SortStableFunc(searchHanFillers, func(a, b string) int { return len(b) - len(a) })
}

// tellingWord reports whether the word w of a query should match something: it is no filler, no single letter, and no number or size such as 5000 or 1k.
func tellingWord(w string) bool {
	r := []rune(w)
	return len(r) > 1 && !unicode.IsDigit(r[0]) && !helpStopWords[w] && !helpPrepositions[w] && !searchFillers[w] && !helpGenerateWords[helpStem(w)] && helpFamilyWords[w] == ""
}

// UnmatchedWords returns what of query matched nothing, in its order: the words for which matched, given the words of the query and an index into them, is false, and the longest runs of Chinese characters that neither a term of searchChinese whose English matched nor a pair of characters known reports covers. kiln help -search and kiln gen -search give it what their own rankings match.
func UnmatchedWords(query string, matched func(words []string, i int) bool, known func(pair string) bool) []string {
	pieces := readPieces(query)
	var words []string
	starts := make([]int, len(pieces)) // the first word of each piece
	for i, p := range pieces {
		starts[i] = len(words)
		words = append(words, replacePhrases(helpWords(p.english), true)...)
	}
	end := func(i int) int {
		if i+1 < len(pieces) {
			return starts[i+1]
		}
		return len(words)
	}
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for i := 0; i < len(pieces); {
		if !pieces[i].han {
			for w := starts[i]; w < end(i); w++ {
				if tellingWord(words[w]) && !matched(words, w) {
					add(words[w])
				}
			}
			i++
			continue
		}
		// A run of Chinese pieces, and what covers each of its characters.
		var run []rune
		var cover []hanCover
		for ; i < len(pieces) && pieces[i].han; i++ {
			telling, ok := false, false
			for w := starts[i]; w < end(i); w++ {
				if tellingWord(words[w]) {
					telling, ok = true, ok || matched(words, w)
				}
			}
			c := hanOpen
			text := []rune(pieces[i].text)
			// A term such as 制作, make a, says nothing to match.
			if pieces[i].english != "" && (ok || !telling) {
				c = hanTerm
				if len(text) == 1 {
					c = hanLetter
				}
			}
			for range text {
				cover = append(cover, c)
			}
			run = append(run, text...)
		}
		for _, s := range uncoveredRuns(run, cover, known) {
			add(s)
		}
	}
	return out
}

// hanCover is what search read a Chinese character of a query as part of.
type hanCover int

const (
	hanOpen   hanCover = iota // nothing
	hanPair                   // a pair of characters of a phrase of searchsaid.tsv
	hanFiller                 // a word of searchHanFillers
	hanLetter                 // a term of searchChinese of this character alone
	hanTerm                   // a longer term
)

// uncoveredRuns returns the longest runs of characters of run that nothing covers, neither the terms in cover nor the pairs known reports, without the words around them that say nothing. A lone character takes in the term of one character beside it, as 水 read as water is half of another word in 水手, and is left out as the end of a longer word beside a pair, as 室 in 会议室.
func uncoveredRuns(run []rune, cover []hanCover, known func(pair string) bool) []string {
	for i := range run {
		if cover[i] == hanOpen && known(string(run[i])) {
			cover[i] = hanPair
		}
		if i > 0 && known(string(run[i-1:i+1])) {
			for j := i - 1; j <= i; j++ {
				if cover[j] == hanOpen || cover[j] == hanLetter {
					cover[j] = hanPair
				}
			}
		}
	}
	for i := 0; i < len(run); i++ {
		for _, f := range searchHanFillers {
			if n := len([]rune(f)); i+n <= len(run) && string(run[i:i+n]) == f && !slices.ContainsFunc(cover[i:i+n], func(c hanCover) bool { return c != hanOpen }) {
				for j := range n {
					cover[i+j] = hanFiller
				}
				break
			}
		}
	}
	at := func(i int) hanCover {
		if i < 0 || i >= len(run) {
			return hanFiller
		}
		return cover[i]
	}
	var out []string
	for i := 0; i < len(run); {
		if cover[i] != hanOpen {
			i++
			continue
		}
		from := i
		for at(i) == hanOpen {
			i++
		}
		to := i
		if !strings.ContainsFunc(string(run[from:to]), func(r rune) bool { return !strings.ContainsRune(searchHanAlone, r) }) {
			continue
		}
		for to-from > 2 && strings.ContainsRune(searchHanEdges, run[from]) {
			from++
		}
		for to-from > 2 && strings.ContainsRune(searchHanEdges, run[to-1]) {
			to--
		}
		if to-from == 1 {
			switch {
			case at(from-1) == hanLetter:
				from--
			case at(to) == hanLetter:
				to++
			case at(from-1) == hanPair || at(to) == hanPair:
				continue
			}
		}
		out = append(out, string(run[from:to]))
	}
	return out
}

// unmatchedNote says that the matches are only for the rest of the query, "" when everything matched.
func unmatchedNote(unmatched []string) string {
	if len(unmatched) == 0 {
		return ""
	}
	quoted := make([]string, len(unmatched))
	for i, w := range unmatched {
		quoted[i] = fmt.Sprintf("%q", w)
	}
	it := "it"
	if len(unmatched) > 1 {
		it = "each"
	}
	return fmt.Sprintf("Nothing matches %s, so these fit only the rest of the query; try another word for %s.", strings.Join(quoted, ", "), it)
}

// Unmatched returns what of query matched none of the topics. A word that is only inside a name, such as rug in corrugated, matched none.
func (x *HelpIndex) Unmatched(query string) []string {
	return UnmatchedWords(query, func(words []string, i int) bool {
		s := helpStem(words[i])
		if slices.ContainsFunc(append([]string{s}, helpSynonyms[s]...), x.holds) || x.said.Holds(s) {
			return true
		}
		for _, t := range helpTasks {
			if slices.ContainsFunc(helpWords(t.words), func(w string) bool { return helpStem(w) == s }) && slices.Contains(HelpTaskNames(words), t.name) {
				return true
			}
		}
		// Two words in a row are the name written as one, such as fishing boat.
		return slices.ContainsFunc(x.docs, func(d helpDoc) bool {
			return i > 0 && d.stem == helpStem(words[i-1]+words[i]) || i+1 < len(words) && d.stem == helpStem(words[i]+words[i+1])
		})
	}, x.said.Holds)
}

// holds reports whether the summary, a flag or the start or end of the name of a topic is the stem s.
func (x *HelpIndex) holds(s string) bool {
	return x.df[s] > 0 || slices.ContainsFunc(x.docs, func(d helpDoc) bool {
		return d.flags[s] || len(s) >= 3 && (strings.HasPrefix(d.name, s) || strings.HasSuffix(d.name, s) || strings.HasSuffix(d.stem, s))
	})
}
