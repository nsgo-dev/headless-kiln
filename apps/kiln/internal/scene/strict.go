package scene

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

// yamlKeyed is a type that decodes a mapping itself with UnmarshalYAML and lists the keys that mapping takes, so decodeStrict reports its unknown keys as it does a struct's.
type yamlKeyed interface {
	yamlKeys() []string
}

var (
	yamlUnmarshalerType = reflect.TypeFor[yaml.Unmarshaler]()
	yamlKeyedType       = reflect.TypeFor[yamlKeyed]()
)

// decodeStrict decodes data into out, a pointer to a struct, after replacing its params, seed and numbers written as expressions with their values (applyVars) unless vars is nil, accepting what a yaml.v3 decode with KnownFields accepts, but reports every problem instead of stopping at the first: an unknown key on its line and column with the key it is likely a misspelling or alias of, a fixed-length list of the wrong length on its line (yaml.v3 abandons the decode there), and each type error on its line. format is the `kiln spec` format the fix points to, or "" for a file kiln spec does not describe. The diagnostics are nil when out holds the decoded document.
func decodeStrict(file, format string, data []byte, out any, vars *Vars) []diag.Diagnostic {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: file, Line: yamlErrLine(err.Error()), Message: err.Error()}}
	}
	if len(root.Content) == 0 {
		return nil
	}
	w := strictWalker{file: file, format: format}
	if vars != nil {
		w.ds = applyVars(file, root.Content[0], reflect.TypeOf(out).Elem(), *vars)
	}
	w.walk(root.Content[0], reflect.TypeOf(out).Elem(), "")
	err := root.Content[0].Decode(out)
	var te *yaml.TypeError
	switch {
	case err == nil:
	case errors.As(err, &te):
		for _, msg := range te.Errors {
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Message: msg}
			if m := yamlLineRE.FindStringSubmatch(msg); m != nil {
				d.Line, _ = strconv.Atoi(m[1])
				d.Message = m[2]
			}
			w.ds = append(w.ds, d)
		}
	default:
		w.ds = append(w.ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: file, Line: yamlErrLine(err.Error()), Message: err.Error()})
	}
	diag.Sort(w.ds)
	return w.ds
}

// strictWalker checks a YAML tree against the Go type it decodes into, collecting what yaml.v3 would refuse or stop at.
type strictWalker struct {
	file, format string
	ds           []diag.Diagnostic
}

func (w *strictWalker) schemaErr(n *yaml.Node, field, msg, fix string) {
	w.ds = append(w.ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: w.file, Line: n.Line, Column: n.Column, Field: field, Message: msg, Fix: fix})
}

// walk checks n against t. A list of the wrong length for an array is padded with zero values or truncated in place, so the decode that follows reports the document's other problems instead of stopping there.
func (w *strictWalker) walk(n *yaml.Node, t reflect.Type, field string) {
	n = snapResolveAlias(n)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if pt := reflect.PointerTo(t); pt.Implements(yamlUnmarshalerType) {
		if pt.Implements(yamlKeyedType) && n.Kind == yaml.MappingNode {
			keys := reflect.New(t).Interface().(yamlKeyed).yamlKeys()
			w.mapping(n, field, func(key string) (reflect.Type, bool) { return nil, slices.Contains(keys, key) }, keys)
		}
		return
	}
	switch t.Kind() {
	case reflect.Struct:
		if n.Kind != yaml.MappingNode {
			return
		}
		fields, keys, rest := structKeys(t)
		w.mapping(n, field, func(key string) (reflect.Type, bool) {
			if ft, ok := fields[key]; ok {
				return ft, true
			}
			return rest, rest != nil
		}, keys)
	case reflect.Map:
		if n.Kind == yaml.MappingNode {
			w.mapping(n, field, func(string) (reflect.Type, bool) { return t.Elem(), true }, nil)
		}
	case reflect.Slice:
		if n.Kind == yaml.SequenceNode {
			for i, e := range n.Content {
				w.walk(e, t.Elem(), loaderr.Join(field, i))
			}
		}
	case reflect.Array:
		if n.Kind != yaml.SequenceNode {
			return
		}
		if got := len(n.Content); got != t.Len() {
			name := field[strings.LastIndexAny(field, ".]")+1:]
			w.schemaErr(n, field, fmt.Sprintf("%s must have %d values, got %d", name, t.Len(), got), fmt.Sprintf("write %d values", t.Len()))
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
			w.walk(e, t.Elem(), loaderr.Join(field, i))
		}
	}
}

// mapping checks each key of the mapping n with lookup, which gives the type its value decodes into or reports the key unknown, and follows `<<` merge keys into the mappings they merge.
func (w *strictWalker) mapping(n *yaml.Node, field string, lookup func(string) (reflect.Type, bool), known []string) {
	for k := 0; k+1 < len(n.Content); k += 2 {
		kn, vn := n.Content[k], n.Content[k+1]
		if kn.Kind == yaml.ScalarNode && kn.Value == "<<" && (kn.Tag == "" || kn.Tag == "!" || kn.ShortTag() == "!!merge") {
			vn = snapResolveAlias(vn)
			merged := []*yaml.Node{vn}
			if vn.Kind == yaml.SequenceNode {
				merged = vn.Content
			}
			for _, m := range merged {
				if m = snapResolveAlias(m); m.Kind == yaml.MappingNode {
					w.mapping(m, field, lookup, known)
				}
			}
			continue
		}
		kf := loaderr.Join(field, kn.Value)
		t, ok := lookup(kn.Value)
		if !ok {
			w.schemaErr(kn, kf, fmt.Sprintf("unknown key %q", kn.Value), formspec.UnknownKeyFix(kn.Value, known, w.format))
			continue
		}
		if t != nil {
			w.walk(vn, t, kf)
		}
	}
}

// structKeys returns the keys a strict yaml.v3 decode of struct t accepts with the type each decodes into, in field order, and the element type of an inline map that takes any other key, or nil.
func structKeys(t reflect.Type) (map[string]reflect.Type, []string, reflect.Type) {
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
				sub, subKeys, subRest := structKeys(ft)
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
