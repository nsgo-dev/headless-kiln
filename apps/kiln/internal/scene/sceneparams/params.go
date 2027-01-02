package sceneparams

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// seedVar is the name the file's effective seed takes in expressions.
const seedVar = "seed"

// exprShape says where a type that decodes itself takes numbers: its own scalar when scalar is set, and every string in its lists and mappings except '#rrggbb' colours and the values of strKeys.
type exprShape struct {
	scalar  bool
	strKeys []string
}

// bareHexRE matches a colour written without its '#', which is no number when it starts with a digit but has a letter.
var bareHexRE = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

// exprOpaque are the self-decoding types of sculpt and assembly files that hold numbers; TestExprOpaqueTypes holds the table to the types the documents reach.
var ExprOpaque = map[reflect.Type]exprShape{
	reflect.TypeFor[scenesculpt.SculptCurve]():       {scalar: true},
	reflect.TypeFor[scenesculpt.SculptRepeatVec]():   {},
	reflect.TypeFor[scenesculpt.SculptRepeatColor](): {},
	reflect.TypeFor[scenesculpt.SculptRepeatAlong](): {},
	reflect.TypeFor[scenesculpt.SculptSnap]():        {strKeys: []string{"mode", "to"}},
	reflect.TypeFor[scenesculpt.SculptCoat]():        {strKeys: []string{"name", "color", "where", "film", "from"}},
	reflect.TypeFor[scenesculpt.SculptGradient]():    {strKeys: []string{"axis", "color", "emissive"}},
	reflect.TypeFor[scenesculpt.SculptFur]():         {scalar: true, strKeys: []string{"colors"}},
	reflect.TypeFor[scenesculpt.SculptStop]():        {strKeys: []string{"color", "emissive"}},
	reflect.TypeFor[scenesculpt.SculptLobes]():       {scalar: true},
	reflect.TypeFor[scenesculpt.SculptRibs]():        {strKeys: []string{"on"}},
	reflect.TypeFor[scenesculpt.SculptJoints]():      {scalar: true},
	reflect.TypeFor[scenesculpt.SculptFolds]():       {scalar: true},
	reflect.TypeFor[scenesculpt.SculptHem]():         {scalar: true, strKeys: []string{"material"}},
	reflect.TypeFor[scenesculpt.SculptOrnament]():    {strKeys: []string{"motif", "color", "material"}},
}

// exprScope evaluates the expressions of one file: its params, then every number written as a string.
type exprScope struct {
	file string
	vars map[string]float64
	seed int64
	ds   []diag.Diagnostic
}

// applyVars resolves the top-level seed and params of the document top, which decodes into t, with v, then replaces every number written as an expression with its value, in place, so the strict decode that follows reads plain numbers on their original lines. Each rand, randint and jitter call is keyed by the field it is written in, with list items named by their name or id key when they have one, so inserting or editing other lines never moves its value.
func applyVars(file string, top *yaml.Node, t reflect.Type, v scenecore3.Vars) []diag.Diagnostic {
	top = scenesculpt.SnapResolveAlias(top)
	s := &exprScope{file: file, vars: map[string]float64{}}
	var paramsNode, seedNode *yaml.Node
	if top.Kind == yaml.MappingNode {
		for k := 0; k+1 < len(top.Content); k += 2 {
			switch top.Content[k].Value {
			case "params":
				paramsNode = scenesculpt.SnapResolveAlias(top.Content[k+1])
			case seedVar:
				seedNode = scenesculpt.SnapResolveAlias(top.Content[k+1])
			}
		}
	}
	switch {
	case v.Seed != nil:
		s.seed = *v.Seed
		if seedNode != nil && seedNode.Kind == yaml.ScalarNode {
			setNumber(seedNode, float64(s.seed), true)
		}
	case seedNode != nil && seedNode.Kind == yaml.ScalarNode:
		if seedNode.Tag == "!!int" {
			s.seed, _ = strconv.ParseInt(seedNode.Value, 10, 64)
		} else if seedNode.Tag == "!!str" {
			s.Number(seedNode, seedVar, seedVar, true)
			s.seed, _ = strconv.ParseInt(seedNode.Value, 10, 64)
		}
	}
	s.vars[seedVar] = float64(s.seed)
	declared := s.params(paramsNode, v.Params)
	for _, name := range slices.Sorted(maps.Keys(v.Params)) {
		if slices.Contains(declared, name) {
			continue
		}
		d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Message: fmt.Sprintf("-param: unknown param %q", name), Fix: "this file declares no params"}
		if v.File != "" {
			d.File, d.Message = v.File, fmt.Sprintf("unknown param %q", name)
			d.Field = loaderr.Join(v.Field, name)
		}
		if len(declared) > 0 {
			d.Fix = "declared params: " + strings.Join(declared, ", ")
		}
		s.ds = append(s.ds, d)
	}
	s.Walk(top, t, "", "")
	return s.ds
}

// params evaluates the params mapping n in order, each over the seed and the params before it, taking a value from overrides instead where it names the param, and returns the declared names in order.
func (s *exprScope) params(n *yaml.Node, overrides map[string]float64) []string {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	var names []string
	for k := 0; k+1 < len(n.Content); k += 2 {
		kn, vn := n.Content[k], scenesculpt.SnapResolveAlias(n.Content[k+1])
		name, field := kn.Value, loaderr.Join("params", kn.Value)
		if !expr.IsIdent(name) || name == seedVar {
			s.err(kn, field, fmt.Sprintf("param name %q must be a letter or _ followed by letters, digits or _, and not seed", name))
			continue
		}
		names = append(names, name)
		if ov, ok := overrides[name]; ok && vn.Kind == yaml.ScalarNode {
			setNumber(vn, ov, false)
		} else {
			s.Number(vn, field, field, false)
		}
		if vn.Kind == yaml.ScalarNode && (vn.Tag == "!!int" || vn.Tag == "!!float") {
			s.vars[name], _ = strconv.ParseFloat(vn.Value, 64)
		}
	}
	return names
}

func (s *exprScope) err(n *yaml.Node, field, msg string) {
	s.ds = append(s.ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: s.file, Line: n.Line, Column: n.Column, Field: field, Message: msg})
}

// number evaluates the scalar n when it is a string, for a number at field keyed by key, and writes its value back as a plain number; an integer position takes only a whole value. Anything else is left for the decode to judge.
func (s *exprScope) Number(n *yaml.Node, field, key string, integer bool) {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		return
	}
	v, err := expr.Eval(n.Value, s.vars, expr.Seeded(s.seed, key))
	if err == nil && integer && v != math.Trunc(v) {
		err = fmt.Errorf("%q is %v, not a whole number", n.Value, v)
	}
	if err != nil {
		s.err(n, field, fmt.Sprintf("%s: %v", field, err))
		v = 0 // the error is reported; the decode then reads a number instead of reporting the string again
	}
	setNumber(n, v, integer)
}

func setNumber(n *yaml.Node, v float64, integer bool) {
	n.Kind, n.Style, n.Alias = yaml.ScalarNode, 0, nil
	if integer {
		n.Tag, n.Value = "!!int", strconv.FormatInt(int64(v), 10)
		return
	}
	n.Tag, n.Value = "!!float", strconv.FormatFloat(v, 'g', -1, 64)
}

// walk follows n as a value of type t, as strictWalker does, evaluating each number written as a string.
func (s *exprScope) Walk(n *yaml.Node, t reflect.Type, field, key string) {
	n = scenesculpt.SnapResolveAlias(n)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if reflect.PointerTo(t).Implements(scenesculpt.YamlUnmarshalerType) {
		if shape, ok := ExprOpaque[t]; ok {
			s.opaque(n, shape, field, key, true)
		}
		return
	}
	switch t.Kind() {
	case reflect.Float32, reflect.Float64:
		s.Number(n, field, key, false)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		s.Number(n, field, key, true)
	case reflect.Struct:
		fields, _, rest := scenesculpt.StructKeys(t)
		s.Mapping(n, field, key, func(k string) reflect.Type {
			if ft, ok := fields[k]; ok {
				return ft
			}
			return rest
		})
	case reflect.Map:
		s.Mapping(n, field, key, func(string) reflect.Type { return t.Elem() })
	case reflect.Slice, reflect.Array:
		if n.Kind == yaml.SequenceNode {
			for i, e := range n.Content {
				s.Walk(e, t.Elem(), loaderr.Join(field, i), key+"["+itemKey(e, i)+"]")
			}
		}
	}
}

// mapping walks each value of the mapping n with the type typeOf gives its key (nil skips it), following `<<` merge keys.
func (s *exprScope) Mapping(n *yaml.Node, field, key string, typeOf func(string) reflect.Type) {
	if n.Kind != yaml.MappingNode {
		return
	}
	for k := 0; k+1 < len(n.Content); k += 2 {
		kn, vn := n.Content[k], n.Content[k+1]
		if kn.Value == "<<" && (kn.Tag == "" || kn.Tag == "!" || kn.ShortTag() == "!!merge") {
			vn = scenesculpt.SnapResolveAlias(vn)
			merged := []*yaml.Node{vn}
			if vn.Kind == yaml.SequenceNode {
				merged = vn.Content
			}
			for _, m := range merged {
				s.Mapping(scenesculpt.SnapResolveAlias(m), field, key, typeOf)
			}
			continue
		}
		if t := typeOf(kn.Value); t != nil {
			s.Walk(vn, t, loaderr.Join(field, kn.Value), joinKey(key, kn.Value))
		}
	}
}

// opaque walks n, a value of a self-decoding type of the given shape, root when n is the value itself rather than part of it.
func (s *exprScope) opaque(n *yaml.Node, shape exprShape, field, key string, root bool) {
	n = scenesculpt.SnapResolveAlias(n)
	switch n.Kind {
	case yaml.ScalarNode:
		if (root && !shape.scalar) || n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
			return
		}
		// A bare word that names no param, such as a colour name, is left for the type's decoder to judge, which says what the value should be.
		if v := strings.TrimSpace(n.Value); strings.HasPrefix(v, "#") || bareHexRE.MatchString(v) || expr.IsIdent(v) && !s.known(v) {
			return
		}
		s.Number(n, field, key, false)
	case yaml.SequenceNode:
		for i, e := range n.Content {
			s.opaque(e, shape, loaderr.Join(field, i), key+"["+strconv.Itoa(i)+"]", false)
		}
	case yaml.MappingNode:
		for k := 0; k+1 < len(n.Content); k += 2 {
			if kv := n.Content[k].Value; !slices.Contains(shape.strKeys, kv) {
				s.opaque(n.Content[k+1], shape, loaderr.Join(field, kv), joinKey(key, kv), false)
			}
		}
	}
}

// known reports whether name is a param, the seed or a constant expressions take.
func (s *exprScope) known(name string) bool {
	if _, ok := s.vars[name]; ok {
		return true
	}
	return slices.Contains(expr.Consts, name)
}

func joinKey(key, name string) string {
	if key == "" {
		return name
	}
	return key + "." + name
}

// itemKey names the list item n at index i in a random key: by its name or id when it has one, so the key survives items inserted before it.
func itemKey(n *yaml.Node, i int) string {
	n = scenesculpt.SnapResolveAlias(n)
	if n.Kind == yaml.MappingNode {
		for _, k := range []string{"name", "id"} {
			for j := 0; j+1 < len(n.Content); j += 2 {
				if n.Content[j].Value == k && n.Content[j+1].Kind == yaml.ScalarNode && n.Content[j+1].Value != "" {
					return k + "=" + n.Content[j+1].Value
				}
			}
		}
	}
	return strconv.Itoa(i)
}
