package scenesculpt

import (
	"math"
)

// SculptTubeGather folds a tube's ribbon into a frill: across its width, from 0 at the edge opposite the side vector cross(tangent, up) to 1 at the edge it points to, raised to Falloff (1 when nil), the ribbon moves along its normal by Flare plus Depth·sin(2π·Count·t + Phase), t the fraction of the length. So the waves die out at the gathered edge and open towards the free one, and Flare turns the free edge out like a skirt's hem. On a closed tube a whole Count joins without a seam.
type SculptTubeGather struct {
	Count   float64  `yaml:"count"`
	Depth   float64  `yaml:"depth"`
	Flare   float64  `yaml:"flare"`
	Falloff *float64 `yaml:"falloff"`
	Phase   float64  `yaml:"phase"`
}

// sculptGatherMaxFalloff bounds a gather's falloff, past which the frill is all at its free edge.
const sculptGatherMaxFalloff = 8

// tubeGather is a compiled gather: its waves (omega = 2π·count per unit of t), the most it moves the ribbon (amp), wmin, the narrowest half-width it folds across, and inv, the factor that keeps the warped distance from changing by more than 1 per metre.
type tubeGather struct {
	omega, depth, flare, falloff, phase float64
	amp, wmin, inv                      float64
}

// reach is how far the gather can move the surface, 0 for none.
func (g *tubeGather) Reach() float64 {
	if g == nil {
		return 0
	}
	return g.amp
}

// scale is the warped distance d scaled so it changes by at most 1 per metre.
func (g *tubeGather) Scale(d float64) float64 { return d * g.inv }

// scaleInterval scales the bounds lo and hi of a warped distance as scale does.
func (g *tubeGather) scaleInterval(lo, hi float64) (float64, float64) { return lo * g.inv, hi * g.inv }

// warp moves (x, y, z) against the gather's displacement at its place across and along the sub-segment, so the distance at the moved point is the distance to the folded ribbon. The place is found as dist finds it: where the point projects onto the segment, and its offset along the side vector there.
func (s *tubeSeg) warp(x, y, z float64) (float64, float64, float64) {
	g := s.g
	pax, pay, paz := x-s.A[0], y-s.A[1], z-s.A[2]
	bax, bay, baz := s.Ba[0], s.Ba[1], s.Ba[2]
	if s.B2 <= 1e-12 {
		return x, y, z
	}
	h := ClampF64((pax*bax+pay*bay+paz*baz)/s.B2, 0, 1)
	sx, sy, sz := s.Sa[0]+s.ds[0]*h, s.Sa[1]+s.ds[1]*h, s.Sa[2]+s.ds[2]*h
	k := (sx*bax + sy*bay + sz*baz) / s.B2
	sx, sy, sz = sx-bax*k, sy-bay*k, sz-baz*k
	sn := math.Sqrt(sx*sx + sy*sy + sz*sz)
	if sn < 1e-12 {
		return x, y, z
	}
	sx, sy, sz = sx/sn, sy/sn, sz/sn
	u := pax*sx + pay*sy + paz*sz
	w := s.Wa + (s.Wb-s.Wa)*h
	if w <= 0 {
		w = s.Ra + (s.Rb-s.Ra)*h
	}
	// The slope inv bounds was taken at the sub-segments' ends; a width tapering to 0 inside one would make the fold a step across the mid-plane.
	w = math.Max(w, g.wmin)
	f := ClampF64((u/w+1)/2, 0, 1)
	if g.falloff != 1 {
		f = math.Pow(f, g.falloff)
	}
	t := s.ta + (s.tb-s.ta)*h
	off := f * (g.flare + g.depth*math.Sin(g.omega*t+g.phase))
	// The normal, up across the ribbon, is the side vector turned a right angle about the segment: cross(tangent, side) is -up.
	bl := math.Sqrt(s.B2)
	nx, ny, nz := (bay*sz-baz*sy)/bl, (baz*sx-bax*sz)/bl, (bax*sy-bay*sx)/bl
	return x + off*nx, y + off*ny, z + off*nz
}

// compileGather validates a tube's gather and attaches it to every sub-segment of t, whose length is length metres.
func compileGather(field func(parts ...any) string, gs *SculptTubeGather, t *compiledTube, length float64) error {
	gf := func(key string) string { return field("gather", key) }
	for _, v := range []struct {
		key string
		x   float64
	}{{"count", gs.Count}, {"depth", gs.Depth}, {"flare", gs.Flare}, {"phase", gs.Phase}} {
		if err := CheckFinite(gf(v.key), v.x); err != nil {
			return err
		}
	}
	if gs.Count < 0 || gs.Depth < 0 {
		return SculptFieldErr(gf("depth"), "count and depth must be non-negative, got %v and %v", gs.Count, gs.Depth)
	}
	if gs.Depth == 0 && gs.Flare == 0 {
		return SculptFieldErrFix(gf("depth"), "set depth, how far the waves fold the ribbon, or flare", "the gather moves nothing")
	}
	if t.Closed && gs.Depth > 0 && math.Abs(gs.Count-math.Round(gs.Count)) > 1e-9 {
		return SculptFieldErrFix(gf("count"), "use a whole count of waves", "a closed tube's waves must meet where it joins itself, got %v", gs.Count)
	}
	falloff := 1.0
	if gs.Falloff != nil {
		falloff = *gs.Falloff
		if err := CheckFinite(gf("falloff"), falloff); err != nil {
			return err
		}
		if falloff < 1 || falloff > sculptGatherMaxFalloff {
			return SculptFieldErr(gf("falloff"), "must be between 1 and %d, got %v", sculptGatherMaxFalloff, falloff)
		}
	}
	// The narrowest half-width the waves fold across bounds how steeply they rise across it.
	wmin := math.Inf(1)
	for k := range t.Segs {
		s := &t.Segs[k]
		for _, w := range [][2]float64{{s.Wa, s.Ra}, {s.Wb, s.Rb}} {
			if w[0] > 0 {
				wmin = min(wmin, w[0])
			} else {
				wmin = min(wmin, w[1])
			}
		}
	}
	if !(wmin > 0) || length <= 0 {
		return SculptFieldErrFix(gf("depth"), "give the tube a width, the ribbon the gather folds", "the tube has no width or radius to fold")
	}
	g := &tubeGather{omega: 2 * math.Pi * gs.Count, depth: gs.Depth, flare: gs.Flare, falloff: falloff, phase: gs.Phase, amp: math.Abs(gs.Flare) + gs.Depth, wmin: wmin}
	// The displacement rises across the width by at most falloff·amp/(2·wmin) per metre and along the length by depth·omega/length; the warped distance changes by at most 1 plus their sum per metre.
	slope := g.amp*falloff/(2*wmin) + gs.Depth*g.omega/length
	g.inv = 1 / (1 + slope)
	t.Gather = g
	for k := range t.Segs {
		t.Segs[k].g = g
	}
	return nil
}
