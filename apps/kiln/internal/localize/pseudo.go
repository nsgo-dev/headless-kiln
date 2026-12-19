package localize

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Pseudo-localization modes: accented rewrites letters with accented look-alikes, expands and brackets each string, as Microsoft's qps-ploc does; rtl does the same and also forces every word right to left with bidi overrides, as Microsoft's qps-plocm and Android's en-XB do.
const (
	PseudoAccented = "accented"
	PseudoRTL      = "rtl"
)

// PseudoModes lists the pseudo-localization modes.
var PseudoModes = []string{PseudoAccented, PseudoRTL}

// DefaultPseudoExpand is how much longer a long string grows; shorter strings grow more, by pseudoScale.
const DefaultPseudoExpand = 0.35

// MaxPseudoExpand bounds the expansion ratio of a long string.
const MaxPseudoExpand = 3

// Bidi format characters the rtl mode writes.
const (
	rlm = '\u200F' // right-to-left mark, a strong right-to-left letter
	lrm = '\u200E' // left-to-right mark
	lro = '\u202D' // left-to-right override
	rlo = '\u202E' // right-to-left override
	pdf = '\u202C' // pop directional formatting
)

// PseudoLocale is the conventional locale name of a pseudo-localization mode.
func PseudoLocale(mode string) string {
	if mode == PseudoRTL {
		return "qps-plocm"
	}
	return "qps-ploc"
}

// Pseudo rewrites source strings into a pseudo locale.
type Pseudo struct {
	Mode   string  // PseudoAccented or PseudoRTL
	Expand float64 // growth of a long string, 0 for brackets only
}

// accents maps ASCII letters to accented look-alikes from Latin-1 Supplement and Latin Extended-A (and ƒ), which WGL4 fonts such as the Go fonts cover; letters with no such look-alike stay as they are.
var accents = map[rune]rune{
	'a': 'å', 'c': 'ç', 'd': 'ď', 'e': 'é', 'f': 'ƒ', 'g': 'ĝ', 'h': 'ĥ', 'i': 'î', 'j': 'ĵ', 'k': 'ķ', 'l': 'ļ', 'n': 'ñ', 'o': 'ö', 'r': 'ŕ', 's': 'š', 't': 'ţ', 'u': 'û', 'w': 'ŵ', 'y': 'ý', 'z': 'ž',
	'A': 'Å', 'C': 'Ç', 'D': 'Ď', 'E': 'É', 'G': 'Ĝ', 'H': 'Ĥ', 'I': 'Î', 'J': 'Ĵ', 'K': 'Ķ', 'L': 'Ļ', 'N': 'Ñ', 'O': 'Ö', 'R': 'Ŕ', 'S': 'Š', 'T': 'Ţ', 'U': 'Û', 'W': 'Ŵ', 'Y': 'Ý', 'Z': 'Ž',
}

// filler pads expanded strings with words, so the padding wraps as translated text would.
const filler = "lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor incididunt ut labore et dolore magna aliqua "

// pseudoScale is how many times the long-string expansion a string of n runes gets, after the common guidance that short strings grow the most in translation (a 10-rune label can double, a paragraph grows about a third).
func pseudoScale(n int) float64 {
	switch {
	case n <= 10:
		return 3
	case n <= 20:
		return 2.5
	case n <= 30:
		return 2
	case n <= 50:
		return 1.5
	case n <= 70:
		return 1.2
	}
	return 1
}

// PseudoPadding is how many runes of padding a string of n runes gets at expansion ratio expand.
func PseudoPadding(n int, expand float64) int {
	return int(math.Round(float64(n) * expand * pseudoScale(n)))
}

// String pseudo-localizes s: text is accented (and, in rtl mode, each word overridden right to left), padded and bracketed, while placeholders, markup and escape sequences stay byte for byte.
func (p Pseudo) String(s string) string {
	var b strings.Builder
	if p.Mode == PseudoRTL {
		b.WriteRune(rlm)
	}
	b.WriteByte('[')
	for _, seg := range SplitPlaceholders(s) {
		if seg.Keep {
			b.WriteString(seg.Text)
		} else {
			p.text(&b, seg.Text)
		}
	}
	if pad := PseudoPadding(utf8.RuneCountInString(s), p.Expand); pad > 0 {
		p.text(&b, padding(pad))
	}
	b.WriteByte(']')
	return b.String()
}

// text writes translatable text accented, each word wrapped in a right-to-left override in rtl mode.
func (p Pseudo) text(b *strings.Builder, s string) {
	inWord := false
	for _, r := range s {
		space := unicode.IsSpace(r)
		if p.Mode == PseudoRTL && space == inWord {
			if inWord {
				b.WriteRune(pdf)
				b.WriteRune(rlm)
			} else {
				b.WriteRune(rlm)
				b.WriteRune(rlo)
			}
			inWord = !inWord
		}
		if a, ok := accents[r]; ok {
			r = a
		}
		b.WriteRune(r)
	}
	if inWord {
		b.WriteRune(pdf)
		b.WriteRune(rlm)
	}
}

// padding returns n runes of filler words, led by a space and never ending in one.
func padding(n int) string {
	src := []rune(filler)
	out := make([]rune, 0, n)
	out = append(out, ' ')
	if n == 1 {
		out[0] = src[0]
	}
	for i := 0; len(out) < n; i++ {
		out = append(out, src[i%len(src)])
	}
	if out[len(out)-1] == ' ' {
		out[len(out)-1] = src[0]
	}
	return string(out)
}

// Table returns a table holding the pseudo locale to: every key of t, its text the pseudo-localized text of locale from. Keys from has no text for stay missing.
func (p Pseudo) Table(t *Table, from, to string) *Table {
	out := NewTable()
	out.Locales = []string{to}
	out.Strings[to] = map[string]string{}
	out.Keys = append(out.Keys, t.Keys...)
	for _, k := range t.Keys {
		if s, ok := t.Lookup(from, k); ok {
			out.Strings[to][k] = p.String(s)
		}
	}
	return out
}

// Segment is a run of a string: translatable text, or a placeholder, markup or escape sequence to keep as it is.
type Segment struct {
	Text string
	Keep bool
}

var (
	// printf verbs: C and POSIX positional (%1$s), Go indexed (%[1]d), Python named (%(name)s), Objective-C %@ and the %% escape. The space flag is left out, so "50% off" stays text.
	printfVerb = regexp.MustCompile(`^%(?:\(\w+\)|\[\d+\]|\d+\$)?[-+#0']*(?:\d+|\*)?(?:\.(?:\d+|\*))?(?:hh|ll|[hlLqjzt])?[diouxXeEfFgGaAcCsSpnvTqbU@%]`)
	// XML and HTML tags and comments.
	markupTag = regexp.MustCompile(`^(?:<!--[^>]*-->|</?[A-Za-z][^<>]*>)`)
	// HTML and XML character references.
	charRef = regexp.MustCompile(`^&(?:[A-Za-z][A-Za-z0-9]*|#[0-9]+|#[xX][0-9A-Fa-f]+);`)
	// Backslash escapes written literally in the string: \n, \t, \\, \", \u00e9, \x41, \U0001F600.
	backslashEsc = regexp.MustCompile(`^\\(?:u[0-9A-Fa-f]{4}|U[0-9A-Fa-f]{8}|x[0-9A-Fa-f]{2}|.)`)
	// ${name} and {{name}} template placeholders.
	templateVar = regexp.MustCompile(`^(?:\$\{[^{}\n]*\}|\{\{[^{}\n]*\}\})`)
	// The head of an ICU argument: {name or {name, type
	icuHead = regexp.MustCompile(`^\{\s*[^\s{},]+\s*(?:,\s*([A-Za-z]+)\s*)?`)
	// An ICU plural or select selector: a keyword, =N or offset:N, then the opening brace of its message.
	icuSelector = regexp.MustCompile(`^\s*(?:offset:\s*\d+\s*)?(?:=\d+|[A-Za-z_][\w-]*)\s*\{`)
)

// SplitPlaceholders splits s into translatable text and the runs pseudo-localization keeps byte for byte: printf verbs and %%, ICU, .NET and Python {0}/{name}/{0:N2} arguments (the messages inside plural and select arguments are text, their # is kept), ${name} and {{name}} templates, markup tags, character references and literal backslash escapes.
func SplitPlaceholders(s string) []Segment {
	var segs []Segment
	scanMessage(s, 0, false, &segs)
	return segs
}

// add appends a run to segs, merging it with the last run of the same kind.
func add(segs *[]Segment, text string, keep bool) {
	if text == "" {
		return
	}
	if n := len(*segs); n > 0 && (*segs)[n-1].Keep == keep {
		(*segs)[n-1].Text += text
		return
	}
	*segs = append(*segs, Segment{Text: text, Keep: keep})
}

// scanMessage splits s from i into segs up to its end or, nested inside a plural or select message, up to the unmatched '}' that closes it, and returns that position.
func scanMessage(s string, i int, nested bool, segs *[]Segment) int {
	for i < len(s) {
		c := s[i]
		if nested && c == '}' {
			return i
		}
		var m string
		switch c {
		case '%':
			m = printfVerb.FindString(s[i:])
		case '<':
			m = markupTag.FindString(s[i:])
		case '&':
			m = charRef.FindString(s[i:])
		case '\\':
			m = backslashEsc.FindString(s[i:])
		case '$':
			m = templateVar.FindString(s[i:])
		case '#':
			if nested {
				m = "#"
			}
		case '{':
			if m = templateVar.FindString(s[i:]); m == "" {
				if end, ok := scanArgument(s, i, segs); ok {
					i = end
					continue
				}
			}
		}
		if m != "" {
			add(segs, m, true)
			i += len(m)
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		add(segs, s[i:i+size], false)
		i += size
	}
	return i
}

// scanArgument splits the ICU argument starting at s[i] == '{' into segs and returns the position past its closing brace; ok is false when it is no argument, and segs is then unchanged.
func scanArgument(s string, i int, segs *[]Segment) (int, bool) {
	head := icuHead.FindStringSubmatchIndex(s[i:])
	if head == nil {
		return i, false
	}
	j := i + head[1]
	argType := ""
	if head[2] >= 0 {
		argType = s[i+head[2] : i+head[3]]
	}
	switch {
	case j < len(s) && s[j] == '}' && argType == "":
		add(segs, s[i:j+1], true)
		return j + 1, true
	case (argType == "plural" || argType == "selectordinal" || argType == "select") && j < len(s) && s[j] == ',':
		j++
		var sub []Segment
		add(&sub, s[i:j], true)
		for {
			if k := len(s[j:]) - len(strings.TrimLeft(s[j:], " \t\r\n")); j+k < len(s) && s[j+k] == '}' {
				add(&sub, s[j:j+k+1], true)
				for _, sg := range sub {
					add(segs, sg.Text, sg.Keep)
				}
				return j + k + 1, true
			}
			sel := icuSelector.FindString(s[j:])
			if sel == "" {
				break
			}
			add(&sub, sel, true)
			j = scanMessage(s, j+len(sel), true, &sub)
			if j >= len(s) {
				break
			}
			add(&sub, "}", true)
			j++
		}
	}
	// Any other argument ({0:N2}, {n, number, ::currency}) is kept whole, up to its balancing brace.
	depth := 0
	for k := i; k < len(s); k++ {
		switch s[k] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				add(segs, s[i:k+1], true)
				return k + 1, true
			}
		}
	}
	return i, false
}
