package authormorph

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Dialogue languages TextToVisemesLang reads.
const (
	LipLangEN = "en"
	LipLangJA = "ja"
	LipLangKO = "ko"
	LipLangZH = "zh"
)

// LipLangs lists the dialogue languages, English first as the default.
var LipLangs = []string{LipLangEN, LipLangJA, LipLangKO, LipLangZH}

var lipLangNames = map[string]string{LipLangJA: "Japanese", LipLangKO: "Korean", LipLangZH: "pinyin"}

// lipSyllablesPerWord converts a words-per-minute rate into the syllable rate of the syllable-timed languages: words per minute times the factor is syllables (morae in Japanese) per minute. The factors put the default 150 wpm at typical conversational rates, 7.5 morae a second in Japanese, 6 syllables in Korean and 5 in Mandarin, and any other rate scales all three as it scales English.
var lipSyllablesPerWord = map[string]float64{LipLangJA: 3, LipLangKO: 2.4, LipLangZH: 2}

// lipSyllable is the unit the syllable-timed languages are spoken in, a Japanese mora, a Hangul syllable block or a pinyin syllable, with its visemes; count is how many syllables long it is, more than one only for an English word read inside Korean.
type lipSyllable struct {
	visemes []Viseme
	count   int
}

// TextToVisemesLang converts dialogue in lang (one of LipLangs; empty means English) into timed visemes. English is timed by words as TextToVisemes does; Japanese, Korean and Mandarin are timed by syllables, every mora, Hangul block or pinyin syllable lasting the same time at the rate wpm converts to by lipSyllablesPerWord, so where the line puts its spaces does not change its timing. English uses TextToVisemes' spelling rules; Japanese reads kana and Hepburn romaji, Korean decomposes Hangul syllables into jamo, and Mandarin reads pinyin with or without tone numbers or marks. In the other languages a reading in braces replaces the Han characters before it (漢字{かんじ}, 你好{ni3 hao3}). The warnings name text that was not spoken: Japanese kanji or Korean hanja without a reading, and letters of other scripts. Hanzi without a reading is an error, since a pinyin line has nothing else to read.
func TextToVisemesLang(text, lang string, wpm float64) ([]VisemeCue, []string, error) {
	var read func(word string) ([]lipSyllable, []string, error)
	switch lang {
	case "", LipLangEN:
		cues, err := TextToVisemes(text, wpm)
		return cues, nil, err
	case LipLangJA:
		read = readJapaneseWord
	case LipLangKO:
		read = readKoreanWord
	case LipLangZH:
		read = readPinyinWord
	default:
		return nil, nil, fmt.Errorf("unknown dialogue language %q (want %s)", lang, strings.Join(LipLangs, ", "))
	}
	prepared := lipNormalizePunct(lipApplyRuby(text))
	if lang == LipLangZH {
		prepared = lipNormalizePinyin(prepared)
	}
	var (
		warnings []string
		readErr  error
	)
	cues, err := textToSyllableVisemes(prepared, wpm, lipSyllablesPerWord[lang], func(word string) []lipSyllable {
		syls, ws, err := read(word)
		for _, w := range ws {
			if !slices.Contains(warnings, w) {
				warnings = append(warnings, w)
			}
		}
		if err != nil && readErr == nil {
			readErr = err
		}
		return syls
	})
	if readErr != nil {
		return nil, warnings, readErr
	}
	if err != nil {
		return nil, warnings, err
	}
	if !slices.ContainsFunc(cues, func(c VisemeCue) bool { return c.Viseme != VisemeSIL }) {
		return nil, warnings, fmt.Errorf("%w as %s", errLipNoWords, lipLangNames[lang])
	}
	return cues, warnings, nil
}

// textToSyllableVisemes splits text into words and pauses as textToVisemes does and times the syllables readWord gives each word, each lasting 60 / (wpm * perWord) seconds shared evenly by its visemes. Words follow each other without a gap, so spaces between syllables change nothing but the word labels.
func textToSyllableVisemes(text string, wpm, perWord float64, readWord func(string) []lipSyllable) ([]VisemeCue, error) {
	tokens, scale, err := lipTokens(text, wpm)
	if err != nil {
		return nil, err
	}
	if wpm == 0 {
		wpm = DefaultLipSyncWPM
	}
	syllableDur := 60 / (wpm * perWord)
	cues := []VisemeCue{{Time: 0, Viseme: VisemeSIL}}
	t := 0.04 * min(scale, 1.5)
	for _, tok := range tokens {
		if tok.pause > 0 {
			if cues[len(cues)-1].Viseme != VisemeSIL {
				cues = append(cues, VisemeCue{Time: Round6(t), Viseme: VisemeSIL})
			}
			t += tok.pause
			continue
		}
		label := tok.word
		for _, syl := range readWord(tok.word) {
			if len(syl.visemes) == 0 {
				continue
			}
			perVis := syllableDur * float64(syl.count) / float64(len(syl.visemes))
			for _, v := range syl.visemes {
				cues = append(cues, VisemeCue{Time: Round6(t), Viseme: v, Word: label})
				label = ""
				t += perVis
			}
		}
	}
	endTime := t + 0.08*min(scale, 1.5)
	if cues[len(cues)-1].Viseme != VisemeSIL || endTime > cues[len(cues)-1].Time {
		cues = append(cues, VisemeCue{Time: Round6(endTime), Viseme: VisemeSIL})
	}
	return cues, nil
}

// lipTimelineLang is the timeline's record of lang: empty for English, the default.
func lipTimelineLang(lang string) string {
	if lang == LipLangEN {
		return ""
	}
	return lang
}

// lipApplyRuby replaces each reading in braces, and the run of Han characters right before it, with the reading.
func lipApplyRuby(text string) string {
	runes := []rune(text)
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		if runes[i] != '{' {
			out = append(out, runes[i])
			continue
		}
		end := slices.Index(runes[i+1:], '}')
		if end < 0 {
			out = append(out, runes[i])
			continue
		}
		for len(out) > 0 && unicode.Is(unicode.Han, out[len(out)-1]) {
			out = out[:len(out)-1]
		}
		out = append(out, runes[i+1:i+1+end]...)
		i += end + 1
	}
	return string(out)
}

// lipNormalizePunct turns full-width CJK punctuation into the ASCII marks the word splitter pauses at.
func lipNormalizePunct(text string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '。', '．', '｡':
			return '.'
		case '！':
			return '!'
		case '？':
			return '?'
		case '、', '，', '､':
			return ','
		case '；':
			return ';'
		case '：':
			return ':'
		}
		return r
	}, text)
}

// lipCJKClass sorts a rune into the scripts the readers tell apart.
func lipCJKClass(r rune) string {
	switch {
	case r >= 'a' && r <= 'z', r == '\'':
		return "latin"
	case unicode.Is(unicode.Han, r):
		return "han"
	case unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r), r == 'ー':
		return "kana"
	case r >= 0xAC00 && r <= 0xD7A3:
		return "hangul"
	case strings.ContainsRune(lipLatinMarks, r):
		return "latin"
	}
	return "other"
}

// lipRuns splits word into runs of runes of one lipCJKClass.
func lipRuns(word string) [][2]string {
	var runs [][2]string
	for _, r := range word {
		c := lipCJKClass(r)
		if n := len(runs); n > 0 && runs[n-1][0] == c {
			runs[n-1][1] += string(r)
			continue
		}
		runs = append(runs, [2]string{c, string(r)})
	}
	return runs
}

// lipLatinMarks are the accented vowels of Hepburn romaji and pinyin; lipMacrons spells each long romaji vowel out.
const lipLatinMarks = "āáǎàēéěèêīíǐìōóǒòôūúǔùûǖǘǚǜüâ"

var lipMacrons = strings.NewReplacer("ā", "aa", "â", "aa", "ī", "ii", "î", "ii", "ū", "uu", "û", "uu", "ē", "ee", "ê", "ee", "ō", "oo", "ô", "oo")

func lipUnspokenWarning(run, lang string) string {
	return fmt.Sprintf("%q is not %s text and is not spoken", run, lipLangNames[lang])
}

// ---- Japanese ----

// readJapaneseWord reads kana and Hepburn romaji into morae; kanji without a reading and other scripts are skipped with a warning.
func readJapaneseWord(word string) ([]lipSyllable, []string, error) {
	var (
		out      []lipSyllable
		warnings []string
	)
	for _, run := range lipRuns(word) {
		switch run[0] {
		case "kana":
			out = append(out, romajiMorae(kanaToRomaji(run[1]))...)
		case "latin":
			out = append(out, romajiMorae(lipMacrons.Replace(run[1]))...)
		case "han":
			warnings = append(warnings, fmt.Sprintf("kanji %q has no reading and is not spoken; give it one as %s{reading}", run[1], run[1]))
		default:
			warnings = append(warnings, lipUnspokenWarning(run[1], LipLangJA))
		}
	}
	return out, warnings, nil
}

// hiraganaRomaji is the Hepburn spelling of each hiragana; katakana are read through their hiragana.
var hiraganaRomaji = map[rune]string{
	'あ': "a", 'い': "i", 'う': "u", 'え': "e", 'お': "o",
	'か': "ka", 'き': "ki", 'く': "ku", 'け': "ke", 'こ': "ko",
	'が': "ga", 'ぎ': "gi", 'ぐ': "gu", 'げ': "ge", 'ご': "go",
	'さ': "sa", 'し': "shi", 'す': "su", 'せ': "se", 'そ': "so",
	'ざ': "za", 'じ': "ji", 'ず': "zu", 'ぜ': "ze", 'ぞ': "zo",
	'た': "ta", 'ち': "chi", 'つ': "tsu", 'て': "te", 'と': "to",
	'だ': "da", 'ぢ': "ji", 'づ': "zu", 'で': "de", 'ど': "do",
	'な': "na", 'に': "ni", 'ぬ': "nu", 'ね': "ne", 'の': "no",
	'は': "ha", 'ひ': "hi", 'ふ': "fu", 'へ': "he", 'ほ': "ho",
	'ば': "ba", 'び': "bi", 'ぶ': "bu", 'べ': "be", 'ぼ': "bo",
	'ぱ': "pa", 'ぴ': "pi", 'ぷ': "pu", 'ぺ': "pe", 'ぽ': "po",
	'ま': "ma", 'み': "mi", 'む': "mu", 'め': "me", 'も': "mo",
	'や': "ya", 'ゆ': "yu", 'よ': "yo",
	'ら': "ra", 'り': "ri", 'る': "ru", 'れ': "re", 'ろ': "ro",
	'わ': "wa", 'ゐ': "wi", 'ゑ': "we", 'を': "o", 'ゔ': "vu",
	'ゎ': "wa", 'ゕ': "ka", 'ゖ': "ke",
	'ヷ': "va", 'ヸ': "vi", 'ヹ': "ve", 'ヺ': "vo",
}

// kanaToRomaji spells a run of kana in Hepburn romaji: small ya, yu and yo join the kana before them, small vowels replace its vowel, a small tsu doubles the next consonant, the long-vowel mark repeats the last vowel and ん is written n'.
func kanaToRomaji(kana string) string {
	var pieces []string
	last := func() string {
		if len(pieces) == 0 {
			return ""
		}
		return pieces[len(pieces)-1]
	}
	geminate := false
	for _, r := range kana {
		if r >= 'ァ' && r <= 'ヶ' {
			r -= 'ァ' - 'ぁ'
		}
		switch r {
		case 'ー':
			if p := last(); p != "" {
				if i := strings.LastIndexAny(p, "aiueo"); i >= 0 {
					pieces = append(pieces, p[i:i+1])
				}
			}
			continue
		case 'っ':
			geminate = true
			continue
		case 'ん':
			pieces = append(pieces, "n'")
			continue
		case 'ゝ', 'ゞ', 'ヽ', 'ヾ':
			if p := last(); p != "" {
				pieces = append(pieces, p)
			}
			continue
		case 'ゃ', 'ゅ', 'ょ':
			v := map[rune]string{'ゃ': "a", 'ゅ': "u", 'ょ': "o"}[r]
			p := last()
			if base, ok := strings.CutSuffix(p, "i"); ok && base != "" {
				if base != "sh" && base != "ch" && base != "j" {
					base += "y"
				}
				pieces[len(pieces)-1] = base + v
			} else {
				pieces = append(pieces, "y"+v)
			}
			continue
		case 'ぁ', 'ぃ', 'ぅ', 'ぇ', 'ぉ':
			v := map[rune]string{'ぁ': "a", 'ぃ': "i", 'ぅ': "u", 'ぇ': "e", 'ぉ': "o"}[r]
			p := last()
			if p == "" || strings.HasSuffix(p, "'") {
				pieces = append(pieces, v)
				continue
			}
			base := strings.TrimRight(p, "aiueo")
			switch {
			case base == "" && p == "u":
				base = "w"
			case base == "" && p == "i":
				base = "y"
			case base == "":
				pieces = append(pieces, v)
				continue
			}
			pieces[len(pieces)-1] = base + v
			continue
		}
		rom, ok := hiraganaRomaji[r]
		if !ok {
			continue
		}
		if geminate {
			geminate = false
			switch {
			case strings.HasPrefix(rom, "ch"):
				rom = "t" + rom
			case !strings.ContainsAny(rom[:1], "aiueon"):
				rom = rom[:1] + rom
			}
		}
		pieces = append(pieces, rom)
	}
	return strings.Join(pieces, "")
}

var romajiVowels = map[byte]Viseme{'a': VisemeAA, 'i': VisemeIH, 'u': VisemeOU, 'e': VisemeE, 'o': VisemeOH}

// romajiConsonant is the viseme of the consonant spelt at s[i:], how many bytes spell it and whether it shows on the lips at all (h, y and a w before o or u do not).
func romajiConsonant(s string, i int) (Viseme, int, bool) {
	rest := s[i:]
	switch {
	case strings.HasPrefix(rest, "sh"), strings.HasPrefix(rest, "ch"):
		return VisemeCH, 2, true
	case strings.HasPrefix(rest, "ts"):
		return VisemeSS, 2, true
	}
	switch rest[0] {
	case 'k', 'g', 'q', 'c', 'x':
		return VisemeKK, 1, true
	case 's', 'z':
		return VisemeSS, 1, true
	case 'j':
		return VisemeCH, 1, true
	case 't', 'd', 'r', 'l':
		// The Japanese r is a flap of the tongue tip.
		return VisemeDD, 1, true
	case 'f', 'v':
		return VisemeFF, 1, true
	case 'b', 'p', 'm':
		return VisemePP, 1, true
	case 'n':
		return VisemeNN, 1, true
	case 'w':
		if len(rest) > 1 && (rest[1] == 'o' || rest[1] == 'u') {
			return "", 1, false
		}
		return VisemeOU, 1, true
	}
	return "", 1, false
}

// romajiMorae reads lowercase Hepburn romaji into morae: a vowel each, with the consonants before it; a doubled consonant held twice, its first a mora of its own; and n before a consonant, an apostrophe or the end as the moraic n, closed to PP before p, b and m.
func romajiMorae(s string) []lipSyllable {
	var out []lipSyllable
	var cur []Viseme
	mora := func(v ...Viseme) {
		out = append(out, lipSyllable{visemes: v, count: 1})
	}
	flush := func() {
		if len(cur) > 0 {
			mora(cur...)
			cur = nil
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		if v, ok := romajiVowels[c]; ok {
			cur = append(cur, v)
			flush()
			i++
			continue
		}
		if c == 'n' && (i+1 == len(s) || s[i+1] == '\'' || (s[i+1] != 'y' && romajiVowels[s[i+1]] == "")) {
			j := i + 1
			for j < len(s) && s[j] == '\'' {
				j++
			}
			flush()
			if j < len(s) && strings.IndexByte("pbm", s[j]) >= 0 {
				mora(VisemePP)
			} else {
				mora(VisemeNN)
			}
			i++
			continue
		}
		if c != '\'' && i+1 < len(s) && romajiVowels[c] == "" && (s[i+1] == c || (c == 't' && strings.HasPrefix(s[i+1:], "ch"))) {
			flush()
			if v, _, ok := romajiConsonant(s, i+1); ok {
				mora(v)
			}
			i++
			continue
		}
		if c == '\'' || c < 'a' || c > 'z' {
			i++
			continue
		}
		v, n, ok := romajiConsonant(s, i)
		if ok {
			cur = append(cur, v)
		}
		i += n
	}
	flush()
	return out
}

// ---- Korean ----

var (
	// hangulInitials, hangulMedials and hangulFinals are the visemes of the 19 initial consonants, 21 vowels and 27 final consonants (after none) a Hangul syllable composes, in Unicode order; ㅇ and ㅎ open no shape as initials, and a final sounds as one of the seven closing consonants.
	hangulInitials = []Viseme{VisemeKK, VisemeKK, VisemeNN, VisemeDD, VisemeDD, VisemeDD, VisemePP, VisemePP, VisemePP, VisemeSS, VisemeSS, "", VisemeCH, VisemeCH, VisemeCH, VisemeKK, VisemeDD, VisemePP, ""}
	hangulMedials  = [][]Viseme{
		{VisemeAA}, {VisemeE}, {VisemeAA}, {VisemeE}, {VisemeAA}, {VisemeE}, {VisemeAA}, {VisemeE}, // ㅏ ㅐ ㅑ ㅒ ㅓ ㅔ ㅕ ㅖ
		{VisemeOH}, {VisemeOU, VisemeAA}, {VisemeOU, VisemeE}, {VisemeOU, VisemeE}, {VisemeOH}, // ㅗ ㅘ ㅙ ㅚ ㅛ
		{VisemeOU}, {VisemeOU, VisemeAA}, {VisemeOU, VisemeE}, {VisemeOU, VisemeIH}, {VisemeOU}, // ㅜ ㅝ ㅞ ㅟ ㅠ
		{VisemeIH}, {VisemeIH}, {VisemeIH}, // ㅡ ㅢ ㅣ
	}
	hangulFinals = []Viseme{"",
		VisemeKK, VisemeKK, VisemeKK, VisemeNN, VisemeNN, VisemeNN, VisemeDD, // ㄱ ㄲ ㄳ ㄴ ㄵ ㄶ ㄷ
		VisemeNN, VisemeKK, VisemePP, VisemeNN, VisemeNN, VisemeNN, VisemePP, VisemeNN, // ㄹ ㄺ ㄻ ㄼ ㄽ ㄾ ㄿ ㅀ
		VisemePP, VisemePP, VisemePP, VisemeDD, VisemeDD, VisemeNN, VisemeDD, VisemeDD, // ㅁ ㅂ ㅄ ㅅ ㅆ ㅇ ㅈ ㅊ
		VisemeKK, VisemeDD, VisemePP, "", // ㅋ ㅌ ㅍ ㅎ
	}
)

// readKoreanWord decomposes Hangul syllables into jamo and reads Latin words by the English rules, as long as the syllables englishSyllables counts in them; hanja without a reading and other scripts are skipped with a warning.
func readKoreanWord(word string) ([]lipSyllable, []string, error) {
	var (
		out      []lipSyllable
		warnings []string
	)
	for _, run := range lipRuns(word) {
		switch run[0] {
		case "hangul":
			for _, r := range run[1] {
				out = append(out, lipSyllable{visemes: hangulVisemes(r), count: 1})
			}
		case "latin":
			out = append(out, lipSyllable{visemes: wordToVisemes(run[1]), count: englishSyllables(run[1])})
		case "han":
			warnings = append(warnings, fmt.Sprintf("hanja %q has no reading and is not spoken; give it one as %s{reading}", run[1], run[1]))
		default:
			warnings = append(warnings, lipUnspokenWarning(run[1], LipLangKO))
		}
	}
	return out, warnings, nil
}

// englishSyllables estimates the syllables of a lowercase English word as its groups of vowel letters (y counting as one), less a silent final e, and at least one.
func englishSyllables(word string) int {
	n := 0
	inVowel := false
	for i := 0; i < len(word); i++ {
		v := strings.IndexByte("aeiouy", word[i]) >= 0
		if v && !inVowel {
			n++
		}
		inVowel = v
	}
	if n > 1 && strings.HasSuffix(word, "e") && !strings.HasSuffix(word, "le") && !strings.HasSuffix(word, "ee") {
		n--
	}
	return max(n, 1)
}

// hangulVisemes decomposes a precomposed Hangul syllable into its initial, vowel and final and reads each.
func hangulVisemes(r rune) []Viseme {
	s := int(r - 0xAC00)
	initial, medial, final := s/588, s%588/28, s%28
	var out []Viseme
	if v := hangulInitials[initial]; v != "" {
		out = append(out, v)
	}
	out = append(out, hangulMedials[medial]...)
	if v := hangulFinals[final]; v != "" {
		out = append(out, v)
	}
	return out
}

// ---- Mandarin pinyin ----

// lipNormalizePinyin lowercases pinyin, strips tone marks (ü, and u: or v, become v) and drops tone numbers after a letter.
func lipNormalizePinyin(text string) string {
	text = strings.ReplaceAll(strings.ToLower(text), "u:", "v")
	var b strings.Builder
	var prev rune
	for _, r := range text {
		switch {
		case strings.ContainsRune("āáǎà", r):
			r = 'a'
		case strings.ContainsRune("ēéěèê", r):
			r = 'e'
		case strings.ContainsRune("īíǐì", r):
			r = 'i'
		case strings.ContainsRune("ōóǒò", r):
			r = 'o'
		case strings.ContainsRune("ūúǔù", r):
			r = 'u'
		case strings.ContainsRune("ǖǘǚǜü", r):
			r = 'v'
		case r >= '0' && r <= '5' && unicode.IsLetter(prev):
			prev = r
			continue
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

var (
	// pinyinInitials are the visemes of the consonant initials, two-letter ones first.
	pinyinInitials = []struct {
		spell string
		v     Viseme
	}{
		{"zh", VisemeCH}, {"ch", VisemeCH}, {"sh", VisemeCH},
		{"b", VisemePP}, {"p", VisemePP}, {"m", VisemePP}, {"f", VisemeFF},
		{"d", VisemeDD}, {"t", VisemeDD}, {"n", VisemeNN}, {"l", VisemeNN},
		{"g", VisemeKK}, {"k", VisemeKK}, {"h", VisemeKK},
		{"j", VisemeCH}, {"q", VisemeCH}, {"x", VisemeCH}, {"r", VisemeRR},
		{"z", VisemeSS}, {"c", VisemeSS}, {"s", VisemeSS},
	}
	// pinyinFinals are the visemes of the finals after a consonant initial; ü is spelt v, and u after j, q and x reads as ü, which shows the same rounded lips.
	pinyinFinals = map[string][]Viseme{
		"a": {VisemeAA}, "o": {VisemeOH}, "e": {VisemeE}, "i": {VisemeIH}, "u": {VisemeOU}, "v": {VisemeOU},
		"ai": {VisemeAA, VisemeIH}, "ei": {VisemeE, VisemeIH}, "ao": {VisemeAA, VisemeOU}, "ou": {VisemeOH, VisemeOU},
		"an": {VisemeAA, VisemeNN}, "en": {VisemeE, VisemeNN}, "ang": {VisemeAA, VisemeNN}, "eng": {VisemeE, VisemeNN}, "ong": {VisemeOU, VisemeNN},
		"ia": {VisemeIH, VisemeAA}, "ie": {VisemeIH, VisemeE}, "iao": {VisemeIH, VisemeAA, VisemeOU}, "iu": {VisemeIH, VisemeOU},
		"ian": {VisemeIH, VisemeE, VisemeNN}, "in": {VisemeIH, VisemeNN}, "iang": {VisemeIH, VisemeAA, VisemeNN}, "ing": {VisemeIH, VisemeNN}, "iong": {VisemeIH, VisemeOU, VisemeNN},
		"ua": {VisemeOU, VisemeAA}, "uo": {VisemeOU, VisemeOH}, "uai": {VisemeOU, VisemeAA, VisemeIH}, "ui": {VisemeOU, VisemeE, VisemeIH},
		"uan": {VisemeOU, VisemeAA, VisemeNN}, "un": {VisemeOU, VisemeNN}, "uang": {VisemeOU, VisemeAA, VisemeNN},
		"ue": {VisemeOU, VisemeE}, "ve": {VisemeOU, VisemeE}, "van": {VisemeOU, VisemeE, VisemeNN}, "vn": {VisemeOU, VisemeNN},
	}
	// pinyinWhole are the syllables without a consonant initial: those that start with a, o or e, and the y and w spellings of i-, u- and ü- finals, whose glide shows as the vowel it stands for.
	pinyinWhole = map[string][]Viseme{
		"a": {VisemeAA}, "o": {VisemeOH}, "e": {VisemeE}, "ai": {VisemeAA, VisemeIH}, "ei": {VisemeE, VisemeIH}, "ao": {VisemeAA, VisemeOU}, "ou": {VisemeOH, VisemeOU},
		"an": {VisemeAA, VisemeNN}, "en": {VisemeE, VisemeNN}, "ang": {VisemeAA, VisemeNN}, "eng": {VisemeE, VisemeNN}, "er": {VisemeAA, VisemeRR},
		"yi": {VisemeIH}, "ya": {VisemeIH, VisemeAA}, "yo": {VisemeIH, VisemeOH}, "ye": {VisemeIH, VisemeE}, "yao": {VisemeIH, VisemeAA, VisemeOU}, "you": {VisemeIH, VisemeOU},
		"yan": {VisemeIH, VisemeE, VisemeNN}, "yin": {VisemeIH, VisemeNN}, "yang": {VisemeIH, VisemeAA, VisemeNN}, "ying": {VisemeIH, VisemeNN}, "yong": {VisemeIH, VisemeOU, VisemeNN},
		"yu": {VisemeOU}, "yue": {VisemeOU, VisemeE}, "yuan": {VisemeOU, VisemeE, VisemeNN}, "yun": {VisemeOU, VisemeNN},
		"wu": {VisemeOU}, "wa": {VisemeOU, VisemeAA}, "wo": {VisemeOU, VisemeOH}, "wai": {VisemeOU, VisemeAA, VisemeIH}, "wei": {VisemeOU, VisemeE, VisemeIH},
		"wan": {VisemeOU, VisemeAA, VisemeNN}, "wen": {VisemeOU, VisemeE, VisemeNN}, "wang": {VisemeOU, VisemeAA, VisemeNN}, "weng": {VisemeOU, VisemeE, VisemeNN},
	}
)

// pinyinSyllable reads one pinyin syllable, or reports that s is not one.
func pinyinSyllable(s string) ([]Viseme, bool) {
	if v, ok := pinyinWhole[s]; ok {
		return v, true
	}
	for _, in := range pinyinInitials {
		if rest, ok := strings.CutPrefix(s, in.spell); ok {
			if f, ok := pinyinFinals[rest]; ok {
				return append([]Viseme{in.v}, f...), true
			}
		}
	}
	return nil, false
}

// pinyinSegment splits run-together pinyin into syllables. Of the splits that read, it takes the one with the fewest syllables starting with a, o or e after the first (pinyin marks those with an apostrophe), then the fewest syllables, then the longest first syllable, so xian is one syllable and fangan is fan gan.
func pinyinSegment(s string) ([]string, bool) {
	type best struct {
		vowelStarts, count, next int
		ok                       bool
	}
	n := len(s)
	memo := make([]best, n+1)
	memo[n] = best{ok: true}
	for i := n - 1; i >= 0; i-- {
		for l := min(6, n-i); l >= 1; l-- {
			if _, ok := pinyinSyllable(s[i : i+l]); !ok || !memo[i+l].ok {
				continue
			}
			c := best{vowelStarts: memo[i+l].vowelStarts, count: memo[i+l].count + 1, next: i + l, ok: true}
			if i+l < n && strings.IndexByte("aoe", s[i+l]) >= 0 {
				c.vowelStarts++
			}
			if cur := memo[i]; !cur.ok || c.vowelStarts < cur.vowelStarts || (c.vowelStarts == cur.vowelStarts && c.count < cur.count) {
				memo[i] = c
			}
		}
	}
	if !memo[0].ok {
		return nil, false
	}
	var out []string
	for i := 0; i < n; i = memo[i].next {
		out = append(out, s[i:memo[i].next])
	}
	return out, true
}

// readPinyinWord reads a word of pinyin into its syllables, splitting run-together ones; Hanzi without a reading and text that is not pinyin are errors.
func readPinyinWord(word string) ([]lipSyllable, []string, error) {
	var out []lipSyllable
	for _, run := range lipRuns(word) {
		switch run[0] {
		case "latin":
			for part := range strings.SplitSeq(run[1], "'") {
				if part == "" {
					continue
				}
				syllables, ok := pinyinSegment(part)
				if !ok {
					return nil, nil, fmt.Errorf("%q is not pinyin", part)
				}
				for _, syl := range syllables {
					v, _ := pinyinSyllable(syl)
					out = append(out, lipSyllable{visemes: v, count: 1})
				}
			}
		case "han":
			return nil, nil, fmt.Errorf("%q is Hanzi without pinyin; write the line in pinyin or give a reading, as %s{pinyin}", run[1], run[1])
		default:
			return nil, nil, fmt.Errorf("%q is not pinyin", run[1])
		}
	}
	return out, nil, nil
}
