package gnstring

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// formatString fills the replacement fields of Format with the node's items, in the replacement field syntax the manual documents for Format String: {} for the next item, {0} for an item by position, {name} for one by name, each with an optional format specification after a colon, and {{ and }} for braces. A format that does not parse, or names an item the node does not have, gives an empty string.
func formatString(x *gn.Exec) error {
	f, err := x.Field("Format", gn.TString)
	if err != nil {
		return err
	}
	var names []string
	var types []gn.Type
	fs := []*gn.Field{f}
	for _, s := range gn.ItemSockets(x.Node.Inputs) {
		if s.Identifier == "Format" {
			continue
		}
		t := s.Type
		if t != gn.TFloat && t != gn.TInt && t != gn.TString {
			t = gn.TString
		}
		v, err := x.Field(s.Identifier, t)
		if err != nil {
			return err
		}
		names = append(names, s.Name)
		types = append(types, t)
		fs = append(fs, v)
	}
	x.SetField("String", gn.Map("format string", fs, gn.TString, func(c *gn.Call, i int) {
		items := make([]item, len(names))
		for k := range names {
			items[k] = item{name: names[k], t: types[k]}
			switch types[k] {
			case gn.TFloat:
				items[k].f = c.Float(k+1, i)
			case gn.TInt:
				items[k].i = int64(c.Int(k+1, i))
			default:
				items[k].s = c.Str(k+1, i)
			}
		}
		out, err := format(c.Str(0, i), items)
		if err != nil {
			out = ""
		}
		c.Out(0).SetStr(i, out)
	}))
	return nil
}

// item is one value Format String fills in.
type item struct {
	name string
	t    gn.Type
	f    float32
	i    int64
	s    string
}

var errFormat = errors.New("invalid format")

func format(f string, items []item) (string, error) {
	var b strings.Builder
	next, named := 0, false
	for i := 0; i < len(f); i++ {
		switch f[i] {
		case '}':
			if i+1 < len(f) && f[i+1] == '}' {
				b.WriteByte('}')
				i++
				continue
			}
			return "", errFormat
		case '{':
			if i+1 < len(f) && f[i+1] == '{' {
				b.WriteByte('{')
				i++
				continue
			}
			end := strings.IndexByte(f[i:], '}')
			if end < 0 {
				return "", errFormat
			}
			field := f[i+1 : i+end]
			i += end
			id, spec, _ := strings.Cut(field, ":")
			var it *item
			switch {
			case id == "":
				// Unnamed fields must all come before the named ones.
				if named || next >= len(items) {
					return "", errFormat
				}
				it = &items[next]
				next++
			case id[0] >= '0' && id[0] <= '9':
				named = true
				k, err := strconv.Atoi(id)
				if err != nil || k >= len(items) {
					return "", errFormat
				}
				it = &items[k]
			default:
				named = true
				for k := range items {
					if items[k].name == id {
						it = &items[k]
						break
					}
				}
				if it == nil {
					return "", errFormat
				}
			}
			s, err := it.format(spec)
			if err != nil {
				return "", err
			}
			b.WriteString(s)
		default:
			b.WriteByte(f[i])
		}
	}
	return b.String(), nil
}

// spec is a parsed format specification: [[fill]align][sign][0][width][.precision][type]. The alternate form (#) and percentages are not supported, as the manual says, and fail the format.
type spec struct {
	fill  rune
	align byte
	sign  byte
	zero  bool
	width int
	prec  int
	typ   byte
}

func parseSpec(s string) (spec, error) {
	sp := spec{fill: ' ', prec: -1}
	isAlign := func(b byte) bool { return b == '<' || b == '>' || b == '^' }
	if r, n := utf8.DecodeRuneInString(s); n > 0 && n < len(s) && isAlign(s[n]) {
		sp.fill, sp.align, s = r, s[n], s[n+1:]
	} else if len(s) > 0 && isAlign(s[0]) {
		sp.align, s = s[0], s[1:]
	}
	if len(s) > 0 && (s[0] == '+' || s[0] == '-' || s[0] == ' ') {
		sp.sign, s = s[0], s[1:]
	}
	if len(s) > 0 && s[0] == '#' {
		return sp, errFormat
	}
	if len(s) > 0 && s[0] == '0' {
		sp.zero, s = true, s[1:]
	}
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	if n > 0 {
		sp.width, _ = strconv.Atoi(s[:n])
		s = s[n:]
	}
	if len(s) > 0 && s[0] == '.' {
		n = 1
		for n < len(s) && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		if n == 1 {
			return sp, errFormat
		}
		sp.prec, _ = strconv.Atoi(s[1:n])
		s = s[n:]
	}
	if len(s) > 1 {
		return sp, errFormat
	}
	if len(s) == 1 {
		sp.typ = s[0]
	}
	return sp, nil
}

func (it *item) format(s string) (string, error) {
	sp, err := parseSpec(s)
	if err != nil {
		return "", err
	}
	switch it.t {
	case gn.TString:
		if sp.typ != 0 && sp.typ != 's' || sp.sign != 0 || sp.zero {
			return "", errFormat
		}
		v := it.s
		if sp.prec >= 0 {
			if r := []rune(v); len(r) > sp.prec {
				v = string(r[:sp.prec])
			}
		}
		return sp.pad("", v, '<'), nil
	case gn.TInt:
		return sp.formatInt(it.i)
	}
	return sp.formatFloat(it.f)
}

func (sp spec) formatInt(v int64) (string, error) {
	if sp.prec >= 0 {
		return "", errFormat
	}
	base := 10
	switch sp.typ {
	case 0, 'd':
	case 'x', 'X':
		base = 16
	case 'b', 'B':
		base = 2
	case 'o':
		base = 8
	default:
		return "", errFormat
	}
	neg := v < 0
	if neg {
		v = -v
	}
	digits := strconv.FormatInt(v, base)
	if sp.typ == 'X' {
		digits = strings.ToUpper(digits)
	}
	return sp.pad(sp.signOf(neg), digits, '>'), nil
}

func (sp spec) formatFloat(v float32) (string, error) {
	neg := v < 0 || v == 0 && 1/v < 0
	a := finite(v)
	if neg {
		a = -a
	}
	var body string
	prec := sp.prec
	switch {
	case v != v:
		body, neg = "nan", false
	case sp.typ == 0 && prec < 0:
		// With no specification at all, as {} or {name}, a whole number keeps a point and a zero after it.
		body = shortest(float32(a), sp == spec{fill: ' ', prec: -1})
	case sp.typ == 0:
		body = strconv.FormatFloat(a, 'g', max(prec, 1), 64)
	case sp.typ == 'f' || sp.typ == 'F':
		body = strconv.FormatFloat(a, 'f', precOr(prec), 64)
	case sp.typ == 'e' || sp.typ == 'E':
		body = strconv.FormatFloat(a, 'e', precOr(prec), 64)
	case sp.typ == 'g' || sp.typ == 'G':
		body = strconv.FormatFloat(a, 'g', max(precOr(prec), 1), 64)
	default:
		return "", errFormat
	}
	if sp.typ == 'E' || sp.typ == 'G' || sp.typ == 'F' {
		body = strings.ToUpper(body)
	}
	return sp.pad(sp.signOf(neg), body, '>'), nil
}

func precOr(p int) int {
	if p < 0 {
		return 6
	}
	return p
}

func (sp spec) signOf(neg bool) string {
	switch {
	case neg:
		return "-"
	case sp.sign == '+':
		return "+"
	case sp.sign == ' ':
		return " "
	}
	return ""
}

// pad pads prefix and body to the width: with zeros between them when the specification asks for them and gives no alignment, else with the fill by the alignment, def when it gives none.
func (sp spec) pad(prefix, body string, def byte) string {
	n := sp.width - utf8.RuneCountInString(prefix) - utf8.RuneCountInString(body)
	if n <= 0 {
		return prefix + body
	}
	if sp.zero && sp.align == 0 && def == '>' {
		return prefix + strings.Repeat("0", n) + body
	}
	fill := string(sp.fill)
	align := sp.align
	if align == 0 {
		align = def
	}
	switch align {
	case '<':
		return prefix + body + strings.Repeat(fill, n)
	case '^':
		return strings.Repeat(fill, n/2) + prefix + body + strings.Repeat(fill, n-n/2)
	}
	return strings.Repeat(fill, n) + prefix + body
}
