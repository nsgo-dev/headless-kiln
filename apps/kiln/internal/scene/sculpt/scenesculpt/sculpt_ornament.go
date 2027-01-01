package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenemotif"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// SculptOrnament runs a motif along a band, or along the trim of a tube's ribbon, a panel or a band, written as the motif's name or as a mapping. Kiln stretches the motif a little so that whole ones go round, and on a lobed body the same number on every panel. It is drawn in Color or Material, gold when it names neither; a painted band's ornament is the band itself cut to the motif, in the band's colour and material. Relief is how far it stands up in metres, in the normal map, and Lines draws a line along either side.
type SculptOrnament struct {
	Motif    string   `yaml:"motif"`
	Count    int      `yaml:"count"`
	Color    string   `yaml:"color"`
	Material string   `yaml:"material"`
	Relief   *float64 `yaml:"relief"`
	Lines    *bool    `yaml:"lines"`
}

// SculptOrnamentKeys are the keys an ornament's mapping takes, and SculptMotifs the motifs it knows.
var (
	SculptOrnamentKeys = []string{"motif", "count", "color", "material", "relief", "lines"}
	SculptMotifs       = scenemotif.Names
)

func (*SculptOrnament) yamlKeys() []string { return SculptOrnamentKeys }

// UnmarshalYAML reads the motif's name or the mapping.
func (o *SculptOrnament) UnmarshalYAML(n *yaml.Node) error {
	type plain SculptOrnament
	*o = SculptOrnament{}
	return shortForm(n, (*plain)(o), &o.Motif, "ornament is a motif, such as fret, or a mapping of motif, count, color, material, relief and lines")
}

// gilt is the colour of an ornament that names none.
const gilt = "#e3b04b"

// Inlay is the layer an ornament paints: what its wearer holds within lift of its surface, where the pattern runs. It is the paint of a painted band, and of any other wearer a paint of its own over it.
type Inlay struct {
	wearer CompiledPrim
	// at is the wearer's place among the sculpt's primitives, -1 for a painted band, which is its own.
	at      int
	pattern *scenemotif.Pattern
	// course is the run of a band, nil for the trim of a ribbon or a panel, whose place comes from its seam.
	course *scenelay.Course
	// from and to are the distances from the wearer's edge a trim's pattern runs between, both 0 for one over the whole band.
	from, to     float64
	lift, relief float64
	// total is the length of the edge the pattern was fitted to, with count motifs, for a garment, which has several; 0 for every other.
	total float64
	count int
	// shift moves the pattern along its course so that a motif stands at the front.
	shift float64
}

// Inlay is the primitive's ornament, nil for every other.
func (cp *CompiledPrim) Inlay() *Inlay {
	in, _ := cp.Lay.(*Inlay)
	return in
}

// place is how far p lies along the pattern and how far up from its middle.
func (in *Inlay) place(p [3]float64) (u, v float64) {
	if in.course == nil {
		s, _ := in.wearer.Seam(p[0], p[1], p[2])
		if in.total > 0 && s.Total != in.total && s.Total > 0 {
			// One edge of several: as many whole motifs as fit its own length.
			pitch := in.total / float64(in.count)
			s.Along *= max(math.Round(s.Total/pitch), 1) * pitch / s.Total
		}
		return s.Along + in.shift, s.Depth - (in.from+in.to)/2
	}
	u, v = in.course.Place(p)
	if in.to > 0 {
		v = in.course.Height/2 - math.Abs(v) - (in.from+in.to)/2
	}
	return u + in.shift, v
}

// Dist is the signed distance to the motif on the wearer's surface.
func (in *Inlay) Dist(p [3]float64) float64 { return in.Under(p, math.Inf(1)) }

// Under reads the wearer no closer than lose asks, since the motif is never nearer than the wearer.
func (in *Inlay) Under(p [3]float64, lose float64) float64 {
	d := EvalPrimSegs(&in.wearer, nil, lose+in.lift, p[0], p[1], p[2])
	if d >= lose+in.lift {
		return max(d-in.lift, lose)
	}
	if d -= in.lift; d > 2*in.pattern.Stroke {
		// Nothing asks how far along the pattern a point off the surface lies.
		return d
	}
	return max(d, in.pattern.Dist(in.place(p)))
}

// Interval bounds Dist by the wearer's distance and the height of the pattern, the most its own distance comes to.
func (in *Inlay) Interval(p [3]float64, r float64) (lo, hi float64) {
	lo, hi = PrimInterval(&in.wearer, p[0], p[1], p[2], r)
	return lo - in.lift, max(hi-in.lift, in.pattern.Reach())
}

// Bounds are the wearer's.
func (in *Inlay) Bounds() (lo, hi [3]float64) {
	lo, hi = PrimBounds(&in.wearer)
	for c := range 3 {
		lo[c] -= in.lift
		hi[c] += in.lift
	}
	return lo, hi
}

// Thickness is how wide a map has to see the ornament: a stroke and half the gap beside it.
func (in *Inlay) Thickness() float64 { return 1.5 * in.pattern.Stroke }

// Thickened is the same inlay: a draft lays it on its thicker wearer (On).
func (in *Inlay) Thickened(float64) scenelay.Layer { return in }

// Ground is p: a paint is on its surface already.
func (in *Inlay) Ground(p [3]float64) [3]float64 { return p }

// Over is the same inlay, which follows its wearer and not a solid (On).
func (in *Inlay) Over(scenelay.Solid) scenelay.Layer { return in }

// Seam is nothing: a paint has no edge to sew.
func (in *Inlay) Seam([3]float64) scenelay.Seam { return scenelay.Seam{} }

// Fine is the ornament's relief: it rises from its outline to a flat top, with a shade along the foot.
func (in *Inlay) Fine(p [3]float64, texel float64) scenelay.Fine {
	if in.relief <= 0 {
		return scenelay.Fine{}
	}
	// A line of two texels or fewer has no flanks a map could hold.
	high := in.relief * ClampF64(in.pattern.Stroke/texel/2-1, 0, 1)
	if high == 0 {
		return scenelay.Fine{}
	}
	u, v := in.place(p)
	bevel := min(max(1.5*in.relief, 1.5*texel), .5*in.pattern.Stroke)
	t := ClampF64(-in.pattern.Dist(u, v)/bevel, 0, 1)
	t = t * t * (3 - 2*t)
	return scenelay.Fine{Height: high * t, Dark: .35 * (1 - t) * high / in.relief}
}

// Raised reports whether the ornament has relief, and Stroke is the width of its lines.
func (in *Inlay) Raised() bool { return in.relief > 0 }

func (in *Inlay) Stroke() float64 { return in.pattern.Stroke }

// On is the inlay over its wearer as prims, a copy of the sculpt's primitives, hold it.
func (in *Inlay) On(prims []CompiledPrim) *Inlay {
	out := *in
	if in.at >= 0 {
		out.wearer = prims[in.at]
	} else if in.wearer.Relay != nil {
		out.wearer.Lay = in.wearer.Relay(prims)
	}
	return &out
}

// OrnamentOf is the ornament the primitive p wears, its own or its trim's, with the path of its keys, or nil.
func OrnamentOf(p *SculptPrimitive) (*SculptOrnament, []any) {
	if p.Ornament != nil {
		return p.Ornament, []any{"ornament"}
	}
	if p.Trim != nil && p.Trim.Ornament != nil {
		return p.Trim.Ornament, []any{"trim", "ornament"}
	}
	return nil, nil
}

// CompileOrnament lays the ornament o, whose keys are at field, on cp, the primitive number at: on a painted band it cuts cp itself to the motif, and for any other wearer it returns the paint that draws it. on are the primitives the wearer lies on, whose lobes the ornament follows, and extra how far detail and blends may lift the surface over the wearer's own.
func CompileOrnament(field func(parts ...any) string, o *SculptOrnament, tr *SculptTrim, scale float64, cp *CompiledPrim, at int, on []*CompiledPrim, extra float64, surfaces []SculptSurface, matByName map[string]int) (*CompiledPrim, error) {
	motif := strings.ToLower(strings.TrimSpace(o.Motif))
	if !slices.Contains(SculptMotifs, motif) {
		return nil, SculptFieldErrFix(field("motif"), formspec.ValueFix("motif", o.Motif, SculptMotifs, ""), "unknown motif %q (want %s)", o.Motif, strings.Join(SculptMotifs, ", "))
	}
	if o.Count < 0 || o.Count > 1024 {
		return nil, SculptFieldErrFix(field("count"), "drop count, and kiln fits whole motifs", "must be between 1 and 1024, got %d", o.Count)
	}
	painted := cp.Op == "paint"
	in := &Inlay{wearer: *cp, at: at}
	if !painted {
		in.lift = max(PrimThickness(cp)/2, 1e-4) + extra
	} else {
		in.at = -1
	}
	round, lobes := true, 0
	var total, height float64
	switch b, _ := cp.Lay.(*scenelay.Band); {
	case b != nil:
		var turn func(p [3]float64) float64
		for _, body := range on {
			if l := body.Panels(); l != nil && lobes == 0 {
				lobes = l.Count
				turn = func(p [3]float64) float64 { return body.Turn(p[0], p[1], p[2]) }
			}
		}
		in.course = b.Course(turn, lobes)
		total, height, lobes, round = in.course.Total, in.course.Height, in.course.Lobes, b.Round()
	case tr == nil:
		return nil, SculptFieldErrFix(field(), "write shape: band with on, the body, and an ornament, or trim: {width: .04, ornament: fret} on cloth", "an ornament runs along a band or along a trim, not on a %s", cp.Shape)
	default:
		s, _ := cp.Seam(cp.Pos[0], cp.Pos[1], cp.Pos[2])
		total = s.Total
		round = cp.Tube == nil || cp.Tube.Closed
	}
	if tr != nil {
		in.from, in.to = tr.Inset*scale, (tr.Inset+tr.Width)*scale
		height = in.to - in.from
	}
	if !(total > 1e-6) || !(height > 1e-6) {
		return nil, SculptFieldErr(field(), "there is no length of edge for the ornament to run along")
	}
	lines := o.Lines == nil || *o.Lines
	count := scenemotif.Fit(motif, total, height, o.Count, lobes, lines)
	in.pattern = scenemotif.New(motif, total, height, count, lines)
	if cp.Shape == Garment {
		in.total, in.count = total, count
	}
	if round && lobes == 0 {
		in.shift = total / float64(count) / 2
	}
	if !painted {
		in.relief = .2 * in.pattern.Stroke
	}
	if o.Relief != nil {
		if err := CheckFinite(field("relief"), *o.Relief); err != nil {
			return nil, err
		}
		if in.relief = *o.Relief * scale; in.relief < 0 {
			return nil, SculptFieldErr(field("relief"), "must be 0 or more, got %v", *o.Relief)
		}
	}
	color, material := strings.TrimSpace(o.Color), strings.TrimSpace(o.Material)
	if painted {
		if color != "" || material != "" {
			key := "color"
			if color == "" {
				key = "material"
			}
			return nil, SculptFieldErrFix(field(key), fmt.Sprintf("move %s to the band, or drop op: paint so that the band is the ground", key), "a painted band's ornament is the band cut to the motif, so it has no %s of its own", key)
		}
		out := *cp
		out.Lay = in
		out.Relay = func(prims []CompiledPrim) scenelay.Layer { return in.On(prims) }
		return &out, nil
	}
	out := &CompiledPrim{Shape: "band", Op: "paint", Pos: cp.Pos, MirrorAxis: cp.MirrorAxis, Bone: -1, MirrorBone: -1, Group: -1, Paints: true, Kept: true, Lay: in, Under: cp.Under}
	out.Relay = func(prims []CompiledPrim) scenelay.Layer { return in.On(prims) }
	if material != "" {
		m, ok := matByName[material]
		if !ok {
			return nil, SculptFieldErr(field("material"), "unknown material %q (declare it under materials)", o.Material)
		}
		out.Mat = m
	}
	surf := &surfaces[out.Mat]
	out.Tints = material == ""
	out.Sheer = out.Tints || !surf.Lit
	out.Color, out.Tint = surf.Mat.BaseColor, surf.Tint
	if color == "" && material == "" {
		color = gilt
	}
	if color != "" {
		c, err := ParseSculptColor(field("color"), color)
		if err != nil {
			return nil, err
		}
		out.Color, out.Tint = math3d.Vec4{X: c.X, Y: c.Y, Z: c.Z, W: 1}, nil
	}
	if material != "" {
		out.Light, out.Glow = surf.Light, surf.Glow
	}
	return out, nil
}

// Count is how many motifs the ornament has, and Turn where p lies among them: a whole number at the edge of one.
func (in *Inlay) Count() int { return in.pattern.Count }

func (in *Inlay) Turn(p [3]float64) float64 {
	u, _ := in.place(p)
	t := in.pattern.Turn(u)
	return t - float64(in.pattern.Count)*math.Floor(t/float64(in.pattern.Count))
}
