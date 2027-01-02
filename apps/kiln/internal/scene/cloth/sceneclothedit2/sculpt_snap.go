package sceneclothedit2

import (
	"math"
	"slices"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Snaps lists every snapped anchor in file order, in sculpt space (before -center, -ground or -normalize-size move the mesh).
func (f *SculptField) Snaps() []scenesculpt.SculptSnapUse { return f.snaps }

// snapTarget is the field a snap reads: the solid folded from the primitives before one primitive, exactly as SDF folds them with paints left out, or one group's own field over its members before it. diag is the diagonal of its primitives' bounds, mirror included, the default reach.
type snapTarget struct {
	f      *SculptField
	group  int
	before int32
	diag   float64
}

func (t *snapTarget) Sdf(p [3]float64) float64 {
	if t.group < 0 {
		return t.f.SdfOf(nil, p[0], p[1], p[2])
	}
	var gd float64
	for n, m := range t.f.Groups[t.group].Members {
		if m >= t.before {
			break
		}
		dp := t.f.PrimDistanceOf(int(m), nil, p[0], p[1], p[2])
		if n == 0 {
			gd = dp
		} else {
			cp := &t.f.Prims[m]
			gd = scenesculpt.SculptCombine(gd, dp, cp.Op, t.f.joinK(cp, gd, p[0], p[1], p[2]))
		}
	}
	return gd
}

// grad is the target's central-difference gradient at p, with the fixed step snapGradH.
func (t *snapTarget) Grad(p [3]float64) [3]float64 {
	var g [3]float64
	for c := range 3 {
		a, b := p, p
		a[c] += scenesculpt.SnapGradH
		b[c] -= scenesculpt.SnapGradH
		g[c] = (t.Sdf(a) - t.Sdf(b)) / (2 * scenesculpt.SnapGradH)
	}
	return g
}

// snapContext resolves the snaps of primitive i against the primitives compiled before it, keeping one target per group it snaps to, and records every snapped anchor in uses.
type snapContext struct {
	prims   []scenesculpt.CompiledPrim
	groups  []scenesculpt.CompiledGroup
	i       int
	path    string
	targets map[int]*snapTarget
	uses    *[]scenesculpt.SculptSnapUse
}

// target builds (once) the field rs snaps to, which must hold at least one primitive.
func (c *snapContext) Target(rs *scenesculpt.ResolvedSnap) (*snapTarget, error) {
	if t, ok := c.targets[rs.To]; ok {
		return t, nil
	}
	if c.i == 0 {
		return nil, scenesculpt.SculptFieldErrFix(rs.Field, "drop snap from the first primitive, and snap later primitives to it", "the first primitive starts the solid, so there is nothing before it to snap to")
	}
	// The fold of the primitives before i: each group's members before i, and the visiting order built from them as CompileSculpt builds it for the whole file.
	groups := make([]scenesculpt.CompiledGroup, len(c.groups))
	for g := range c.groups {
		groups[g] = c.groups[g]
		ms := groups[g].Members
		k := 0
		for k < len(ms) && int(ms[k]) < c.i {
			k++
		}
		groups[g].Members = ms[:k:k]
	}
	prims := c.prims[:c.i:c.i]
	order := make([]int32, 0, len(prims))
	placed := make([]bool, len(groups))
	for j := range prims {
		g := prims[j].Group
		switch {
		case g < 0:
			order = append(order, int32(j))
		case groups[g].Separate:
			// A separate group is not part of the main solid; snap to it with to.
		case !placed[g]:
			placed[g] = true
			order = append(order, groups[g].Members...)
		}
	}
	if rs.To < 0 && !slices.ContainsFunc(order, func(j int32) bool { return prims[j].Op != "paint" }) {
		return nil, scenesculpt.SculptFieldErrFix(rs.Field, "snap to the group with to, or move this primitive after a primitive of the main solid", "every primitive before this one is in a separate group, so the main solid has no surface to snap to yet")
	}
	// A snap targets the base surface, without detail: the anchor then lands within the detail's amplitude of the surface the mesh draws, and the search keeps the exact distance its tracing relies on.
	t := &snapTarget{f: &SculptField{Prims: prims, Groups: groups, order: order, noDetail: true}, group: rs.To, before: int32(c.i)}
	var members []int32
	if rs.To >= 0 {
		members = groups[rs.To].Members
		if len(members) == 0 {
			return nil, scenesculpt.SculptFieldErrFix(rs.Field+".to", "snap to the whole solid by dropping to, or move this primitive after the group's first member", "group %q has no members before this primitive, so it has no surface to snap to yet", groups[rs.To].Name)
		}
	} else {
		members = order
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range members {
		cp := &prims[m]
		if cp.Op == "paint" {
			continue
		}
		plo, phi := scenesculpt.PrimBounds(cp)
		for k := range 3 {
			lo[k], hi[k] = math.Min(lo[k], plo[k]), math.Max(hi[k], phi[k])
		}
		if cp.MirrorAxis != "" {
			ax := scenesculpt.AxisIdx(cp.MirrorAxis)
			lo[ax], hi[ax] = math.Min(lo[ax], -phi[ax]), math.Max(hi[ax], -plo[ax])
		}
	}
	t.diag = scenesculpt.Dist3(lo, hi)
	if c.targets == nil {
		c.targets = map[int]*snapTarget{}
	}
	c.targets[rs.To] = t
	return t, nil
}

// apply snaps the anchor p by rs, recording it under the field path anchor; what names the anchor in an error message.
func (c *snapContext) Apply(rs *scenesculpt.ResolvedSnap, anchor, what string, p [3]float64) ([3]float64, error) {
	t, err := c.Target(rs)
	if err != nil {
		return p, err
	}
	s := *rs
	if s.Reach == 0 {
		s.Reach = t.diag
	}
	q, closest, ok := t.Place(p, &s)
	if !ok {
		along := "to the closest point of the surface"
		fix := "set a dir that points at the surface, or a larger reach"
		if s.HasDir {
			along = "along " + scenesculpt.FmtVec3(s.Dir)
			if s.Mode == "onto" {
				along += " either way"
			}
			fix = "point dir at the surface (another direction), or set a larger reach"
		}
		return p, scenesculpt.SculptFieldErrFix(rs.Field, fix, "%s of %s finds no point %g m from the target's surface %s within reach %.4g m; the closest |d - gap| it found was %.4g m", what, c.path, s.Gap, along, s.Reach, closest)
	}
	*c.uses = append(*c.uses, scenesculpt.SculptSnapUse{Field: anchor, Pos: q, Moved: scenesculpt.Dist3(p, q)})
	return q, nil
}

// align turns cp so that its own +Y, or a panel's outer face, points out of the target's surface at q, where the snap rs put it, by the shortest turn.
func (c *snapContext) align(cp *scenesculpt.CompiledPrim, rs *scenesculpt.ResolvedSnap, q [3]float64) error {
	if cp.Shape == "sphere" {
		return nil
	}
	t, err := c.Target(rs)
	if err != nil {
		return err
	}
	n := scenesculpt.Unit3(t.Grad(q))
	up := [3]float64{0, 1, 0}
	if cp.Shape == "capsule" {
		up = scenesculpt.Unit3(scenecore3.Sub3(cp.B, cp.A))
	} else {
		// A panel's outer face is its +Z, every other shape's top its +Y.
		k := 1
		if cp.Shape == "panel" {
			k = 2
		}
		up = [3]float64{}
		up[k] = 1
		if cp.Rotated {
			up = [3]float64{cp.Rot[0][k], cp.Rot[1][k], cp.Rot[2][k]}
		}
	}
	if n == [3]float64{} || up == [3]float64{} {
		return nil
	}
	turn := scenesculpt.TurnOnto(up, n)
	if cp.Shape == "capsule" {
		cp.B = scenesculpt.RotateAbout(turn, cp.A, cp.B)
		return nil
	}
	if cp.Rotated {
		turn = scenesculpt.MulMat3(turn, cp.Rot)
	}
	cp.Rotated, cp.Rot = true, turn
	return nil
}

// place moves p to where the target's distance is s.gap: along s.dir when set, else to the closest such point by Newton steps on the gradient, falling back to a line search along the gradient at p when those do not converge within reach. It returns the smallest |d - gap| seen when it finds no root.
func (t *snapTarget) Place(p [3]float64, s *scenesculpt.ResolvedSnap) ([3]float64, float64, bool) {
	g0 := t.Sdf(p) - s.Gap
	switch {
	case s.Mode == "outside" && g0 >= 0, s.Mode == "inside" && g0 <= 0, math.Abs(g0) < scenesculpt.SnapTol:
		return p, 0, true
	}
	if s.HasDir {
		return t.trace(p, g0, s)
	}
	best := math.Abs(g0)
	q, g := p, g0
	for range scenesculpt.SnapProjectIters {
		n := t.Grad(q)
		n2 := scenecore3.Dot3(n, n)
		if n2 < 1e-12 {
			break
		}
		// A Newton step: the closest-point step p - (d - gap)·n of an exact distance, whose gradient is unit length, and still convergent where an approximate distance's gradient is not.
		q = scenecore3.Sub3(q, scenesculpt.Scale3(n, g/n2))
		g = t.Sdf(q) - s.Gap
		best = math.Min(best, math.Abs(g))
		if math.Abs(g) < scenesculpt.SnapTol {
			if scenesculpt.Dist3(p, q) <= s.Reach {
				return q, 0, true
			}
			break
		}
	}
	n := t.Grad(p)
	if scenecore3.Dot3(n, n) < 1e-12 {
		return p, best, false
	}
	line := *s
	line.Dir, line.HasDir, line.Mode = scenesculpt.Scale3(scenesculpt.Unit3(n), -math.Copysign(1, g0)), true, "onto"
	q, b, ok := t.trace(p, g0, &line)
	return q, math.Min(best, b), ok
}

// trace solves d(p + t·dir) = gap for t by sphere tracing with steps of max(0.9·|d - gap|, snapMinStep) up to s.reach, then bisecting the crossing snapBisections times, and returns the point on the far side of the crossing. onto searches both +dir and -dir and keeps the smaller |t|, +dir on a tie; outside and inside search +dir only.
func (t *snapTarget) trace(p [3]float64, g0 float64, s *scenesculpt.ResolvedSnap) ([3]float64, float64, bool) {
	best := math.Abs(g0)
	at := func(tt float64) float64 {
		return t.Sdf([3]float64{p[0] + tt*s.Dir[0], p[1] + tt*s.Dir[1], p[2] + tt*s.Dir[2]}) - s.Gap
	}
	crossed := func(g float64) bool { return g == 0 || (g < 0) != (g0 < 0) }
	search := func(sign float64) (float64, bool) {
		tt, gPrev := 0.0, g0
		for range scenesculpt.SnapMaxSteps {
			if tt >= s.Reach {
				return 0, false
			}
			tn := math.Min(tt+math.Max(0.9*math.Abs(gPrev), scenesculpt.SnapMinStep), s.Reach)
			gn := at(sign * tn)
			best = math.Min(best, math.Abs(gn))
			if crossed(gn) {
				lo, hi := tt, tn
				for range scenesculpt.SnapBisections {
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
	if s.Mode == "onto" {
		if tn, okn := search(-1); okn && (!ok || -tn < tp) {
			tp, ok = tn, true
		}
	}
	if !ok {
		return p, best, false
	}
	return [3]float64{p[0] + tp*s.Dir[0], p[1] + tp*s.Dir[1], p[2] + tp*s.Dir[2]}, 0, true
}

// coverTerm is one step of a body's fold: primitives joined by their own ops, then into the body by op over k.
type coverTerm struct {
	members []int32
	op      string
	k       float64
}

// coverSolid is a solid a cover reads (scenesculpt.LayCover), folded from its terms without detail, sharpWith's seams and deforms, and, when half is set, without its primitives' reflections. lo and hi bound its unions.
type coverSolid struct {
	f      *SculptField
	terms  []coverTerm
	half   bool
	lo, hi [3]float64
	// into is the separate group the solid is part of, -1 for the main solid.
	into int
	// cells is what dist reads near each place, nil to read everything.
	cells *solidCells
}

// solidCells divides space into cubes of side side, each with the primitives and tube sub-segments of a solid that can decide its distance there. slots holds the last cube seen of those that share a slot: building one again gives the same cube, so which callers meet in a slot changes no distance.
type solidCells struct {
	side  float64
	slots [1 << 14]atomic.Pointer[solidCell]
}

// solidCell holds a keep for each of the solid's terms, empty for a term that changes nothing in the cube.
type solidCell struct {
	key   [3]int32
	terms []scenesculpt.SculptKeep
}

// solidCellParts is the fewest primitives and sub-segments worth looking for the near ones among.
const solidCellParts = 3

// divide gives the solid cubes of side side to read, unless it has too few parts to gain from them.
func (c *coverSolid) divide(side float64) {
	c.cells = nil
	parts := 0
	for _, t := range c.terms {
		for _, m := range t.members {
			parts++
			if tube := c.f.Prims[m].Tube; tube != nil {
				parts += len(tube.Segs)
			}
		}
	}
	if parts >= solidCellParts && side > 0 {
		c.cells = &solidCells{side: side}
	}
}

// cell is the cube p lies in, or nil when the solid has none there.
func (c *coverSolid) cell(p [3]float64) *solidCell {
	if c.cells == nil {
		return nil
	}
	var key [3]int32
	for k := range 3 {
		v := math.Floor(p[k] / c.cells.side)
		if !(math.Abs(v) < 1<<30) {
			return nil
		}
		key[k] = int32(v)
	}
	h := uint32(key[0])*0x9e3779b1 ^ uint32(key[1])*0x85ebca77 ^ uint32(key[2])*0xc2b2ae3d
	slot := &c.cells.slots[h>>18]
	if at := slot.Load(); at != nil && at.key == key {
		return at
	}
	at := c.near(key)
	slot.Store(at)
	return at
}

// near finds what can decide the solid's distance in cube key, as SculptField.Bound does for a brick.
func (c *coverSolid) near(key [3]int32) *solidCell {
	var q [3]float64
	for k := range 3 {
		q[k] = (float64(key[k]) + .5) * c.cells.side
	}
	return &solidCell{key: key, terms: c.nearIn(q, c.cells.side*(math.Sqrt(3)/2+1e-6))}
}

// nearIn is a keep for each of the solid's terms of what can decide its distance within r of q, empty for a term that changes nothing there.
func (c *coverSolid) nearIn(q [3]float64, r float64) []scenesculpt.SculptKeep {
	at := make([]scenesculpt.SculptKeep, len(c.terms))
	lo, hi := 0.0, 0.0
	for n, t := range c.terms {
		tlo, thi := 0.0, 0.0
		at[n] = scenesculpt.KeepOf(func(keep *scenesculpt.SculptKeep) {
			for k, m := range t.members {
				start := int32(len(keep.Segs))
				plo, phi := c.interval(m, q, r, &keep.Segs)
				if cp := &c.f.Prims[m]; k == 0 {
					tlo, thi = plo, phi
				} else {
					var drop bool
					if drop, tlo, thi = scenesculpt.FoldInterval(tlo, thi, plo, phi, cp.Op, cp.K, scenesculpt.SminTerm(cp.K)); drop {
						keep.Segs = keep.Segs[:start]
						continue
					}
				}
				keep.Prims = append(keep.Prims, m)
				keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
			}
		})
		if n == 0 {
			lo, hi = tlo, thi
			continue
		}
		var drop bool
		if drop, lo, hi = scenesculpt.FoldInterval(lo, hi, tlo, thi, t.op, t.k, scenesculpt.SminTerm(t.k)); drop {
			at[n] = scenesculpt.SculptKeep{}
		}
	}
	return at
}

// interval bounds prim m's distance within r of q and lists the sub-segments that can be its nearest there.
func (c *coverSolid) interval(m int32, q [3]float64, r float64, segs *[]int32) (lo, hi float64) {
	cp := &c.f.Prims[m]
	cs := [2][3]float64{q, q}
	centres := cs[:1]
	if !c.half && cp.MirrorAxis != "" {
		ax := scenesculpt.AxisIdx(cp.MirrorAxis)
		cs[1][ax] = -cs[1][ax]
		centres = cs[:2]
	}
	if cp.Tube != nil {
		lo, hi = cp.Tube.Near(centres, r, segs)
		return lo - scenesculpt.SculptMargin(lo), hi + scenesculpt.SculptMargin(hi)
	}
	lo, hi = math.Inf(1), math.Inf(1)
	for _, p := range centres {
		l, h := scenesculpt.PrimInterval(cp, p[0], p[1], p[2], r)
		lo, hi = min(lo, l), min(hi, h)
	}
	return lo, hi
}

func (c *coverSolid) prim(m int32, segs []int32, p [3]float64) float64 {
	if cp := &c.f.Prims[m]; cp.Tube != nil && segs != nil && c.f.noDetail {
		d := cp.Tube.EvalUnder(segs, math.Inf(1), p[0], p[1], p[2])
		if !c.half && cp.MirrorAxis != "" {
			ax := scenesculpt.AxisIdx(cp.MirrorAxis)
			p[ax] = -p[ax]
			d = min(d, cp.Tube.EvalUnder(segs, d, p[0], p[1], p[2]))
		}
		return d
	}
	if c.half {
		return scenesculpt.EvalPrimSegs(&c.f.Prims[m], segs, math.Inf(1), p[0], p[1], p[2])
	}
	return c.f.PrimDistanceOf(int(m), segs, p[0], p[1], p[2])
}

func (c *coverSolid) dist(p [3]float64) float64 {
	if at := c.cell(p); at != nil {
		return c.distIn(at, p)
	}
	d := 0.0
	for n, t := range c.terms {
		dt := 0.0
		for k, m := range t.members {
			if dp := c.prim(m, nil, p); k == 0 {
				dt = dp
			} else {
				dt = scenesculpt.SculptCombine(dt, dp, c.f.Prims[m].Op, c.f.Prims[m].K)
			}
		}
		if n == 0 {
			d = dt
		} else {
			d = scenesculpt.SculptCombine(d, dt, t.op, t.k)
		}
	}
	return d
}

// distIn is dist at a point of cube at.
func (c *coverSolid) distIn(at *solidCell, p [3]float64) float64 {
	d := 0.0
	for n := range at.terms {
		keep := &at.terms[n]
		if len(keep.Prims) == 0 {
			continue
		}
		dt := 0.0
		for k, m := range keep.Prims {
			if dp := c.prim(m, keep.TubeSegs(k), p); k == 0 {
				dt = dp
			} else {
				dt = scenesculpt.SculptCombine(dt, dp, c.f.Prims[m].Op, c.f.Prims[m].K)
			}
		}
		if t := &c.terms[n]; n == 0 {
			d = dt
		} else {
			d = scenesculpt.SculptCombine(d, dt, t.op, t.k)
		}
	}
	return d
}

// contains reports whether p lies inside the solid.
func (c *coverSolid) contains(p [3]float64) bool {
	for k := range 3 {
		if p[k] < c.lo[k] || p[k] > c.hi[k] {
			return false
		}
	}
	return c.dist(p) < 0
}

// solids are the members of the terms that are solids rather than cuts: those of the first, and of each joined to it.
func (c *coverSolid) solids() []int32 {
	ms := c.terms[0].members
	for _, t := range c.terms[1:] {
		if t.op == "union" {
			ms = slices.Concat(ms, t.members)
		}
	}
	return ms
}

// bound sets lo and hi from the unions of the solids, which the other terms cut.
func (c *coverSolid) bound() {
	c.lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	c.hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range c.solids() {
		cp := &c.f.Prims[m]
		if cp.Op != "union" {
			continue
		}
		lo, hi := scenesculpt.PrimBounds(cp)
		for k := range 3 {
			c.lo[k], c.hi[k] = math.Min(c.lo[k], lo[k]), math.Max(c.hi[k], hi[k])
		}
		if !c.half && cp.MirrorAxis != "" {
			ax := scenesculpt.AxisIdx(cp.MirrorAxis)
			c.lo[ax], c.hi[ax] = math.Min(c.lo[ax], -hi[ax]), math.Max(c.hi[ax], -lo[ax])
		}
	}
}

// coverSolidOf is the solid of members, primitives of group g (-1 for none), with the cuts the primitives after them make in it: those of their own group unless the members are all of it, and those of the main solid's fold unless the group is a surface of its own.
func coverSolidOf(f *SculptField, members []int32, g int32, whole bool) *coverSolid {
	c := &coverSolid{f: f, terms: []coverTerm{{members: members}}, into: -1}
	if g >= 0 && f.Groups[g].Separate {
		c.into = int(g)
	}
	cuts := func(op string) bool { return op == "subtract" || op == "intersect" }
	done := map[int32]bool{}
	for i := int(members[0]) + 1; i < len(f.Prims); i++ {
		cp := &f.Prims[i]
		switch {
		case cp.Op == "paint":
		case cp.Group == g:
			if !whole && cuts(cp.Op) {
				c.terms = append(c.terms, coverTerm{[]int32{int32(i)}, cp.Op, cp.K})
			}
		case g >= 0 && f.Groups[g].Separate:
		case cp.Group < 0:
			if cuts(cp.Op) {
				c.terms = append(c.terms, coverTerm{[]int32{int32(i)}, cp.Op, cp.K})
			}
		case !done[cp.Group]:
			done[cp.Group] = true
			if o := &f.Groups[cp.Group]; !o.Separate && cuts(o.Op) && o.Members[0] == int32(i) {
				c.terms = append(c.terms, coverTerm{o.Members, o.Op, o.K})
			}
		}
	}
	c.bound()
	return c
}

// coverBodies are the bodies a cover lies on, read from prims, the primitives built before it: each of the primitives on lists, the copies of the one it names, or group g when that is not negative. A body that is one of a mirrored pair is covered as the file writes it and its plates are mirrored with it, while one that spans the mirror plane is covered whole. field is the cover's on.
func coverBodies(prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, bones []scenesculpt.InternalSculptBone, on []int32, g int, field string) ([]scenesculpt.CoverBody, error) {
	return fusedBodies(prims, groups, bones, on, g, field, nil)
}

// fusedBodies is coverBodies with each body taken together with the parts blended into it, as fuse does unless it is nil.
func fusedBodies(prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, bones []scenesculpt.InternalSculptBone, on []int32, g int, field string, fuse *coverFuse) ([]scenesculpt.CoverBody, error) {
	f := &SculptField{Prims: prims[:len(prims):len(prims)], Groups: slices.Clone(groups), noDetail: true}
	var solids []*coverSolid
	inBody := make([]bool, len(prims))
	if g >= 0 {
		members := slices.Clone(groups[g].Members)
		if len(members) == 0 {
			return nil, scenesculpt.SculptFieldErrFix(field, "move the cover after the group's members", "group %q has no members before this cover, so there is nothing to lie on yet", groups[g].Name)
		}
		if groups[g].Op != "union" {
			return nil, scenesculpt.SculptFieldErrFix(field, "name the solid it changes", "group %q is a %s, not a solid", groups[g].Name, groups[g].Op)
		}
		on = members
		solids = append(solids, coverSolidOf(f, members, int32(g), true))
	} else {
		for _, m := range on {
			solids = append(solids, coverSolidOf(f, []int32{m}, prims[m].Group, false))
		}
	}
	for _, m := range on {
		inBody[m] = true
	}
	var others []*coverSolid
	for i := range prims {
		cp := &prims[i]
		if _, feathers := cp.Lay.(*sceneplume.Plumage); feathers {
			continue
		}
		if inBody[i] || cp.Plate || cp.Op != "union" || cp.Group >= 0 && groups[cp.Group].Op != "union" {
			continue
		}
		others = append(others, coverSolidOf(f, []int32{int32(i)}, cp.Group, false))
	}
	out := make([]scenesculpt.CoverBody, 0, len(solids))
	for n, s := range solids {
		b := scenesculpt.CoverBody{Side: -1}
		first := &prims[s.terms[0].members[0]]
		if len(s.terms[0].members) == 1 && first.Tube != nil {
			if first.Tube.Closed {
				return nil, scenesculpt.SculptFieldErrFix(field, "drop closed from the tube, or cover part of the ring with a tube of its own", "a closed tube has no end for the rows to start at")
			}
			segs := first.Tube.Segs
			b.Line = append(b.Line, segs[0].A)
			for k := range segs {
				b.Line = append(b.Line, segs[k].B)
			}
		}
		if ax := pairAxis(prims, s.terms[0].members); ax >= 0 {
			s.half = true
			s.bound()
			b.Side, b.Sign = ax, math.Copysign(1, s.lo[ax]+s.hi[ax])
		}
		b.Dist, b.Lo, b.Hi = s.dist, s.lo, s.hi
		b.Blocked = func(p [3]float64) bool {
			for k, o := range solids {
				// Plates of one copy stop where another copy of the body begins.
				if k != n && o.contains(p) {
					return true
				}
			}
			return slices.ContainsFunc(others, func(o *coverSolid) bool { return o.contains(p) })
		}
		b.Solid = s.into
		b.Beside = func(p [3]float64) bool {
			own := s.dist(p)
			nearer := func(o *coverSolid) bool { return o != s && o.into == s.into && o.dist(p) < own }
			return slices.ContainsFunc(solids, nearer) || slices.ContainsFunc(others, nearer)
		}
		b.Bind = func(p [3]float64) scenesculpt.CoverBind { return s.bind(bones, p) }
		if fuse != nil {
			fuse.fuse(n, &b, s, s.terms[0].members, first.Group, g >= 0, solids, others)
		}
		out = append(out, b)
	}
	return out, nil
}

// pairAxis is the mirror axis of members that are one half of a mirrored pair, which lie all but whole on one side of the plane, or -1.
func pairAxis(prims []scenesculpt.CompiledPrim, members []int32) int {
	ax, lo, hi := -1, math.Inf(1), math.Inf(-1)
	for _, m := range members {
		cp := &prims[m]
		if cp.Op != "union" {
			continue
		}
		if cp.MirrorAxis == "" {
			return -1
		}
		ax = scenesculpt.AxisIdx(cp.MirrorAxis)
		plo, phi := scenesculpt.PrimBounds(cp)
		lo, hi = math.Min(lo, plo[ax]), math.Max(hi, phi[ax])
	}
	if ax >= 0 && lo < 0 && hi > 0 && math.Min(-lo, hi) > .25*math.Max(-lo, hi) {
		return -1
	}
	return ax
}

// bind is what the member of the solid nearest p moves with there.
func (c *coverSolid) bind(bones []scenesculpt.InternalSculptBone, p [3]float64) scenesculpt.CoverBind {
	best, at := math.Inf(1), int32(-1)
	for _, m := range c.solids() {
		if cp := &c.f.Prims[m]; cp.Op == "union" {
			if d := c.prim(m, nil, p); d < best {
				best, at = d, m
			}
		}
	}
	if at < 0 {
		return scenesculpt.CoverBind{}
	}
	cp := &c.f.Prims[at]
	if cp.Tube != nil && cp.Tube.Chain != nil {
		t := c.f.tubeParam(int(at), p[0], p[1], p[2])
		r := scenesculpt.PlateRide{}
		r.B0, r.B1, r.W = cp.Tube.Chain.Weights(t, false)
		r.M0, r.M1, _ = cp.Tube.Chain.Weights(t, true)
		return scenesculpt.CoverBind{Ride: &r}
	}
	name := func(b int) string {
		if b < 0 {
			return ""
		}
		return bones[b].Name
	}
	b := scenesculpt.CoverBind{Bone: name(cp.Bone), MirrorBone: name(cp.MirrorBone)}
	if !c.half && cp.MirrorAxis != "" && cp.MirrorBone >= 0 {
		q := p
		ax := scenesculpt.AxisIdx(cp.MirrorAxis)
		q[ax] = -q[ax]
		if scenesculpt.EvalPrim(cp, q[0], q[1], q[2]) < scenesculpt.EvalPrim(cp, p[0], p[1], p[2]) {
			b.Bone = b.MirrorBone
		}
	}
	return b
}
