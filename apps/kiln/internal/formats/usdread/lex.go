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
		return token{kind: tokAsset, text: l.src[start : start+end], line: line}, nil
	case c == '<':
		end := strings.IndexByte(l.src[l.pos+1:], '>')
		if end < 0 || strings.ContainsRune(l.src[l.pos+1:l.pos+1+end], '\n') {
			return token{}, fmt.Errorf("line %d: unterminated path", line)
		}
		text := l.src[l.pos+1 : l.pos+1+end]
		l.pos += end + 2
		return token{kind: tokPath, text: text, line: line}, nil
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
		return token{kind: tokWord, text: l.src[start:l.pos], line: line}, nil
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
		return text, nil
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
