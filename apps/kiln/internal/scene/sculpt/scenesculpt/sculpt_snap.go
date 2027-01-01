package scenesculpt

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// SculptSnap is a primitive's or a tube point's surface snap: it moves the anchor to Gap metres from the solid the primitives before it built (or the group To names), along Dir when set and to the closest such point otherwise. Align then turns the primitive so that its own +Y, or a panel's outer face, points out of the surface there. Off is `snap: false` on a tube point, which keeps that point where it is written when its tube snaps.
type SculptSnap struct {
	Gap   float64
	Dir   *[3]float64
	Mode  string
	To    string
	Reach *float64
	Align bool
	Off   bool
}

// UnmarshalYAML decodes a snap mapping strictly, as ParseSculpt decodes the rest of the file (yaml.v3 does not carry KnownFields or its duplicate-key check into a custom unmarshaler), or the scalar false. A key written twice is refused as yaml.v3 refuses it elsewhere in the file, and `<<` merge keys resolve as yaml.v3 resolves them: the mapping's own keys override merged ones, and an earlier mapping in a merged sequence overrides a later one. Each problem is a yaml.TypeError entry on its line.
func (s *SculptSnap) UnmarshalYAML(n *yaml.Node) error {
	n = SnapResolveAlias(n)
	switch n.Kind {
	case yaml.ScalarNode:
		var b bool
		if n.Tag == "!!bool" && n.Decode(&b) == nil && !b {
			*s = SculptSnap{Off: true}
			return nil
		}
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: snap must be a mapping of gap, dir, mode, to, reach and align, or false on a tube point, got %q", n.Line, n.Value)}}
	case yaml.MappingNode:
	default:
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: snap must be a mapping of gap, dir, mode, to, reach and align, or false on a tube point", n.Line)}}
	}
	*s = SculptSnap{}
	var errs []string
	for _, e := range snapEntries(n, &errs) {
		key, val := e[0], e[1]
		var dst any
		switch key.Value {
		case "gap":
			dst = &s.Gap
		case "dir":
			s.Dir = new([3]float64)
			dst = s.Dir
		case "mode":
			dst = &s.Mode
		case "to":
			dst = &s.To
		case "reach":
			s.Reach = new(float64)
			dst = s.Reach
		case "align":
			dst = &s.Align
		default:
			// decodeStrict reports the unknown key, on its line and column with a suggestion, from yamlKeys.
			continue
		}
		if err := val.Decode(dst); err != nil {
			var te *yaml.TypeError
			if errors.As(err, &te) {
				errs = append(errs, te.Errors...)
			} else {
				errs = append(errs, fmt.Sprintf("line %d: %v", val.Line, err))
			}
		}
	}
	if len(errs) > 0 {
		return &yaml.TypeError{Errors: errs}
	}
	return nil
}

// yamlKeys lists the keys a snap mapping takes, for decodeStrict.
func (*SculptSnap) yamlKeys() []string { return []string{"gap", "dir", "mode", "to", "reach", "align"} }

// snapResolveAlias follows n through any aliases to the node they name.
func SnapResolveAlias(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// snapEntries flattens the mapping n into its key and value nodes, merges resolved: the mapping's own keys in file order, then each merged key no earlier entry set. A key n writes twice, and a merge value that is not a mapping or a sequence of mappings, is appended to errs, in yaml.v3's words.
func snapEntries(n *yaml.Node, errs *[]string) [][2]*yaml.Node {
	var own [][2]*yaml.Node
	var merges []*yaml.Node
	line := map[string]int{}
	for k := 0; k+1 < len(n.Content); k += 2 {
		key, val := n.Content[k], n.Content[k+1]
		merge := key.Kind == yaml.ScalarNode && key.Value == "<<" && (key.Tag == "" || key.Tag == "!" || key.ShortTag() == "!!merge")
		id := key.Value
		if merge {
			id = "\x00<<"
		}
		if at, dup := line[id]; dup {
			*errs = append(*errs, fmt.Sprintf("line %d: mapping key %q already defined at line %d", key.Line, key.Value, at))
			continue
		}
		line[id] = key.Line
		if merge {
			merges = append(merges, val)
			continue
		}
		own = append(own, [2]*yaml.Node{key, val})
	}
	for _, m := range merges {
		m = SnapResolveAlias(m)
		var srcs []*yaml.Node
		switch m.Kind {
		case yaml.MappingNode:
			srcs = []*yaml.Node{m}
		case yaml.SequenceNode:
			for _, c := range m.Content {
				srcs = append(srcs, SnapResolveAlias(c))
			}
		default:
			srcs = []*yaml.Node{m}
		}
		for _, src := range srcs {
			if src.Kind != yaml.MappingNode {
				*errs = append(*errs, fmt.Sprintf("line %d: map merge requires map or sequence of maps as the value", src.Line))
				continue
			}
			for _, e := range snapEntries(src, errs) {
				if _, set := line[e[0].Value]; set {
					continue
				}
				line[e[0].Value] = e[0].Line
				own = append(own, e)
			}
		}
	}
	return own
}

// SculptSnapUse is one snapped anchor as -json reports it: the field path of the anchor (a primitive's pos, a capsule's a, or a tube point's pos, with the primitive's name after its index when it has one), where it ended up in sculpt space, and how far the snap moved it.
type SculptSnapUse struct {
	Field string     `json:"field"`
	Pos   [3]float64 `json:"pos"`
	Moved float64    `json:"moved"`
}

// Snap solver constants: the convergence tolerance on |d - gap|, the central-difference step of the gradient, the closest-point iterations, the sphere tracer's smallest step and bisections, and a bound on its steps.
const (
	SnapTol          = 1e-6
	SnapGradH        = 1e-5
	SnapProjectIters = 32
	SnapMinStep      = 1e-4
	SnapBisections   = 48
	SnapMaxSteps     = 1 << 17
)

// resolvedSnap is a validated snap: field is the loaderr path of its mapping, dir is unit length when hasDir, to indexes the target group (-1 for the whole solid), and reach is 0 until the target's default fills it.
type ResolvedSnap struct {
	Field  string `json:"-" yaml:"-" xml:"-"`
	Gap    float64
	Dir    [3]float64 `json:"-" yaml:"-" xml:"-"`
	HasDir bool
	Mode   string
	To     int     `json:"-" yaml:"-" xml:"-"`
	Reach  float64 `json:"-" yaml:"-" xml:"-"`
	Align  bool
	Off    bool
}

// compileSnap validates the snap s at field.
func CompileSnap(field string, s *SculptSnap, groupByName map[string]int) (*ResolvedSnap, error) {
	if s.Off {
		return &ResolvedSnap{Field: field, Off: true}, nil
	}
	sub := func(key string) string { return field + "." + key }
	rs := &ResolvedSnap{Field: field, Gap: s.Gap, To: -1, Align: s.Align}
	if err := CheckFinite(sub("gap"), s.Gap); err != nil {
		return nil, err
	}
	rs.Mode = strings.ToLower(strings.TrimSpace(s.Mode))
	switch rs.Mode {
	case "":
		rs.Mode = "onto"
	case "onto", "outside", "inside":
	default:
		return nil, SculptFieldErr(sub("mode"), "unknown snap mode %q (want onto, outside or inside)", s.Mode)
	}
	if s.Dir != nil {
		if err := CheckFinite(sub("dir"), s.Dir[:]...); err != nil {
			return nil, err
		}
		l := Norm3(*s.Dir)
		if l < 1e-12 {
			return nil, SculptFieldErr(sub("dir"), "must not be zero length")
		}
		rs.Dir, rs.HasDir = Scale3(*s.Dir, 1/l), true
	}
	if s.Reach != nil {
		if err := CheckFinite(sub("reach"), *s.Reach); err != nil {
			return nil, err
		}
		if *s.Reach <= 0 {
			return nil, SculptFieldErr(sub("reach"), "must be positive, got %v", *s.Reach)
		}
		rs.Reach = *s.Reach
	}
	if name := strings.TrimSpace(s.To); name != "" {
		g, ok := groupByName[name]
		if !ok {
			return nil, SculptFieldErr(sub("to"), "unknown group %q (declare it under groups)", s.To)
		}
		rs.To = g
	}
	return rs, nil
}
