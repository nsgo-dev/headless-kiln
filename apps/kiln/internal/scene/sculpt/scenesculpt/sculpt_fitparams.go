package scenesculpt

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// SculptFitMinSize is the smallest value kiln fit lets a field that must stay positive or non-negative reach, unless it starts below it.
const SculptFitMinSize = 1e-4

// SculptParam is one number of a sculpt file that kiln fit may change: a scalar field of a primitive, one component of a vector field, or a field of a tube point.
type SculptParam struct {
	// Path names the number, such as "primitives[3].pos[1]" or "primitives[12].points[4].radius".
	Path string
	// Prim indexes the file's primitives, Point a tube's points (-1 for a primitive's own field), and Comp a vector's component (-1 for a scalar).
	Prim, Point, Comp int
	// Field is the key: pos, radius, radiusB, tubeRadius, radii, size, round, a, b, rot or k on a primitive, pos, radius or width on a tube point.
	Field string
	// Angle marks rot, in radians in the file; Size marks a field that must stay non-negative, so fit keeps it at least SculptFitMinSize, or its starting value when that is smaller.
	Angle, Size bool
	// Line and Column place the number in the file (1-based, Column counting characters), and Value is its text there.
	Line, Column int
	Value        string
	// walk is the key and index path from the primitive to a nested number (sculptFitNested), nil for the fields above.
	walk []any
}

// sculptFitFields lists, for each shape, the numeric fields that shape its surface and that kiln fit may vary; k applies to every shape and a tube's point fields come under points.
var SculptFitFields = map[string][]string{
	"sphere":    {"pos", "radius", "k"},
	"ellipsoid": {"pos", "radii", "rot", "k"},
	"capsule":   {"a", "b", "radius", "radiusB", "rot", "k"},
	"box":       {"pos", "size", "round", "rot", "k"},
	"torus":     {"pos", "radius", "tubeRadius", "rot", "k"},
	"tube":      {"rot", "k"},
	"panel":     {"pos", "rot", "k"},
	"band":      {"pos", "rot", "k"},
	"beard":     {"k"},
	"layer":     {"pos", "radii", "rot", "k"},
	"eye":       {"pos", "radius"},
	"garment":   {"k"},
	"wing":      {"pos", "rot"},
	"fan":       {"pos", "rot"},
	"hand":      {"a", "b", "radius"},
	"leg":       {"a", "b", "k"},
}

// sculptFitNested lists, for each shape, the fields beyond sculptFitFields kiln fit may vary, reached by key and index (primitives[2].wrap[1][0], primitives[5].locks.length[1]): a panel's place, cloth and wrap, the size and lift of a cover's plates, and the numbers that shape a tube's locks and gather. Each says whether its numbers must stay non-negative, for every index or, when sizeAt is set, only where the last index is sizeAt (a wrap's radius, not its height).
var sculptFitNested = map[string]map[string]fitNested{
	"panel": {"pos": {}, "rot": {angle: true}, "k": {size: true}, "thickness": {size: true}, "conform": {}, "roll": {size: true}, "wrap": {size: true, sizeAt: 0, last: true}, "outline": {},
		"cover.size": {size: true}, "cover.lift": {angle: true}},
	"ellipsoid": {"cover.size": {size: true}, "cover.lift": {angle: true}},
	"box":       {"cover.size": {size: true}, "cover.lift": {angle: true}},
	"band":      {"pos": {}, "rot": {angle: true}, "k": {size: true}, "width": {size: true}, "thickness": {size: true}, "roll": {size: true}, "around": {angle: true}},
	"beard":     {"k": {size: true}, "line": {}, "tips": {}, "thickness": {size: true}},
	"layer":     {"thickness": {size: true}},
	"sphere":    {"cover.size": {size: true}, "cover.lift": {angle: true}},
	"tube": {"locks.pos": {}, "locks.radii": {size: true}, "locks.crown": {}, "locks.around": {}, "locks.length": {size: true}, "locks.lift": {size: true}, "locks.flare": {angle: true},
		"locks.flick": {}, "locks.sway": {size: true}, "gather.depth": {size: true}, "gather.flare": {}},
}

// fitNested is one entry of sculptFitNested.
type fitNested struct {
	size, angle bool
	// last marks size as holding only where the last index is sizeAt.
	last   bool
	sizeAt int
}

var sculptParamNestedRE = regexp.MustCompile(`^primitives\[(\d+|\*)\]\.((?:locks|gather|cover)\.[A-Za-z]+|[A-Za-z]+)((?:\[\d+\])*)$`)

// resolveNested resolves path, primitive i's nested field (key) at the indices idx, against its mapping item, or reports false when the shape lists no such field.
func resolveNested(p *SculptPrimitive, item *yaml.Node, i int, key, idx string) ([]SculptParam, bool, error) {
	nf, ok := sculptFitNested[strings.ToLower(strings.TrimSpace(p.Shape))][key]
	if !ok {
		return nil, false, nil
	}
	base := fmt.Sprintf("primitives[%d]", i)
	node := item
	var walk []any
	for _, k := range strings.Split(key, ".") {
		m, err := plainMapping(node, base)
		if err != nil {
			return nil, true, err
		}
		if node, err = plainChild(m, k, base); err != nil {
			return nil, true, err
		}
		base += "." + k
		walk = append(walk, k)
	}
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(idx, -1) {
		j, _ := strconv.Atoi(m)
		if node.Kind == yaml.AliasNode {
			return nil, true, fmt.Errorf("%s is reached through an alias, so kiln fit cannot rewrite it in place; write the numbers out", base)
		}
		if node.Kind != yaml.SequenceNode || j >= len(node.Content) {
			return nil, true, fmt.Errorf("%s[%d] is out of range or not a list kiln fit can read", base, j)
		}
		node = node.Content[j]
		base += fmt.Sprintf("[%d]", j)
		walk = append(walk, j)
	}
	mk := func(n *yaml.Node, path string, walk []any) (SculptParam, error) {
		if n.Kind != yaml.ScalarNode || n.Style != 0 || (n.Tag != "!!int" && n.Tag != "!!float") {
			return SculptParam{}, fmt.Errorf("%s is not a plain number in the file (%q), so kiln fit cannot rewrite it in place; write it as a bare integer or decimal", path, n.Value)
		}
		v, err := strconv.ParseFloat(n.Value, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return SculptParam{}, fmt.Errorf("%s is %q, which kiln fit cannot read as a finite number", path, n.Value)
		}
		size := nf.size
		if nf.last {
			last, _ := walk[len(walk)-1].(int)
			size = size && last == nf.sizeAt
		}
		return SculptParam{Path: path, Prim: i, Point: -1, Comp: -1, Field: key, Angle: nf.angle, Size: size, Line: n.Line, Column: n.Column, Value: n.Value, walk: walk}, nil
	}
	if node.Kind == yaml.ScalarNode {
		sp, err := mk(node, base, walk)
		return []SculptParam{sp}, true, err
	}
	if node.Kind != yaml.SequenceNode || len(node.Content) == 0 || slices.ContainsFunc(node.Content, func(c *yaml.Node) bool { return c.Kind != yaml.ScalarNode }) {
		return nil, true, fmt.Errorf("%s is not a number or a list of numbers; name one with its index, such as %s[0]", base, base)
	}
	var out []SculptParam
	for c, n := range node.Content {
		sp, err := mk(n, fmt.Sprintf("%s[%d]", base, c), append(slices.Clone(walk), c))
		if err != nil {
			return nil, true, err
		}
		out = append(out, sp)
	}
	return out, true, nil
}

// nestedRef is the address of the number walk reaches from v, following yaml keys through structs and pointers and indices through slices and arrays.
func nestedRef(v reflect.Value, walk []any) *float64 {
	for _, w := range walk {
		for v.Kind() == reflect.Pointer {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		switch k := w.(type) {
		case string:
			t := v.Type()
			for f := range t.NumField() {
				if strings.Split(t.Field(f).Tag.Get("yaml"), ",")[0] == k {
					v = v.Field(f)
					break
				}
			}
		case int:
			v = v.Index(k)
		}
	}
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		v = v.Elem()
	}
	return v.Addr().Interface().(*float64)
}

// SculptFitPointFields are the fields of a tube point kiln fit may vary.
var SculptFitPointFields = []string{"pos", "radius", "width"}

// SculptFitFieldList is the fields kiln fit varies, for messages.
const SculptFitFieldList = "pos, radius, radiusB, tubeRadius, radii, size, round, a, b, rot and k of a primitive, as its shape uses them, and pos, radius and width of a tube's points"

var (
	sculptParamPrimRE  = regexp.MustCompile(`^primitives\[(\d+|\*)\]\.([A-Za-z]+)(?:\[(\d+)\])?$`)
	sculptParamPointRE = regexp.MustCompile(`^primitives\[(\d+|\*)\]\.points\[(\d+|\*)\]\.([A-Za-z]+)(?:\[(\d+)\])?$`)
)

// ResolveSculptParams expands path into the numbers of doc (parsed from data by ParseSculpt) it names, in file order: `[*]` stands for every index of primitives or points, and a vector field without a component stands for its three components. It refuses a path that does not match the grammar, a repeat's copy (primitives[i]#j), an index out of range, a paint primitive, a field the shape does not use for its surface or does not fit, a field the file does not write, an anchor surface snapping moves (which would undo the change), and a number that is not a plain integer or decimal written in place, such as one quoted or reached through an alias or a merge key, which kiln fit could not rewrite.
func ResolveSculptParams(doc *SculptDoc, data []byte, path string) ([]SculptParam, error) {
	if strings.Contains(path, "#") {
		return nil, fmt.Errorf("%s names a repeat's copy, which the repeat derives from its primitive; vary the primitive's own field, or its repeat", path)
	}
	prims, points, field, comp := "", "", "", ""
	if m := sculptParamNestedRE.FindStringSubmatch(path); m != nil && !sculptParamPointRE.MatchString(path) {
		if m[1] == "*" {
			// Each primitive picks its own grammar: a panel's pos is nested, a sphere's is not.
			var out []SculptParam
			for i := range doc.Primitives {
				ps, err := ResolveSculptParams(doc, data, fmt.Sprintf("primitives[%d].%s%s", i, m[2], m[3]))
				if err != nil {
					return nil, err
				}
				out = append(out, ps...)
			}
			return out, nil
		}
		if out, ok, err := resolveNestedPath(doc, data, m[1], m[2], m[3]); ok {
			return out, err
		}
	}
	if m := sculptParamPointRE.FindStringSubmatch(path); m != nil {
		prims, points, field, comp = m[1], m[2], m[3], m[4]
	} else if m := sculptParamPrimRE.FindStringSubmatch(path); m != nil {
		prims, field, comp = m[1], m[2], m[3]
	} else {
		return nil, fmt.Errorf("%s is not a field path such as primitives[3].pos, primitives[3].pos[1] or primitives[2].points[*].radius", path)
	}
	root, err := sculptPrimitiveNodes(data, len(doc.Primitives))
	if err != nil {
		return nil, err
	}
	primIdx, err := expandIndex(prims, len(doc.Primitives), "primitives")
	if err != nil {
		return nil, err
	}
	var out []SculptParam
	for _, i := range primIdx {
		p := &doc.Primitives[i]
		shape := strings.ToLower(strings.TrimSpace(p.Shape))
		base := fmt.Sprintf("primitives[%d]", i)
		if strings.EqualFold(strings.TrimSpace(p.Op), "paint") {
			return nil, fmt.Errorf("%s is a paint primitive, which colours the surface without changing it, so no silhouette can fit it", base)
		}
		allowed, ok := SculptFitFields[shape]
		if !ok {
			return nil, fmt.Errorf("%s has shape %q, which kiln fit does not know", base, p.Shape)
		}
		item, err := plainMapping(root[i], base)
		if err != nil {
			return nil, err
		}
		if points == "" {
			if field == "points" {
				return nil, fmt.Errorf("%s.points needs an index and a field, such as %s.points[*].radius", base, base)
			}
			if !slices.Contains(allowed, field) {
				return nil, fmt.Errorf("%s.%s cannot be fitted on a %s: kiln fit varies %s", base, field, shape, SculptFitFieldList)
			}
			if p.Snap != nil && !p.Snap.Off && (field == "pos" || (shape == "capsule" && field == "a")) {
				return nil, fmt.Errorf("%s.%s is the anchor the primitive's snap moves, so a change to it would be undone; vary the snap's gap, or drop the snap", base, field)
			}
			ps, err := sculptFieldParams(item, base, field, comp, i, -1)
			if err != nil {
				return nil, err
			}
			out = append(out, ps...)
			continue
		}
		if shape != "tube" {
			return nil, fmt.Errorf("%s is a %s, which has no points", base, shape)
		}
		if !slices.Contains(SculptFitPointFields, field) {
			return nil, fmt.Errorf("%s.points[].%s cannot be fitted: kiln fit varies %s", base, field, SculptFitFieldList)
		}
		ptIdx, err := expandIndex(points, len(p.Points), base+".points")
		if err != nil {
			return nil, err
		}
		seq, err := plainChild(item, "points", base)
		if err != nil {
			return nil, err
		}
		if seq.Kind != yaml.SequenceNode || len(seq.Content) != len(p.Points) {
			return nil, fmt.Errorf("%s.points is not a list kiln fit can read", base)
		}
		for _, j := range ptIdx {
			pt := &p.Points[j]
			pbase := fmt.Sprintf("%s.points[%d]", base, j)
			// A point's own snap decides; without one it follows its tube's.
			snapped := p.Snap != nil && !p.Snap.Off
			if pt.Snap != nil {
				snapped = !pt.Snap.Off
			}
			if field == "pos" && snapped {
				return nil, fmt.Errorf("%s.pos is snapped to the surface, so a change to it would be undone; vary the snap's gap, or write snap: false on the point", pbase)
			}
			pitem, err := plainMapping(seq.Content[j], pbase)
			if err != nil {
				return nil, err
			}
			ps, err := sculptFieldParams(pitem, pbase, field, comp, i, j)
			if err != nil {
				return nil, err
			}
			out = append(out, ps...)
		}
	}
	return out, nil
}

// resolveNestedPath resolves a nested field path (sculptFitNested) on the primitive prims names, or reports false when its shape lists no such undotted field, leaving the path to the other grammars.
func resolveNestedPath(doc *SculptDoc, data []byte, prims, key, idx string) ([]SculptParam, bool, error) {
	primIdx, err := expandIndex(prims, len(doc.Primitives), "primitives")
	if err != nil {
		return nil, false, nil
	}
	// A dotted key (locks.length) matches no other grammar, so it is refused here.
	if _, ok := sculptFitNested[strings.ToLower(strings.TrimSpace(doc.Primitives[primIdx[0]].Shape))][key]; !ok && !strings.Contains(key, ".") {
		return nil, false, nil
	}
	root, err := sculptPrimitiveNodes(data, len(doc.Primitives))
	if err != nil {
		return nil, true, err
	}
	var out []SculptParam
	for _, i := range primIdx {
		p := &doc.Primitives[i]
		base := fmt.Sprintf("primitives[%d]", i)
		if strings.EqualFold(strings.TrimSpace(p.Op), "paint") {
			return nil, true, fmt.Errorf("%s is a paint primitive, which colours the surface without changing it, so no silhouette can fit it", base)
		}
		if key == "pos" && p.Snap != nil && !p.Snap.Off {
			return nil, true, fmt.Errorf("%s.pos is the anchor the primitive's snap moves, so a change to it would be undone; vary the snap's gap, or drop the snap", base)
		}
		item, err := plainMapping(root[i], base)
		if err != nil {
			return nil, true, err
		}
		ps, ok, err := resolveNested(p, item, i, key, idx)
		if !ok {
			return nil, true, fmt.Errorf("%s.%s cannot be fitted on a %s", base, key, p.Shape)
		}
		if err != nil {
			return nil, true, err
		}
		out = append(out, ps...)
	}
	return out, true, nil
}

// sculptFieldParams is the params of field of the mapping item (at base), the one component comp names or every component of a vector.
func sculptFieldParams(item *yaml.Node, base, field, comp string, prim, point int) ([]SculptParam, error) {
	vector := field == "pos" || field == "radii" || field == "size" || field == "a" || field == "b" || field == "rot"
	if comp != "" && !vector {
		return nil, fmt.Errorf("%s.%s is a single number, so it takes no [%s]", base, field, comp)
	}
	val, err := plainChild(item, field, base)
	if err != nil {
		return nil, err
	}
	mk := func(n *yaml.Node, path string, c int) (SculptParam, error) {
		if n.Kind == yaml.AliasNode {
			return SculptParam{}, fmt.Errorf("%s is reached through an alias, so kiln fit cannot rewrite it in place; write the number out", path)
		}
		if n.Kind != yaml.ScalarNode || n.Style != 0 || (n.Tag != "!!int" && n.Tag != "!!float") {
			return SculptParam{}, fmt.Errorf("%s is not a plain number in the file (%q), so kiln fit cannot rewrite it in place; write it as a bare integer or decimal", path, n.Value)
		}
		v, err := strconv.ParseFloat(n.Value, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return SculptParam{}, fmt.Errorf("%s is %q, which kiln fit cannot read as a finite number", path, n.Value)
		}
		size := field != "pos" && field != "a" && field != "b" && field != "rot"
		return SculptParam{Path: path, Prim: prim, Point: point, Comp: c, Field: field, Angle: field == "rot", Size: size, Line: n.Line, Column: n.Column, Value: n.Value}, nil
	}
	if !vector {
		p, err := mk(val, base+"."+field, -1)
		if err != nil {
			return nil, err
		}
		return []SculptParam{p}, nil
	}
	if val.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("%s.%s is reached through an alias, so kiln fit cannot rewrite it in place; write the numbers out", base, field)
	}
	if val.Kind != yaml.SequenceNode || len(val.Content) != 3 {
		return nil, fmt.Errorf("%s.%s is not a list of three numbers kiln fit can read", base, field)
	}
	comps := []int{0, 1, 2}
	if comp != "" {
		c, _ := strconv.Atoi(comp)
		if c > 2 {
			return nil, fmt.Errorf("%s.%s[%d] is out of range: a vector has components 0, 1 and 2", base, field, c)
		}
		comps = []int{c}
	}
	var out []SculptParam
	for _, c := range comps {
		p, err := mk(val.Content[c], fmt.Sprintf("%s.%s[%d]", base, field, c), c)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// sculptPrimitiveNodes returns the nodes of the file's primitives list, refusing a document whose top level or primitives list is not written out in place.
func sculptPrimitiveNodes(data []byte, n int) ([]*yaml.Node, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 {
		return nil, fmt.Errorf("the sculpt file cannot be read as YAML: %v", err)
	}
	top, err := plainMapping(root.Content[0], "the document")
	if err != nil {
		return nil, err
	}
	seq, err := plainChild(top, "primitives", "the document")
	if err != nil {
		return nil, err
	}
	if seq.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("primitives is reached through an alias, so kiln fit cannot rewrite it in place")
	}
	if seq.Kind != yaml.SequenceNode || len(seq.Content) != n {
		return nil, fmt.Errorf("primitives is not a list kiln fit can read")
	}
	return seq.Content, nil
}

// plainMapping checks that n, at what, is a mapping written in place rather than an alias.
func plainMapping(n *yaml.Node, what string) (*yaml.Node, error) {
	if n.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("%s is reached through an alias, so kiln fit cannot rewrite it in place", what)
	}
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not a mapping kiln fit can read", what)
	}
	return n, nil
}

// plainChild is the value of key in the mapping n, at base. A key the mapping only takes through a merge key (<<) is refused, since rewriting it would change every mapping that merges the same one, and a key it does not write at all is refused too: kiln fit changes numbers that are there.
func plainChild(n *yaml.Node, key, base string) (*yaml.Node, error) {
	merged := false
	for k := 0; k+1 < len(n.Content); k += 2 {
		switch n.Content[k].Value {
		case key:
			return n.Content[k+1], nil
		case "<<":
			merged = true
		}
	}
	if merged {
		return nil, fmt.Errorf("%s.%s comes from a merge key (<<), so kiln fit cannot rewrite it in place; write the key on the mapping itself", base, key)
	}
	return nil, fmt.Errorf("%s does not write %s, so kiln fit has no number to change; write it out first, at its current value", base, key)
}

// expandIndex is the indices idx names among n: one, or all of them for "*".
func expandIndex(idx string, n int, what string) ([]int, error) {
	if idx == "*" {
		if n == 0 {
			return nil, fmt.Errorf("%s is empty", what)
		}
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out, nil
	}
	i, err := strconv.Atoi(idx)
	if err != nil || i >= n {
		return nil, fmt.Errorf("%s[%s] is out of range: there are %d", what, idx, n)
	}
	return []int{i}, nil
}

// Get reads the param's value from doc.
func (p *SculptParam) Get(doc *SculptDoc) float64 {
	return *p.Ref(doc)
}

// Set writes v into doc as the param's value.
func (p *SculptParam) Set(doc *SculptDoc, v float64) {
	*p.Ref(doc) = v
}

// ref is the address of the param's value in doc; ResolveSculptParams has checked that doc has it.
func (p *SculptParam) Ref(doc *SculptDoc) *float64 {
	prim := &doc.Primitives[p.Prim]
	if p.walk != nil {
		return nestedRef(reflect.ValueOf(prim).Elem(), p.walk)
	}
	if p.Point >= 0 {
		pt := &prim.Points[p.Point]
		switch p.Field {
		case "pos":
			return &pt.Pos[p.Comp]
		case "radius":
			return &pt.Radius
		}
		return &pt.Width
	}
	switch p.Field {
	case "pos":
		return &prim.Pos[p.Comp]
	case "radius":
		return &prim.Radius
	case "radiusB":
		return &prim.RadiusB
	case "tubeRadius":
		return &prim.TubeRadius
	case "radii":
		return &prim.Radii[p.Comp]
	case "size":
		return &prim.Size[p.Comp]
	case "round":
		return &prim.Round
	case "a":
		return &prim.A[p.Comp]
	case "b":
		return &prim.B[p.Comp]
	case "rot":
		return &prim.Rot[p.Comp]
	}
	if prim.K == nil {
		// ResolveSculptParams only resolves k where the file writes it, so ParseSculpt has set it.
		prim.K = new(float64)
	}
	return prim.K
}
