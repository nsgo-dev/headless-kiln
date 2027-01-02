package scenesculpt

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenemotif"
)

// SculptTubePoint is one control point of a tube primitive: the centre line passes through Pos, where the cross-section is a disc of Radius swept along a segment of half-length Width (a round tube at 0, a flat ribbon above it), turned by Twist radians about the centre line.
type SculptTubePoint struct {
	Pos    [3]float64 `yaml:"pos"`
	Radius float64    `yaml:"radius"`
	Width  float64    `yaml:"width"`
	Twist  float64    `yaml:"twist"`
	// Snap places this point at a set distance from the solid built before the tube, overriding the tube's own snap; `snap: false` keeps the point where it is written when the tube snaps.
	Snap *SculptSnap `yaml:"snap"`
	// Frame names the frame the point is written in instead of its tube's, so posing that frame moves the point and bends the tube.
	Frame string `yaml:"frame"`
	// Color is the sRGB colour of the surface at this point, blended along the length to the next point that sets one (sculpt_tube_ramp.go); Bone binds the surface here to a bone, the weight moving to the next point's bone along the length.
	Color string `yaml:"color"`
	Bone  string `yaml:"bone"`
}

// Tube limits: the control points of one tube, the straight sub-segments one span (or the piece of one between two keys of a generated tube's curves) is divided into, and the sub-segments of every tube of a sculpt together, which bound the work of compiling and evaluating the field.
const (
	SculptTubeMinPoints   = 2
	SculptTubeMaxPoints   = 256
	sculptTubeMaxSpanSegs = 128
	SculptTubeMaxSegments = 65536
)

// sculptTubeMinGap is the shortest distance two consecutive control points may be apart, below which the centre line has no direction between them.
const sculptTubeMinGap = 1e-6

// sculptTubeChunk is how many consecutive sub-segments share one bounding sphere, which lets a distance query or a brick's bound skip the sub-segments of a far part of a long tube together.
const sculptTubeChunk = 16

// tubeSeg is one straight sub-segment of a compiled tube from a to b: its radius, its half-width and its side vector (the unit direction the width extends along) at each end, each lerped along the segment. ba is b - a and b2 its squared length, and ds is sb - sa, kept so each distance does not recompute them.
type tubeSeg struct {
	A, B   [3]float64 `json:"-" yaml:"-" xml:"-"`
	Ra, Rb float64    `json:"-" yaml:"-" xml:"-"`
	Wa, Wb float64
	Sa, Sb [3]float64
	Ba, ds [3]float64 `json:"-" yaml:"-" xml:"-"`
	B2     float64
	// sec is the cross-section, and qa and qb the edge rounding of a lens or ellipse at each end (0 for a stadium).
	sec    uint8
	qa, qb float64
	// mitreA and mitreB are whether a lens or ellipse sub-segment meets its neighbour at a and at b, where na and nb are the unit normals, along the way the tube runs, of the plane halfway between their directions; an end that meets none, an open tube's tip, is flat. cosh is the cosine of the larger half-angle a mitred end turns by, 1 with none.
	mitreA, mitreB bool
	na, nb         [3]float64
	cosh           float64
	// ta and tb are the fractions of the tube's length at a and b, and g the tube's gather, nil for none.
	ta, tb float64
	g      *tubeGather
	// curl bends a stadium into a crescent (sheet), and inv is the factor that keeps its distance from changing by more than 1 per metre, 1 without.
	curl, inv float64
}

// newTubeSeg is the sub-segment from a to b with those end values.
func newTubeSeg(a, b [3]float64, ra, rb, wa, wb float64, sa, sb [3]float64) tubeSeg {
	ba := scenecore3.Sub3(b, a)
	return tubeSeg{A: a, B: b, Ra: ra, Rb: rb, Wa: wa, Wb: wb, Sa: sa, Sb: sb, Ba: ba, ds: scenecore3.Sub3(sb, sa), B2: ba[0]*ba[0] + ba[1]*ba[1] + ba[2]*ba[2], cosh: 1, inv: 1}
}

// tubeChunk bounds sub-segments [from, to) of a tube: every end point lies within rad of c, and pad is their largest radius plus their largest half-width.
type tubeChunk struct {
	c        [3]float64
	rad, pad float64
	from, to int32
	// cosh is the smallest of the sub-segments' cosh.
	cosh float64
}

// tubeBall is the sphere of radius rad about c that holds a sub-segment's centre line, with pad the most its surface stands off the line and icosh the inverse of its cosh, both scaled as a tubeChunk's are.
type tubeBall struct {
	c               [3]float64
	rad, pad, icosh float64
}

// loses reports whether the sub-segment is farther than d from (x, y, z), so it cannot be the nearest where another one is at d. It may miss that, and never says so wrongly.
func (b *tubeBall) loses(x, y, z, d float64) bool {
	return b.clear(Sq(x-b.c[0])+Sq(y-b.c[1])+Sq(z-b.c[2]), d+SculptMargin(d))
}

// clear is loses for a point whose squared distance from the middle of the sphere is away, with near the distance to lose to and its margin.
func (b *tubeBall) clear(away, near float64) bool {
	reach := (near+b.pad)*b.icosh + b.rad
	return reach > 0 && away > reach*reach
}

// compiledTube is a tube primitive divided into straight sub-segments, the field's only use of it: its distance is the hard minimum over them.
type compiledTube struct {
	Segs   []tubeSeg `json:"-" yaml:"-" xml:"-"`
	chunks []tubeChunk
	// rmax is the largest radius along the tube, and tips the radius at its first and last point when it is open (closed tubes have none).
	Rmax   float64    `json:"-" yaml:"-" xml:"-"`
	Tips   [2]float64 `json:"-" yaml:"-" xml:"-"`
	Closed bool
	// section is the cross-section and edge the fraction of the radius its rim keeps, for a lens or ellipse; curl is a crescent's (a stadium's) bend.
	Section uint8   `json:"-" yaml:"-" xml:"-"`
	Edge    float64 `json:"-" yaml:"-" xml:"-"`
	curl    float64
	// balls bounds each sub-segment on its own, as chunks bounds runs of them.
	balls []tubeBall
	// order is every sub-segment in turn, for what reads a list of them, and fine whether they are so short (Smoothed) that bounds tell as much by chunk as by sub-segment.
	order []int32
	fine  bool
	// all bounds every chunk: each chunk's sphere lies within all.rad of all.c, and all.pad is their largest pad.
	all tubeChunk
	// pointT is the fraction of the length at each control point, colors and chain the colour ramp and bone chain along the length (nil for none), and gather the waves folding a ribbon (sculpt_tube_gather.go).
	PointT []float64 `json:"-" yaml:"-" xml:"-"`
	Colors *tubeRamp
	Chain  *tubeChain
	Gather *tubeGather `json:"-" yaml:"-" xml:"-"`
	// lobes are the panels about the centre line, nil for none (sculpt_lobes.go).
	lobes *scenemotif.Lobes
}

// dist is the sub-segment's distance at (x, y, z). The point's offset from the centre line is split into u along the side vector, taken where the point projects onto the segment, and the rest; ρ = hypot(max(|u| - w, 0), rest) is then its distance from the flat stadium of half-length w the section sweeps, and the distance is that of the round cone, the convex hull of the discs of radius ra at a and rb at b, in the plane of ρ and the position along the segment. With no width it is the round cone's exact distance, and with equal radii the capsule's. A round cone rather than a disc of radius lerped along the segment makes consecutive sub-segments of a tapering tube meet without a ridge: each is tangent to the sphere at their shared end instead of that sphere standing proud of the thinner one.
func (s *tubeSeg) Dist(x, y, z float64) float64 { return s.distUnder(x, y, z, math.Inf(1)) }

// distUnder is dist, or +Inf as soon as it is certain to be above lose: most of a tube's sub-segments lose to the nearest one by their distance from the centre line alone.
func (s *tubeSeg) distUnder(x, y, z, lose float64) float64 {
	if s.g != nil {
		x, y, z = s.warp(x, y, z)
	}
	if s.sec != tubeStadium {
		return s.distSection(x, y, z, lose)
	}
	pax, pay, paz := x-s.A[0], y-s.A[1], z-s.A[2]
	bax, bay, baz := s.Ba[0], s.Ba[1], s.Ba[2]
	b2 := s.B2
	if b2 <= 1e-12 {
		return math.Sqrt(pax*pax+pay*pay+paz*paz) - max(s.Ra, s.Rb)
	}
	ax := pax*bax + pay*bay + paz*baz // the position along the segment, times b2
	t := ax / b2
	h := ClampF64(t, 0, 1)
	// The offset from the centre line, perpendicular to the segment.
	dx, dy, dz := pax-bax*t, pay-bay*t, paz-baz*t
	rho2 := dx*dx + dy*dy + dz*dz
	if s.curl == 0 && s.beyond(rho2, t, lose) {
		return math.Inf(1)
	}
	if w := s.Wa + (s.Wb-s.Wa)*h; w > 0 {
		sx, sy, sz := s.Sa[0]+s.ds[0]*h, s.Sa[1]+s.ds[1]*h, s.Sa[2]+s.ds[2]*h
		k := (sx*bax + sy*bay + sz*baz) / b2
		sx, sy, sz = sx-bax*k, sy-bay*k, sz-baz*k
		if n := math.Sqrt(sx*sx + sy*sy + sz*sz); n >= 1e-12 {
			u := (dx*sx + dy*sy + dz*sz) / n
			if s.curl > 0 {
				// Moving the offset back by the sheet's place along the normal cross(tangent, side), which is -up, measures from the bent sheet.
				c := s.sheet(math.Abs(u), w, s.Ra+(s.Rb-s.Ra)*h)
				bl := math.Sqrt(b2) * n
				nx, ny, nz := (bay*sz-baz*sy)/bl, (baz*sx-bax*sz)/bl, (bax*sy-bay*sx)/bl
				dx, dy, dz = dx-c*nx, dy-c*ny, dz-c*nz
				rho2 = dx*dx + dy*dy + dz*dz
			}
			e := max(math.Abs(u)-w, 0)
			rho2 = max(rho2-u*u, 0) + e*e
		}
	}
	return roundCone(rho2, ax, b2, s.Ra, s.Rb) * s.inv
}

// sheet is how far towards -up a crescent's centre sheet lies u from its middle, for a half-width of w and a radius of r: curl·u²/w across the width, and past it, inside the rounded rim, a slope that eases off to none at the tip. A sheet that ran on flat from the width's end would leave a crease along both rims, which a lock of hair shows as a line down its side.
func (s *tubeSeg) sheet(u, w, r float64) float64 {
	if u <= w {
		return s.curl * (u * u) / w
	}
	if e := u - w; e < r {
		return s.curl * (w + e*(2-e/r))
	}
	return s.curl * (w + r)
}

// drop is the farthest a crescent's sheet lies from the flat one, 0 for any other section.
func (s *tubeSeg) drop() float64 { return s.curl * (max(s.Wa, s.Wb) + max(s.Ra, s.Rb)) }

// beyond reports whether a point is farther than lose from the sub-segment, given its squared distance rho2 from the line through its ends and its place t along it, 0 at a and 1 at b: the surface stands off the centre line by at most the radius and the half-width.
func (s *tubeSeg) beyond(rho2, t, lose float64) bool {
	over := max(-t, t-1, 0)
	reach := lose + SculptMargin(lose) + max(s.Ra, s.Rb) + max(s.Wa, s.Wb)
	return reach < 0 || rho2+over*over*s.B2 > reach*reach
}

// roundCone is the distance from a point to the round cone of radius r1 at a and r2 at b, the convex hull of those two balls, given the point's squared distance rho2 from the line through a and b and ax, its position along it times l2 = |b - a|² (0 at a, l2 at b), by Inigo Quilez's closed form. When one ball holds the other the hull is the larger ball.
func roundCone(rho2, ax, l2, r1, r2 float64) float64 {
	bz := ax - l2
	rr := r1 - r2
	a2 := l2 - rr*rr
	if a2 <= 0 {
		return min(math.Sqrt(rho2+ax*ax/l2)-r1, math.Sqrt(rho2+bz*bz/l2)-r2)
	}
	il2 := 1 / l2
	x2 := rho2 * l2 * l2
	y2 := ax * ax * l2
	z2 := bz * bz * l2
	k := math.Copysign(rr*rr*x2, rr)
	if rr == 0 {
		k = 0
	}
	if math.Copysign(a2*z2, bz) > k {
		return math.Sqrt(x2+z2)*il2 - r2
	}
	if math.Copysign(a2*y2, ax) < k {
		return math.Sqrt(x2+y2)*il2 - r1
	}
	return (math.Sqrt(x2*a2*il2)+ax*rr)*il2 - r1
}

// segDist is the distance from (x, y, z) to the sub-segment's centre line, computed as dist computes it.
func (s *tubeSeg) segDist(x, y, z float64) float64 {
	pax, pay, paz := x-s.A[0], y-s.A[1], z-s.A[2]
	bax, bay, baz := s.Ba[0], s.Ba[1], s.Ba[2]
	b2 := s.B2
	h := 0.0
	if b2 > 1e-12 {
		h = ClampF64((pax*bax+pay*bay+paz*baz)/b2, 0, 1)
	}
	dx, dy, dz := pax-bax*h, pay-bay*h, paz-baz*h
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// interval bounds the sub-segment's distance over the ball of radius r about (x, y, z). The distance lies between the centre-line distance less the radius and half-width and the centre-line distance less the radius, whatever the twist, and the centre-line distance changes by at most 1 per metre. A mitred end reaches past its end of the centre line by up to its half-angle, so there the centre-line distance counts only times cosh (distSection).
func (s *tubeSeg) interval(x, y, z, r float64) (lo, hi float64) {
	seg := s.segDist(x, y, z)
	lo = max(0, seg-r)*s.cosh - (max(s.Ra, s.Rb) + max(s.Wa, s.Wb))
	if s.sec != tubeStadium {
		hi = s.sectionHi(x, y, z, r, seg)
	} else {
		hi = seg + r - min(s.Ra, s.Rb)
	}
	if s.g != nil {
		// The gather moves the ribbon by up to its amplitude along its normal.
		lo, hi = lo-s.g.amp, hi+s.g.amp
	}
	if s.curl > 0 {
		c := s.drop()
		lo, hi = (lo-c)*s.inv, (hi+c)*s.inv
	}
	return lo, hi
}

// chunkLower is a lower bound of the distance of every sub-segment of c over the ball of radius r about (x, y, z).
func (c *tubeChunk) Lower(x, y, z, r float64) float64 {
	d := math.Sqrt(Sq(x-c.c[0]) + Sq(y-c.c[1]) + Sq(z-c.c[2]))
	return max(0, d-c.rad-r)*c.cosh - c.pad
}

// eval is the tube's distance at (x, y, z), the minimum over the sub-segments segs lists, or over all of them when segs is nil. Over all of them it skips a chunk whose lower bound cannot beat the nearest sub-segment found so far, which leaves the minimum exactly as a sweep of every sub-segment gives it.
func (t *compiledTube) Eval(segs []int32, x, y, z float64) float64 {
	return t.EvalUnder(segs, math.Inf(1), x, y, z)
}

// EvalUnder is eval, except that a distance of lose or more may come out as any value of lose or more.
func (t *compiledTube) EvalUnder(segs []int32, lose, x, y, z float64) float64 {
	if t.Gather != nil {
		return t.Gather.Scale(t.evalWarped(segs, math.Inf(1), x, y, z))
	}
	if t.lobes != nil {
		return t.evalLobed(segs, x, y, z)
	}
	return t.evalWarped(segs, lose, x, y, z)
}

// evalWarped is eval before a gather's distance scaling: the minimum over the sub-segments of the distance at the point each one's gather moves (x, y, z) to, or d when none is under it.
func (t *compiledTube) evalWarped(segs []int32, d, x, y, z float64) float64 {
	if segs != nil {
		for len(segs) > tubeBatch {
			d = t.evalBatch(segs[:tubeBatch], d, x, y, z)
			segs = segs[tubeBatch:]
		}
		return t.evalBatch(segs, d, x, y, z)
	}
	// The chunk that comes nearest first, so that most others lose to it by their spheres; the minimum is the same in any order.
	var los [64]float64
	for from := 0; from < len(t.chunks); from += len(los) {
		chunks := t.chunks[from:min(from+len(los), len(t.chunks))]
		first := 0
		for k := range chunks {
			los[k] = chunks[k].Lower(x, y, z, 0)
			if los[k] < los[first] {
				first = k
			}
		}
		for n := range chunks {
			k := n
			switch n {
			case 0:
				k = first
			case first:
				k = 0
			}
			if los[k]-SculptMargin(los[k]) <= d {
				d = t.evalBatch(t.order[chunks[k].from:chunks[k].to], d, x, y, z)
			}
		}
	}
	return d
}

// TubeSide is the coordinate along axis ax of the middle of the sphere holding a tube primitive, whose sign says on which side of a mirror plane the tube lies; 0 for any other shape.
func (p *CompiledPrim) TubeSide(ax int) float64 {
	if p.Tube == nil {
		return 0
	}
	return p.Tube.all.c[ax]
}

// tubeBatch is how many sub-segments evalBatch takes at most.
const tubeBatch = 16

// evalBatch is the minimum of d and the distances of the sub-segments segs lists. It reads the one whose middle is nearest first, since most others then lose to it by their spheres, or an ellipse's by their tangent lines, at a fraction of what a distance costs; the minimum is the same in any order.
func (t *compiledTube) evalBatch(segs []int32, d, x, y, z float64) float64 {
	if len(segs) < 3 {
		// A plain comparison rather than math.Min: no distance is NaN, and it is the hot loop of sampling.
		for _, j := range segs {
			if t.balls[j].loses(x, y, z, d) {
				continue
			}
			if v := t.Segs[j].distUnder(x, y, z, d); v < d {
				d = v
			}
		}
		return d
	}
	var away [tubeBatch]float64
	first := 0
	for k, j := range segs {
		c := &t.balls[j].c
		away[k&(tubeBatch-1)] = Sq(x-c[0]) + Sq(y-c[1]) + Sq(z-c[2])
		if away[k&(tubeBatch-1)] < away[first&(tubeBatch-1)] {
			first = k
		}
	}
	lines := t.Section == tubeEllipse && t.Gather == nil
	near := d + SculptMargin(d)
	if j := segs[first]; !t.balls[j].clear(away[first&(tubeBatch-1)], near) {
		if v := t.Segs[j].distUnder(x, y, z, d); v < d {
			d, near = v, v+SculptMargin(v)
		}
	}
	for k, j := range segs {
		if k == first || t.balls[j].clear(away[k&(tubeBatch-1)], near) || lines && t.Segs[j].misses(x, y, z, d) {
			continue
		}
		if v := t.Segs[j].distUnder(x, y, z, d); v < d {
			d, near = v, v+SculptMargin(v)
		}
	}
	return d
}

// Near is Bound with a closer look at each sub-segment it keeps, which costs the distance of each: for a small ball many samples share. What it keeps still holds the nearest sub-segment of every point of the balls.
func (t *compiledTube) Near(centres [][3]float64, r float64, segs *[]int32) (lo, hi float64) {
	start := len(*segs)
	lo, hi = t.Bound(centres, r, segs)
	found, least, most := t.Nearer(centres, r, (*segs)[start:], nil)
	*segs = (*segs)[:start+len(found)]
	return max(lo, least), min(hi, most)
}

// Nearer leaves in segs, as Bound finds them for the balls of radius r about centres, those a closer look still finds may be the nearest somewhere in the balls, and bounds their minimum there. room, when it is not nil, is scratch space for their lower bounds.
func (t *compiledTube) Nearer(centres [][3]float64, r float64, segs []int32, room *[]float64) (kept []int32, lo, hi float64) {
	lo, hi = math.Inf(-1), math.Inf(1)
	if t.Gather != nil || t.lobes != nil || t.curl > 0 || len(segs) < 3 {
		return segs, lo, hi
	}
	if room == nil {
		room = new([]float64)
	}
	*room = slices.Grow((*room)[:0], len(segs))
	los := (*room)[:len(segs)]
	lo = math.Inf(1)
	for k, j := range segs {
		los[k] = math.Inf(1)
		for _, c := range centres {
			l, h := t.Segs[j].around(c, r)
			los[k], hi = min(los[k], l), min(hi, h)
		}
		lo = min(lo, los[k])
	}
	kept = segs[:0]
	for k, j := range segs {
		if los[k]-SculptMargin(los[k]) <= hi+SculptMargin(hi) {
			kept = append(kept, j)
		}
	}
	return kept, lo, hi
}

// around bounds the sub-segment's distance over the ball of radius r about p from its distance at p, as interval does without it: infinite where the sub-segment twists too much or is too thin to tell.
func (s *tubeSeg) around(p [3]float64, r float64) (lo, hi float64) {
	lo, hi = math.Inf(-1), math.Inf(1)
	wide := max(s.Ra, s.Rb) + max(s.Wa, s.Wb)
	if s.B2 <= 1e-12 || s.curl > 0 || s.g != nil {
		return lo, hi
	}
	l := math.Sqrt(s.B2)
	t := scenecore3.Dot3(scenecore3.Sub3(p, s.A), s.Ba) / s.B2
	h := ClampF64(t, 0, 1)
	// vary is how far the section's outline moves from one end to the other: as its half-axes change, and as its side vector turns.
	vary := math.Abs(s.Wb - s.Wa)
	var side [3]float64
	if max(s.Wa, s.Wb) > 0 {
		along := scenecore3.Dot3(s.Sa, s.Ba) / s.B2
		turn := Norm3(s.ds)
		if Norm3(scenecore3.Sub3(s.Sa, Scale3(s.Ba, along))) < .5 || turn > .05 {
			return lo, hi
		}
		vary += 5 * turn * wide
		for k := range 3 {
			side[k] = s.Sa[k] + s.ds[k]*h
		}
		side = Unit3(scenecore3.Sub3(side, Scale3(s.Ba, scenecore3.Dot3(side, s.Ba)/s.B2)))
	}
	slack := 1e-6*wide + 1e-9
	if s.sec == tubeStadium {
		d := s.Dist(p[0], p[1], p[2])
		return d - r - vary - slack, d + r + vary + slack
	}
	vary += math.Abs(s.Rb-s.Ra) + 2*math.Abs(s.qb-s.qa)
	if s.flat() {
		return lo, hi
	}
	off := scenecore3.Sub3(scenecore3.Sub3(p, s.A), Scale3(s.Ba, t))
	rho := Norm3(off)
	u := min(math.Abs(scenecore3.Dot3(off, side)), rho)
	w, rad, q := s.Wa+(s.Wb-s.Wa)*h, s.Ra+(s.Rb-s.Ra)*h, s.qa+(s.qb-s.qa)*h
	dc := sectionCore(s.sec, u, math.Sqrt(max(rho*rho-u*u, 0)), rad+w-q, rad-q)
	da := max(-t, t-1) * l
	// The flat-ended section is never nearer than the mitred one.
	hi = math.Hypot(max(dc, 0), max(da, 0)) + min(max(dc, da), 0) - q + r + 2*vary + slack
	// A point past a mitred end belongs to the section alone as far as that end's plane, which leans out by less than the turn's tangent times the distance from the centre line.
	lean := math.Sqrt(max(1-s.cosh*s.cosh, 0)) / s.cosh
	across, past := dc-r-vary-slack, da-r-(rho+r)*lean-slack
	qm := max(s.qa, s.qb)
	if across <= 0 && past <= 0 {
		return across - qm, hi
	}
	return math.Hypot(max(across, 0), max(past, 0)) - qm, hi
}

// bound bounds the tube's distance, joined with its reflection when centres holds the mirrored centre too, over the ball of radius r about each centre, and appends to segs, when it is not nil, the sub-segments that can be the nearest anywhere in those balls: every other one is above the bound's upper end there, so the minimum over the ones kept is exactly the tube's distance.
func (t *compiledTube) Bound(centres [][3]float64, r float64, segs *[]int32) (lo, hi float64) {
	lo, hi = t.boundWarped(centres, r, segs)
	if t.Gather != nil {
		lo, hi = t.Gather.scaleInterval(lo, hi)
	}
	return lo, hi
}

// boundWarped is bound before a gather's distance scaling.
func (t *compiledTube) boundWarped(centres [][3]float64, r float64, segs *[]int32) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(1)
	start := 0
	if segs != nil {
		start = len(*segs)
	}
	// hi starts from the chunk with the lowest bound, which prunes far more chunks in the index-order pass below than starting from +Inf. That chunk is never pruned (its bound is at most its sub-segments' upper ends), and a pruned chunk's sub-segments all lie above the final hi, so lo, hi and the sub-segments kept are what a pass from +Inf gives.
	best, bestLo := -1, math.Inf(1)
	// The first lower bounds of the chunks and of the sub-segments in segs, so that a later pass need not compute them again.
	var clos [32]float64
	var jlos [128]float64
	for ci := range t.chunks {
		clo := t.chunkLower(ci, centres, r)
		if ci < len(clos) {
			clos[ci] = clo
		}
		if clo < bestLo {
			best, bestLo = ci, clo
		}
	}
	if best >= 0 {
		for j := t.chunks[best].from; j < t.chunks[best].to; j++ {
			_, jhi := t.SegInterval(j, centres, r)
			hi = min(hi, jhi)
		}
	}
	if segs == nil && t.fine {
		return bestLo, hi
	}
	for ci := range t.chunks {
		c := &t.chunks[ci]
		var clo float64
		if ci < len(clos) {
			clo = clos[ci]
		} else {
			clo = t.chunkLower(ci, centres, r)
		}
		if ci != best && clo-SculptMargin(clo) > hi+SculptMargin(hi) {
			lo = min(lo, clo)
			continue
		}
		for j := c.from; j < c.to; j++ {
			jlo, jhi := t.SegInterval(j, centres, r)
			lo, hi = min(lo, jlo), min(hi, jhi)
			if segs != nil {
				if k := len(*segs) - start; k < len(jlos) {
					jlos[k] = jlo
				}
				*segs = append(*segs, j)
			}
		}
	}
	if segs != nil {
		// Keep only the sub-segments whose lower bound reaches the final upper bound, in index order.
		kept := (*segs)[:start]
		for k, j := range (*segs)[start:] {
			var jlo float64
			if k < len(jlos) {
				jlo = jlos[k]
			} else {
				jlo, _ = t.SegInterval(j, centres, r)
			}
			if jlo-SculptMargin(jlo) <= hi+SculptMargin(hi) {
				kept = append(kept, j)
			}
		}
		*segs = kept
	}
	return lo, hi
}

// chunkLower is chunk ci's lower bound over the ball of radius r about each of centres.
func (t *compiledTube) chunkLower(ci int, centres [][3]float64, r float64) float64 {
	lo := math.Inf(1)
	for _, p := range centres {
		lo = min(lo, t.chunks[ci].Lower(p[0], p[1], p[2], r))
	}
	if t.lobes != nil {
		lo *= t.lobes.Inv()
	}
	return lo
}

// segInterval is sub-segment j's interval over the ball of radius r about each of centres, joined by a hard minimum.
func (t *compiledTube) SegInterval(j int32, centres [][3]float64, r float64) (lo, hi float64) {

	lo, hi = math.Inf(1), math.Inf(1)
	for _, p := range centres {
		l, h := t.Segs[j].interval(p[0], p[1], p[2], r)
		lo, hi = min(lo, l), min(hi, h)
	}
	if t.lobes != nil {
		// The grooves lie between the plain tube and their full depth under it.
		lo, hi = lo*t.lobes.Inv(), (hi+t.lobes.Reach())*t.lobes.Inv()
	}
	return lo, hi
}

// lower is a lower bound of the tube's distance over the ball of radius r about each of centres, from the sphere that holds every chunk: no larger than the lower bound bound gives, and far cheaper.
func (t *compiledTube) Lower(centres [][3]float64, r float64) float64 {
	lo := math.Inf(1)
	for _, p := range centres {
		lo = min(lo, t.all.Lower(p[0], p[1], p[2], r))
	}
	if t.lobes != nil {
		lo *= t.lobes.Inv()
	}
	if t.Gather != nil {
		lo, _ = t.Gather.scaleInterval(lo, lo)
	}
	return lo
}

// compileTube validates tube primitive i and divides it into sub-segments, refusing a tube that would take the sculpt's sub-segments past SculptTubeMaxSegments, of which used are taken already.
// snap, when not nil, moves the centre line's points after rot has turned them and before the spline is built through them, as CompileSculpt's surface snapping does.
// xf, when not nil, is the repeated copy's transform, applied to the points and up after rot and before snap; the points' radii and widths arrive scaled.
func CompileTube(path string, p *SculptPrimitive, used int, xf *RepeatXform, snap func(pts [][3]float64) error, draft bool) (*compiledTube, error) {
	field := func(parts ...any) string { return SubPath(path, parts...) }
	for _, fv := range []struct {
		key string
		set bool
	}{
		{"pos", p.Pos != [3]float64{}}, {"radius", p.Radius != 0}, {"radiusB", p.RadiusB != 0}, {"tubeRadius", p.TubeRadius != 0},
		{"radii", p.Radii != [3]float64{}}, {"size", p.Size != [3]float64{}}, {"round", p.Round != 0}, {"a", p.A != [3]float64{}}, {"b", p.B != [3]float64{}},
	} {
		if p.Sets(fv.key, fv.set) && !(p.generated && fv.key == "radius") {
			return nil, SculptFieldErr(field(fv.key), "a tube reads its shape from points (each a pos, radius, width and twist), not %s; move it into the points", fv.key)
		}
	}
	n := len(p.Points)
	if n < SculptTubeMinPoints || n > SculptTubeMaxPoints {
		return nil, SculptFieldErr(field("points"), "a tube needs %d to %d points, got %d", SculptTubeMinPoints, SculptTubeMaxPoints, n)
	}
	if p.Closed && n < 3 {
		return nil, SculptFieldErr(field("closed"), "a closed tube needs at least 3 points, got %d", n)
	}
	anyThick := false
	for j, pt := range p.Points {
		for _, fv := range []struct {
			Key string    `json:"-" yaml:"-" xml:"-"`
			Vs  []float64 `json:"-" yaml:"-" xml:"-"`
		}{{"pos", pt.Pos[:]}, {"radius", []float64{pt.Radius}}, {"width", []float64{pt.Width}}, {"twist", []float64{pt.Twist}}} {
			if err := CheckFinite(field("points", j, fv.Key), fv.Vs...); err != nil {
				return nil, err
			}
		}
		if pt.Radius < 0 {
			return nil, SculptFieldErr(field("points", j, "radius"), "must be non-negative, got %v", pt.Radius)
		}
		if pt.Width < 0 {
			return nil, SculptFieldErr(field("points", j, "width"), "must be non-negative, got %v", pt.Width)
		}
		anyThick = anyThick || pt.Radius > 0 || pt.Width > 0
	}
	if !anyThick {
		return nil, SculptFieldErr(field("points"), "every point has radius and width 0, so the tube has no volume; give some points a radius")
	}
	for j := 1; j < n && p.pointFrames == nil; j++ {
		if Dist3(p.Points[j].Pos, p.Points[j-1].Pos) < sculptTubeMinGap {
			return nil, SculptFieldErr(field("points", j, "pos"), "is within %g m of points[%d]; consecutive points must be apart for the centre line to have a direction, so drop the repeated point", sculptTubeMinGap, j-1)
		}
	}
	if p.Closed && p.pointFrames == nil && Dist3(p.Points[n-1].Pos, p.Points[0].Pos) < sculptTubeMinGap {
		return nil, SculptFieldErr(field("points", n-1, "pos"), "is within %g m of points[0]; a closed tube joins its last point back to the first, so drop the repeated last point", sculptTubeMinGap)
	}
	section := p.Section
	if section == "" && p.Joints != nil {
		// A ball swept along the tube would make a knot as long as the tube is thick.
		section = "ellipse"
	}
	if section == "" && p.Edge != nil {
		// Who rounds the edge of a cuff, a dial or a cap means one with flat ends, which a stadium closes with a ball.
		section = "ellipse"
	}
	sec, err := tubeSection(field("section"), section)
	if err != nil {
		return nil, err
	}
	if err := checkEdge(field("edge"), p.Edge); err != nil {
		return nil, err
	}
	edge := SculptDefaultEdge
	if p.Edge != nil {
		if sec == tubeStadium {
			return nil, SculptFieldErrFix(field("edge"), "set section: lens, ellipse or crescent, or drop edge", "a stadium section is rounded by its radius, so it has no edge")
		}
		edge = *p.Edge
	}
	curl := 0.0
	if sec == tubeCrescent {
		sec, curl = tubeStadium, edge
	}
	var up [3]float64
	if p.Up != nil {
		if err := CheckFinite(field("up"), p.Up[:]...); err != nil {
			return nil, err
		}
		up = *p.Up
		if l := Norm3(up); l < 1e-12 {
			return nil, SculptFieldErr(field("up"), "must not be zero length")
		}
	}

	pts := make([][3]float64, n)
	for j := range pts {
		pts[j] = p.Points[j].Pos
	}
	if p.Rot != [3]float64{} {
		// A tube turns about its points' centroid, and its up with it, as a capsule turns about its midpoint.
		rot := SculptRotation(p.Rot)
		var c [3]float64
		for _, q := range pts {
			for k := range 3 {
				c[k] += q[k] / float64(n)
			}
		}
		for j := range pts {
			pts[j] = RotateAbout(rot, c, pts[j])
		}
		if p.Up != nil {
			up = RotateAbout(rot, [3]float64{}, up)
		}
	}
	if xf != nil {
		for j := range pts {
			pts[j] = xf.Point(pts[j])
		}
		up = xf.Dir(up)
	}
	p.placeOwnFramePoints(pts)
	if p.pointFrames != nil {
		// Points of different frames can meet once placed, which the check on the written points cannot see.
		for j := 1; j < n; j++ {
			if Dist3(pts[j], pts[j-1]) < sculptTubeMinGap {
				return nil, SculptFieldErr(field("points", j, "pos"), "is placed within %g m of points[%d] by their frames; consecutive points must be apart for the centre line to have a direction", sculptTubeMinGap, j-1)
			}
		}
		if p.Closed && Dist3(pts[n-1], pts[0]) < sculptTubeMinGap {
			return nil, SculptFieldErr(field("points", n-1, "pos"), "is placed within %g m of points[0] by their frames, which a closed tube joins it back to", sculptTubeMinGap)
		}
	}
	if snap != nil {
		if err := snap(pts); err != nil {
			return nil, err
		}
		// Snapping can bring two consecutive points together, which leaves the centre line no direction between them.
		for j := 1; j < n; j++ {
			if Dist3(pts[j], pts[j-1]) < sculptTubeMinGap {
				return nil, SculptFieldErr(field("points", j, "pos"), "snaps to within %g m of points[%d]; consecutive points must stay apart for the centre line to have a direction, so give one of them another snap dir or drop it", sculptTubeMinGap, j-1)
			}
		}
		if p.Closed && Dist3(pts[n-1], pts[0]) < sculptTubeMinGap {
			return nil, SculptFieldErr(field("points", n-1, "pos"), "snaps to within %g m of points[0], which a closed tube joins it back to; give one of them another snap dir or drop it", sculptTubeMinGap)
		}
	}

	// The spans of the centre line: n-1 for an open tube, n for a closed one, each a cubic Hermite equal to the centripetal Catmull-Rom span through its four neighbouring points.
	spans := n - 1
	if p.Closed {
		spans = n
	}
	ctrl := func(k int) [3]float64 {
		if p.Closed {
			return pts[((k%n)+n)%n]
		}
		switch {
		case k < 0:
			return scenecore3.Sub3(Scale3(pts[0], 2), pts[1])
		case k >= n:
			return scenecore3.Sub3(Scale3(pts[n-1], 2), pts[n-2])
		}
		return pts[k]
	}
	type hermite struct{ p0, p1, m0, m1 [3]float64 }
	curves := make([]hermite, spans)
	for s := range spans {
		p0, p1, p2, p3 := ctrl(s-1), ctrl(s), ctrl(s+1), ctrl(s+2)
		t01, t12, t23 := math.Sqrt(Dist3(p0, p1)), math.Sqrt(Dist3(p1, p2)), math.Sqrt(Dist3(p2, p3))
		var m1, m2 [3]float64
		for k := range 3 {
			m1[k] = t12 * ((p1[k]-p0[k])/t01 - (p2[k]-p0[k])/(t01+t12) + (p2[k]-p1[k])/t12)
			m2[k] = t12 * ((p2[k]-p1[k])/t12 - (p3[k]-p1[k])/(t12+t23) + (p3[k]-p2[k])/t23)
		}
		curves[s] = hermite{p1, p2, m1, m2}
	}
	at := func(h *hermite, u float64) (pos, tan [3]float64) {
		u2, u3 := u*u, u*u*u
		h00, h10, h01, h11 := 2*u3-3*u2+1, u3-2*u2+u, -2*u3+3*u2, u3-u2
		d00, d10, d01, d11 := 6*u2-6*u, 3*u2-4*u+1, -6*u2+6*u, 3*u2-2*u
		for k := range 3 {
			pos[k] = h00*h.p0[k] + h10*h.m0[k] + h01*h.p1[k] + h11*h.m1[k]
			tan[k] = d00*h.p0[k] + d10*h.m0[k] + d01*h.p1[k] + d11*h.m1[k]
		}
		if l := Norm3(tan); l > 1e-15 {
			return pos, Scale3(tan, 1/l)
		}
		// A vanishing derivative (the spline stops for an instant) takes the chord's direction.
		return pos, Unit3(scenecore3.Sub3(h.p1, h.p0))
	}

	// radiusAt, widthAt and twistAt are the values on span s at u: the points' own, interpolated between them, or for a tube written with from its curves at t = (s + u) / (n - 1), the fraction of its length (its points lie evenly along it), so a key between two points is kept rather than smoothed over by the points' interpolation.
	radius := monotoneProfile(p.Points, p.Closed, func(q SculptTubePoint) float64 { return q.Radius })
	width := monotoneProfile(p.Points, p.Closed, func(q SculptTubePoint) float64 { return q.Width })
	twist := monotoneProfile(p.Points, p.Closed, func(q SculptTubePoint) float64 { return q.Twist })
	radiusAt, widthAt, twistAt := radius.At, width.At, twist.At
	gen := p.curves
	if gen != nil {
		tOf := func(s int, u float64) float64 { return (float64(s) + u) / float64(n-1) }
		radiusAt = func(s int, u float64) float64 { return gen.radius.At(tOf(s, u)) }
		widthAt = func(s int, u float64) float64 { return gen.width.At(tOf(s, u)) }
		twistAt = func(s int, u float64) float64 { return gen.twist.At(tOf(s, u)) }
	}

	// swollen are the knots of a jointed tube, and lengthTo the fraction of its length at the start of every span.
	var swollen *tubeJoints
	var lengthTo []float64
	if p.Joints != nil {
		lengthTo = make([]float64, spans+1)
		thick := 0.0
		for s := range spans {
			prev, _ := at(&curves[s], 0)
			lengthTo[s+1] = lengthTo[s]
			for k := 1; k <= 32; k++ {
				u := float64(k) / 32
				q, _ := at(&curves[s], u)
				lengthTo[s+1] += Dist3(prev, q)
				prev, thick = q, max(thick, radiusAt(s, u))
			}
		}
		full := lengthTo[spans]
		for s := range lengthTo {
			lengthTo[s] /= full
		}
		var err error
		if swollen, err = compileJoints(field, p.Joints, full, thick, p.Closed); err != nil {
			return nil, err
		}
		swell := func(f func(s int, u float64) float64) func(s int, u float64) float64 {
			return func(s int, u float64) float64 {
				return f(s, u) * swollen.swell(lengthTo[s]+(lengthTo[s+1]-lengthTo[s])*u)
			}
		}
		radiusAt, widthAt = swell(radiusAt), swell(widthAt)
	}

	// Samples along the centre line: the sub-segments' end points, shared between neighbours.
	type sample struct {
		pos, tan [3]float64
		r, w, tw float64
	}
	samples := make([]sample, 0, spans+1)
	// pointSample is the sample at each control point, the first point's first; a closed tube's last span ends back at the first point.
	pointSample := make([]int, 1, spans+1)
	total := used
	var breaks []float64
	for s := range spans {
		h := &curves[s]
		// A span is divided at every key of a generated tube's curves inside it, where the curve may turn sharply, and each piece between into as many sub-segments as its turn, twist, radius and width ask for.
		breaks = append(breaks[:0], 0)
		if gen != nil {
			breaks = gen.keysIn(float64(s)/float64(n-1), float64(s+1)/float64(n-1), breaks)
			slices.Sort(breaks)
			breaks = slices.Compact(breaks)
		}
		if swollen != nil {
			breaks = swollen.breaks(lengthTo[s], lengthTo[s+1], breaks)
			slices.Sort(breaks)
			breaks = slices.Compact(breaks)
		}
		breaks = append(breaks, 1)
		for b := 1; b < len(breaks); b++ {
			ua, ub := breaks[b-1], breaks[b]
			uAt := func(frac float64) float64 { return ua + (ub-ua)*frac }
			var turn float64
			_, prev := at(h, ua)
			for k := 1; k < 64; k++ {
				_, tk := at(h, uAt(float64(k)/63))
				turn += math.Acos(ClampF64(scenecore3.Dot3(prev, tk), -1, 1))
				prev = tk
			}
			turnDeg := turn * 180 / math.Pi
			twistDeg := math.Abs(twistAt(s, ub)-twistAt(s, ua)) * 180 / math.Pi
			valueSegs := max(profileSegments(func(u float64) float64 { return radiusAt(s, u) }, ua, ub), profileSegments(func(u float64) float64 { return widthAt(s, u) }, ua, ub))
			var segs int
			if draft {
				segs = int(math.Ceil(turnDeg/12-1e-9)) + int(math.Ceil(twistDeg/20-1e-9)) + min(valueSegs, 4)
				segs = min(max(segs, 1), 16)
			} else {
				segs = int(math.Ceil(turnDeg/2-1e-9)) + int(math.Ceil(twistDeg/5-1e-9)) + valueSegs
				segs = min(max(segs, 1), sculptTubeMaxSpanSegs)
			}
			total += segs
			if total > SculptTubeMaxSegments {
				return nil, SculptFieldErr(field("points"), "the sculpt's tubes need %d or more straight sub-segments, more than the %d kiln evaluates; use fewer points, less turn or less twist between them", total, SculptTubeMaxSegments)
			}
			for k := range segs + 1 {
				if k == 0 && (s > 0 || b > 1) {
					continue
				}
				u := uAt(float64(k) / float64(segs))
				pos, tan := at(h, u)
				samples = append(samples, sample{pos: pos, tan: tan, r: math.Max(0, radiusAt(s, u)), w: math.Max(0, widthAt(s, u)), tw: twistAt(s, u)})
			}
		}
		pointSample = append(pointSample, len(samples)-1)
	}
	if p.Closed {
		// The last sample is the first point again; its frame must come back to the first's.
		samples[len(samples)-1].pos = samples[0].pos
	}

	// The side vector: normalize(cross(T, up)) at the first point, carried along by the rotation-minimising double-reflection frame (Wang et al. 2008).
	t0 := samples[0].tan
	if p.Up == nil {
		// A repeated copy takes the default up of the authored tube, turned with it, so a fan of ribbons keeps its faces turned as the repeat turns them.
		up = defaultTubeUp(t0)
		if xf != nil {
			up = xf.Dir(defaultTubeUp(xf.undir(t0)))
		}
	}
	upN := Unit3(up)
	side0 := scenecore3.Cross3(t0, upN)
	if Norm3(side0) < 1e-6 {
		// The author writes up in the file's frame, before rot turns it, so the suggestion is a perpendicular to the first tangent as written: the transpose of the rotation takes t0 back to it.
		tw := t0
		if xf != nil {
			tw = Unit3(xf.undir(tw))
		}
		if p.Rot != [3]float64{} {
			tw = Unit3(RotateAbout(transpose3(SculptRotation(p.Rot)), [3]float64{}, tw))
		}
		return nil, SculptFieldErr(field("up"), "is parallel to the tube's direction at its first point, so it cannot orient the cross-section; give an up perpendicular to it, such as %v", FmtVec3(Unit3(scenecore3.Cross3(scenecore3.Cross3(tw, defaultTubeUp(tw)), tw))))
	}
	sides := make([][3]float64, len(samples))
	sides[0] = Unit3(side0)
	for k := 1; k < len(samples); k++ {
		sides[k] = rmfStep(samples[k-1].pos, samples[k].pos, samples[k-1].tan, samples[k].tan, sides[k-1])
	}
	lengths := make([]float64, len(samples))
	for k := 1; k < len(samples); k++ {
		lengths[k] = lengths[k-1] + Dist3(samples[k-1].pos, samples[k].pos)
	}
	var seam float64
	if p.Closed {
		// Spread the frame's leftover rotation at the seam linearly along the length, so it comes back to where it started.
		last := sides[len(sides)-1]
		seam = math.Atan2(scenecore3.Dot3(scenecore3.Cross3(last, sides[0]), t0), scenecore3.Dot3(last, sides[0]))
	}
	for k := range samples {
		angle := samples[k].tw
		if p.Closed && lengths[len(lengths)-1] > 0 {
			angle += seam * lengths[k] / lengths[len(lengths)-1]
		}
		sides[k] = Unit3(RotateAboutAxis(sides[k], samples[k].tan, angle))
	}

	t := &compiledTube{Closed: p.Closed, Section: sec, curl: curl}
	full := lengths[len(lengths)-1]
	frac := func(k int) float64 {
		if full <= 0 {
			return 0
		}
		return lengths[k] / full
	}
	t.PointT = make([]float64, n)
	for j := range n {
		t.PointT[j] = frac(pointSample[j])
	}
	if sec != tubeStadium {
		t.Edge = edge
	}
	// The samples, rather than the points, hold a generated tube's radius between its points; a tube written with points never exceeds them between.
	for _, q := range samples {
		t.Rmax = math.Max(t.Rmax, q.r)
	}
	if !p.Closed {
		t.Tips = [2]float64{samples[0].r, samples[len(samples)-1].r}
	}
	t.Segs = make([]tubeSeg, len(samples)-1)
	for k := range t.Segs {
		a, b := &samples[k], &samples[k+1]
		t.Segs[k] = newTubeSeg(a.pos, b.pos, a.r, b.r, a.w, b.w, sides[k], sides[k+1])
		t.Segs[k].ta, t.Segs[k].tb = frac(k), frac(k+1)
		if sec != tubeStadium {
			t.Segs[k].sec, t.Segs[k].qa, t.Segs[k].qb = sec, edge*a.r, edge*b.r
		}
	}
	if sec != tubeStadium {
		for k := range t.Segs {
			next := k + 1
			if next == len(t.Segs) {
				if !p.Closed {
					break
				}
				next = 0
			}
			mitre(&t.Segs[k], &t.Segs[next])
		}
	}
	if curl > 0 {
		t.bend()
	}
	if p.Gather != nil {
		if err := compileGather(field, p.Gather, t, full); err != nil {
			return nil, err
		}
	}
	t.rebuildBounds()
	return t, nil
}

// rebuildBounds builds the bounding spheres of each sub-segment, each chunk and the whole tube from t.segs.
func (t *compiledTube) rebuildBounds() {
	t.balls, t.order = make([]tubeBall, len(t.Segs)), make([]int32, len(t.Segs))
	for j := range t.Segs {
		t.order[j] = int32(j)
		s := &t.Segs[j]
		b := &t.balls[j]
		for k := range 3 {
			b.c[k] = (s.A[k] + s.B[k]) * 0.5
		}
		b.rad = max(Dist3(b.c, s.A), Dist3(b.c, s.B))
		b.rad += 1e-9 * (1 + b.rad)
		b.pad = (max(s.Ra, s.Rb) + max(s.Wa, s.Wb) + s.drop() + s.g.Reach()) * s.inv
		b.icosh = 1 / (s.cosh * s.inv)
	}
	t.chunks = t.chunks[:0]
	for from := 0; from < len(t.Segs); from += sculptTubeChunk {
		to := min(from+sculptTubeChunk, len(t.Segs))
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		var pad float64
		cosh := 1.0
		for j := from; j < to; j++ {
			s := &t.Segs[j]
			cosh = math.Min(cosh, s.cosh)
			for k := range 3 {
				lo[k] = math.Min(lo[k], math.Min(s.A[k], s.B[k]))
				hi[k] = math.Max(hi[k], math.Max(s.A[k], s.B[k]))
			}
			pad = math.Max(pad, math.Max(s.Ra, s.Rb)+math.Max(s.Wa, s.Wb)+s.drop()+s.g.Reach())
		}
		// A crescent's distances are scaled by its inv, the same on every sub-segment, so its bounds are too.
		inv := t.Segs[from].inv
		c := tubeChunk{from: int32(from), to: int32(to), pad: pad * inv, cosh: cosh * inv}
		for k := range 3 {
			c.c[k] = (lo[k] + hi[k]) * 0.5
		}
		for j := from; j < to; j++ {
			c.rad = math.Max(c.rad, math.Max(Dist3(c.c, t.Segs[j].A), Dist3(c.c, t.Segs[j].B)))
		}
		// Rounding in the distances above must not shrink the sphere below an end point.
		c.rad += 1e-9 * (1 + c.rad)
		t.chunks = append(t.chunks, c)
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	t.all = tubeChunk{cosh: 1}
	for _, c := range t.chunks {
		t.all.cosh = math.Min(t.all.cosh, c.cosh)
		for k := range 3 {
			lo[k], hi[k] = math.Min(lo[k], c.c[k]-c.rad), math.Max(hi[k], c.c[k]+c.rad)
		}
		t.all.pad = math.Max(t.all.pad, c.pad)
	}
	for k := range 3 {
		t.all.c[k] = (lo[k] + hi[k]) * 0.5
	}
	for _, c := range t.chunks {
		t.all.rad = math.Max(t.all.rad, Dist3(t.all.c, c.c)+c.rad)
	}
	t.all.rad += 1e-9 * (1 + t.all.rad)
}

// bend makes every sub-segment a crescent's, curling by t.curl, and scales their distances so they change by at most 1 per metre: the sheet rises across the width by at most 2·curl per metre, and along a sub-segment by at most curl times how fast its half-width and its radius change.
func (t *compiledTube) bend() {
	slope := 0.0
	for k := range t.Segs {
		s := &t.Segs[k]
		if s.B2 > 1e-12 {
			slope = math.Max(slope, (math.Abs(s.Wb-s.Wa)+math.Abs(s.Rb-s.Ra))/math.Sqrt(s.B2))
		}
	}
	inv := 1 / (1 + t.curl*(2+slope))
	for k := range t.Segs {
		t.Segs[k].curl, t.Segs[k].inv = t.curl, inv
	}
}

// defaultTubeUp is whichever of +Y, +Z and +X is least parallel to the tangent t, the first in that order on a tie.
func defaultTubeUp(t [3]float64) [3]float64 {
	best, bestDot := [3]float64{0, 1, 0}, math.Abs(t[1])
	if d := math.Abs(t[2]); d < bestDot {
		best, bestDot = [3]float64{0, 0, 1}, d
	}
	if d := math.Abs(t[0]); d < bestDot {
		best = [3]float64{1, 0, 0}
	}
	return best
}

// rmfStep carries the reference vector r at x0 (tangent t0) to x1 (tangent t1) by the double reflection of Wang, Jüttler, Zheng and Liu (2008), which approximates the rotation-minimising frame to fourth order.
func rmfStep(x0, x1, t0, t1, r [3]float64) [3]float64 {
	v1 := scenecore3.Sub3(x1, x0)
	c1 := scenecore3.Dot3(v1, v1)
	if c1 < 1e-30 {
		return r
	}
	rl := scenecore3.Sub3(r, Scale3(v1, 2/c1*scenecore3.Dot3(v1, r)))
	tl := scenecore3.Sub3(t0, Scale3(v1, 2/c1*scenecore3.Dot3(v1, t0)))
	v2 := scenecore3.Sub3(t1, tl)
	c2 := scenecore3.Dot3(v2, v2)
	if c2 < 1e-30 {
		return Unit3(rl)
	}
	return Unit3(scenecore3.Sub3(rl, Scale3(v2, 2/c2*scenecore3.Dot3(v2, rl))))
}

// rotateAboutAxis turns v by angle radians about the unit axis k (Rodrigues' formula).
func RotateAboutAxis(v, k [3]float64, angle float64) [3]float64 {
	if angle == 0 {
		return v
	}
	c, s := math.Cos(angle), math.Sin(angle)
	kv := scenecore3.Cross3(k, v)
	kd := scenecore3.Dot3(k, v) * (1 - c)
	var out [3]float64
	for i := range 3 {
		out[i] = v[i]*c + kv[i]*s + k[i]*kd
	}
	return out
}

// tubeProfile is one per-point value of a tube (radius, width or twist) interpolated along each span by a monotone cubic Hermite (Fritsch and Carlson 1980), which never leaves the range of the span's two end values, so a radius never dips below zero or overshoots past its neighbours.
type tubeProfile struct {
	y, m []float64
	n    int
}

// monotoneProfile builds the profile of get over the points, periodic when closed.
func monotoneProfile(pts []SculptTubePoint, closed bool, get func(SculptTubePoint) float64) tubeProfile {
	n := len(pts)
	y := make([]float64, n)
	for i, q := range pts {
		y[i] = get(q)
	}
	spans := n - 1
	if closed {
		spans = n
	}
	delta := make([]float64, spans)
	for k := range spans {
		delta[k] = y[(k+1)%n] - y[k]
	}
	m := make([]float64, n)
	for i := range n {
		switch {
		case !closed && i == 0:
			m[i] = delta[0]
		case !closed && i == n-1:
			m[i] = delta[n-2]
		default:
			dl, dr := delta[(i-1+spans)%spans], delta[i%spans]
			if dl*dr <= 0 {
				m[i] = 0
			} else {
				m[i] = (dl + dr) / 2
			}
		}
	}
	// Limit the slopes so that alpha^2 + beta^2 <= 9 on every span, which keeps it monotone.
	for k := range spans {
		k1 := (k + 1) % n
		if delta[k] == 0 {
			m[k], m[k1] = 0, 0
			continue
		}
		a, b := m[k]/delta[k], m[k1]/delta[k]
		if s := a*a + b*b; s > 9 {
			tau := 3 / math.Sqrt(s)
			m[k], m[k1] = tau*a*delta[k], tau*b*delta[k]
		}
	}
	return tubeProfile{y: y, m: m, n: n}
}

// at is the profile on span s at u in [0, 1].
func (p *tubeProfile) At(s int, u float64) float64 {
	k1 := (s + 1) % p.n
	u2, u3 := u*u, u*u*u
	return (2*u3-3*u2+1)*p.y[s] + (u3-2*u2+u)*p.m[s] + (-2*u3+3*u2)*p.y[k1] + (u3-u2)*p.m[k1]
}

// profileSegments is how many straight sub-segments the piece of a span from ua to ub needs for a piecewise-linear f to stay within 2% of its larger end value: the curve's largest departure from its chord, measured on 64 samples, falls with the square of the sub-segments. A linear piece needs none beyond those the turn asks for.
func profileSegments(f func(u float64) float64, ua, ub float64) int {
	y0, y1 := f(ua), f(ub)
	var dev float64
	for k := 1; k < 63; k++ {
		frac := float64(k) / 63
		dev = math.Max(dev, math.Abs(f(ua+(ub-ua)*frac)-(y0+(y1-y0)*frac)))
	}
	tol := 0.02 * math.Max(math.Abs(y0), math.Abs(y1))
	if tol <= 0 || dev <= tol {
		return 0
	}
	return int(math.Ceil(math.Sqrt(dev / tol)))
}

// tubeBounds is the box of a compiled tube: every sub-segment's box padded by its largest radius and half-width.
func tubeBounds(t *compiledTube) (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for j := range t.Segs {
		s := &t.Segs[j]
		r, w := math.Max(s.Ra, s.Rb), math.Max(s.Wa, s.Wb)
		pad := r + w
		if s.curl > 0 {
			// The rim's tip and the outside of the sheet at the width's end lie farthest from the centre line.
			pad = max(pad, math.Hypot(w+r, s.drop()), math.Hypot(w, s.curl*w+r))
		}
		pad += s.g.Reach()
		for k := range 3 {
			lo[k] = math.Min(lo[k], math.Min(s.A[k], s.B[k])-pad)
			hi[k] = math.Max(hi[k], math.Max(s.A[k], s.B[k])+pad)
		}
	}
	return lo, hi
}

func Scale3(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func Norm3(a [3]float64) float64 { return math.Sqrt(scenecore3.Dot3(a, a)) }

func Dist3(a, b [3]float64) float64 { return Norm3(scenecore3.Sub3(a, b)) }

func Unit3(a [3]float64) [3]float64 {
	l := Norm3(a)
	if l == 0 {
		return a
	}
	return Scale3(a, 1/l)
}

// fmtVec3 formats v to three decimals for a fix, with no negative zero.
func FmtVec3(v [3]float64) string {
	r := func(x float64) float64 { return math.Round(x*1000)/1000 + 0 }
	return fmt.Sprintf("[%g, %g, %g]", r(v[0]), r(v[1]), r(v[2]))
}

// transpose3 is the transpose of m, the inverse of a rotation.
func transpose3(m [3][3]float64) [3][3]float64 {
	return [3][3]float64{{m[0][0], m[1][0], m[2][0]}, {m[0][1], m[1][1], m[2][1]}, {m[0][2], m[1][2], m[2][2]}}
}
