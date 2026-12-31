package usdread

import (
	"fmt"
	"strings"
)

// Token kinds besides the punctuation characters ( ) [ ] { } = , : ; which are their own kind.
const (
	tokEOF    byte = 0
	tokWord   byte = 'w'
	tokString byte = 's'
	tokAsset  byte = 'a'
	tokPath   byte = 'p'
)

type token struct {
	kind byte
	text string
	line int
}

type lexer struct {
	src  string
	pos  int
	line int
}

func describe(kind byte, text string) string {
	switch kind {
	case tokEOF:
		return "the end of the layer"
	case tokWord:
		if text == "" {
			return "a name"
		}
		return fmt.Sprintf("%q", text)
	case tokString:
		return "a string"
	case tokAsset:
		return "an asset path"
	case tokPath:
		return "a path"
	}
	return fmt.Sprintf("%q", string(kind))
}

func isWordStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '+' || c == '.'
}

func isWordPart(c byte) bool {
	return isWordStart(c)
}

// next returns the next token, skipping blanks and # comments.
func (l *lexer) next() (token, error) {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == '\n':
			l.line++
			l.pos++
			continue
		case c == ' ' || c == '\t' || c == '\r':
			l.pos++
			continue
		case c == '#':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
			continue
		}
		break
	}
	if l.pos >= len(l.src) {
		return token{kind: tokEOF, line: l.line}, nil
	}
	c := l.src[l.pos]
	line := l.line
	switch {
	case strings.IndexByte("()[]{}=,:;", c) >= 0:
		l.pos++
		return token{kind: c, text: string(c), line: line}, nil
	case c == '"' || c == '\'':
		s, err := l.str(c)
		return token{kind: tokString, text: s, line: line}, err
	case c == '@':
		delim := "@"
		if strings.HasPrefix(l.src[l.pos:], "@@@") {
			delim = "@@@"
		}
		start := l.pos + len(delim)
		end := strings.Index(l.src[start:], delim)
		if end < 0 || strings.ContainsRune(l.src[start:start+end], '\n') {
			return token{}, fmt.Errorf("line %d: unterminated asset path", line)
		}
		l.pos = start + end + len(delim)
		return token{kind: tokAsset, text: strings.Clone(l.src[start : start+end]), line: line}, nil
	case c == '<':
		end := strings.IndexByte(l.src[l.pos+1:], '>')
		if end < 0 || strings.ContainsRune(l.src[l.pos+1:l.pos+1+end], '\n') {
			return token{}, fmt.Errorf("line %d: unterminated path", line)
		}
		text := l.src[l.pos+1 : l.pos+1+end]
		l.pos += end + 2
		return token{kind: tokPath, text: strings.Clone(text), line: line}, nil
	case isWordStart(c):
		start := l.pos
		for l.pos < len(l.src) {
			d := l.src[l.pos]
			// A colon joins namespaces (inputs:file) only between name characters, so a time sample's "1:" ends at it.
			if d == ':' && l.pos+1 < len(l.src) && isWordStart(l.src[l.pos+1]) {
				if _, num := parseNumber(l.src[start:l.pos]); !num {
					l.pos++
					continue
				}
			}
			if !isWordPart(d) {
				break
			}
			l.pos++
		}
		word := l.src[start:l.pos]
		if c == '_' || c >= 'A' {
			// Names outlive the parse, which must not keep the whole layer in memory for them.
			word = strings.Clone(word)
		}
		return token{kind: tokWord, text: word, line: line}, nil
	}
	return token{}, fmt.Errorf("line %d: unexpected character %q", line, c)
}

// str reads a single, double or triple quoted string with its escapes.
func (l *lexer) str(q byte) (string, error) {
	line := l.line
	triple := strings.Repeat(string(q), 3)
	if strings.HasPrefix(l.src[l.pos:], triple) {
		start := l.pos + 3
		end := strings.Index(l.src[start:], triple)
		if end < 0 {
			return "", fmt.Errorf("line %d: unterminated string", line)
		}
		text := l.src[start : start+end]
		l.line += strings.Count(text, "\n")
		l.pos = start + end + 3
		return strings.Clone(text), nil
	}
	var b strings.Builder
	for i := l.pos + 1; i < len(l.src); i++ {
		c := l.src[i]
		switch c {
		case q:
			l.pos = i + 1
			return b.String(), nil
		case '\n':
			return "", fmt.Errorf("line %d: unterminated string", line)
		case '\\':
			if i+1 >= len(l.src) {
				return "", fmt.Errorf("line %d: unterminated string", line)
			}
			i++
			switch e := l.src[i]; e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(e)
			}
		default:
			b.WriteByte(c)
		}
	}
	return "", fmt.Errorf("line %d: unterminated string", line)
}

// numbers reads the rest of a list or tuple opened just before the lexer's position, up to closer, when it holds only numbers or tuples of numbers, a list's all of the same width: it returns them flattened, with that width (a tuple's own for a tuple), and moves past closer. It returns nil and stays where it is for anything else, an empty list among it.
func (l *lexer) numbers(closer byte) ([]float64, int) {
	var out []float64
	pos, line, depth := l.pos, l.line, 0
	width, first := 0, 0
	wantComma := false
	// item closes the element of a list that began at out[first].
	item := func() bool {
		if closer != ']' {
			return true
		}
		n := len(out) - first
		first = len(out)
		if width == 0 {
			width = n
		}
		return n > 0 && n == width
	}
	for pos < len(l.src) {
		c := l.src[pos]
		switch {
		case c == '\n':
			line++
			pos++
		case c == ' ' || c == '\t' || c == '\r':
			pos++
		case c == ',':
			if !wantComma {
				return nil, 0
			}
			wantComma = false
			pos++
		case c == closer && depth == 0:
			if len(out) == 0 {
				return nil, 0
			}
			if closer != ']' {
				width = len(out)
			}
			l.pos, l.line = pos+1, line
			return out, width
		case c == '(':
			if depth++; wantComma || depth > maxNesting {
				return nil, 0
			}
			pos++
		case c == ')' && depth > 0:
			depth--
			if depth == 0 && !item() {
				return nil, 0
			}
			wantComma = true
			pos++
		case c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.' || c == 'i' || c == 'n':
			start := pos
			for pos < len(l.src) && isWordPart(l.src[pos]) {
				pos++
			}
			v, ok := parseNumber(l.src[start:pos])
			if !ok || wantComma {
				return nil, 0
			}
			if out == nil && closer == ']' {
				// The commas up to the bracket count the numbers.
				if end := strings.IndexByte(l.src[pos:], ']'); end >= 0 {
					out = make([]float64, 0, strings.Count(l.src[pos:pos+end], ",")+1)
				}
			}
			out = append(out, v)
			if depth == 0 && !item() {
				return nil, 0
			}
			wantComma = true
		default:
			return nil, 0
		}
	}
	return nil, 0
}
