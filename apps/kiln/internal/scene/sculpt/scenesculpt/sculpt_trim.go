package scenesculpt

import (
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// SculptTrim colours a band along an edge of cloth or leather: on a tube's ribbon, the band Width wide starting Inset in from the edge its side vector points to (a gather's free edge, a hem); on a panel, the band starting Inset inside its outline, as the stripes along a sailor collar's edge; on a band, along both its edges; on a garment, along all of them. Stitch sews a dashed line of thread there, with or without the colour.
type SculptTrim struct {
	Width  float64       `yaml:"width"`
	Inset  float64       `yaml:"inset"`
	Color  string        `yaml:"color"`
	Stitch *SculptStitch `yaml:"stitch"`
	// Ornament runs a motif along the trim's stripe, which Color then only fills when it is set.
	Ornament *SculptOrnament `yaml:"ornament"`
}

// SculptStitch is a seam along an edge: threads Length long with a Gap between them, Width thick, Inset in from the edge and Relief high, in metres. Every length left out follows from the width of the part, and the colour from its colour.
type SculptStitch struct {
	Length *float64 `yaml:"length"`
	Gap    *float64 `yaml:"gap"`
	Width  *float64 `yaml:"width"`
	Inset  *float64 `yaml:"inset"`
	Relief *float64 `yaml:"relief"`
	Color  string   `yaml:"color"`
}

// SculptFolds lays cloth in folds, as those of a part do in a *.cad.yaml: Count side by side round the body, each standing Depth metres out to both sides, 0 for what suits the cloth, and another way for every Seed. It is written as true, as the count or as the mapping; None is false.
type SculptFolds struct {
	Count int     `yaml:"count"`
	Depth float64 `yaml:"depth"`
	Seed  int64   `yaml:"seed"`
	None  bool    `yaml:"-"`
}

// SculptHem turns the edges of cloth over, Width metres wide, 0 for what suits it, in Material, or the cloth's own. It is written as true, as the width or as the mapping; None is false.
type SculptHem struct {
	Width    float64 `yaml:"width"`
	Material string  `yaml:"material"`
	None     bool    `yaml:"-"`
}

// The keys of the mappings above.
var (
	SculptFoldsKeys = []string{"count", "depth", "seed"}
	SculptHemKeys   = []string{"width", "material"}
)

func (*SculptFolds) yamlKeys() []string { return SculptFoldsKeys }
func (*SculptHem) yamlKeys() []string   { return SculptHemKeys }

// UnmarshalYAML reads true, false, the count or the mapping.
func (f *SculptFolds) UnmarshalYAML(n *yaml.Node) error {
	type plain SculptFolds
	*f = SculptFolds{}
	if on, ok := yamlSwitch(n); ok {
		f.None = !on
		return nil
	}
	return shortForm(n, (*plain)(f), &f.Count, "folds is true, how many folds, such as 18, or a mapping of count, depth and seed")
}

// UnmarshalYAML reads true, false, the width or the mapping.
func (h *SculptHem) UnmarshalYAML(n *yaml.Node) error {
	type plain SculptHem
	*h = SculptHem{}
	if on, ok := yamlSwitch(n); ok {
		h.None = !on
		return nil
	}
	return shortForm(n, (*plain)(h), &h.Width, "hem is true, its width in metres, such as 0.02, or a mapping of width and material")
}

// yamlSwitch is the value of n when it is true or false.
func yamlSwitch(n *yaml.Node) (on, ok bool) {
	n = yamlDeref(n)
	return on, n.Kind == yaml.ScalarNode && n.ShortTag() == "!!bool" && n.Decode(&on) == nil
}

// Cloth is what the garment p is made of, its folds called after it.
func (p *SculptPrimitive) Cloth() scenelay.Cloth {
	c := scenelay.Cloth{Thickness: p.Thickness, Roll: p.Roll}
	if f := p.Folds; f != nil && !f.None {
		c.Folds = &scenelay.Folds{Count: f.Count, Depth: f.Depth, Seed: f.Seed, Name: p.Name}
	}
	if h := p.Hem; h != nil && !h.None {
		c.Hem = &scenelay.Hem{Width: h.Width}
	}
	return c
}

// compiledTrim is a trim's band, from in to out metres from the edge, and its linear colour; out is in when it only stitches. Stitch is its seam, nil for none, in linear colour Thread.
type compiledTrim struct {
	in, out float64
	Color   math3d.Vec4      `json:"-" yaml:"-" xml:"-"`
	Stitch  *scenelay.Stitch `json:"-" yaml:"-" xml:"-"`
	Thread  math3d.Vec4      `json:"-" yaml:"-" xml:"-"`
}

// Striped reports whether the trim colours a band rather than only stitching.
func (tr *compiledTrim) Striped() bool { return tr.out > tr.in }

// Width is how wide the band is that the trim colours.
func (tr *compiledTrim) Width() float64 { return tr.out - tr.in }

// compileTrim validates trim on the tube, panel or band cp, whose shape and colour are already compiled.
func CompileTrim(field func(parts ...any) string, tr *SculptTrim, cp *CompiledPrim) (*compiledTrim, error) {
	if tr == nil {
		return nil, nil
	}
	if cp.Tube == nil && cp.Panel == nil && cp.Shape != "band" && cp.Shape != Garment {
		return nil, SculptFieldErr(field("trim"), "only a tube's ribbon, a panel, a band or a garment has an edge to trim, not a %s", cp.Shape)
	}
	out := &compiledTrim{in: tr.Inset, out: tr.Inset}
	if tr.Ornament != nil && strings.TrimSpace(tr.Color) == "" {
		if err := CheckFinite(field("trim"), tr.Width, tr.Inset); err != nil {
			return nil, err
		}
		if tr.Width <= 0 || tr.Inset < 0 {
			return nil, SculptFieldErrFix(field("trim", "width"), "give the ornament's width in metres and an inset of 0 or more", "got width %v and inset %v", tr.Width, tr.Inset)
		}
	} else if tr.Stitch == nil || tr.Width != 0 || strings.TrimSpace(tr.Color) != "" {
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
		out.out, out.Color = tr.Inset+tr.Width, c
	}
	if st := tr.Stitch; st != nil {
		size := partSize(cp)
		if cp.Panel != nil {
			lo, hi := cp.Panel.Poly[0], cp.Panel.Poly[0]
			for _, q := range cp.Panel.Poly {
				for k := range 2 {
					lo[k], hi[k] = min(lo[k], q[k]), max(hi[k], q[k])
				}
			}
			// A sheet is sewn near its edge with the thread of a strap half its breadth.
			size = .5 * cp.Panel.Scale * min(hi[0]-lo[0], hi[1]-lo[1])
		}
		if cp.Shape == Garment {
			// Cloth is sewn finer than the body it is round is wide.
			size *= .25
		}
		seam := scenelay.Across(size)
		for _, v := range []struct {
			key string
			set *float64
			to  *float64
		}{{"length", st.Length, &seam.Length}, {"gap", st.Gap, &seam.Gap}, {"width", st.Width, &seam.Width}, {"inset", st.Inset, &seam.Inset}, {"relief", st.Relief, &seam.Relief}} {
			if v.set == nil {
				continue
			}
			if err := CheckFinite(field("trim", "stitch", v.key), *v.set); err != nil {
				return nil, err
			}
			if *v.set < 0 || *v.set == 0 && v.key != "relief" && v.key != "gap" {
				return nil, SculptFieldErrFix(field("trim", "stitch", v.key), "give it in metres, or drop it for one that suits the part", "must be positive, got %v", *v.set)
			}
			*v.to = *v.set
		}
		out.Stitch = &seam
		// Waxed thread is lighter and yellower than the leather it sews.
		mix := func(a, b float32) float32 { return .45*a + .55*b }
		out.Thread = math3d.Vec4{X: mix(cp.Color.X, .8), Y: mix(cp.Color.Y, .56), Z: mix(cp.Color.Z, .27), W: 1}
		if strings.TrimSpace(st.Color) != "" {
			c, err := ParseSculptColor(field("trim", "stitch", "color"), st.Color)
			if err != nil {
				return nil, err
			}
			out.Thread = c
		}
	}
	return out, nil
}

// share is how much of the trim's colour a point depth metres in from the edge takes: 1 inside the band, fading to 0 over a tenth of its width (at most a millimetre) beyond either side.
func (tr *compiledTrim) Share(depth float64) float64 {
	if !tr.Striped() {
		return 0
	}
	fade := math.Min(0.1*(tr.out-tr.in), 0.001)
	a := ClampF64((depth-tr.in)/fade+0.5, 0, 1)
	b := ClampF64((tr.out-depth)/fade+0.5, 0, 1)
	return a * b
}

// Seam is where (x, y, z) lies along the edge the primitive's stitches follow, and its distance to the primitive: a band's nearer edge, a panel's outline, and the nearer long edge of a tube's ribbon, or the edge its stripe colours.
func (cp *CompiledPrim) Seam(x, y, z float64) (scenelay.Seam, float64) {
	switch {
	case cp.Lay != nil:
		p := [3]float64{x, y, z}
		return cp.Lay.Seam(p), cp.Lay.Dist(p)
	case cp.Panel != nil:
		pn := cp.Panel
		u, v, d := cp.sheetPlace(x, y, z)
		s := scenelay.Seam{Depth: -pn.outline(u, v) * pn.Scale}
		best := math.Inf(1)
		for i, j := 0, len(pn.Poly)-1; i < len(pn.Poly); j, i = i, i+1 {
			a, b := pn.Poly[j], pn.Poly[i]
			ex, ey := b[0]-a[0], b[1]-a[1]
			l := math.Hypot(ex, ey)
			h := 0.0
			if l > 0 {
				h = ClampF64(((u-a[0])*ex+(v-a[1])*ey)/(l*l), 0, 1)
			}
			if r := math.Hypot(u-a[0]-ex*h, v-a[1]-ey*h); r < best {
				best, s.Along = r, (s.Total+l*h)*pn.Scale
			}
			s.Total += l
		}
		s.Total *= pn.Scale
		return s, d
	}
	depth, d := cp.EdgeDepth(x, y, z)
	t, _ := cp.Tube.ParamAt(x, y, z)
	s := scenelay.Seam{Depth: depth}
	for i := range cp.Tube.Segs {
		s.Total += math.Sqrt(cp.Tube.Segs[i].B2)
	}
	s.Along = t * s.Total
	if best, _ := cp.Tube.Nearest(x, y, z); best >= 0 && !cp.Trim.Striped() {
		seg := &cp.Tube.Segs[best]
		h := ClampF64((t-seg.ta)/max(seg.tb-seg.ta, 1e-12), 0, 1)
		full := 2 * (seg.Wa + (seg.Wb-seg.Wa)*h + seg.Ra + (seg.Rb-seg.Ra)*h)
		s.Depth = min(depth, full-depth)
	}
	return s, d
}

// sheetPlace is where (x, y, z) lies on a panel's outline, and its distance to the panel.
func (cp *CompiledPrim) sheetPlace(x, y, z float64) (u, v, d float64) {
	pn := cp.Panel
	lx, ly, lz := cp.Local(x, y, z)
	q := [3]float64{lx, ly, lz}
	if pn.Scale != 1 {
		q = Scale3(q, 1/pn.Scale)
	}
	u, v, _ = pn.Local(q)
	return u, v, EvalPrim(cp, x, y, z)
}

// edgeDepth is how far (x, y, z) lies in from the primitive's trimmed edge, and its distance to the primitive. On a tube it is measured across the nearest sub-segment from its +side edge; on a panel, inside its outline.
func (cp *CompiledPrim) EdgeDepth(x, y, z float64) (float64, float64) {
	if cp.Panel != nil {
		u, v, d := cp.sheetPlace(x, y, z)
		return -cp.Panel.outline(u, v) * cp.Panel.Scale, d
	}
	if cp.Lay != nil {
		p := [3]float64{x, y, z}
		return cp.Lay.Seam(p).Depth, cp.Lay.Dist(p)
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
