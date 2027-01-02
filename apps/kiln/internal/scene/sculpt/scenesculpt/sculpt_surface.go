package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// SculptCoat is one coat of a material: a named one (moss, lichen, dust, dirt, snow, rust or wear), written as its name alone or with keys that change it, or one made of a color.
type SculptCoat struct {
	Name      string   `yaml:"name"`
	Color     string   `yaml:"color"`     // sRGB #rrggbb; a coat without a name needs it
	Roughness *float64 `yaml:"roughness"` // 0..1
	Metallic  *float64 `yaml:"metallic"`  // 0..1
	Where     string   `yaml:"where"`     // the mask: up, cavity, edge, low, high, noise, patina, rust or weather
	Amount    *float64 `yaml:"amount"`    // 0..1, how much of the surface it covers (0.5 when nil)
	Reach     *float64 `yaml:"reach"`     // metres, how wide a hollow or an edge it sees (the document's aoRadius when nil, or less in the cavities, BoundCavities)
	Film      string   `yaml:"film"`      // sRGB #rrggbb of the dark film that patina and rust start with
	From      coatFrom `yaml:"from"`      // the materials whose patina or rust runs down on this one
}

// UnmarshalYAML reads a coat's name or its mapping, whose unknown keys the strict decode reports from yamlKeys.
func (c *SculptCoat) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	switch n.Kind {
	case yaml.ScalarNode:
		*c = SculptCoat{Name: n.Value}
		return nil
	case yaml.MappingNode:
		type plain SculptCoat
		return n.Decode((*plain)(c))
	}
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: a coat is a name such as moss, or a mapping of name, color, roughness, metallic, where, amount, reach, film and from", n.Line)}}
}

// coatFrom is one material's name or a list of them.
type coatFrom []string

// UnmarshalYAML reads a name or a list of names.
func (f *coatFrom) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	if n.Kind == yaml.ScalarNode {
		*f = coatFrom{n.Value}
		return nil
	}
	return n.Decode((*[]string)(f))
}

// checkFrom checks that the coats of a material, whose keys are at field, take their water from materials that exist.
func (s *SculptSurface) checkFrom(field func(key string) string, known map[string]int) error {
	if s.Look == nil {
		return nil
	}
	for _, from := range s.Look.Waters() {
		for name := range strings.SplitSeq(from, scenelook.FromSep) {
			if _, ok := known[name]; !ok && from != "" {
				return SculptFieldErrFix(field("coats"), "name one of the file's materials", "from names the material %q, which the file has not", name)
			}
		}
	}
	return nil
}

// SculptCoatKeys are the keys a coat's mapping takes.
var SculptCoatKeys = []string{"name", "color", "roughness", "metallic", "where", "amount", "reach", "film", "from"}

func (*SculptCoat) yamlKeys() []string { return SculptCoatKeys }

// surfaceKeys are the keys that give a material or the document a surface.
type surfaceKeys struct {
	name                     string
	scale, relief, variation *float64
	coats                    []SculptCoat
}

// compileSurface reads the surface keys of a material, whose keys are at field, or returns nil without any. A material with coats alone wears them over its plain colour.
func compileSurface(field func(key string) string, k surfaceKeys, seed int64) (*scenelook.Look, error) {
	name := strings.TrimSpace(k.name)
	if name == "" && len(k.coats) == 0 {
		for _, kv := range []struct {
			key string
			v   *float64
		}{{"surfaceScale", k.scale}, {"surfaceRelief", k.relief}, {"variation", k.variation}} {
			if kv.v != nil {
				return nil, SculptFieldErrFix(field(kv.key), "add surface: one of "+strings.Join(scenelook.Names(), ", "), "%s changes a surface, and the material has none", kv.key)
			}
		}
		return nil, nil
	}
	kind := scenelook.Named(name)
	if name == "" {
		kind = scenelook.Named(scenelook.Plain)
	}
	if kind == nil {
		return nil, SculptFieldErrFix(field("surface"), "use one of "+strings.Join(scenelook.Names(), ", "), "unknown surface %q", k.name)
	}
	vals := []float64{1, 1, kind.Vary}
	for i, kv := range []struct {
		key string
		v   *float64
		max float64
	}{{"surfaceScale", k.scale, 20}, {"surfaceRelief", k.relief, 4}, {"variation", k.variation, 1}} {
		if kv.v == nil {
			continue
		}
		if err := CheckFinite(field(kv.key), *kv.v); err != nil {
			return nil, err
		}
		if *kv.v < 0 || *kv.v > kv.max || (i == 0 && *kv.v < 0.05) {
			lo := "0"
			if i == 0 {
				lo = "0.05"
			}
			return nil, SculptFieldErr(field(kv.key), "must be between %s and %v, got %v", lo, kv.max, *kv.v)
		}
		vals[i] = *kv.v
	}
	coats, err := CompileCoats(field, k.coats)
	if err != nil {
		return nil, err
	}
	look := scenelook.NewLook(kind, vals[1], vals[2], coats, seed)
	look.Times = vals[0]
	return look, nil
}

// CompileCoats reads the coats of a material, whose keys are at field.
func CompileCoats(field func(key string) string, in []SculptCoat) ([]scenelook.Coat, error) {
	coats := make([]scenelook.Coat, 0, len(in))
	for i := range in {
		c := &in[i]
		at := func(key string) string { return loaderr.Join(loaderr.Join(field("coats"), i), key) }
		out := scenelook.Coat{Name: strings.ToLower(strings.TrimSpace(c.Name)), On: strings.ToLower(strings.TrimSpace(c.Where)), Amount: 0.5}
		if out.Name != "" && !scenelook.KnownCoat(out.Name) {
			return nil, SculptFieldErrFix(at("name"), "use one of "+strings.Join(scenelook.CoatNames(), ", ")+", or drop name and give the coat a color", "unknown coat %q", c.Name)
		}
		if out.On != "" && !slices.Contains(scenelook.Masks, out.On) {
			return nil, SculptFieldErrFix(at("where"), "use one of "+strings.Join(scenelook.Masks, ", "), "unknown place %q", c.Where)
		}
		if strings.TrimSpace(c.Color) != "" {
			v, err := ParseSculptColor(at("color"), c.Color)
			if err != nil {
				return nil, err
			}
			out.Color, out.HasColor = scenelook.RGB{float64(v.X), float64(v.Y), float64(v.Z)}, true
		} else if out.Name == "" && !scenelook.IsProcess(out.On) {
			return nil, SculptFieldErrFix(loaderr.Join(field("coats"), i), "give it a name ("+strings.Join(scenelook.CoatNames(), ", ")+"), a color, or where: patina, rust or weather", "a coat needs a name or a color")
		}
		if film := strings.TrimSpace(c.Film); film != "" {
			v, err := ParseSculptColor(at("film"), film)
			if err != nil {
				return nil, err
			}
			out.Film, out.HasFilm = scenelook.RGB{float64(v.X), float64(v.Y), float64(v.Z)}, true
		}
		for _, name := range c.From {
			if out.From != "" {
				out.From += scenelook.FromSep
			}
			out.From += strings.TrimSpace(name)
		}
		for _, kv := range []struct {
			key string
			set bool
		}{{"film", out.HasFilm}, {"from", len(c.From) > 0}} {
			if kv.set && !scenelook.Grows(out) {
				return nil, SculptFieldErrFix(at(kv.key), "add where: patina or where: rust", "%s is for a coat that grows by water", kv.key)
			}
		}
		for _, kv := range []struct {
			key string
			v   *float64
			dst *float64
			has *bool
		}{{"roughness", c.Roughness, &out.Roughness, &out.HasRough}, {"metallic", c.Metallic, &out.Metallic, &out.HasMetallic}, {"amount", c.Amount, &out.Amount, new(bool)}} {
			if kv.v == nil {
				continue
			}
			v, err := SculptUnit(at(kv.key), kv.v, 0)
			if err != nil {
				return nil, err
			}
			*kv.dst, *kv.has = float64(v), true
		}
		if c.Reach != nil {
			if err := CheckFinite(at("reach"), *c.Reach); err != nil {
				return nil, err
			}
			if *c.Reach <= 0 {
				return nil, SculptFieldErr(at("reach"), "must be positive metres, got %v", *c.Reach)
			}
			if !scenelook.LooksAround(out) {
				return nil, SculptFieldErrFix(at("reach"), "drop reach, or use where: cavity", "reach is how wide a hollow or an edge the coat sees, and this one looks for neither")
			}
			out.Reach = *c.Reach
		}
		coats = append(coats, out)
	}
	return coats, nil
}

// wear gives the material the surface its keys name and, for the values it leaves out, the surface's own; hasColor to hasDarken say which it sets itself.
func (s *SculptSurface) wear(field func(key string) string, k surfaceKeys, seed int64, hasColor, hasRough, hasMetal, hasDarken bool) error {
	var err error
	if s.Look, err = compileSurface(field, k, seed); err != nil || s.Look == nil || s.Look.Kind.Name == scenelook.Plain {
		return err
	}
	kind := s.Look.Kind
	if !hasColor {
		c, err := ParseSculptColor(field("surface"), kind.Color)
		if err != nil {
			return err
		}
		s.Mat.BaseColor = WithAlpha(c, s.Mat.BaseColor)
	}
	if !hasRough {
		s.Mat.Roughness = float32(kind.Roughness)
	}
	if !hasMetal {
		s.Mat.Metallic = float32(kind.Metallic)
	}
	if kind.Sheen > 0 && s.Mat.Sheen.Color == [3]float32{} {
		c := s.Mat.BaseColor
		for a, v := range [3]float32{c.X, c.Y, c.Z} {
			s.Mat.Sheen.Color[a] = float32(kind.Sheen * math.Sqrt(float64(v)))
		}
		s.Mat.Sheen.Roughness = 0.45
	}
	if !hasDarken {
		c := s.Mat.BaseColor
		s.AoDarken = kind.AODarken * scenelook.Darken(scenelook.RGB{float64(c.X), float64(c.Y), float64(c.Z)})
	}
	return nil
}

// FitLooks sizes the surfaces' patterns for a sculpt whose longest side is span: each to the sculpt and to the typical part made of its material, the one half of the material's area lies on parts thinner than.
func FitLooks(surfaces []SculptSurface, prims []CompiledPrim, span float64) {
	for m := range surfaces {
		look := surfaces[m].Look
		if look == nil {
			continue
		}
		type part struct{ size, area float64 }
		var parts []part
		total := 0.0
		for i := range prims {
			cp := &prims[i]
			if cp.Mat != m || !cp.Paints {
				continue
			}
			s := partSize(cp)
			parts = append(parts, part{s, s * s})
			total += s * s
		}
		size := span
		slices.SortFunc(parts, func(a, b part) int {
			switch {
			case a.size < b.size:
				return -1
			case a.size > b.size:
				return 1
			}
			return 0
		})
		sum := 0.0
		for _, p := range parts {
			size = p.size
			if sum += p.area; sum >= total/2 {
				break
			}
		}
		look.Fit(span, size)
	}
}

// BoundCavities has the coats that settle in the cavities and name no reach look no further than half the thickness of the parts that wear them, each primitive's copies counted once and the middle one taken. What shelters a point from as far off as most, in metres, is no joint on a part much thinner, and a coat that looks as far covers a toe whole. One primitive more, a plinth, hardly moves the middle. least is the shortest reach there is anything to see in.
func BoundCavities(surfaces []SculptSurface, prims []CompiledPrim, srcs []int, least, most float64) {
	for m := range surfaces {
		look := surfaces[m].Look
		if look == nil || !look.Settles() {
			continue
		}
		var thick []float64
		for i := range prims {
			cp := &prims[i]
			if cp.Mat != m || !cp.Paints || cp.Op == "paint" || cp.Op == "subtract" || i > 0 && srcs[i] == srcs[i-1] {
				continue
			}
			thick = append(thick, PrimThickness(cp))
		}
		if len(thick) == 0 {
			continue
		}
		slices.Sort(thick)
		if r := max(least, thick[(len(thick)-1)/2]/2); r < most {
			look.Settle(r)
		}
	}
}

// partSize is how thick a primitive looks: across a capsule, tube or torus, and the middle side of anything else, since a plate's thickness does not show on its face.
func partSize(cp *CompiledPrim) float64 {
	switch cp.Shape {
	case "capsule", "torus":
		return PrimThickness(cp)
	case "band":
		if b, ok := cp.Lay.(*scenelay.Band); ok {
			return b.Width
		}
	case Garment:
		if g, ok := cp.Lay.(*scenelay.Garment); ok {
			return g.Breadth()
		}
	case "tube":
		w := 0.0
		for i := range cp.Tube.Segs {
			w = max(w, cp.Tube.Segs[i].Wa+cp.Tube.Segs[i].Ra)
		}
		return 2 * w
	}
	lo, hi := primShapeBounds(cp)
	s := []float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	slices.Sort(s)
	return s[1]
}

// GrainFrame is a point in the frame a primitive's grain runs in: Q has its third coordinate along the primitive's length and the first two across it from its centre line, in metres, Axes are those three directions in sculpt space, and Along is the fraction of the length, -1 for a shape without ends. Long is Q's third coordinate, but for a tube it grows steadily along its centre line, where Q's jumps a little from one straight piece of a bend to the next.
type GrainFrame struct {
	Q     [3]float64
	Axes  [3][3]float64
	Along float64
	Long  float64
}

// Rounded reports whether the primitive is round about the third axis of its Grain.
func (cp *CompiledPrim) Rounded() bool {
	if cp.Sharp {
		return false
	}
	if cp.Tube != nil {
		for i := range cp.Tube.Segs {
			if s := &cp.Tube.Segs[i]; s.sec == TubeLens || max(s.Wa, s.Wb) > 0.3*max(s.Ra, s.Rb) {
				return false
			}
		}
		return true
	}
	return cp.Shape == "sphere" || cp.Shape == "ellipsoid" || cp.Shape == "capsule"
}

// Grain is the grain frame of (x, y, z) on the primitive itself, not its reflection. A tube's grain follows its centre line and twist and a capsule's its segment; an ellipsoid's or box's runs along its longest side and any other shape's along its own +Y.
func (cp *CompiledPrim) Grain(x, y, z float64) GrainFrame {
	p := [3]float64{x, y, z}
	switch {
	case cp.Tube != nil:
		best, _ := cp.Tube.Nearest(x, y, z)
		if best < 0 {
			best = 0
		}
		s := &cp.Tube.Segs[best]
		length := math.Sqrt(s.B2)
		if length < 1e-9 {
			return straightGrain(p, s.A, [3]float64{0, 1, 0}, [3]float64{1, 0, 0})
		}
		tan := Scale3(s.Ba, 1/length)
		pa := scenecore3.Sub3(p, s.A)
		h := ClampF64(scenecore3.Dot3(pa, tan)/length, 0, 1)
		side := scenecore3.Vec3Add(s.Sa, Scale3(s.ds, h))
		g := straightGrain(p, s.A, tan, side)
		t := s.ta + (s.tb-s.ta)*h
		g.Long = h * length
		if d := s.tb - s.ta; d > 1e-12 {
			g.Q[2] += s.ta * length / d
			g.Long += s.ta * length / d
		}
		g.Along = t
		return g
	case cp.Shape == "capsule":
		ax := scenecore3.Sub3(cp.B, cp.A)
		l := Norm3(ax)
		if l < 1e-9 {
			break
		}
		g := straightGrain(p, cp.A, Scale3(ax, 1/l), [3]float64{1, 0, 0})
		g.Along = ClampF64(g.Q[2]/l, 0, 1)
		return g
	}
	ax := 1
	var ext [3]float64
	switch cp.Shape {
	case "ellipsoid":
		ext = cp.Radii
	case "box":
		ext = cp.HalfSize
	}
	for a, v := range ext {
		if v > ext[ax]*1.001 {
			ax = a
		}
	}
	var axis, side [3]float64
	axis[ax], side[(ax+1)%3] = 1, 1
	if cp.Rotated {
		r := &cp.Rot
		axis = [3]float64{r[0][ax], r[1][ax], r[2][ax]}
		side = [3]float64{r[0][(ax+1)%3], r[1][(ax+1)%3], r[2][(ax+1)%3]}
	}
	return straightGrain(p, cp.Pos, axis, side)
}

// Rows is the frame of (x, y, z) for rows that run round the primitive itself, not its reflection, as a plait or a weave does: the third coordinate along the axis it is round about, which is a tube's centre line, a torus's ring and the +Y of anything else but an ellipsoid much rounder about another of its axes.
func (cp *CompiledPrim) Rows(x, y, z float64) (GrainFrame, scenelook.Shape) {
	switch cp.Shape {
	case "tube":
		w := 0.0
		for i := range cp.Tube.Segs {
			w = max(w, cp.Tube.Segs[i].Wa+cp.Tube.Segs[i].Ra, cp.Tube.Segs[i].Wb+cp.Tube.Segs[i].Rb)
		}
		return cp.Grain(x, y, z), scenelook.Shape{Form: scenelook.Turned, Half: [2]float64{w, cp.Tube.Rmax}}
	case "capsule":
		r := max(cp.R1, cp.R2)
		return cp.Grain(x, y, z), scenelook.Shape{Form: scenelook.Turned, Half: [2]float64{r, r}}
	}
	rot := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	if cp.Rotated {
		rot = cp.Rot
	}
	column := func(a int) [3]float64 { return [3]float64{rot[0][a], rot[1][a], rot[2][a]} }
	p, ax, shape := [3]float64{x, y, z}, 1, scenelook.Shape{}
	switch cp.Shape {
	case "sphere":
		shape = scenelook.Shape{Form: scenelook.Domed, Half: [2]float64{cp.R1, cp.R1}}
	case "ellipsoid":
		// An oval basket stands on its bottom, so only a shape drawn out along another axis lies down.
		out := func(a int) float64 { return math.Abs(math.Log(cp.Radii[(a+1)%3] / cp.Radii[(a+2)%3])) }
		for _, a := range [2]int{0, 2} {
			if out(a) < out(ax)-0.5 {
				ax = a
			}
		}
		shape = scenelook.Shape{Form: scenelook.Domed, Half: [2]float64{cp.Radii[(ax+1)%3], cp.Radii[(ax+2)%3]}}
	case "box":
		shape.Half = [2]float64{cp.HalfSize[2], cp.HalfSize[0]}
	case "torus":
		d := scenecore3.Sub3(p, cp.Pos)
		u, v := scenecore3.Dot3(d, column(2)), scenecore3.Dot3(d, column(0))
		if n := math.Hypot(u, v); n > 1e-9 {
			out := scenecore3.Vec3Add(Scale3(column(2), u/n), Scale3(column(0), v/n))
			g := straightGrain(p, scenecore3.Vec3Add(cp.Pos, Scale3(out, cp.R1)), scenecore3.Cross3(column(1), out), out)
			g.Q[2] += math.Atan2(v, u) * cp.R1
			g.Long = g.Q[2]
			return g, scenelook.Shape{Form: scenelook.Turned, Half: [2]float64{cp.R2, cp.R2}}
		}
	}
	return straightGrain(p, cp.Pos, column(ax), column((ax+1)%3)), shape
}

// straightGrain is p in the frame at origin whose length runs along the unit vector axis, side turned square to it.
func straightGrain(p, origin, axis, side [3]float64) GrainFrame {
	side = scenecore3.Sub3(side, Scale3(axis, scenecore3.Dot3(side, axis)))
	if n := Norm3(side); n > 1e-9 {
		side = Scale3(side, 1/n)
	} else {
		side = defaultTubeUp(axis)
	}
	bin := scenecore3.Cross3(axis, side)
	d := scenecore3.Sub3(p, origin)
	return GrainFrame{Q: [3]float64{scenecore3.Dot3(d, side), scenecore3.Dot3(d, bin), scenecore3.Dot3(d, axis)}, Axes: [3][3]float64{side, bin, axis}, Along: -1, Long: scenecore3.Dot3(d, axis)}
}

// Relief is how deep (x, y, z) lies in the detail's layers, from 0 on their crests to 1 at the bottom, or -1 when it has none there.
func (c *CompiledDetail) Relief(x, y, z float64) float64 {
	a := c.Reach(x, y, z, 0, true)
	if a <= 0 {
		return -1
	}
	return ClampF64(0.5+0.5*c.Displace(0, x, y, z, true)/a, 0, 1)
}

// SculptFur is the fur key of a material or of the document: fur grown on the finished mesh over everything that wears the material, or for the document over the fused solid except what looks bare. It is written as a length alone, as true for a length that suits the model, as a mapping, or as false for bare skin.
type SculptFur struct {
	Length    *float64    `yaml:"length"`    // metres; 3 % of the model's longest side when nil
	Density   *float64    `yaml:"density"`   // strands per square centimetre; suits the length when nil
	Clump     *float64    `yaml:"clump"`     // 0 for an even plush to 1 for shaggy tufts
	Ticked    *float64    `yaml:"ticked"`    // share of dark hairs among the pale ones, as in agouti fur
	Flat      *float64    `yaml:"flat"`      // 0 as combed to 1 for hair that lies on the skin
	Colors    []string    `yaml:"colors"`    // one sRGB #rrggbb, or the root's and the tip's; the surface's own when empty
	Comb      *FurComb    `yaml:"comb"`      // the direction the fur lies in, as long as its tips lean as a share of the length, or strokes of a comb over the body
	Tie       *[3]float64 `yaml:"tie"`       // where the hair is tied: it is drawn there over what it grows on
	Style     string      `yaml:"style"`     // plush for fur of shells or shag for locks of hair; the length decides when empty
	Triangles *int        `yaml:"triangles"` // the budget of the coat, which picks the number of shells or locks
	// Bare is whether the key says there is no fur.
	Bare bool `yaml:"-"`
}

// FurComb is a fur's comb key: one direction, or a list of strokes, each two or more points in the order the comb passes them, near which the fur lies along them.
type FurComb struct {
	Dir     *[3]float64
	Strokes [][][3]float64
}

// UnmarshalYAML reads the direction or the strokes.
func (c *FurComb) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	*c = FurComb{}
	if n.Kind == yaml.SequenceNode && len(n.Content) > 0 && yamlDeref(n.Content[0]).Kind == yaml.SequenceNode {
		if n.Decode(&c.Strokes) == nil {
			return nil
		}
	} else if n.Kind == yaml.SequenceNode && len(n.Content) == 3 {
		c.Dir = new([3]float64)
		if n.Decode(c.Dir) == nil {
			return nil
		}
	}
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: comb is a direction such as [0, -0.4, -0.7], or a list of strokes over the body, such as [[[0, 0.5, 0.2], [0.1, 0.4, 0.1]]]", n.Line)}}
}

// The styles of a fur key.
const (
	FurPlush = "plush"
	FurShag  = "shag"
)

// SculptFurKeys are the keys a fur mapping takes.
var SculptFurKeys = []string{"length", "density", "clump", "ticked", "flat", "colors", "comb", "tie", "style", "triangles"}

func (*SculptFur) yamlKeys() []string { return SculptFurKeys }

// UnmarshalYAML reads the length, true, false or the mapping.
func (f *SculptFur) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	*f = SculptFur{}
	if n.Kind == yaml.MappingNode {
		type plain SculptFur
		return n.Decode((*plain)(f))
	}
	if n.Kind == yaml.ScalarNode {
		var on bool
		var length float64
		switch {
		case n.Value == "none" || n.ShortTag() == "!!bool" && n.Decode(&on) == nil && !on:
			f.Bare = true
			return nil
		case on:
			return nil
		case n.Decode(&length) == nil && n.ShortTag() != "!!null":
			f.Length = &length
			return nil
		}
	}
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: fur is its length in metres, such as 0.02, true, false, or a mapping of %s", n.Line, strings.Join(SculptFurKeys, ", "))}}
}

// FurCoat is a compiled fur key. A Length of 0 suits the model, a Density of 0 the length and Triangles of 0 is the usual budget. Root and Tip, linear RGB, are nil for the surface's own colour.
type FurCoat struct {
	Bare                   bool
	Length, Density, Clump float64
	// Ticked is the share of dark hairs, and Flat how close to the skin they lie.
	Ticked, Flat float64
	Comb         [3]float64
	// Strokes are the comb's strokes in sculpt space, nil for none; coats with the same ones share the pointer.
	Strokes   *[][][3]float64
	Root, Tip *[3]float64
	// Tie is where the hair is tied, in sculpt space, nil for hair that hangs.
	Tie       *[3]float64
	Triangles int
	// Style is FurPlush, FurShag or empty for what suits the length.
	Style string
	// Named is whether no key asks for it but the material's name, which gives it the short fur of an animal, and Kin whether only the name of another material does: such fur grows nowhere but on the same piece as that one's.
	Named, Kin bool
}

// maxFurStrokes is the most strokes a comb takes, and maxFurStrokePoints the most points of one.
const (
	maxFurStrokes      = 128
	maxFurStrokePoints = 64
)

// strokes checks the strokes of the comb at field.
func (c *FurComb) strokes(field string) error {
	if len(c.Strokes) > maxFurStrokes {
		return SculptFieldErr(field, "takes at most %d strokes, got %d", maxFurStrokes, len(c.Strokes))
	}
	for i, s := range c.Strokes {
		at := loaderr.Join(field, i)
		if len(s) < 2 || len(s) > maxFurStrokePoints {
			return SculptFieldErr(at, "a stroke runs through 2 to %d points, got %d", maxFurStrokePoints, len(s))
		}
		for j, p := range s {
			for _, v := range p {
				if err := CheckFinite(loaderr.Join(at, j), v); err != nil {
					return err
				}
			}
			if j > 0 && p == s[j-1] {
				return SculptFieldErr(loaderr.Join(at, j), "is the same point as the one before it")
			}
		}
	}
	return nil
}

// SculptFurComb is how fur lies unless its comb says otherwise: back from the face, which looks along +Z, and down.
var SculptFurComb = [3]float64{0, -0.4, -0.7}

// CompileFur checks the fur key at field, taking what it leaves out from the document's fur, base; nil without the key.
func CompileFur(field func(key string) string, f *SculptFur, base *FurCoat) (*FurCoat, error) {
	if f == nil {
		return nil, nil
	}
	out := FurCoat{Clump: 0.5, Comb: SculptFurComb}
	if base != nil && !base.Bare {
		out = *base
	}
	if out.Bare = f.Bare; out.Bare {
		return &out, nil
	}
	at := func(key string) string { return SubPath(field("fur"), key) }
	for _, kv := range []struct {
		key    string
		v      *float64
		lo, hi float64
		dst    *float64
	}{{"length", f.Length, 0.0002, 5, &out.Length}, {"density", f.Density, 0.01, 10000, &out.Density}, {"clump", f.Clump, 0, 1, &out.Clump}, {"ticked", f.Ticked, 0, 1, &out.Ticked}, {"flat", f.Flat, 0, 1, &out.Flat}} {
		if kv.v == nil {
			continue
		}
		if err := CheckFinite(at(kv.key), *kv.v); err != nil {
			return nil, err
		}
		if *kv.v < kv.lo || *kv.v > kv.hi {
			return nil, SculptFieldErr(at(kv.key), "must be between %v and %v, got %v", kv.lo, kv.hi, *kv.v)
		}
		*kv.dst = *kv.v
	}
	if f.Comb != nil {
		if d := f.Comb.Dir; d != nil {
			for _, v := range d {
				if err := CheckFinite(at("comb"), v); err != nil {
					return nil, err
				}
			}
			if Norm3(*d) > 2 {
				return nil, SculptFieldErr(at("comb"), "must be a direction no longer than 2, got %v", *d)
			}
			out.Comb, out.Strokes = *d, nil
		} else {
			if err := f.Comb.strokes(at("comb")); err != nil {
				return nil, err
			}
			out.Strokes = &f.Comb.Strokes
		}
	}
	if f.Tie != nil {
		if err := CheckFinite(at("tie"), f.Tie[:]...); err != nil {
			return nil, err
		}
		if f.Style == FurPlush {
			return nil, SculptFieldErrFix(at("style"), "drop style", "cannot be %s with a tie, which draws long hair", FurPlush)
		}
		if f.Comb != nil {
			return nil, SculptFieldErrFix(at("comb"), "drop comb: the hair runs to the tie", "cannot go with tie")
		}
		out.Tie = f.Tie
	}
	if f.Style != "" {
		if f.Style != FurPlush && f.Style != FurShag {
			return nil, SculptFieldErrFix(at("style"), "write style: shag for locks of hair or style: plush for short fur", "must be %s or %s, got %q", FurShag, FurPlush, f.Style)
		}
		out.Style = f.Style
	}
	if f.Triangles != nil {
		if *f.Triangles < 1000 || *f.Triangles > 2_000_000 {
			return nil, SculptFieldErr(at("triangles"), "must be between 1000 and 2000000, got %d", *f.Triangles)
		}
		out.Triangles = *f.Triangles
	}
	if len(f.Colors) > 2 {
		return nil, SculptFieldErrFix(at("colors"), "write colors: ['#rrggbb', '#rrggbb']", "takes the colour of the roots and that of the tips, got %d colours", len(f.Colors))
	}
	for i, s := range f.Colors {
		v, err := ParseSculptColor(loaderr.Join(at("colors"), i), s)
		if err != nil {
			return nil, err
		}
		c := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
		if i == 0 {
			out.Root = &c
		}
		out.Tip = &c
	}
	return &out, nil
}
