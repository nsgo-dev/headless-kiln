package scenesculpt

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// yamlKeyed is a type that decodes a mapping itself with UnmarshalYAML and lists the keys that mapping takes, so decodeStrict reports its unknown keys as it does a struct's.
type yamlKeyed interface {
	yamlKeys() []string
}

var (
	YamlUnmarshalerType = reflect.TypeFor[yaml.Unmarshaler]()
	yamlKeyedType       = reflect.TypeFor[yamlKeyed]()
	sculptPrimitiveType = reflect.TypeFor[SculptPrimitive]()
)

// strictWalker checks a YAML tree against the Go type it decodes into, collecting what yaml.v3 would refuse or stop at.
type StrictWalker struct {
	File, Format string `json:"-" yaml:"-" xml:"-"`
	Ds           []diag.Diagnostic
}

func (w *StrictWalker) schemaErr(n *yaml.Node, field, msg, fix string) {
	w.Ds = append(w.Ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: w.File, Line: n.Line, Column: n.Column, Field: field, Message: msg, Fix: fix})
}

// walk checks n against t. A list of the wrong length for an array is padded with zero values or truncated in place, so the decode that follows reports the document's other problems instead of stopping there.
func (w *StrictWalker) Walk(n *yaml.Node, t reflect.Type, field string) {
	n = SnapResolveAlias(n)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if pt := reflect.PointerTo(t); pt.Implements(YamlUnmarshalerType) {
		if pt.Implements(yamlKeyedType) && n.Kind == yaml.MappingNode {
			keys := reflect.New(t).Interface().(yamlKeyed).yamlKeys()
			fields, _, _ := StructKeys(t)
			w.Mapping(n, field, func(key string) (reflect.Type, bool) {
				// A list of mappings that decode themselves too, such as a gradient's stops, is checked item by item.
				if ft := fields[key]; ft != nil && (ft.Implements(yamlKeyedType) || ft.Kind() == reflect.Slice && reflect.PointerTo(ft.Elem()).Implements(yamlKeyedType)) {
					return ft, true
				}
				return nil, slices.Contains(keys, key)
			}, keys)
		}
		return
	}
	switch t.Kind() {
	case reflect.String:
		what := map[yaml.Kind]string{yaml.SequenceNode: "a list", yaml.MappingNode: "a mapping"}[n.Kind]
		if what != "" {
			name := field[strings.LastIndexAny(field, ".]")+1:]
			w.schemaErr(n, field, fmt.Sprintf("%s must be text, not %s", name, what), formspec.TextFix(name, n))
			_ = n.Encode("")
		}
	case reflect.Bool, reflect.Int, reflect.Int64, reflect.Float64:
		if n.Decode(reflect.New(t).Interface()) == nil {
			return
		}
		name := field[strings.LastIndexAny(field, ".]")+1:]
		want, fix := "a number", ""
		switch t.Kind() {
		case reflect.Bool:
			want, fix = "true or false", fmt.Sprintf("write %s: true or %[1]s: false", name)
			if name == "mirror" {
				fix = "write mirror: true here, and the plane once at the top of the file, as in mirror: x"
			}
		case reflect.Int, reflect.Int64:
			want = "a whole number"
		}
		got := map[yaml.Kind]string{yaml.SequenceNode: "a list", yaml.MappingNode: "a mapping"}[n.Kind]
		if got == "" {
			got = strconv.Quote(n.Value)
		}
		w.schemaErr(n, field, fmt.Sprintf("%s must be %s, not %s", name, want, got), fix)
		_ = n.Encode(reflect.Zero(t).Interface())
	case reflect.Struct:
		if n.Kind != yaml.MappingNode {
			return
		}
		fields, keys, rest := StructKeys(t)
		from := len(w.Ds)
		w.Mapping(n, field, func(key string) (reflect.Type, bool) {
			if ft, ok := fields[key]; ok {
				return ft, true
			}
			return rest, rest != nil
		}, keys)
		if t == sculptPrimitiveType {
			w.unknownPrimitiveKeys(n, field, from)
		}
	case reflect.Map:
		if n.Kind == yaml.MappingNode {
			w.Mapping(n, field, func(string) (reflect.Type, bool) { return t.Elem(), true }, nil)
		}
	case reflect.Slice:
		if n.Kind == yaml.SequenceNode {
			for i, e := range n.Content {
				w.Walk(e, t.Elem(), loaderr.Join(field, i))
			}
		}
	case reflect.Array:
		if n.Kind != yaml.SequenceNode {
			if n.Kind == yaml.ScalarNode && n.ShortTag() != "!!null" {
				name := field[strings.LastIndexAny(field, ".]")+1:]
				w.schemaErr(n, field, fmt.Sprintf("%s must be a list of %d values, got %q", name, t.Len(), n.Value), formspec.VectorFix(n, field, t.Len()))
				_ = n.Encode(reflect.Zero(t).Interface())
			}
			return
		}
		if got := len(n.Content); got != t.Len() {
			name := field[strings.LastIndexAny(field, ".]")+1:]
			w.schemaErr(n, field, fmt.Sprintf("%s must have %d values, got %d", name, t.Len(), got), formspec.VectorFix(n, field, t.Len()))
			if got > t.Len() {
				n.Content = n.Content[:t.Len()]
			}
			for len(n.Content) < t.Len() {
				var zero yaml.Node
				_ = zero.Encode(reflect.Zero(t.Elem()).Interface())
				n.Content = append(n.Content, &zero)
			}
		}
		for i, e := range n.Content {
			w.Walk(e, t.Elem(), loaderr.Join(field, i))
		}
	}
}

// mapping checks each key of the mapping n with lookup, which gives the type its value decodes into or reports the key unknown, and follows `<<` merge keys into the mappings they merge.
func (w *StrictWalker) Mapping(n *yaml.Node, field string, lookup func(string) (reflect.Type, bool), known []string) {
	for k := 0; k+1 < len(n.Content); k += 2 {
		kn, vn := n.Content[k], n.Content[k+1]
		if kn.Kind == yaml.ScalarNode && kn.Value == "<<" && (kn.Tag == "" || kn.Tag == "!" || kn.ShortTag() == "!!merge") {
			vn = SnapResolveAlias(vn)
			merged := []*yaml.Node{vn}
			if vn.Kind == yaml.SequenceNode {
				merged = vn.Content
			}
			for _, m := range merged {
				if m = SnapResolveAlias(m); m.Kind == yaml.MappingNode {
					w.Mapping(m, field, lookup, known)
				}
			}
			continue
		}
		kf := loaderr.Join(field, kn.Value)
		t, ok := lookup(kn.Value)
		if !ok {
			w.schemaErr(kn, kf, fmt.Sprintf("unknown key %q", kn.Value), formspec.UnknownKeyFix(kn.Value, known, w.Format))
			continue
		}
		if t != nil {
			w.Walk(vn, t, kf)
		}
	}
}

// structKeys returns the keys a strict yaml.v3 decode of struct t accepts with the type each decodes into, in field order, and the element type of an inline map that takes any other key, or nil.
func StructKeys(t reflect.Type) (map[string]reflect.Type, []string, reflect.Type) {
	fields := map[string]reflect.Type{}
	var keys []string
	var rest reflect.Type
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("yaml")
		if tag == "-" || (!f.IsExported() && !f.Anonymous) {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if strings.Contains(","+opts+",", ",inline,") {
			switch ft := f.Type; ft.Kind() {
			case reflect.Map:
				rest = ft.Elem()
			case reflect.Struct, reflect.Pointer:
				for ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				sub, subKeys, subRest := StructKeys(ft)
				for _, k := range subKeys {
					fields[k] = sub[k]
				}
				keys = append(keys, subKeys...)
				if subRest != nil {
					rest = subRest
				}
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		fields[name] = f.Type
		keys = append(keys, name)
	}
	return fields, keys, rest
}
