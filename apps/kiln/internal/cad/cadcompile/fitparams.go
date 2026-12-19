package cadcompile

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"go.yaml.in/yaml/v3"
)

// CADFitMinSize is the smallest positive value (in metres) kiln fit lets a CAD dimension reach,
// unless it starts smaller. Converted to document units by dividing by unitScale.
const CADFitMinSize = 1e-4

// CADParam is one plain numeric scalar in a *.cad.yaml file that kiln fit may vary:
// either a top-level named parameter under params: or a direct numeric field on a part.
type CADParam struct {
	// Path is the canonical field path, e.g. "params.width", "parts[0].width", or "parts[body].size[0]".
	Path string
	// ParamIdx indexes doc.Params (>= 0 for top-level params, -1 for part fields).
	ParamIdx int
	// PartIdx indexes doc.Parts (>= 0 for part fields, -1 for top-level params).
	PartIdx int
	// Field is the part field name (empty for top-level params).
	Field string
	// Comp is the vector component 0..2 (-1 for scalar).
	Comp int
	// AngleRad is true for radian angle fields (rot, angle, twist).
	AngleRad bool
	// AngleDeg is true for degree angle fields (rotDeg, angleDeg, twistDeg).
	AngleDeg bool
	// Size is true for positive-only dimension/scale fields.
	Size bool
	// Line and Column are 1-based YAML source coordinates of the numeric literal.
	Line, Column int
	// Value is the exact raw literal text in the YAML file.
	Value string
}

var (
	cadParamTopRE  = regexp.MustCompile(`^(?:params\.)?([A-Za-z_][A-Za-z0-9_]*)$`)
	cadParamPartRE = regexp.MustCompile(`^parts\[([^\]]+)\]\.([A-Za-z][A-Za-z0-9]*)(?:\[(\d+)\])?$`)
)

// ResolveCADParams resolves a -vary path against doc and its raw YAML bytes.
// Accepted forms:
//   - "params.<name>" or "<name>" for a top-level scalar parameter in params:
//   - "parts[<index_or_name>].<field>" or "parts[<index_or_name>].<field>[<0|1|2>]"
//     for direct numeric fields on top-level parts.
//
// Expression-only values, aliases, merge keys, and missing fields are refused with
// line-accurate errors.
func ResolveCADParams(doc *cadcore.Doc, data []byte, path string) ([]CADParam, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("empty parameter path")
	}

	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 {
		return nil, fmt.Errorf("the CAD file cannot be read as YAML: %v", err)
	}
	top := root.Content[0]
	if top.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("the document root is an alias, so kiln fit cannot rewrite it in place")
	}
	if top.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the CAD document root is not a mapping")
	}

	if m := cadParamPartRE.FindStringSubmatch(path); m != nil {
		return resolveCADPartParams(doc, top, m[1], m[2], m[3])
	}
	if m := cadParamTopRE.FindStringSubmatch(path); m != nil {
		return resolveCADTopParam(doc, top, m[1])
	}
	return nil, fmt.Errorf("%s is not a CAD parameter path such as params.width, width, parts[0].size[0] or parts[body].height", path)
}

func resolveCADTopParam(doc *cadcore.Doc, top *yaml.Node, name string) ([]CADParam, error) {
	paramIdx := -1
	for i, pd := range doc.Params {
		if pd.Name == name {
			paramIdx = i
			break
		}
	}
	if paramIdx < 0 {
		if len(doc.Params) == 0 {
			return nil, fmt.Errorf("params.%s does not exist: this CAD file declares no params", name)
		}
		names := make([]string, len(doc.Params))
		for i, pd := range doc.Params {
			names[i] = pd.Name
		}
		return nil, fmt.Errorf("unknown CAD parameter %q (declared params: %s)", name, strings.Join(names, ", "))
	}

	paramsNode, err := cadPlainChild(top, "params", "the document")
	if err != nil {
		return nil, err
	}
	if paramsNode.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("params is reached through an alias, so kiln fit cannot rewrite it in place")
	}
	if paramsNode.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("params is not a mapping kiln fit can read")
	}
	valNode, err := cadPlainChild(paramsNode, name, "params")
	if err != nil {
		return nil, err
	}
	p, err := cadScalarParam(valNode, "params."+name, paramIdx, -1, "", -1, false, false, false)
	if err != nil {
		return nil, err
	}
	return []CADParam{p}, nil
}

func resolveCADPartParams(doc *cadcore.Doc, top *yaml.Node, selector, field, comp string) ([]CADParam, error) {
	partsNode, err := cadPlainChild(top, "parts", "the document")
	if err != nil {
		return nil, err
	}
	if partsNode.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("parts is reached through an alias, so kiln fit cannot rewrite it in place")
	}
	if partsNode.Kind != yaml.SequenceNode || len(partsNode.Content) != len(doc.Parts) {
		return nil, fmt.Errorf("parts is not a list kiln fit can read")
	}

	partIdx := -1
	if idx, err := strconv.Atoi(selector); err == nil {
		if idx < 0 || idx >= len(doc.Parts) {
			return nil, fmt.Errorf("parts[%d] is out of range: there are %d top-level parts", idx, len(doc.Parts))
		}
		partIdx = idx
	} else {
		for i, pt := range doc.Parts {
			if pt.Name == selector {
				partIdx = i
				break
			}
		}
		if partIdx < 0 {
			return nil, fmt.Errorf("parts[%s]: no top-level part named %q", selector, selector)
		}
	}

	base := fmt.Sprintf("parts[%s]", selector)
	item := partsNode.Content[partIdx]
	if item.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("%s is reached through an alias, so kiln fit cannot rewrite it in place", base)
	}
	if item.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not a mapping kiln fit can read", base)
	}

	isVec, isSize, isAngleRad, isAngleDeg, ok := cadPartFieldKind(field)
	if !ok {
		return nil, fmt.Errorf("%s.%s cannot be fitted: kiln fit varies params.<name> or numeric part fields (width, height, depth, radius, radiusBottom, radiusTop, majorRadius, minorRadius, outerRadius, innerRadius, thickness, boreRadius, pitch, turns, endScale, module, angle, angleDeg, twist, twistDeg, size, move, rot, rotDeg, scale)", base, field)
	}
	if comp != "" && !isVec {
		return nil, fmt.Errorf("%s.%s is a single number, so it takes no [%s]", base, field, comp)
	}

	valNode, err := cadPlainChild(item, field, base)
	if err != nil {
		return nil, err
	}

	if !isVec {
		p, err := cadScalarParam(valNode, base+"."+field, -1, partIdx, field, -1, isSize, isAngleRad, isAngleDeg)
		if err != nil {
			return nil, err
		}
		return []CADParam{p}, nil
	}

	if valNode.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("%s.%s is reached through an alias, so kiln fit cannot rewrite it in place", base, field)
	}
	if valNode.Kind != yaml.SequenceNode || len(valNode.Content) != 3 {
		return nil, fmt.Errorf("%s.%s is not a list of three numbers kiln fit can read", base, field)
	}
	comps := []int{0, 1, 2}
	if comp != "" {
		c, _ := strconv.Atoi(comp)
		if c < 0 || c > 2 {
			return nil, fmt.Errorf("%s.%s[%d] is out of range: a vector has components 0, 1 and 2", base, field, c)
		}
		comps = []int{c}
	}
	out := make([]CADParam, 0, len(comps))
	for _, c := range comps {
		p, err := cadScalarParam(valNode.Content[c], fmt.Sprintf("%s.%s[%d]", base, field, c), -1, partIdx, field, c, isSize, isAngleRad, isAngleDeg)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func cadPartFieldKind(field string) (isVec, isSize, isAngleRad, isAngleDeg, ok bool) {
	switch field {
	case "width", "height", "depth", "radius", "radiusBottom", "radiusTop",
		"majorRadius", "minorRadius", "outerRadius", "innerRadius",
		"thickness", "boreRadius", "pitch", "turns", "endScale", "module":
		return false, true, false, false, true
	case "angle", "twist":
		return false, false, true, false, true
	case "angleDeg", "twistDeg":
		return false, false, false, true, true
	case "size", "scale":
		return true, true, false, false, true
	case "move":
		return true, false, false, false, true
	case "rot":
		return true, false, true, false, true
	case "rotDeg":
		return true, false, false, true, true
	default:
		return false, false, false, false, false
	}
}

func cadScalarParam(n *yaml.Node, path string, paramIdx, partIdx int, field string, comp int, isSize, isAngleRad, isAngleDeg bool) (CADParam, error) {
	if n.Kind == yaml.AliasNode {
		return CADParam{}, fmt.Errorf("%s (line %d, column %d) is reached through an alias, so kiln fit cannot rewrite it in place; write the number out", path, n.Line, n.Column)
	}
	if n.Kind != yaml.ScalarNode {
		return CADParam{}, fmt.Errorf("%s (line %d, column %d) is not a scalar number", path, n.Line, n.Column)
	}
	if n.Style != 0 || (n.Tag != "!!int" && n.Tag != "!!float") {
		return CADParam{}, fmt.Errorf("%s (line %d, column %d) is an expression or non-numeric value (%q), not a plain number, so kiln fit cannot rewrite it in place; vary a plain scalar parameter instead", path, n.Line, n.Column, n.Value)
	}
	v, err := strconv.ParseFloat(n.Value, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return CADParam{}, fmt.Errorf("%s (line %d, column %d) is %q, which kiln fit cannot read as a finite number", path, n.Line, n.Column, n.Value)
	}
	return CADParam{
		Path:     path,
		ParamIdx: paramIdx,
		PartIdx:  partIdx,
		Field:    field,
		Comp:     comp,
		AngleRad: isAngleRad,
		AngleDeg: isAngleDeg,
		Size:     isSize,
		Line:     n.Line,
		Column:   n.Column,
		Value:    n.Value,
	}, nil
}

func cadPlainChild(n *yaml.Node, key, base string) (*yaml.Node, error) {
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

// Get reads the parameter's current float64 value from doc.
func (p *CADParam) Get(doc *cadcore.Doc) float64 {
	e := p.exprRef(doc)
	v, _ := strconv.ParseFloat(strings.TrimSpace(e.Raw), 64)
	return v
}

// Set updates the parameter's expression in doc to the formatted decimal value v.
func (p *CADParam) Set(doc *cadcore.Doc, v float64) {
	e := p.exprRef(doc)
	e.Raw = FormatCADNumber(v)
	e.Set = true
}

func (p *CADParam) exprRef(doc *cadcore.Doc) *cadcore.Expr {
	if p.ParamIdx >= 0 {
		return &doc.Params[p.ParamIdx].Expr
	}
	pt := &doc.Parts[p.PartIdx]
	vecComp := func(ve *cadcore.Vec3Expr) *cadcore.Expr {
		switch p.Comp {
		case 0:
			return &ve.X
		case 1:
			return &ve.Y
		default:
			return &ve.Z
		}
	}
	switch p.Field {
	case "width":
		return &pt.Width
	case "height":
		return &pt.Height
	case "depth":
		return &pt.Depth
	case "radius":
		return &pt.Radius
	case "radiusBottom":
		return &pt.RadiusBottom
	case "radiusTop":
		return &pt.RadiusTop
	case "majorRadius":
		return &pt.MajorRadius
	case "minorRadius":
		return &pt.MinorRadius
	case "outerRadius":
		return &pt.OuterRadius
	case "innerRadius":
		return &pt.InnerRadius
	case "thickness":
		return &pt.Thickness
	case "boreRadius":
		return &pt.BoreRadius
	case "pitch":
		return &pt.Pitch
	case "turns":
		return &pt.Turns
	case "endScale":
		return &pt.EndScale
	case "module":
		return &pt.Module
	case "angle":
		return &pt.Angle
	case "angleDeg":
		return &pt.AngleDeg
	case "twist":
		return &pt.Twist
	case "twistDeg":
		return &pt.TwistDeg
	case "size":
		return vecComp(&pt.Size)
	case "move":
		return vecComp(&pt.Move)
	case "rot":
		return vecComp(&pt.Rot)
	case "rotDeg":
		return vecComp(&pt.RotDeg)
	case "scale":
		return vecComp(&pt.Scale)
	}
	panic("cad: unknown CADParam field " + p.Field)
}
