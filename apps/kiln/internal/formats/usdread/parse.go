// Package usdread reads Universal Scene Description text layers (.usda, and .usdz packages whose root layer is one) far enough to import the models games ship: prims with their transforms, polygon meshes with their primvars and material subsets, UsdPreviewSurface materials with their UsdUVTexture maps, UsdSkel skeletons, skin bindings, blend shapes and animations, time-sampled transforms, stage units and up axis, and the references, payloads, sublayers and selected variants that compose a stage from several layers. It follows the grammar of OpenUSD's sdf/textFileFormat.yy for that subset, reports what it leaves out as warnings and imports only the standard library.
package usdread

import (
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
)

// Kind is the kind of a parsed Value.
type Kind uint8

const (
	KindNone Kind = iota
	// KindNumber is a number, Num.
	KindNumber
	// KindString is a quoted string, Str.
	KindString
	// KindToken is a bare word other than a number, such as a token or None, Str.
	KindToken
	// KindAsset is an asset path, Str as written and Asset resolved against the layer's directory; Target is the prim path written after it, if any.
	KindAsset
	// KindPath is a prim or property path, Str.
	KindPath
	// KindTuple is a parenthesised tuple, Items.
	KindTuple
	// KindList is a bracketed list, Items.
	KindList
	// KindDict is a dictionary, Dict.
	KindDict
	// KindSamples is a time-sample map: Times and, for each, Items.
	KindSamples
)

// Value is a parsed value of an attribute or a metadata field.
type Value struct {
	Kind   Kind
	Num    float64
	Str    string
	Asset  string
	Target string
	Items  []Value
	Times  []float64
	Dict   map[string]Value
}

// Attr is a property spec: an attribute or, when Rel is set, a relationship.
type Attr struct {
	Name    string
	Type    string // the value type, such as float3, without []
	Array   bool
	Uniform bool
	Rel     bool
	// Default is the default value, nil when the spec authors none.
	Default *Value
	// Connect lists the paths of an attribute's connections; Targets those of a relationship.
	Connect []string
	Targets []string
	// Samples is the attribute's time samples, nil when it has none.
	Samples *Value
	Meta    map[string]Value
}

// Ref is a reference or payload arc of a prim.
type Ref struct {
	// Asset is the layer's path in the stage's file system, resolved against the directory of the layer that wrote the arc; empty for a reference inside that layer.
	Asset string
	// Raw is the asset path as written.
	Raw string
	// Target is the prim path named after the asset, empty for the layer's default prim.
	Target  string
	Payload bool
	// Layer is the layer that wrote the arc, for internal references.
	Layer string
}

// Prim is a prim spec, or after composition the prim composed from its specs.
type Prim struct {
	Specifier string // def, over or class
	Type      string
	Name      string
	Meta      map[string]Value
	Attrs     map[string]*Attr
	AttrOrder []string
	Children  []*Prim
	Refs      []Ref
	// Variants maps each variant set to its variants, each a prim holding what the variant writes; VariantOrder lists the sets as written.
	Variants     map[string]map[string]*Prim
	VariantOrder []string
	// Arcs lists the composition arcs Open does not follow (inherits, specializes), as written.
	Arcs []string
}

// Layer is a parsed text layer.
type Layer struct {
	// Path is the layer's path in its file system.
	Path string
	Meta map[string]Value
	// SubLayers are its sublayers, strongest first, resolved like Ref.Asset.
	SubLayers []string
	Prims     []*Prim
}

// Child returns p's child named name, nil when it has none.
func (p *Prim) Child(name string) *Prim {
	for _, c := range p.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Attr returns p's property named name, nil when it has none.
func (p *Prim) Attr(name string) *Attr {
	if p == nil {
		return nil
	}
	return p.Attrs[name]
}

// Value returns the attribute's default value or, without one, its first time sample; nil when it has neither.
func (a *Attr) Value() *Value {
	if a == nil {
		return nil
	}
	if a.Default != nil {
		return a.Default
	}
	if a.Samples != nil && len(a.Samples.Items) > 0 {
		return &a.Samples.Items[0]
	}
	return nil
}

// Floats flattens v's numbers, tuples and lists into one slice, nil when it holds anything else.
func (v *Value) Floats() []float64 {
	if v == nil {
		return nil
	}
	var out []float64
	var walk func(v *Value) bool
	walk = func(v *Value) bool {
		switch v.Kind {
		case KindNumber:
			out = append(out, v.Num)
		case KindTuple, KindList:
			for i := range v.Items {
				if !walk(&v.Items[i]) {
					return false
				}
			}
		default:
			return false
		}
		return true
	}
	if !walk(v) {
		return nil
	}
	return out
}

// Text returns a string, token or asset value's text, "" for anything else.
func (v *Value) Text() string {
	if v == nil {
		return ""
	}
	switch v.Kind {
	case KindString, KindToken, KindAsset, KindPath:
		return v.Str
	}
	return ""
}

// maxNesting bounds how deeply tuples, lists, dictionaries and prims may nest, so a hostile file cannot exhaust the stack.
const maxNesting = 256

type parser struct {
	lex   *lexer
	tok   token
	dir   string
	layer string
	depth int
}

// Parse parses a text layer. name is its path in the stage's file system, against whose directory asset paths are resolved.
func Parse(data []byte, name string) (*Layer, error) {
	src := string(data)
	if !strings.HasPrefix(src, "#usda ") {
		if strings.HasPrefix(src, "PXR-USDC") {
			return nil, fmt.Errorf("%s: %w", name, ErrCrate)
		}
		return nil, fmt.Errorf("%s: not a USD text layer (it does not start with #usda)", name)
	}
	nl := strings.IndexByte(src, '\n')
	if nl < 0 {
		nl = len(src)
	}
	if v := strings.TrimSpace(src[len("#usda "):nl]); v != "1.0" {
		return nil, fmt.Errorf("%s: USD text version %q, want 1.0", name, v)
	}
	p := &parser{lex: &lexer{src: src, pos: nl, line: 1}, dir: path.Dir(name), layer: name}
	l := &Layer{Path: name, Meta: map[string]Value{}}
	if err := p.advance(); err != nil {
		return nil, p.wrap(err)
	}
	if p.tok.kind == '(' {
		if err := p.layerMeta(l); err != nil {
			return nil, p.wrap(err)
		}
	}
	for p.tok.kind != tokEOF {
		prim, err := p.prim()
		if err != nil {
			return nil, p.wrap(err)
		}
		l.Prims = append(l.Prims, prim)
	}
	return l, nil
}

func (p *parser) wrap(err error) error {
	return fmt.Errorf("%s:%d: %w", p.layer, p.tok.line, err)
}

func (p *parser) advance() error {
	t, err := p.lex.next()
	if err != nil {
		return err
	}
	p.tok = t
	return nil
}

func (p *parser) expect(kind byte) error {
	if p.tok.kind != kind {
		return fmt.Errorf("want %s, got %s", describe(kind, ""), describe(p.tok.kind, p.tok.text))
	}
	return p.advance()
}

func (p *parser) word() (string, error) {
	if p.tok.kind != tokWord {
		return "", fmt.Errorf("want a name, got %s", describe(p.tok.kind, p.tok.text))
	}
	w := p.tok.text
	return w, p.advance()
}

func (p *parser) nest() error {
	p.depth++
	if p.depth > maxNesting {
		return fmt.Errorf("nested more than %d deep", maxNesting)
	}
	return nil
}

// layerMeta parses the layer's metadata block.
func (p *parser) layerMeta(l *Layer) error {
	return p.metaBlock(func(op, key string, v Value) {
		if key == "subLayers" {
			for _, it := range listItems(v) {
				if it.Kind == KindAsset {
					l.SubLayers = append(l.SubLayers, it.Asset)
				}
			}
			return
		}
		l.Meta[key] = v
	})
}

// metaBlock parses a parenthesised metadata block, calling f with each field's list op ("" when none), key and value; a bare string is the doc field.
func (p *parser) metaBlock(f func(op, key string, v Value)) error {
	if err := p.expect('('); err != nil {
		return err
	}
	if err := p.nest(); err != nil {
		return err
	}
	defer func() { p.depth-- }()
	for p.tok.kind != ')' {
		switch p.tok.kind {
		case tokEOF:
			return fmt.Errorf("unterminated metadata")
		case ';':
			if err := p.advance(); err != nil {
				return err
			}
			continue
		case tokString:
			f("", "doc", Value{Kind: KindString, Str: p.tok.text})
			if err := p.advance(); err != nil {
				return err
			}
			continue
		}
		key, err := p.word()
		if err != nil {
			return err
		}
		op := ""
		switch key {
		case "prepend", "append", "add", "delete", "reorder":
			op = key
			if key, err = p.word(); err != nil {
				return err
			}
		}
		var v Value
		if p.tok.kind == '=' {
			if err := p.advance(); err != nil {
				return err
			}
			if v, err = p.value(true); err != nil {
				return err
			}
		}
		f(op, key, v)
	}
	return p.advance()
}

// prim parses a prim spec: specifier, optional type, name, optional metadata and its body.
func (p *parser) prim() (*Prim, error) {
	if err := p.nest(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	spec, err := p.word()
	if err != nil {
		return nil, err
	}
	if spec != "def" && spec != "over" && spec != "class" {
		return nil, fmt.Errorf("want def, over or class, got %q", spec)
	}
	prim := &Prim{Specifier: spec, Meta: map[string]Value{}, Attrs: map[string]*Attr{}}
	if p.tok.kind == tokWord {
		prim.Type = p.tok.text
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	if p.tok.kind != tokString {
		return nil, fmt.Errorf("want the prim's quoted name, got %s", describe(p.tok.kind, p.tok.text))
	}
	prim.Name = p.tok.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind == '(' {
		if err := p.metaBlock(func(op, key string, v Value) { p.primMeta(prim, op, key, v) }); err != nil {
			return nil, err
		}
	}
	if err := p.primBody(prim); err != nil {
		return nil, err
	}
	return prim, nil
}

// primMeta records one metadata field of prim: composition arcs as Refs or Arcs, the rest in Meta.
func (p *parser) primMeta(prim *Prim, op, key string, v Value) {
	switch key {
	case "references", "payload":
		if op == "delete" || op == "reorder" {
			return
		}
		for _, it := range listItems(v) {
			switch it.Kind {
			case KindAsset:
				prim.Refs = append(prim.Refs, Ref{Asset: it.Asset, Raw: it.Str, Target: it.Target, Payload: key == "payload", Layer: p.layer})
			case KindPath:
				prim.Refs = append(prim.Refs, Ref{Target: it.Str, Payload: key == "payload", Layer: p.layer})
			}
		}
	case "inherits", "specializes":
		if op != "delete" && v.Kind != KindNone && v.Kind != KindToken {
			prim.Arcs = append(prim.Arcs, key)
		}
	default:
		prim.Meta[key] = v
	}
}

// primBody parses the braces of a prim (or a variant): properties, child prims, variant sets and reorder statements.
func (p *parser) primBody(prim *Prim) error {
	if err := p.expect('{'); err != nil {
		return err
	}
	for p.tok.kind != '}' {
		if p.tok.kind == tokEOF {
			return fmt.Errorf("prim %q is not closed", prim.Name)
		}
		if p.tok.kind == ';' {
			if err := p.advance(); err != nil {
				return err
			}
			continue
		}
		if p.tok.kind != tokWord {
			return fmt.Errorf("want a property or prim in %q, got %s", prim.Name, describe(p.tok.kind, p.tok.text))
		}
		switch p.tok.text {
		case "def", "over", "class":
			c, err := p.prim()
			if err != nil {
				return err
			}
			addChild(prim, c)
		case "variantSet":
			if err := p.variantSet(prim); err != nil {
				return err
			}
		case "reorder":
			// reorder nameChildren / properties = [...]: order only.
			if err := p.advance(); err != nil {
				return err
			}
			if _, err := p.word(); err != nil {
				return err
			}
			if err := p.expect('='); err != nil {
				return err
			}
			if _, err := p.value(false); err != nil {
				return err
			}
		default:
			if err := p.property(prim); err != nil {
				return err
			}
		}
	}
	return p.advance()
}

// addChild adds c to prim, merging it into a child of the same name a layer writes twice.
func addChild(prim *Prim, c *Prim) {
	if old := prim.Child(c.Name); old != nil {
		mergeInto(old, c)
		return
	}
	prim.Children = append(prim.Children, c)
}

// variantSet parses variantSet "name" = { "variant" (meta)? { body } ... }.
func (p *parser) variantSet(prim *Prim) error {
	if err := p.advance(); err != nil {
		return err
	}
	if p.tok.kind != tokString {
		return fmt.Errorf("want the variant set's quoted name, got %s", describe(p.tok.kind, p.tok.text))
	}
	set := p.tok.text
	if err := p.advance(); err != nil {
		return err
	}
	if err := p.expect('='); err != nil {
		return err
	}
	if err := p.expect('{'); err != nil {
		return err
	}
	if prim.Variants == nil {
		prim.Variants = map[string]map[string]*Prim{}
	}
	if prim.Variants[set] == nil {
		prim.Variants[set] = map[string]*Prim{}
		prim.VariantOrder = append(prim.VariantOrder, set)
	}
	for p.tok.kind != '}' {
		if p.tok.kind != tokString {
			return fmt.Errorf("want a quoted variant name in variant set %q, got %s", set, describe(p.tok.kind, p.tok.text))
		}
		v := &Prim{Specifier: "over", Name: p.tok.text, Meta: map[string]Value{}, Attrs: map[string]*Attr{}}
		if err := p.advance(); err != nil {
			return err
		}
		if p.tok.kind == '(' {
			if err := p.metaBlock(func(op, key string, val Value) { p.primMeta(v, op, key, val) }); err != nil {
				return err
			}
		}
		if err := p.nest(); err != nil {
			return err
		}
		if err := p.primBody(v); err != nil {
			return err
		}
		p.depth--
		prim.Variants[set][v.Name] = v
	}
	return p.advance()
}

// property parses an attribute or relationship spec.
func (p *parser) property(prim *Prim) error {
	a := &Attr{}
	listOp := ""
qualifiers:
	for p.tok.kind == tokWord {
		switch p.tok.text {
		case "custom", "varying", "config":
		case "uniform":
			a.Uniform = true
		case "prepend", "append", "add", "delete", "reorder":
			listOp = p.tok.text
		default:
			break qualifiers
		}
		if err := p.advance(); err != nil {
			return err
		}
	}
	t, err := p.word()
	if err != nil {
		return err
	}
	if t == "rel" {
		a.Rel = true
	} else {
		a.Type = t
		if p.tok.kind == '[' {
			if err := p.advance(); err != nil {
				return err
			}
			if err := p.expect(']'); err != nil {
				return err
			}
			a.Array = true
		}
	}
	name := p.tok.text
	switch p.tok.kind {
	case tokWord, tokString:
	default:
		return fmt.Errorf("want a property name after %q, got %s", t, describe(p.tok.kind, p.tok.text))
	}
	if err := p.advance(); err != nil {
		return err
	}
	field := ""
	for _, suffix := range []string{".connect", ".timeSamples", ".default", ".spline"} {
		if strings.HasSuffix(name, suffix) {
			name, field = strings.TrimSuffix(name, suffix), suffix
			break
		}
	}
	a.Name = name
	var v *Value
	if p.tok.kind == '=' {
		if err := p.advance(); err != nil {
			return err
		}
		val, err := p.value(false)
		if err != nil {
			return err
		}
		v = &val
	}
	if p.tok.kind == '(' {
		a.Meta = map[string]Value{}
		if err := p.metaBlock(func(op, key string, val Value) { a.Meta[key] = val }); err != nil {
			return err
		}
	}
	if listOp == "delete" || listOp == "reorder" {
		return nil
	}
	paths := func() []string {
		var out []string
		for _, it := range listItems(*v) {
			if it.Kind == KindPath {
				out = append(out, it.Str)
			}
		}
		return out
	}
	switch {
	case v == nil:
	case a.Rel:
		a.Targets = paths()
	case field == ".connect":
		a.Connect = paths()
	case field == ".timeSamples":
		if v.Kind == KindSamples {
			a.Samples = v
		}
	case field == ".spline":
	default:
		if v.Kind != KindToken || v.Str != "None" {
			a.Default = v
		}
	}
	if old := prim.Attrs[name]; old != nil {
		// A layer may author a value and its connection as two specs of one attribute.
		mergeAttr(old, a)
		return nil
	}
	prim.Attrs[name] = a
	prim.AttrOrder = append(prim.AttrOrder, name)
	return nil
}

// listItems returns a list's items, or v itself when it is a single value.
func listItems(v Value) []Value {
	if v.Kind == KindList {
		return v.Items
	}
	if v.Kind == KindNone {
		return nil
	}
	return []Value{v}
}

// value parses one value. inList lets an asset take the layer offset written after it in a sublayer or reference list.
func (p *parser) value(inList bool) (Value, error) {
	t := p.tok
	switch t.kind {
	case tokWord:
		if err := p.advance(); err != nil {
			return Value{}, err
		}
		if n, ok := parseNumber(t.text); ok {
			return Value{Kind: KindNumber, Num: n}, nil
		}
		return Value{Kind: KindToken, Str: t.text}, nil
	case tokString:
		return Value{Kind: KindString, Str: t.text}, p.advance()
	case tokPath:
		return Value{Kind: KindPath, Str: t.text}, p.advance()
	case tokAsset:
		v := Value{Kind: KindAsset, Str: t.text, Asset: p.resolve(t.text)}
		if err := p.advance(); err != nil {
			return Value{}, err
		}
		if p.tok.kind == tokPath {
			v.Target = p.tok.text
			if err := p.advance(); err != nil {
				return Value{}, err
			}
		}
		if inList && p.tok.kind == '(' {
			// A layer offset or reference metadata, which the import does not apply.
			if err := p.metaBlock(func(string, string, Value) {}); err != nil {
				return Value{}, err
			}
		}
		return v, nil
	case '(', '[':
		if err := p.nest(); err != nil {
			return Value{}, err
		}
		defer func() { p.depth-- }()
		closer := byte(')')
		v := Value{Kind: KindTuple}
		if t.kind == '[' {
			closer, v.Kind = ']', KindList
		}
		if err := p.advance(); err != nil {
			return Value{}, err
		}
		for p.tok.kind != closer {
			if p.tok.kind == tokEOF {
				return Value{}, fmt.Errorf("unterminated %s", describe(t.kind, ""))
			}
			it, err := p.value(t.kind == '[' || inList)
			if err != nil {
				return Value{}, err
			}
			v.Items = append(v.Items, it)
			if p.tok.kind == ',' {
				if err := p.advance(); err != nil {
					return Value{}, err
				}
			} else if p.tok.kind != closer {
				return Value{}, fmt.Errorf("want , or %s, got %s", describe(closer, ""), describe(p.tok.kind, p.tok.text))
			}
		}
		return v, p.advance()
	case '{':
		return p.braces()
	}
	return Value{}, fmt.Errorf("want a value, got %s", describe(t.kind, t.text))
}

// braces parses a dictionary or a time-sample map.
func (p *parser) braces() (Value, error) {
	if err := p.nest(); err != nil {
		return Value{}, err
	}
	defer func() { p.depth-- }()
	if err := p.advance(); err != nil {
		return Value{}, err
	}
	if p.tok.kind == tokWord {
		if _, ok := parseNumber(p.tok.text); ok {
			return p.samples()
		}
	}
	v := Value{Kind: KindDict, Dict: map[string]Value{}}
	for p.tok.kind != '}' {
		switch p.tok.kind {
		case tokEOF:
			return Value{}, fmt.Errorf("unterminated dictionary")
		case ';', ',':
			if err := p.advance(); err != nil {
				return Value{}, err
			}
			continue
		}
		// type[] key = value, the key a name or a string.
		if _, err := p.word(); err != nil {
			return Value{}, err
		}
		if p.tok.kind == '[' {
			if err := p.advance(); err != nil {
				return Value{}, err
			}
			if err := p.expect(']'); err != nil {
				return Value{}, err
			}
		}
		if p.tok.kind != tokWord && p.tok.kind != tokString {
			return Value{}, fmt.Errorf("want a dictionary key, got %s", describe(p.tok.kind, p.tok.text))
		}
		key := p.tok.text
		if err := p.advance(); err != nil {
			return Value{}, err
		}
		if err := p.expect('='); err != nil {
			return Value{}, err
		}
		it, err := p.value(false)
		if err != nil {
			return Value{}, err
		}
		v.Dict[key] = it
	}
	return v, p.advance()
}

// samples parses time: value pairs up to the closing brace.
func (p *parser) samples() (Value, error) {
	v := Value{Kind: KindSamples}
	for p.tok.kind != '}' {
		if p.tok.kind == tokEOF {
			return Value{}, fmt.Errorf("unterminated time samples")
		}
		if p.tok.kind == ',' {
			if err := p.advance(); err != nil {
				return Value{}, err
			}
			continue
		}
		n, ok := parseNumber(p.tok.text)
		if p.tok.kind != tokWord || !ok {
			return Value{}, fmt.Errorf("want a sample time, got %s", describe(p.tok.kind, p.tok.text))
		}
		if err := p.advance(); err != nil {
			return Value{}, err
		}
		if err := p.expect(':'); err != nil {
			return Value{}, err
		}
		it, err := p.value(false)
		if err != nil {
			return Value{}, err
		}
		v.Times = append(v.Times, n)
		v.Items = append(v.Items, it)
	}
	return v, p.advance()
}

// resolve turns an asset path into a path in the stage's file system, relative to the layer that wrote it; a path into a package (pkg.usdz[file]) resolves to the file inside it, which is only readable when pkg is the package being read.
func (p *parser) resolve(asset string) string {
	a := strings.ReplaceAll(asset, "\\", "/")
	if i := strings.IndexByte(a, '['); i >= 0 && strings.HasSuffix(a, "]") {
		a = a[i+1 : len(a)-1]
	}
	if a == "" {
		return ""
	}
	if path.IsAbs(a) {
		return path.Clean(strings.TrimPrefix(a, "/"))
	}
	return path.Clean(path.Join(p.dir, a))
}

func parseNumber(s string) (float64, bool) {
	switch s {
	case "inf":
		return math.Inf(1), true
	case "-inf":
		return math.Inf(-1), true
	case "nan":
		return math.NaN(), true
	}
	if s == "" || !(s[0] >= '0' && s[0] <= '9' || s[0] == '-' || s[0] == '+' || s[0] == '.') {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	return n, err == nil
}
