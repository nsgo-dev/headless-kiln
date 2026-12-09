package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// SculptSnap is a primitive's or a tube point's surface snap: it moves the anchor to Gap metres from the solid the primitives before it built (or the group To names), along Dir when set and to the closest such point otherwise. Off is `snap: false` on a tube point, which keeps that point where it is written when its tube snaps.
type SculptSnap struct {
	Gap   float64
	Dir   *[3]float64
	Mode  string
	To    string
	Reach *float64
	Off   bool
}

// UnmarshalYAML decodes a snap mapping strictly, as ParseSculpt decodes the rest of the file (yaml.v3 does not carry KnownFields or its duplicate-key check into a custom unmarshaler), or the scalar false. A key written twice is refused as yaml.v3 refuses it elsewhere in the file, and `<<` merge keys resolve as yaml.v3 resolves them: the mapping's own keys override merged ones, and an earlier mapping in a merged sequence overrides a later one. Each problem is a yaml.TypeError entry on its line.
func (s *SculptSnap) UnmarshalYAML(n *yaml.Node) error {
	n = snapResolveAlias(n)
	switch n.Kind {
	case yaml.ScalarNode:
		var b bool
		if n.Tag == "!!bool" && n.Decode(&b) == nil && !b {
			*s = SculptSnap{Off: true}
			return nil
		}
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: snap must be a mapping of gap, dir, mode, to and reach, or false on a tube point, got %q", n.Line, n.Value)}}
	case yaml.MappingNode:
	default:
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: snap must be a mapping of gap, dir, mode, to and reach, or false on a tube point", n.Line)}}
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
func (*SculptSnap) yamlKeys() []string { return []string{"gap", "dir", "mode", "to", "reach"} }

// snapResolveAlias follows n through any aliases to the node they name.
func snapResolveAlias(n *yaml.Node) *yaml.Node {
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
		m = snapResolveAlias(m)
		var srcs []*yaml.Node
		switch m.Kind {
		case yaml.MappingNode:
			srcs = []*yaml.Node{m}
		case yaml.SequenceNode:
			for _, c := range m.Content {
				srcs = append(srcs, snapResolveAlias(c))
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

// Snaps lists every snapped anchor in file order, in sculpt space (before -center, -ground or -normalize-size move the mesh).
func (f *SculptField) Snaps() []SculptSnapUse { return f.snaps }

// Snap solver constants: the convergence tolerance on |d - gap|, the central-difference step of the gradient, the closest-point iterations, the sphere tracer's smallest step and bisections, and a bound on its steps.
const (
	snapTol          = 1e-6
	snapGradH        = 1e-5
	snapProjectIters = 32
	snapMinStep      = 1e-4
	snapBisections   = 48
	snapMaxSteps     = 1 << 17
)

// resolvedSnap is a validated snap: field is the loaderr path of its mapping, dir is unit length when hasDir, to indexes the target group (-1 for the whole solid), and reach is 0 until the target's default fills it.
type resolvedSnap struct {
	field  string
	gap    float64
	dir    [3]float64
	hasDir bool
	mode   string
	to     int
	reach  float64
	off    bool
}

// compileSnap validates the snap s at field.
func compileSnap(field string, s *SculptSnap, groupByName map[string]int) (*resolvedSnap, error) {
	if s.Off {
		return &resolvedSnap{field: field, off: true}, nil
	}
	sub := func(key string) string { return field + "." + key }
	rs := &resolvedSnap{field: field, gap: s.Gap, to: -1}
	if err := checkFinite(sub("gap"), s.Gap); err != nil {
		return nil, err
	}
	rs.mode = strings.ToLower(strings.TrimSpace(s.Mode))
	switch rs.mode {
	case "":
		rs.mode = "onto"
	case "onto", "outside", "inside":
	default:
		return nil, sculptFieldErr(sub("mode"), "unknown snap mode %q (want onto, outside or inside)", s.Mode)
	}
	if s.Dir != nil {
		if err := checkFinite(sub("dir"), s.Dir[:]...); err != nil {
			return nil, err
		}
		l := norm3(*s.Dir)
		if l < 1e-12 {
			return nil, sculptFieldErr(sub("dir"), "must not be zero length")
		}
		rs.dir, rs.hasDir = scale3(*s.Dir, 1/l), true
	}
	if s.Reach != nil {
		if err := checkFinite(sub("reach"), *s.Reach); err != nil {
			return nil, err
		}
		if *s.Reach <= 0 {
			return nil, sculptFieldErr(sub("reach"), "must be positive, got %v", *s.Reach)
		}
		rs.reach = *s.Reach
	}
	if name := strings.TrimSpace(s.To); name != "" {
		g, ok := groupByName[name]
		if !ok {
			return nil, sculptFieldErr(sub("to"), "unknown group %q (declare it under groups)", s.To)
		}
		rs.to = g
	}
	return rs, nil
}

// snapTarget is the field a snap reads: the solid folded from the primitives before one primitive, exactly as SDF folds them with paints left out, or one group's own field over its members before it. diag is the diagonal of its primitives' bounds, mirror included, the default reach.
type snapTarget struct {
	f      *SculptField
	group  int
	before int32
	diag   float64
}

func (t *snapTarget) sdf(p [3]float64) float64 {
	if t.group < 0 {
		return t.f.sdfOf(nil, p[0], p[1], p[2])
	}
	var gd float64
	for n, m := range t.f.groups[t.group].members {
		if m >= t.before {
			break
		}
		dp := t.f.primDistanceOf(int(m), nil, p[0], p[1], p[2])
		if n == 0 {
			gd = dp
		} else {
			cp := &t.f.prims[m]
			gd = sculptCombine(gd, dp, cp.op, t.f.joinK(cp, gd, p[0], p[1], p[2]))
		}
	}
	return gd
}

// grad is the target's central-difference gradient at p, with the fixed step snapGradH.
func (t *snapTarget) grad(p [3]float64) [3]float64 {
	var g [3]float64
	for c := range 3 {
		a, b := p, p
		a[c] += snapGradH
		b[c] -= snapGradH
		g[c] = (t.sdf(a) - t.sdf(b)) / (2 * snapGradH)
	}
	return g
}

// snapContext resolves the snaps of primitive i against the primitives compiled before it, keeping one target per group it snaps to, and records every snapped anchor in uses.
type snapContext struct {
	prims   []compiledPrim
	groups  []compiledGroup
	i       int
	path    string
	targets map[int]*snapTarget
	uses    *[]SculptSnapUse
}

// target builds (once) the field rs snaps to, which must hold at least one primitive.
func (c *snapContext) target(rs *resolvedSnap) (*snapTarget, error) {
	if t, ok := c.targets[rs.to]; ok {
		return t, nil
	}
	if c.i == 0 {
		return nil, sculptFieldErrFix(rs.field, "drop snap from the first primitive, and snap later primitives to it", "the first primitive starts the solid, so there is nothing before it to snap to")
	}
	// The fold of the primitives before i: each group's members before i, and the visiting order built from them as CompileSculpt builds it for the whole file.
	groups := make([]compiledGroup, len(c.groups))
	for g := range c.groups {
		groups[g] = c.groups[g]
		ms := groups[g].members
		k := 0
		for k < len(ms) && int(ms[k]) < c.i {
			k++
		}
		groups[g].members = ms[:k:k]
	}
	prims := c.prims[:c.i:c.i]
	order := make([]int32, 0, len(prims))
	placed := make([]bool, len(groups))
	for j := range prims {
		g := prims[j].group
		switch {
		case g < 0:
			order = append(order, int32(j))
		case groups[g].separate:
			// A separate group is not part of the main solid; snap to it with to.
		case !placed[g]:
			placed[g] = true
			order = append(order, groups[g].members...)
		}
	}
	if rs.to < 0 && !slices.ContainsFunc(order, func(j int32) bool { return prims[j].op != "paint" }) {
		return nil, sculptFieldErrFix(rs.field, "snap to the group with to, or move this primitive after a primitive of the main solid", "every primitive before this one is in a separate group, so the main solid has no surface to snap to yet")
	}
	// A snap targets the base surface, without detail: the anchor then lands within the detail's amplitude of the surface the mesh draws, and the search keeps the exact distance its tracing relies on.
	t := &snapTarget{f: &SculptField{prims: prims, groups: groups, order: order, noDetail: true}, group: rs.to, before: int32(c.i)}
	var members []int32
	if rs.to >= 0 {
		members = groups[rs.to].members
		if len(members) == 0 {
			return nil, sculptFieldErrFix(rs.field+".to", "snap to the whole solid by dropping to, or move this primitive after the group's first member", "group %q has no members before this primitive, so it has no surface to snap to yet", groups[rs.to].name)
		}
	} else {
		members = order
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range members {
		cp := &prims[m]
		if cp.op == "paint" {
			continue
		}
		plo, phi := primBounds(cp)
		for k := range 3 {
			lo[k], hi[k] = math.Min(lo[k], plo[k]), math.Max(hi[k], phi[k])
		}
		if cp.mirrorAxis != "" {
			ax := axisIdx(cp.mirrorAxis)
			lo[ax], hi[ax] = math.Min(lo[ax], -phi[ax]), math.Max(hi[ax], -plo[ax])
		}
	}
	t.diag = dist3(lo, hi)
	if c.targets == nil {
		c.targets = map[int]*snapTarget{}
	}
	c.targets[rs.to] = t
	return t, nil
}

// apply snaps the anchor p by rs, recording it under the field path anchor; what names the anchor in an error message.
func (c *snapContext) apply(rs *resolvedSnap, anchor, what string, p [3]float64) ([3]float64, error) {
	t, err := c.target(rs)
	if err != nil {
		return p, err
	}
	s := *rs
	if s.reach == 0 {
		s.reach = t.diag
	}
	q, closest, ok := t.place(p, &s)
	if !ok {
		along := "to the closest point of the surface"
		fix := "set a dir that points at the surface, or a larger reach"
		if s.hasDir {
			along = "along " + fmtVec3(s.dir)
			if s.mode == "onto" {
				along += " either way"
			}
			fix = "point dir at the surface (another direction), or set a larger reach"
		}
		return p, sculptFieldErrFix(rs.field, fix, "%s of %s finds no point %g m from the target's surface %s within reach %.4g m; the closest |d - gap| it found was %.4g m", what, c.path, s.gap, along, s.reach, closest)
	}
	*c.uses = append(*c.uses, SculptSnapUse{Field: anchor, Pos: q, Moved: dist3(p, q)})
	return q, nil
}

// place moves p to where the target's distance is s.gap: along s.dir when set, else to the closest such point by Newton steps on the gradient, falling back to a line search along the gradient at p when those do not converge within reach. It returns the smallest |d - gap| seen when it finds no root.
func (t *snapTarget) place(p [3]float64, s *resolvedSnap) ([3]float64, float64, bool) {
	g0 := t.sdf(p) - s.gap
	switch {
	case s.mode == "outside" && g0 >= 0, s.mode == "inside" && g0 <= 0, math.Abs(g0) < snapTol:
		return p, 0, true
	}
	if s.hasDir {
		return t.trace(p, g0, s)
	}
	best := math.Abs(g0)
	q, g := p, g0
	for range snapProjectIters {
		n := t.grad(q)
		n2 := dot3(n, n)
		if n2 < 1e-12 {
			break
		}
		// A Newton step: the closest-point step p - (d - gap)·n of an exact distance, whose gradient is unit length, and still convergent where an approximate distance's gradient is not.
		q = sub3(q, scale3(n, g/n2))
		g = t.sdf(q) - s.gap
		best = math.Min(best, math.Abs(g))
		if math.Abs(g) < snapTol {
			if dist3(p, q) <= s.reach {
				return q, 0, true
			}
			break
		}
	}
	n := t.grad(p)
	if dot3(n, n) < 1e-12 {
		return p, best, false
	}
	line := *s
	line.dir, line.hasDir, line.mode = scale3(unit3(n), -math.Copysign(1, g0)), true, "onto"
	q, b, ok := t.trace(p, g0, &line)
	return q, math.Min(best, b), ok
}

// trace solves d(p + t·dir) = gap for t by sphere tracing with steps of max(0.9·|d - gap|, snapMinStep) up to s.reach, then bisecting the crossing snapBisections times, and returns the point on the far side of the crossing. onto searches both +dir and -dir and keeps the smaller |t|, +dir on a tie; outside and inside search +dir only.
func (t *snapTarget) trace(p [3]float64, g0 float64, s *resolvedSnap) ([3]float64, float64, bool) {
	best := math.Abs(g0)
	at := func(tt float64) float64 {
		return t.sdf([3]float64{p[0] + tt*s.dir[0], p[1] + tt*s.dir[1], p[2] + tt*s.dir[2]}) - s.gap
	}
	crossed := func(g float64) bool { return g == 0 || (g < 0) != (g0 < 0) }
	search := func(sign float64) (float64, bool) {
		tt, gPrev := 0.0, g0
		for range snapMaxSteps {
			if tt >= s.reach {
				return 0, false
			}
			tn := math.Min(tt+math.Max(0.9*math.Abs(gPrev), snapMinStep), s.reach)
			gn := at(sign * tn)
			best = math.Min(best, math.Abs(gn))
			if crossed(gn) {
				lo, hi := tt, tn
				for range snapBisections {
					mid := 0.5 * (lo + hi)
					if crossed(at(sign * mid)) {
						hi = mid
					} else {
						lo = mid
					}
				}
				return sign * hi, true
			}
			tt, gPrev = tn, gn
		}
		return 0, false
	}
	tp, ok := search(1)
	if s.mode == "onto" {
		if tn, okn := search(-1); okn && (!ok || -tn < tp) {
			tp, ok = tn, true
		}
	}
	if !ok {
		return p, best, false
	}
	return [3]float64{p[0] + tp*s.dir[0], p[1] + tp*s.dir[1], p[2] + tp*s.dir[2]}, 0, true
}
