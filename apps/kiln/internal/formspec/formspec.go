// Package formspec describes kiln's YAML authoring formats as data. One description per format drives the parser's key and enum checks, the JSON Schema `kiln schema` writes and the language reference `kiln spec` prints, so the three cannot drift apart.
package formspec

import (
	"slices"
	"strings"
)

// Kind is the YAML value a Type accepts.
type Kind uint8

const (
	KString  Kind = iota // a string, optionally one of Enum
	KNumber              // a number
	KInteger             // an integer
	KBool                // true or false
	KExpr                // a number or an arithmetic expression string
	KList                // a sequence of Elem, of exactly Len items when Len > 0
	KTuple               // a sequence of exactly len(Items) items, each its own type
	KMap                 // a mapping of names to Elem
	KObject              // a mapping of Obj's keys
	KAnyOf               // any one of Alts
	KAny                 // any value, which the format hands on unread
)

// Type is the value a key takes.
type Type struct {
	Kind  Kind
	Enum  []string // KString: the values allowed
	Elem  *Type    // KList, KMap
	Len   int      // KList: exact length, 0 for any
	Items []*Type  // KTuple
	Obj   *Object  // KObject
	Alts  []*Type  // KAnyOf
	// Label replaces the type's name in the language reference.
	Label string
}

// Str is any string.
func Str() *Type { return &Type{Kind: KString} }

// Enum is one of vals.
func Enum(vals ...string) *Type { return &Type{Kind: KString, Enum: vals} }

// Num is a number.
func Num() *Type { return &Type{Kind: KNumber} }

// Int is an integer.
func Int() *Type { return &Type{Kind: KInteger} }

// Bool is true or false.
func Bool() *Type { return &Type{Kind: KBool} }

// Expr is a number or an arithmetic expression.
func Expr() *Type { return &Type{Kind: KExpr} }

// List is a sequence of e.
func List(e *Type) *Type { return &Type{Kind: KList, Elem: e} }

// Vec is a sequence of exactly n values of e.
func Vec(e *Type, n int) *Type { return &Type{Kind: KList, Elem: e, Len: n} }

// Tuple is a sequence of one value of each item type, in order.
func Tuple(items ...*Type) *Type { return &Type{Kind: KTuple, Items: items} }

// Map is a mapping of names to e.
func Map(e *Type) *Type { return &Type{Kind: KMap, Elem: e} }

// Ref is a mapping with o's keys.
func Ref(o *Object) *Type { return &Type{Kind: KObject, Obj: o} }

// Any is any value at all.
func Any() *Type { return &Type{Kind: KAny} }

// AnyOf accepts a value of any of alts.
func AnyOf(alts ...*Type) *Type { return &Type{Kind: KAnyOf, Alts: alts} }

// Labeled sets the name the language reference gives t.
func (t *Type) Labeled(label string) *Type { t.Label = label; return t }

// Field is one key of an Object.
type Field struct {
	Name    string
	Aliases []string
	Type    *Type
	// Required is whether the key must be present.
	Required bool
	// Default is the value an absent key takes, as written in YAML.
	Default string
	// Unit is the unit of a number, such as m, rad or deg.
	Unit string
	Doc  string
	// Old is whether the key is still read but no longer described.
	Old bool
}

// Key is a field named name of type t.
func Key(name string, t *Type) Field { return Field{Name: name, Type: t} }

// Alias adds names the field also answers to.
func (f Field) Alias(names ...string) Field {
	f.Aliases = append(slices.Clone(f.Aliases), names...)
	return f
}

// Def sets the field's default.
func (f Field) Def(v string) Field { f.Default = v; return f }

// In sets the field's unit.
func (f Field) In(unit string) Field { f.Unit = unit; return f }

// Note sets the field's documentation.
func (f Field) Note(doc string) Field { f.Doc = doc; return f }

// Req marks the field required.
func (f Field) Req() Field { f.Required = true; return f }

// Object is a YAML mapping with a fixed set of keys.
type Object struct {
	// Name is the object's name in the reference and its $defs entry in the JSON Schema.
	Name   string
	Doc    string
	Fields []Field
	// Tag names the field that picks one of Variants, such as a primitive's kind; its values are the variants' names and aliases.
	Tag      string
	Variants []Variant
}

// Variant is one value of an Object's Tag and the keys it reads.
type Variant struct {
	Name    string
	Aliases []string
	Params  []Param
	Doc     string
}

// Param is one key a Variant reads, with the default it takes there.
type Param struct {
	Name     string
	Default  string
	Required bool
	Doc      string
	// Type replaces the type of the object's field of the same name.
	Type *Type
}

// P is a param named name defaulting to def ("" for none).
func P(name, def string) Param { return Param{Name: name, Default: def} }

// PReq is a required param.
func PReq(name string) Param { return Param{Name: name, Required: true} }

// PDoc is a param with documentation and no default.
func PDoc(name, doc string) Param { return Param{Name: name, Doc: doc} }

// Field returns the field key names, by its name or an alias.
func (o *Object) Field(key string) (*Field, bool) {
	for i := range o.Fields {
		f := &o.Fields[i]
		if f.Name == key || slices.Contains(f.Aliases, key) {
			return f, true
		}
	}
	return nil, false
}

// Has reports whether key is one of the object's keys or aliases.
func (o *Object) Has(key string) bool {
	_, ok := o.Field(key)
	return ok
}

// Keys returns every key and alias the object accepts, in declaration order.
func (o *Object) Keys() []string {
	var out []string
	for _, f := range o.Fields {
		out = append(out, f.Name)
		out = append(out, f.Aliases...)
	}
	return out
}

// VariantNames returns every name and alias of the object's variants, in declaration order.
func (o *Object) VariantNames() []string {
	var out []string
	for _, v := range o.Variants {
		out = append(out, v.Name)
		out = append(out, v.Aliases...)
	}
	return out
}

// Variant returns the variant name names, by its name or an alias, ignoring case and surrounding space.
func (o *Object) Variant(name string) (*Variant, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for i := range o.Variants {
		v := &o.Variants[i]
		if v.Name == name || slices.Contains(v.Aliases, name) {
			return v, true
		}
	}
	return nil, false
}

// Format is one authoring format.
type Format struct {
	// Name is the format's argument to kiln spec and kiln schema, such as cad.
	Name string
	// Title is the first line of the reference.
	Title string
	// Notes are the conventions the reference states before the keys, one line each.
	Notes []string
	Root  *Object
	// List makes the file a YAML list of Root objects rather than one, as the hooks and sound map files are.
	List bool
	// BareKey names a list key of Root whose items may also make up the whole file as a bare list, as the RBF and IK files take either.
	BareKey string
	// Map makes the file a YAML mapping of names to Root objects rather than one, as the surface type and budget files are.
	Map bool
	// Exprs is whether every number and integer also takes an arithmetic expression string, as in sculpt and assembly files.
	Exprs bool
	// Example is a minimal valid file.
	Example string
}

// Objects returns the objects reachable from the format's root, root first, each once, in the order their keys first name them.
func (f *Format) Objects() []*Object {
	var out []*Object
	seen := map[*Object]bool{}
	var visitType func(t *Type)
	var visit func(o *Object)
	visit = func(o *Object) {
		if o == nil || seen[o] {
			return
		}
		seen[o] = true
		out = append(out, o)
		for _, fd := range o.Fields {
			visitType(fd.Type)
		}
	}
	visitType = func(t *Type) {
		if t == nil {
			return
		}
		switch t.Kind {
		case KObject:
			visit(t.Obj)
		case KList, KMap:
			visitType(t.Elem)
		case KTuple:
			for _, it := range t.Items {
				visitType(it)
			}
		case KAnyOf:
			for _, a := range t.Alts {
				visitType(a)
			}
		}
	}
	visit(f.Root)
	return out
}
