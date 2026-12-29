package formspec

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// SchemaDraft is the JSON Schema dialect JSONSchema writes.
const SchemaDraft = "https://json-schema.org/draft/2020-12/schema"

// JSONSchema returns the format's JSON Schema (draft 2020-12) as indented JSON: the root object inline, every other object under $defs; a List format is a list of its root object, a Map format a mapping of names to it and a BareKey format either form, the root then under $defs too. Arithmetic expressions are strings; the schema checks keys, types and enums, while ranges and cross-key rules stay with kiln's diagnostics.
func JSONSchema(f *Format) ([]byte, error) {
	objs := f.Objects()
	var root map[string]any
	switch {
	case f.List:
		// A list file keeps its item object under $defs with the rest.
		root = map[string]any{"type": "array", "items": typeSchema(Ref(f.Root), f.Exprs), "minItems": 1}
	case f.Map:
		root = map[string]any{"type": "object", "additionalProperties": typeSchema(Ref(f.Root), f.Exprs)}
	case f.BareKey != "":
		fd, ok := f.Root.Field(f.BareKey)
		if !ok || fd.Type.Kind != KList {
			return nil, fmt.Errorf("formspec: %s: bare key %q is no list key of %s", f.Name, f.BareKey, f.Root.Name)
		}
		root = map[string]any{"anyOf": []any{typeSchema(Ref(f.Root), f.Exprs), typeSchema(fd.Type, f.Exprs)}}
	default:
		root = objectSchema(f.Root, f.Exprs)
		objs = objs[1:]
	}
	root["$schema"] = SchemaDraft
	root["$id"] = "https://kiln.nsgo.dev/schema/" + f.Name + ".json"
	root["title"] = f.Title
	defs := map[string]any{}
	for _, o := range objs {
		defs[o.Name] = objectSchema(o, f.Exprs)
	}
	if len(defs) > 0 {
		root["$defs"] = defs
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// objectSchema is o's schema; with exprs every number and integer also takes an expression string.
func objectSchema(o *Object, exprs bool) map[string]any {
	props := map[string]any{}
	var req []string
	for _, fd := range o.Fields {
		t := fd.Type
		if fd.Name == o.Tag && len(o.Variants) > 0 && t.Kind == KString && t.Enum == nil {
			t = Enum(o.VariantNames()...)
		}
		s := typeSchema(t, exprs)
		if d := fieldDescription(fd); d != "" {
			s["description"] = d
		}
		if fd.Default != "" {
			s["default"] = defaultValue(fd.Default)
		}
		props[fd.Name] = s
		for _, a := range fd.Aliases {
			props[a] = aliasSchema(fd, s)
		}
		if fd.Required {
			req = append(req, fd.Name)
		}
	}
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(req) > 0 {
		s["required"] = req
	}
	if o.Doc != "" {
		s["description"] = o.Doc
	}
	if len(o.Variants) > 0 {
		var vs []string
		for _, v := range o.Variants {
			vs = append(vs, variantText(o, v))
		}
		d := o.Doc
		if d != "" {
			d += " "
		}
		s["description"] = d + o.Tag + ": " + strings.Join(vs, "; ")
	}
	return s
}

// aliasSchema is the schema of an alias key: the same type as the field it names, without repeating its description.
func aliasSchema(fd Field, s map[string]any) map[string]any {
	a := map[string]any{}
	for k, v := range s {
		if k != "description" && k != "default" {
			a[k] = v
		}
	}
	a["description"] = "Alias of " + fd.Name + "."
	return a
}

func fieldDescription(fd Field) string {
	var parts []string
	if fd.Doc != "" {
		parts = append(parts, fd.Doc)
	}
	if fd.Unit != "" {
		parts = append(parts, "Unit: "+fd.Unit+".")
	}
	return strings.Join(parts, " ")
}

// defaultValue is the JSON value of a default written as YAML: a number or boolean as such, anything else as a string.
func defaultValue(s string) any {
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v
	}
	if b, err := strconv.ParseBool(s); err == nil {
		return b
	}
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return s
}

func typeSchema(t *Type, exprs bool) map[string]any {
	switch t.Kind {
	case KString:
		s := map[string]any{"type": "string"}
		if len(t.Enum) > 0 {
			s["enum"] = t.Enum
		}
		return s
	case KNumber:
		if exprs {
			return map[string]any{"type": []string{"number", "string"}}
		}
		return map[string]any{"type": "number"}
	case KInteger:
		if exprs {
			return map[string]any{"type": []string{"integer", "string"}}
		}
		return map[string]any{"type": "integer"}
	case KBool:
		return map[string]any{"type": "boolean"}
	case KExpr:
		return map[string]any{"type": []string{"number", "string"}}
	case KList:
		s := map[string]any{"type": "array", "items": typeSchema(t.Elem, exprs)}
		if t.Len > 0 {
			s["minItems"], s["maxItems"] = t.Len, t.Len
		}
		return s
	case KTuple:
		items := make([]any, len(t.Items))
		for i, it := range t.Items {
			items[i] = typeSchema(it, exprs)
		}
		return map[string]any{"type": "array", "prefixItems": items, "items": false, "minItems": len(t.Items)}
	case KMap:
		return map[string]any{"type": "object", "additionalProperties": typeSchema(t.Elem, exprs)}
	case KObject:
		return map[string]any{"$ref": "#/$defs/" + t.Obj.Name}
	case KAnyOf:
		alts := make([]any, len(t.Alts))
		for i, a := range t.Alts {
			alts[i] = typeSchema(a, exprs)
		}
		return map[string]any{"anyOf": alts}
	case KAny:
		return map[string]any{}
	}
	panic("formspec: unknown kind")
}
