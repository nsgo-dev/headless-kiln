package formspec

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Note annotates a key FromStruct reflects with what its Go type cannot carry.
type Note struct {
	Default  string
	Unit     string
	Doc      string
	Required bool
	// Enum restricts a string key to these values.
	Enum []string
	// Type replaces the reflected type.
	Type *Type
	// Old is whether the key is still read but no longer described, another having taken its place.
	Old bool
}

// StructOptions configures FromStruct.
type StructOptions struct {
	// Name is an object's name from its Go type's name.
	Name func(goName string) string
	// Types are the types of Go types that decode themselves with UnmarshalYAML.
	Types map[reflect.Type]*Type
	// Notes annotate keys by "GoType.key" and objects by "GoType".
	Notes map[string]Note
}

// FromStruct describes the YAML mapping a strict yaml.v3 decode of Go struct type t reads: one key per exported field with a yaml tag, typed by the field's Go type, so the description always has exactly the keys the decoder accepts. It returns the root object and every object by Go type name, and an error naming any note that matches no key or object.
func FromStruct(t reflect.Type, opts StructOptions) (*Object, map[string]*Object, error) {
	r := &reflector{opts: opts, objs: map[reflect.Type]*Object{}, byName: map[string]*Object{}, used: map[string]bool{}}
	root := r.object(t)
	var unused []string
	for k := range opts.Notes {
		if !r.used[k] {
			unused = append(unused, k)
		}
	}
	if len(unused) > 0 {
		slices.Sort(unused)
		return nil, nil, fmt.Errorf("formspec: notes name no key: %s", strings.Join(unused, ", "))
	}
	return root, r.byName, nil
}

type reflector struct {
	opts   StructOptions
	objs   map[reflect.Type]*Object
	byName map[string]*Object
	used   map[string]bool
}

func (r *reflector) object(t reflect.Type) *Object {
	if o, ok := r.objs[t]; ok {
		return o
	}
	name := t.Name()
	if r.opts.Name != nil {
		name = r.opts.Name(name)
	}
	o := &Object{Name: name}
	r.objs[t] = o
	r.byName[t.Name()] = o
	if n, ok := r.opts.Notes[t.Name()]; ok {
		r.used[t.Name()] = true
		o.Doc = n.Doc
	}
	r.fields(o, t)
	return o
}

func (r *reflector) fields(o *Object, t reflect.Type) {
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		tag, opts, _ := strings.Cut(sf.Tag.Get("yaml"), ",")
		if tag == "-" {
			continue
		}
		if strings.Contains(opts, "inline") {
			r.fields(o, sf.Type)
			continue
		}
		if tag == "" {
			tag = strings.ToLower(sf.Name)
		}
		fd := Field{Name: tag}
		key := t.Name() + "." + tag
		n, noted := r.opts.Notes[key]
		if noted {
			r.used[key] = true
		}
		if n.Type != nil {
			fd.Type = n.Type
		} else {
			fd.Type = r.typeOf(sf.Type)
		}
		if len(n.Enum) > 0 {
			fd.Type = Enum(n.Enum...)
		}
		fd.Default, fd.Unit, fd.Doc, fd.Required, fd.Old = n.Default, n.Unit, n.Doc, n.Required, n.Old
		o.Fields = append(o.Fields, fd)
	}
}

func (r *reflector) typeOf(t reflect.Type) *Type {
	if ty, ok := r.opts.Types[t]; ok {
		return ty
	}
	switch t.Kind() {
	case reflect.Pointer:
		return r.typeOf(t.Elem())
	case reflect.String:
		return Str()
	case reflect.Bool:
		return Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Int()
	case reflect.Float32, reflect.Float64:
		return Num()
	case reflect.Array:
		return Vec(r.typeOf(t.Elem()), t.Len())
	case reflect.Slice:
		return List(r.typeOf(t.Elem()))
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			panic("formspec: map key of " + t.String() + " is not a string")
		}
		return Map(r.typeOf(t.Elem()))
	case reflect.Struct:
		return Ref(r.object(t))
	}
	panic("formspec: cannot describe " + t.String())
}
