// Package usdatest parses the USD text layers Kiln writes far enough for tests to check their structure where OpenUSD is not installed: layer metadata, prims with their specifier, type, metadata, properties and children, and variant sets with what each variant writes. It follows the usda grammar of OpenUSD's sdf/textFileFormat.yy for that subset and rejects what it does not recognise. It imports only the standard library.
package usdatest

import (
	"fmt"
	"strings"
	"unicode"
)

// Layer is a parsed .usda layer.
type Layer struct {
	DefaultPrim string
	// SubLayers are the asset paths of the layer's sublayers, strongest first.
	SubLayers []string
	Prims     []*Prim
}

// Prim is a prim spec.
type Prim struct {
	Specifier string // def, over or class
	Type      string
	Name      string
	// Meta holds the prim's metadata values as written, by key with any list op before it ("prepend references").
	Meta map[string]string
	// References are the asset paths of its references metadata.
	References []string
	// VariantSets lists the names in its variantSets metadata, and Selection its variants metadata.
	VariantSets []string
	Selection   map[string]string
	// Props holds each property's value as written, by name ("material:binding", "int[] indices" without the type: "indices"); a property without a value maps to "".
	Props    map[string]string
	Children []*Prim
	// Variants holds each variant set's variants, in the order written: the prims and properties each variant writes, as a prim of its own named after the variant.
	Variants map[string][]*Prim
}

// Child returns the child named name, or nil.
func (p *Prim) Child(name string) *Prim {
	for _, c := range p.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Variant returns variant name of set, or nil.
func (p *Prim) Variant(set, name string) *Prim {
	for _, v := range p.Variants[set] {
		if v.Name == name {
			return v
		}
	}
	return nil
}

// Find returns the prim at path, slash-separated from a root prim, or nil.
func (l *Layer) Find(path string) *Prim {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	var p *Prim
	for _, r := range l.Prims {
		if r.Name == segs[0] {
			p = r
		}
	}
	for _, s := range segs[1:] {
		if p == nil {
			return nil
		}
		p = p.Child(s)
	}
	return p
}

// Walk calls f for every prim of the layer outside variants, with its path.
func (l *Layer) Walk(f func(path string, p *Prim)) {
	var walk func(parent string, ps []*Prim)
	walk = func(parent string, ps []*Prim) {
		for _, p := range ps {
			path := parent + "/" + p.Name
			f(path, p)
			walk(path, p.Children)
		}
	}
	walk("", l.Prims)
}

type token struct {
	kind byte // 'w' word, 's' string, 'a' asset, 'p' path, or the punctuation character
	text string
	line int
}

func tokenize(src string) ([]token, error) {
	var out []token
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.IndexByte("(){}[]=,:", c) >= 0:
			out = append(out, token{kind: c, text: string(c), line: line})
			i++
		case strings.HasPrefix(src[i:], `"""`):
			j := strings.Index(src[i+3:], `"""`)
			if j < 0 {
				return nil, fmt.Errorf("line %d: unterminated string", line)
			}
			text := src[i+3 : i+3+j]
			out = append(out, token{kind: 's', text: text, line: line})
			line += strings.Count(text, "\n")
			i += j + 6
		case c == '"':
			j := i + 1
			var b strings.Builder
			for ; j < len(src) && src[j] != '"'; j++ {
				if src[j] == '\n' {
					return nil, fmt.Errorf("line %d: unterminated string", line)
				}
				if src[j] == '\\' && j+1 < len(src) {
					j++
				}
				b.WriteByte(src[j])
			}
			if j >= len(src) {
				return nil, fmt.Errorf("line %d: unterminated string", line)
			}
			out = append(out, token{kind: 's', text: b.String(), line: line})
			i = j + 1
		case c == '@':
			j := strings.IndexByte(src[i+1:], '@')
			if j < 0 || strings.ContainsRune(src[i+1:i+1+j], '\n') {
				return nil, fmt.Errorf("line %d: unterminated asset path", line)
			}
			out = append(out, token{kind: 'a', text: src[i+1 : i+1+j], line: line})
			i += j + 2
		case c == '<':
			j := strings.IndexByte(src[i+1:], '>')
			if j < 0 || strings.ContainsRune(src[i+1:i+1+j], '\n') {
				return nil, fmt.Errorf("line %d: unterminated path", line)
			}
			out = append(out, token{kind: 'p', text: src[i+1 : i+1+j], line: line})
			i += j + 2
		case c < 128 && (unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c)) || strings.IndexByte("_-+.", c) >= 0):
			j := i
			for j < len(src) && src[j] < 128 && (unicode.IsLetter(rune(src[j])) || unicode.IsDigit(rune(src[j])) || strings.IndexByte("_-+.:", src[j]) >= 0) {
				j++
			}
			out = append(out, token{kind: 'w', text: src[i:j], line: line})
			i = j
		default:
			return nil, fmt.Errorf("line %d: unexpected %q", line, c)
		}
	}
	return out, nil
}

type parser struct {
	toks []token
	pos  int
}

func (p *parser) peek() token {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return token{kind: 0, line: -1}
}

func (p *parser) next() token {
	t := p.peek()
	p.pos++
	return t
}

func (p *parser) expect(kind byte) (token, error) {
	t := p.next()
	if t.kind != kind {
		return t, fmt.Errorf("line %d: want %q, got %q", t.line, string(kind), t.text)
	}
	return t, nil
}

// Parse parses a .usda layer.
func Parse(data []byte) (*Layer, error) {
	src := string(data)
	if !strings.HasPrefix(src, "#usda 1.0\n") {
		return nil, fmt.Errorf("layer does not start with #usda 1.0")
	}
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	l := &Layer{}
	if p.peek().kind == '(' {
		p.next()
		for p.peek().kind != ')' {
			key, err := p.expect('w')
			if err != nil {
				return nil, err
			}
			if _, err := p.expect('='); err != nil {
				return nil, err
			}
			start := p.pos
			if err := p.value(); err != nil {
				return nil, err
			}
			switch key.text {
			case "defaultPrim":
				l.DefaultPrim = p.toks[start].text
			case "subLayers":
				for _, t := range p.toks[start:p.pos] {
					if t.kind == 'a' {
						l.SubLayers = append(l.SubLayers, t.text)
					}
				}
			}
		}
		p.next()
	}
	for p.peek().kind != 0 {
		prim, err := p.prim()
		if err != nil {
			return nil, err
		}
		l.Prims = append(l.Prims, prim)
	}
	return l, nil
}

func isSpecifier(s string) bool { return s == "def" || s == "over" || s == "class" }

// value skips one value: an atom, a list, a tuple, or a dictionary or time samples.
func (p *parser) value() error {
	t := p.next()
	switch t.kind {
	case 'w', 's', 'a', 'p':
		return nil
	case '[', '(':
		closing := byte(']')
		if t.kind == '(' {
			closing = ')'
		}
		for p.peek().kind != closing {
			if err := p.value(); err != nil {
				return err
			}
			if p.peek().kind == ',' {
				p.next()
			} else if p.peek().kind != closing {
				return fmt.Errorf("line %d: want , or %q in a list, got %q", p.peek().line, string(closing), p.peek().text)
			}
		}
		p.next()
		return nil
	case '{':
		return p.dict()
	}
	return fmt.Errorf("line %d: unexpected %q in a value", t.line, t.text)
}

// dict skips the entries of a dictionary ("type key = value") or time samples ("time: value,") up to its closing brace.
func (p *parser) dict() error {
	for p.peek().kind != '}' {
		t := p.next()
		if t.kind != 'w' && t.kind != 's' {
			return fmt.Errorf("line %d: unexpected %q in a dictionary", t.line, t.text)
		}
		// A time sample's key is its time and a colon, which the tokenizer keeps in a word.
		sample := t.kind == 'w' && strings.HasSuffix(t.text, ":")
		if !sample && p.peek().kind == ':' {
			p.next()
			sample = true
		}
		if sample {
			if err := p.value(); err != nil {
				return err
			}
			if p.peek().kind == ',' {
				p.next()
			}
			continue
		}
		if p.peek().kind == '[' {
			p.next()
			if _, err := p.expect(']'); err != nil {
				return err
			}
		}
		if k := p.next(); k.kind != 'w' && k.kind != 's' {
			return fmt.Errorf("line %d: want a dictionary key, got %q", k.line, k.text)
		}
		if _, err := p.expect('='); err != nil {
			return err
		}
		if err := p.value(); err != nil {
			return err
		}
	}
	p.next()
	return nil
}

// metadata parses a parenthesised metadata block into m, collecting references, variant sets and the variant selection into prim when it is not nil.
func (p *parser) metadata(prim *Prim, m map[string]string) error {
	if _, err := p.expect('('); err != nil {
		return err
	}
	for p.peek().kind != ')' {
		t, err := p.expect('w')
		if err != nil {
			return err
		}
		key := t.text
		switch key {
		case "prepend", "append", "add", "delete", "reorder":
			k, err := p.expect('w')
			if err != nil {
				return err
			}
			key += " " + k.text
		}
		if _, err := p.expect('='); err != nil {
			return err
		}
		start := p.pos
		if key == "variants" && prim != nil {
			if _, err := p.expect('{'); err != nil {
				return err
			}
			for p.peek().kind != '}' {
				if typ, err := p.expect('w'); err != nil || typ.text != "string" {
					return fmt.Errorf("line %d: variant selections are strings", typ.line)
				}
				set, err := p.expect('w')
				if err != nil {
					return err
				}
				if _, err := p.expect('='); err != nil {
					return err
				}
				sel, err := p.expect('s')
				if err != nil {
					return err
				}
				prim.Selection[set.text] = sel.text
			}
			p.next()
		} else if err := p.value(); err != nil {
			return err
		}
		var raw []string
		for _, t := range p.toks[start:p.pos] {
			raw = append(raw, t.text)
			if prim == nil {
				continue
			}
			if strings.HasSuffix(key, "references") && t.kind == 'a' {
				prim.References = append(prim.References, t.text)
			}
			if strings.HasSuffix(key, "variantSets") && t.kind == 's' {
				prim.VariantSets = append(prim.VariantSets, t.text)
			}
		}
		m[key] = strings.Join(raw, " ")
	}
	p.next()
	return nil
}

func (p *parser) prim() (*Prim, error) {
	spec, err := p.expect('w')
	if err != nil {
		return nil, err
	}
	if !isSpecifier(spec.text) {
		return nil, fmt.Errorf("line %d: want def, over or class, got %q", spec.line, spec.text)
	}
	prim := &Prim{Specifier: spec.text, Meta: map[string]string{}, Selection: map[string]string{}, Props: map[string]string{}, Variants: map[string][]*Prim{}}
	if p.peek().kind == 'w' {
		prim.Type = p.next().text
	}
	name, err := p.expect('s')
	if err != nil {
		return nil, err
	}
	prim.Name = name.text
	if p.peek().kind == '(' {
		if err := p.metadata(prim, prim.Meta); err != nil {
			return nil, err
		}
	}
	return prim, p.body(prim)
}

// body parses a prim's or variant's braced contents into prim.
func (p *parser) body(prim *Prim) error {
	if _, err := p.expect('{'); err != nil {
		return err
	}
	for p.peek().kind != '}' {
		t := p.peek()
		switch {
		case t.kind == 0:
			return fmt.Errorf("prim %q is not closed", prim.Name)
		case t.kind == 'w' && isSpecifier(t.text):
			c, err := p.prim()
			if err != nil {
				return err
			}
			prim.Children = append(prim.Children, c)
		case t.kind == 'w' && t.text == "variantSet":
			p.next()
			set, err := p.expect('s')
			if err != nil {
				return err
			}
			if _, err := p.expect('='); err != nil {
				return err
			}
			if _, err := p.expect('{'); err != nil {
				return err
			}
			for p.peek().kind != '}' {
				vn, err := p.expect('s')
				if err != nil {
					return err
				}
				v := &Prim{Specifier: "variant", Name: vn.text, Meta: map[string]string{}, Selection: map[string]string{}, Props: map[string]string{}, Variants: map[string][]*Prim{}}
				if p.peek().kind == '(' {
					if err := p.metadata(v, v.Meta); err != nil {
						return err
					}
				}
				if err := p.body(v); err != nil {
					return err
				}
				prim.Variants[set.text] = append(prim.Variants[set.text], v)
			}
			p.next()
		default:
			if err := p.property(prim); err != nil {
				return err
			}
		}
	}
	p.next()
	return nil
}

// property parses an attribute or relationship: [custom] [uniform] type[[]] name [= value] [(metadata)], or rel name [= target].
func (p *parser) property(prim *Prim) error {
	t := p.next()
	for t.kind == 'w' && (t.text == "custom" || t.text == "uniform" || t.text == "varying" || t.text == "config") {
		t = p.next()
	}
	if t.kind != 'w' {
		return fmt.Errorf("line %d: unexpected %q in prim %q", t.line, t.text, prim.Name)
	}
	if t.text != "rel" && p.peek().kind == '[' {
		p.next()
		if _, err := p.expect(']'); err != nil {
			return err
		}
	}
	name, err := p.expect('w')
	if err != nil {
		return err
	}
	value := ""
	if p.peek().kind == '=' {
		p.next()
		start := p.pos
		if err := p.value(); err != nil {
			return err
		}
		var raw []string
		for _, t := range p.toks[start:p.pos] {
			if t.kind == 'p' {
				raw = append(raw, "<"+t.text+">")
			} else {
				raw = append(raw, t.text)
			}
		}
		value = strings.Join(raw, " ")
	}
	if p.peek().kind == '(' {
		if err := p.metadata(nil, map[string]string{}); err != nil {
			return err
		}
	}
	if _, dup := prim.Props[name.text]; dup {
		return fmt.Errorf("line %d: prim %q authors %s twice", name.line, prim.Name, name.text)
	}
	prim.Props[name.text] = value
	return nil
}
