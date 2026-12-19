// Package formspectest holds the checks tests use to hold formspec descriptions to the code: a small JSON Schema checker for the subset formspec.JSONSchema writes, and the string cases of a parser's switch statements.
package formspectest

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Validate checks doc, a value as yaml.v3 decodes a file into any, against the JSON Schema document schema. It supports $ref into $defs, type, enum, properties, additionalProperties, required, items, prefixItems, minItems, maxItems and anyOf, and reports any other validation keyword as an error so a schema it cannot check never passes. It returns one message per problem, each with the JSON pointer of the value.
func Validate(schema []byte, doc any) []string {
	var root map[string]any
	if err := json.Unmarshal(schema, &root); err != nil {
		return []string{err.Error()}
	}
	c := &checker{root: root}
	c.check(root, doc, "")
	return c.errs
}

type checker struct {
	root map[string]any
	errs []string
}

var annotations = []string{"$schema", "$id", "$defs", "title", "description", "default"}

func (c *checker) fail(ptr, format string, args ...any) {
	if ptr == "" {
		ptr = "/"
	}
	c.errs = append(c.errs, ptr+": "+fmt.Sprintf(format, args...))
}

func (c *checker) resolve(ref string) map[string]any {
	name, ok := strings.CutPrefix(ref, "#/$defs/")
	if !ok {
		return nil
	}
	defs, _ := c.root["$defs"].(map[string]any)
	s, _ := defs[name].(map[string]any)
	return s
}

func (c *checker) check(s map[string]any, v any, ptr string) {
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch k {
		case "$ref":
			target := c.resolve(s[k].(string))
			if target == nil {
				c.fail(ptr, "unresolved $ref %v", s[k])
				continue
			}
			c.check(target, v, ptr)
		case "type":
			var ts []string
			switch t := s[k].(type) {
			case string:
				ts = []string{t}
			case []any:
				for _, x := range t {
					ts = append(ts, x.(string))
				}
			}
			if !slices.ContainsFunc(ts, func(t string) bool { return isType(v, t) }) {
				c.fail(ptr, "%s is not %s", describe(v), strings.Join(ts, " or "))
				return
			}
		case "enum":
			if !slices.ContainsFunc(s[k].([]any), func(e any) bool { return equal(e, v) }) {
				c.fail(ptr, "%s is not one of %v", describe(v), s[k])
			}
		case "properties", "additionalProperties", "required":
			c.checkObject(s, v, ptr, k)
		case "items", "prefixItems", "minItems", "maxItems":
			c.checkArray(s, v, ptr, k)
		case "anyOf":
			ok := false
			for _, alt := range s[k].([]any) {
				sub := &checker{root: c.root}
				sub.check(alt.(map[string]any), v, ptr)
				if len(sub.errs) == 0 {
					ok = true
					break
				}
			}
			if !ok {
				c.fail(ptr, "%s matches none of anyOf", describe(v))
			}
		default:
			if !slices.Contains(annotations, k) {
				c.fail(ptr, "unsupported schema keyword %q", k)
			}
		}
	}
}

func (c *checker) checkObject(s map[string]any, v any, ptr, k string) {
	m, ok := asMap(v)
	if !ok {
		return
	}
	props, _ := s["properties"].(map[string]any)
	switch k {
	case "properties":
		for name, val := range m {
			if ps, ok := props[name].(map[string]any); ok {
				c.check(ps, val, ptr+"/"+name)
			}
		}
	case "additionalProperties":
		for _, name := range sortedKeys(m) {
			if _, ok := props[name]; ok {
				continue
			}
			switch ap := s[k].(type) {
			case bool:
				if !ap {
					c.fail(ptr, "unknown key %q", name)
				}
			case map[string]any:
				c.check(ap, m[name], ptr+"/"+name)
			}
		}
	case "required":
		for _, r := range s[k].([]any) {
			if _, ok := m[r.(string)]; !ok {
				c.fail(ptr, "missing required key %q", r)
			}
		}
	}
}

func (c *checker) checkArray(s map[string]any, v any, ptr, k string) {
	a, ok := v.([]any)
	if !ok {
		return
	}
	prefix, _ := s["prefixItems"].([]any)
	switch k {
	case "prefixItems":
		for i, ps := range prefix {
			if i < len(a) {
				c.check(ps.(map[string]any), a[i], ptr+"/"+strconv.Itoa(i))
			}
		}
	case "items":
		for i := len(prefix); i < len(a); i++ {
			switch is := s[k].(type) {
			case bool:
				if !is {
					c.fail(ptr, "has %d items, want %d", len(a), len(prefix))
					return
				}
			case map[string]any:
				c.check(is, a[i], ptr+"/"+strconv.Itoa(i))
			}
		}
	case "minItems":
		if n := int(s[k].(float64)); len(a) < n {
			c.fail(ptr, "has %d items, want at least %d", len(a), n)
		}
	case "maxItems":
		if n := int(s[k].(float64)); len(a) > n {
			c.fail(ptr, "has %d items, want at most %d", len(a), n)
		}
	}
}

func asMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, x := range m {
			out[fmt.Sprint(k)] = x
		}
		return out, true
	}
	return nil, false
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func isType(v any, t string) bool {
	switch t {
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		_, ok := number(v)
		return ok
	case "integer":
		n, ok := number(v)
		return ok && n == math.Trunc(n)
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		_, ok := asMap(v)
		return ok
	case "null":
		return v == nil
	}
	return false
}

func equal(e, v any) bool {
	if en, ok := number(e); ok {
		vn, ok := number(v)
		return ok && en == vn
	}
	return e == v
}

func describe(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return strconv.Quote(v.(string))
	case []any:
		return "a list"
	}
	if _, ok := asMap(v); ok {
		return "a mapping"
	}
	return fmt.Sprint(v)
}

// SwitchCases returns the non-empty string literal cases, unquoted and sorted, of the switch statements whose tag is written tag (such as key or op.Op) in function or method fn of the Go file path.
func SwitchCases(path, fn, tag string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	found := false
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn || fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok || sw.Tag == nil || types.ExprString(sw.Tag) != tag {
				return true
			}
			found = true
			for _, st := range sw.Body.List {
				for _, e := range st.(*ast.CaseClause).List {
					if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						s, err := strconv.Unquote(lit.Value)
						if err == nil {
							out = append(out, s)
						}
					}
				}
			}
			return true
		})
	}
	if !found {
		return nil, fmt.Errorf("%s: no switch %s in %s", path, tag, fn)
	}
	return Sorted(out), nil
}

// Sorted returns names sorted and without duplicates or the empty string.
func Sorted(names []string) []string {
	out := slices.DeleteFunc(slices.Clone(names), func(s string) bool { return s == "" })
	slices.Sort(out)
	return slices.Compact(out)
}

// CheckFormat reports inconsistencies within a format description: a variant key that names no field of its object, a tag that is no field, or two fields answering to one key.
func CheckFormat(f *formspec.Format) []string {
	var errs []string
	for _, o := range f.Objects() {
		seen := map[string]bool{}
		for _, k := range o.Keys() {
			if seen[k] {
				errs = append(errs, fmt.Sprintf("%s: key %q is declared twice", o.Name, k))
			}
			seen[k] = true
		}
		if len(o.Variants) > 0 && !o.Has(o.Tag) {
			errs = append(errs, fmt.Sprintf("%s: tag %q is no field", o.Name, o.Tag))
		}
		for _, v := range o.Variants {
			for _, p := range v.Params {
				for _, n := range strings.Split(p.Name, "|") {
					if !o.Has(n) {
						errs = append(errs, fmt.Sprintf("%s.%s %s: %q is no field", o.Name, o.Tag, v.Name, n))
					}
				}
			}
		}
	}
	return errs
}

// MissingFromSpec returns the keys of the format's objects, and the names of their variants, that its reference never mentions.
func MissingFromSpec(f *formspec.Format) []string {
	text := formspec.Spec(f)
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool {
		return !(r == '_' || r == '+' || r == '-' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z')
	}) {
		words[w] = true
	}
	var missing []string
	for _, o := range f.Objects() {
		for _, k := range append(o.Keys(), o.VariantNames()...) {
			if !words[k] {
				missing = append(missing, o.Name+"."+k)
			}
		}
	}
	return missing
}
