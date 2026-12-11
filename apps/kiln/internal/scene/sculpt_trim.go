package scene

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// SculptTrim colours a band along an edge of cloth: on a tube's ribbon, the band Width wide starting Inset in from the edge its side vector points to (a gather's free edge, a hem); on a panel, the band starting Inset inside its outline, as the stripes along a sailor collar's edge.
type SculptTrim struct {
	Width float64 `yaml:"width"`
	Inset float64 `yaml:"inset"`
	Color string  `yaml:"color"`
}

// compiledTrim is a trim's band, from in to out metres from the edge, and its linear colour.
type compiledTrim struct {
	in, out float64
	color   math3d.Vec4
}

// compileTrim validates trim on a tube or panel primitive of shape sh.
func compileTrim(field func(parts ...any) string, tr *SculptTrim, sh string) (*compiledTrim, error) {
	if tr == nil {
		return nil, nil
	}
	if sh != "tube" && sh != "panel" {
		return nil, sculptFieldErr(field("trim"), "only a tube's ribbon or a panel has an edge to trim, not a %s", sh)
	}
	if err := checkFinite(field("trim"), tr.Width, tr.Inset); err != nil {
		return nil, err
	}
	if tr.Width <= 0 || tr.Inset < 0 {
		return nil, sculptFieldErrFix(field("trim", "width"), "give the band's width in metres and an inset of 0 or more", "got width %v and inset %v", tr.Width, tr.Inset)
	}
	c, err := parseSculptColor(field("trim", "color"), tr.Color)
	if err != nil {
		return nil, err
	}
	return &compiledTrim{in: tr.Inset, out: tr.Inset + tr.Width, color: c}, nil
}

// share is how much of the trim's colour a point depth metres in from the edge takes: 1 inside the band, fading to 0 over a tenth of its width (at most a millimetre) beyond either side.
func (tr *compiledTrim) share(depth float64) float64 {
	fade := math.Min(0.1*(tr.out-tr.in), 0.001)
	a := clampF64((depth-tr.in)/fade+0.5, 0, 1)
	b := clampF64((tr.out-depth)/fade+0.5, 0, 1)
	return a * b
}

// trimDepth is how far (x, y, z) lies in from the edge prim i's trim runs along, on the primitive or, mirrored, on whichever of it and its reflection is nearer.
func (f *SculptField) trimDepth(i int, x, y, z float64) float64 {
	cp := &f.prims[i]
	depth, d := cp.edgeDepth(x, y, z)
	if cp.mirrorAxis != "" {
		q := [3]float64{x, y, z}
		ax := axisIdx(cp.mirrorAxis)
		q[ax] = -q[ax]
		if dm, ddm := cp.edgeDepth(q[0], q[1], q[2]); ddm < d {
			depth = dm
		}
	}
	return depth
}

// edgeDepth is how far (x, y, z) lies in from the primitive's trimmed edge, and its distance to the primitive. On a tube it is measured across the nearest sub-segment from its +side edge; on a panel, inside its outline.
func (cp *compiledPrim) edgeDepth(x, y, z float64) (float64, float64) {
	if cp.panel != nil {
		pn := cp.panel
		lx, ly, lz := cp.local(x, y, z)
		q := [3]float64{lx, ly, lz}
		if pn.scale != 1 {
			q = scale3(q, 1/pn.scale)
		}
		u, v, _ := pn.local(q)
		return -pn.outline(u, v) * pn.scale, evalPrim(cp, x, y, z)
	}
	t := cp.tube
	best, bd := t.nearest(x, y, z)
	if best < 0 {
		return 0, bd
	}
	s := &t.segs[best]
	if s.b2 <= 1e-12 {
		return 0, bd
	}
	h := clampF64(((x-s.a[0])*s.ba[0]+(y-s.a[1])*s.ba[1]+(z-s.a[2])*s.ba[2])/s.b2, 0, 1)
	sv := add3(s.sa, scale3(s.ds, h))
	sv = sub3(sv, scale3(s.ba, dot3(sv, s.ba)/s.b2))
	if norm3(sv) < 1e-12 {
		return 0, bd
	}
	u := dot3(sub3([3]float64{x, y, z}, s.a), unit3(sv))
	w := s.wa + (s.wb-s.wa)*h + s.ra + (s.rb-s.ra)*h
	return w - u, bd
}
