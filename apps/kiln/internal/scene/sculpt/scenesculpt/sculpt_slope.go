package scenesculpt

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// perlinSlopeMax bounds improved Perlin noise's slope per lattice unit for any choice of its corners' gradients: it is steepest at a cell's centre, where it reaches 15/4, twice the fade's largest slope.
const perlinSlopeMax = 3.8

// SlopeIn bounds how fast EvalPrimSegs(p, segs) changes per metre in the ball of radius r about (x, y, z), or is +Inf for a shape whose distance no bound is proven for: a custom sdf, a wrapped or conforming panel, a gathered, crescent, lens or ellipse tube.
//
// Where the samplers prune by assuming every distance changes by at most 1 per metre, which the slack around the surface forgives, a caller that decides a sign by this bound needs it to hold exactly.
func (p *CompiledPrim) SlopeIn(segs []int32, x, y, z, r float64) float64 {
	if p.Sdf != nil {
		return math.Inf(1)
	}
	if p.Lobes != nil {
		plain := *p
		plain.Lobes = nil
		return (plain.SlopeIn(segs, x, y, z, r) + p.Lobes.Slope()) * p.Lobes.Inv()
	}
	switch p.Shape {
	case "sphere", "box", "torus":
		return 1
	case "capsule":
		return p.lipschitz()
	case "ellipsoid":
		return p.ellipsoidSlope(x, y, z, r)
	case "panel":
		if p.Panel.Wrap == nil && p.Panel.Body == nil {
			return 1
		}
	case "tube":
		if p.Tube.lobes != nil {
			break
		}
		return p.Tube.slopeIn(segs, x, y, z, r)
	}
	return math.Inf(1)
}

// ellipsoidSlope bounds the slope of the ellipsoid's distance estimate (k0-1)·k0/k1 over the ball of radius r about (x, y, z). The gradient of k0 times k0/k1 has length 1, and what k0/k1 changes by adds at most |k0-1|·(1/k0 + k0·|∇k1|/k1²), with |∇k1| = |p/radii⁴|/k1, itself at most 1/rmin².
func (p *CompiledPrim) ellipsoidSlope(x, y, z, r float64) float64 {
	px, py, pz := p.Local(x, y, z)
	rx, ry, rz := p.Radii[0], p.Radii[1], p.Radii[2]
	inv := 1 / min(rx, min(ry, rz))
	k0 := math.Sqrt(Sq(px/rx) + Sq(py/ry) + Sq(pz/rz))
	k1 := math.Sqrt(Sq(px/(rx*rx)) + Sq(py/(ry*ry)) + Sq(pz/(rz*rz)))
	k2 := math.Sqrt(Sq(px/(rx*rx*rx*rx)) + Sq(py/(ry*ry*ry*ry)) + Sq(pz/(rz*rz*rz*rz)))
	k0lo, k0hi := k0-r*inv, k0+r*inv
	k1lo := k1 - r*inv*inv
	if k0lo <= 1e-3 || k1lo <= 1e-3*k1 {
		// The estimate is undefined at the centre, where EvalPrim steps to -rmin.
		return math.Inf(1)
	}
	dk1 := min(inv*inv, (k2+r*inv*inv*inv*inv)/k1lo)
	return 1 + max(math.Abs(k0lo-1), math.Abs(k0hi-1))*(1/k0lo+k0hi*dk1/(k1lo*k1lo))
}

// slopeIn is SlopeIn for a tube, the steepest of the sub-segments segs lists, all of them when nil. A round cone's distance changes by at most 1 per metre with the point's place along the segment and its distance from the flat stadium the section sweeps; that distance also changes along the segment as the half-width does, and as the side vector turns, by its offset from the centre line per radian.
func (t *compiledTube) slopeIn(segs []int32, x, y, z, r float64) float64 {
	if t.Gather != nil {
		return math.Inf(1)
	}
	if segs == nil {
		l := 1.0
		for j := range t.Segs {
			l = max(l, t.Segs[j].slopeIn(x, y, z, r))
		}
		return l
	}
	l := 1.0
	for _, j := range segs {
		l = max(l, t.Segs[j].slopeIn(x, y, z, r))
	}
	return l
}

// slopeIn is one sub-segment's share of the tube's slopeIn.
func (s *tubeSeg) slopeIn(x, y, z, r float64) float64 {
	if s.sec != tubeStadium || s.curl > 0 || s.g != nil {
		return math.Inf(1)
	}
	if s.B2 <= 1e-12 {
		return 1
	}
	if a2 := s.B2 - Sq(s.Ra-s.Rb); a2 > 0 && a2 < 1e-9*s.B2 {
		// One end's ball all but holds the other's, where the cone's own slope drowns in rounding.
		return math.Inf(1)
	}
	if s.Wa <= 0 && s.Wb <= 0 {
		return 1
	}
	across := func(v [3]float64) [3]float64 {
		return scenecore3.Sub3(v, Scale3(s.Ba, scenecore3.Dot3(v, s.Ba)/s.B2))
	}
	sa, sb := across(s.Sa), across(s.Sb)
	// near is the shortest the side vector gets between the ends before it is scaled to 1.
	near := PointSegmentDist([3]float64{}, sa, sb)
	if near < 1e-3 {
		return math.Inf(1)
	}
	off := Norm3(across([3]float64{x - s.A[0], y - s.A[1], z - s.A[2]})) + r
	return 1 + (math.Abs(s.Wb-s.Wa)+off*Dist3(sa, sb)/near)/math.Sqrt(s.B2)
}

// SlopeIn bounds how fast the detail's mesh layers, and its normal layers too with normals, change the distance per metre in the ball of radius r about (x, y, z), leaving out the layers whose region the ball cannot reach. It is +Inf for a layer that can step there: cracks where cellsSteady does not hold, and a flow toward a point or along a tube.
func (c *CompiledDetail) SlopeIn(x, y, z, r float64, normals bool) float64 {
	lp := c.Local(x, y, z)
	lr := r / c.S
	var s float64
	for i := range c.Layers {
		l := &c.Layers[i]
		if l.Normal && !normals {
			continue
		}
		mask := 0.0
		if l.Region != nil {
			if lo, _ := PrimInterval(l.Region, lp[0], lp[1], lp[2], lr); lo >= l.Falloff+SculptMargin(l.Falloff) {
				continue
			}
			mask = 1.5 / l.Falloff * l.Region.SlopeIn(nil, lp[0], lp[1], lp[2], lr)
		}
		if l.flow == flowToward || l.flow == flowTube || ((l.Kind == detailCracks || (l.Kind == detailVoronoi && l.ridge)) && !l.cellsSteady(lp, lr)) {
			return math.Inf(1)
		}
		s += l.amp * (l.patternSlope(perlinSlopeMax) + mask)
	}
	return s
}

// cellsSteady reports whether both closest points of a cellular layer's every octave stay less than a cell away in the ball of radius r about the frame point lp. InternalVoronoi3 looks no farther than the neighbouring cells, so a second closest point beyond them would change in a step as the ball crosses a cell's face.
func (l *detailLayer) cellsSteady(lp [3]float64, r float64) bool {
	if l.flow == flowAxis {
		lp, _ = l.flowMap(lp, 0, 0, 0, 1)
	}
	lac := l.Lacunarity
	if lac == 0 {
		lac = 2
	}
	f := l.inv
	for i := range l.Octaves {
		if _, f2 := InternalVoronoi3(lp[0]*f, lp[1]*f, lp[2]*f, l.seeds[i]); f2+r*f >= 1-1e-9 {
			return false
		}
		f *= lac
	}
	return true
}
