package scenesculpt

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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
	Color   math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
}

// compileTrim validates trim on a tube or panel primitive of shape sh.
func CompileTrim(field func(parts ...any) string, tr *SculptTrim, sh string) (*compiledTrim, error) {
	if tr == nil {
		return nil, nil
	}
	if sh != "tube" && sh != "panel" {
		return nil, SculptFieldErr(field("trim"), "only a tube's ribbon or a panel has an edge to trim, not a %s", sh)
	}
	if err := CheckFinite(field("trim"), tr.Width, tr.Inset); err != nil {
		return nil, err
	}
	if tr.Width <= 0 || tr.Inset < 0 {
		return nil, SculptFieldErrFix(field("trim", "width"), "give the band's width in metres and an inset of 0 or more", "got width %v and inset %v", tr.Width, tr.Inset)
	}
	c, err := ParseSculptColor(field("trim", "color"), tr.Color)
	if err != nil {
		return nil, err
	}
	return &compiledTrim{in: tr.Inset, out: tr.Inset + tr.Width, Color: c}, nil
}

// share is how much of the trim's colour a point depth metres in from the edge takes: 1 inside the band, fading to 0 over a tenth of its width (at most a millimetre) beyond either side.
func (tr *compiledTrim) Share(depth float64) float64 {
	fade := math.Min(0.1*(tr.out-tr.in), 0.001)
	a := ClampF64((depth-tr.in)/fade+0.5, 0, 1)
	b := ClampF64((tr.out-depth)/fade+0.5, 0, 1)
	return a * b
}

// edgeDepth is how far (x, y, z) lies in from the primitive's trimmed edge, and its distance to the primitive. On a tube it is measured across the nearest sub-segment from its +side edge; on a panel, inside its outline.
func (cp *CompiledPrim) EdgeDepth(x, y, z float64) (float64, float64) {
	if cp.Panel != nil {
		pn := cp.Panel
		lx, ly, lz := cp.Local(x, y, z)
		q := [3]float64{lx, ly, lz}
		if pn.Scale != 1 {
			q = Scale3(q, 1/pn.Scale)
		}
		u, v, _ := pn.Local(q)
		return -pn.outline(u, v) * pn.Scale, EvalPrim(cp, x, y, z)
	}
	t := cp.Tube
	best, bd := t.Nearest(x, y, z)
	if best < 0 {
		return 0, bd
	}
	s := &t.Segs[best]
	if s.B2 <= 1e-12 {
		return 0, bd
	}
	h := ClampF64(((x-s.A[0])*s.Ba[0]+(y-s.A[1])*s.Ba[1]+(z-s.A[2])*s.Ba[2])/s.B2, 0, 1)
	sv := scenecore1.Add3(s.Sa, Scale3(s.ds, h))
	sv = scenecore3.Sub3(sv, Scale3(s.Ba, scenecore3.Dot3(sv, s.Ba)/s.B2))
	if Norm3(sv) < 1e-12 {
		return 0, bd
	}
	u := scenecore3.Dot3(scenecore3.Sub3([3]float64{x, y, z}, s.A), Unit3(sv))
	w := s.Wa + (s.Wb-s.Wa)*h + s.Ra + (s.Rb-s.Ra)*h
	return w - u, bd
}
