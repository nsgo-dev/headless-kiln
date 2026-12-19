package sceneclothedit2

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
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
