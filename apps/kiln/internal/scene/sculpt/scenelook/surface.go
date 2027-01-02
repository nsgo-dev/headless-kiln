// Package scenelook holds the named surfaces of a sculpt's materials: what stone, bark, hide or horn looks like at a point of a solid, in colour, roughness and relief drawn from one pattern, so the three always agree. A surface is evaluated in object space per texel of the maps kiln sculpt bakes; it knows nothing of sculpts, meshes or textures.
package scenelook

import (
	"math"
	"slices"
	"strings"
)

// RGB is a linear colour.
type RGB [3]float64

// Kind is one named surface.
type Kind struct {
	Name string
	// Doc says in a few words what it looks like.
	Doc string
	// Color is the sRGB base colour it has when its material sets none, and Roughness, Metallic and AODarken the other values.
	Color                         string
	Roughness, Metallic, AODarken float64
	// Vary is how far one primitive's tint strays from the next one's when the material does not say.
	Vary float64
	// Grain is set when the pattern runs along the primitive, as bark and horn do, rather than through the sculpt's space.
	Grain bool
	// Rows is set when the pattern lies in rows round the primitive, as a plaited hat's and a basket's do: P is then in the frame of its axis, and Shape says what it is.
	Rows bool
	// Sheen is the strength of the pale bloom the surface has at grazing angles, in the root of its own colour, when its material sets no sheen.
	Sheen float64
	// size is the pattern's length scale in metres for a sculpt whose longest side is span and whose parts of this material are about part thick.
	size func(span, part float64) float64
	// draw evaluates the pattern.
	draw func(s *Sample, in *Point, q [3]float64, l *Look)
	// coats are the coats it wears by itself.
	coats []Coat
	// pattern names what the surface is known by where a coarse map leaves it out, and across is how wide that is in units of its scale.
	pattern string
	across  float64
}

// Point is where a surface is evaluated.
type Point struct {
	// P is the point in metres: in the sculpt's space or, for a surface with Grain, in the primitive's own frame with the third coordinate along its length and the first two across it from its centre line.
	P [3]float64
	// Up is how far the surface faces up, from -1 to 1, Open the share of the sky it sees, from 0 in a crevice to 1, and Curv the curvature, positive on edges and negative in creases.
	Up, Open, Curv float64
	// Around is what the coats see of the whole model, one entry for each of Look.Reaches, or empty where the surface alone says it.
	Around []Around
	// Waters are how wet the point is, one entry for each of Look.Waters.
	Waters []Water
	// Side is the unit normal in P's axes, for patterns that lie on the surface such as a weave.
	Side [3]float64
	// Along is the fraction of the primitive's length P lies at, from its first point, or -1 when it has none.
	Along float64
	// Round is set on a body that is round about P's third axis, such as a tube or a ball.
	Round bool
	// Shape is the primitive the rows of a surface with Rows lie on.
	Shape Shape
	// Low is how deep the point lies in the relief of the sculpt's own detail layers, from 0 on top to 1 at the bottom, or -1 without any.
	Low float64
	// Foot and Top are the heights, in P's second coordinate, of the lowest and the highest point of the thing the surface covers, for one that runs down it, and equal where they are not known.
	Foot, Top float64
	// Member is the primitive's own number in [-1, 1), the same over all of it.
	Member float64
	// Base, Rough and Metal are the colour, roughness and metalness the material gives the point.
	Base         RGB
	Rough, Metal float64
	// Own is the frame the pattern is drawn in when the point lies on one piece of many, so that no piece continues another's, or nil for P itself. Joint is how close another piece meets it, from 0 to 1, and Lean how far the surface leans out of the piece's face, from 0 to 1 on its side.
	Own         *Frame
	Joint, Lean float64
	// Nest is how far the point of a feather lies in among the feathers over it, and Rim how near its free edge it is, each from 0 to 1.
	Nest, Rim float64
	// Groove is how close beside the point something stands over it, from 0 as far off as a groove is wide to 1 at the bottom of a seam (Around.Groove).
	Groove float64
	// Corner is how much of what Open and Curv say comes from the corner between two flat faces, which is sheltered for some way and deep only at its bottom.
	Corner float64
	// Piece is a number of the one piece of many the point lies on where they are solids of their own, such as feathers, or 0: what runs down one starts anew on the next.
	Piece uint64
	// Texel is the size in metres of what the result is stored in; anything finer fades out rather than turning into noise.
	Texel float64
}

// Frame is where one piece draws its pattern: the coordinates of a point are its offset from Origin along Axes, in units of the look's scale, moved by Shift.
type Frame struct {
	Axes          [3][3]float64
	Origin, Shift [3]float64
}

// Sample is what a surface looks like at a point. Height is its relief in metres and Shade how much light its own creases keep out, from 0 to 1.
type Sample struct {
	Color         RGB
	Rough, Metal  float64
	Height, Shade float64
	// heightOnly skips what does not change Height.
	heightOnly bool
}

// Look is a surface as one material wears it.
type Look struct {
	Kind *Kind
	// Scale is the pattern's length scale in metres (Kind.size), Relief and Vary the material's multiplier of the relief and its tint variation.
	Scale, Relief, Vary float64
	// Times is the material's own multiplier of the scale.
	Times float64
	Coats []Coat
	Seed  uint64
	// Clay is the linear colour of the body below a glaze, or zero for that of buff stoneware.
	Clay RGB
	// calm is how the pattern is drawn on a light colour.
	calm calm
	// drift is the length scale in metres of the patches of powder, a share of the sculpt.
	drift float64
	// grain is the width in metres of the streaks of a coat that is a process.
	grain float64
	// settled is set once Settle shortened a coat's reach.
	settled bool
}

// Plain is the surface of a material that has only coats: its own flat colour.
const Plain = "plain"

// kinds lists the surfaces in the order messages name them.
var kinds = []Kind{
	{Name: "stone", Doc: "mottled, chipped rock", Color: "#8b8880", Roughness: 0.88, AODarken: 0.5, Vary: 0.5, size: blocky, draw: drawStone},
	{Name: "cracked-stone", Doc: "rock with dark cracks and pale lichen", Color: "#8b8880", Roughness: 0.88, AODarken: 0.5, Vary: 0.5, size: blocky, draw: drawStone, coats: []Coat{{Name: "lichen", Amount: 0.38}}},
	{Name: "mossy-stone", Doc: "cracked rock with moss on top and in the seams", Color: "#7a7871", Roughness: 0.88, AODarken: 0.5, Vary: 0.5, size: blocky, draw: drawStone, coats: []Coat{{Name: "lichen", Amount: 0.27}, {Name: "moss", Amount: 0.56}}},
	{Name: "hide", Doc: "thick creased animal skin", Color: "#74664f", Roughness: 0.75, AODarken: 0.5, size: fine(38, 7), draw: drawHide},
	{Name: "scaly-hide", Doc: "reptile scales with dark seams", Color: "#6f6a48", Roughness: 0.62, AODarken: 0.5, size: fine(46, 6), draw: drawScales},
	{Name: "skin", Doc: "soft skin with pores and blotches", Color: "#c79a7e", Roughness: 0.55, AODarken: 0.35, size: fine(24, 3), draw: drawSkin},
	{Name: "horn", Doc: "ringed horn, dark at the root", Color: "#a8946f", Roughness: 0.45, AODarken: 0.4, Vary: 0.3, Grain: true, size: girth(0.34), draw: drawHorn},
	{Name: "bone", Doc: "ivory, stained in the creases", Color: "#d8caa6", Roughness: 0.5, AODarken: 0.45, Vary: 0.3, Grain: true, size: grained(0.5, 5), draw: drawBone},
	{Name: "bark", Doc: "fissured tree bark", Color: "#6d5a47", Roughness: 0.92, AODarken: 0.5, Vary: 0.2, Grain: true, size: grained(0.21, 15), draw: drawBark},
	{Name: "wood", Doc: "carved wood with grain and rings", Color: "#9a6b42", Roughness: 0.6, AODarken: 0.4, Vary: 0.5, Grain: true, size: grained(0.16, 32), draw: drawWood},
	{Name: "moss", Doc: "tufts of moss", Color: "#4c6128", Roughness: 0.97, AODarken: 0.6, Vary: 0.4, size: fine(26, 3), draw: drawMoss},
	{Name: "leather", Doc: "grained leather, creased where it bends", Color: "#6b4329", Roughness: 0.5, AODarken: 0.45, Vary: 0.2, size: woven(150, 22), draw: drawLeather, pattern: "grain", across: 0.35},
	{Name: "cloth", Doc: "coarse woven cloth", Color: "#7c7466", Roughness: 0.93, AODarken: 0.45, Vary: 0.2, size: woven(260, 45), draw: drawCloth, pattern: "weave", across: 0.5},
	{Name: "velvet", Doc: "velvet, felt or baize: an even nap in soft strokes", Color: "#7a1f2b", Roughness: 0.95, AODarken: 0.35, Vary: 0.1, Sheen: 0.35, size: woven(260, 45), draw: drawVelvet},
	{Name: "straw", Doc: "plaited straw, sewn in rows round a hat or along a mat", Color: "#d2ab5c", Roughness: 0.72, AODarken: 0.45, Vary: 0.1, Rows: true, size: fine(40, 36), draw: drawStraw, pattern: "plait", across: 0.35},
	{Name: "wicker", Doc: "a basket's rods, over one stake and under the next", Color: "#a87c48", Roughness: 0.68, AODarken: 0.5, Vary: 0.1, Rows: true, size: fine(36, 20), draw: drawWicker, pattern: "weave", across: 0.5},
	{Name: "metal", Doc: "used steel with scratches and dull patches", Color: "#a3a5a8", Roughness: 0.38, Metallic: 1, AODarken: 0.5, Vary: 0.2, size: fine(5, 1.2), draw: drawMetal},
	{Name: "painted-metal", Doc: "paint chipped off the edges", Color: "#46695e", Roughness: 0.5, AODarken: 0.5, Vary: 0.1, size: fine(5, 1.2), draw: drawPainted},
	{Name: "rusty-metal", Doc: "steel eaten by rust", Color: "#8d8f92", Roughness: 0.42, Metallic: 1, AODarken: 0.5, Vary: 0.2, size: fine(5, 1.2), draw: drawRusty},
	{Name: "glaze", Doc: "glossy pottery glaze that ran, thin at the rim, over a bare clay foot", Color: "#2f5d7c", Roughness: 0.14, AODarken: 0.3, size: glazed, draw: drawGlaze},
	{Name: Crystal, Doc: "grown crystal, milky at the root and clear at the tip, with veils inside and chipped edges", Color: "#7d5fb0", Roughness: 0.12, AODarken: 0.3, Vary: 0.25, Grain: true, size: girth(0.5), draw: drawCrystal},
	{Name: Plain, Doc: "the material's flat colour, for coats alone", size: blocky, draw: func(*Sample, *Point, [3]float64, *Look) {}},
}

// Names are the surfaces' names.
func Names() []string {
	out := make([]string, len(kinds))
	for i := range kinds {
		out[i] = kinds[i].Name
	}
	return out
}

// Named is the surface called name, or nil.
func Named(name string) *Kind {
	name = strings.ToLower(strings.TrimSpace(name))
	for i := range kinds {
		if kinds[i].Name == name {
			return &kinds[i]
		}
	}
	return nil
}

// NewLook is kind with its own coats, then the given ones, one of which replaces the kind's own coat of the same name.
func NewLook(k *Kind, relief, vary float64, coats []Coat, seed int64) *Look {
	l := &Look{Kind: k, Relief: relief, Vary: vary, Times: 1, Seed: uint64(seed) * 0x9e3779b97f4a7c15, calm: calms[k.Name]}
	for _, c := range k.coats {
		if !slices.ContainsFunc(coats, func(o Coat) bool { return o.Name == c.Name }) {
			l.Coats = append(l.Coats, c.filled())
		}
	}
	for _, c := range coats {
		if c.Amount > 0 {
			l.Coats = append(l.Coats, c.filled())
		}
	}
	return l
}

// Fit sets the pattern's length scale for a sculpt whose longest side is span, whose parts of this material are about part thick, times the material's own multiplier.
func (l *Look) Fit(span, part float64) {
	l.Scale = max(l.Kind.size(span, part)*l.Times, span*1e-4)
	l.grain, l.drift = span*processGrain, span/20
	for i := range l.Coats {
		if c := &l.Coats[i]; c.kind.process != nil && c.Reach == 0 {
			c.Reach = ProcessReach(span)
		}
	}
}

// Carved reports whether things of this material are cut or cast, with the lines of their relief deeper than life.
func (k *Kind) Carved() bool {
	return slices.Contains([]string{"stone", "cracked-stone", "mossy-stone", "bone"}, k.Name)
}

// Grooved reports whether a coat of the look's own sits in seams and grooves (Around.Groove).
func (l *Look) Grooved() bool {
	return slices.ContainsFunc(l.Coats, func(c Coat) bool { return c.kind.process != nil && c.From == "" })
}

// ReadsRelief reports whether a coat settles by the relief of the sculpt's detail layers (Point.Low).
func (l *Look) ReadsRelief() bool {
	return slices.ContainsFunc(l.Coats, func(c Coat) bool { return c.kind.on == "low" || c.kind.on == "high" })
}

// The surfaces' length scales. A viewer sees the whole sculpt, so a pattern is a share of its span, but no coarser than a share of the part it lies on.
func blocky(span, part float64) float64 { return min(span/3, max(span/20, part*0.42)) }

func fine(ofSpan, ofPart float64) func(span, part float64) float64 {
	return func(span, part float64) float64 { return max(span/140, min(span/ofSpan, part/ofPart)) }
}

// woven is fine for what people wear, whose threads and grain stay small on a figure of any size.
func woven(ofSpan, ofPart float64) func(span, part float64) float64 {
	return func(span, part float64) float64 { return max(span/320, min(span/ofSpan, part/ofPart)) }
}

// glazed is the width of the broad runs of a glaze, which are as wide on a jar as on the cups beside it.
func glazed(span, _ float64) float64 { return span / 9 }

func girth(share float64) func(span, part float64) float64 {
	return func(span, part float64) float64 { return max(span/160, part*share) }
}

// grained is girth, but no coarser than a share of the span, for the grain and the bark of a thick block are those of a thinner one beside it and do not grow with it.
func grained(share, ofSpan float64) func(span, part float64) float64 {
	return func(span, part float64) float64 { return max(span/160, min(part*share, span/ofSpan)) }
}

// tangents are two unit vectors across the unit vector n.
func tangents(n [3]float64) (u, v [3]float64) {
	sign := math.Copysign(1, n[2])
	a := -1 / (sign + n[2])
	b := n[0] * n[1] * a
	return [3]float64{1 + sign*n[0]*n[0]*a, sign * b, -sign * n[0]}, [3]float64{b, sign + n[1]*n[1]*a, -n[1]}
}

// maxSlope is the steepest a surface's relief tilts the normal, about 60 degrees.
const maxSlope = 1.8

// At is the surface at in and the slope of its relief there: the vector to take from in.Side, before scaling it to length 1 again, to tilt the normal.
func (l *Look) At(in *Point) (Sample, [3]float64) {
	s := l.eval(in, false)
	// The relief is differenced over a texel, the finest the normal map can hold, along two directions on the surface.
	e := max(in.Texel, l.Scale*0.004)
	u, v := tangents(in.Side)
	var g [3]float64
	p := in.P
	for _, t := range [2][3]float64{u, v} {
		in.P = [3]float64{p[0] + e*t[0], p[1] + e*t[1], p[2] + e*t[2]}
		h := l.eval(in, true)
		d := (h.Height - s.Height) / e
		g = [3]float64{g[0] + d*t[0], g[1] + d*t[1], g[2] + d*t[2]}
	}
	in.P = p
	if n := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2]); n > maxSlope {
		g = scaled(g, maxSlope/n)
	}
	return s, g
}

func (l *Look) eval(in *Point, heightOnly bool) Sample {
	s := Sample{Color: in.Base, Rough: in.Rough, Metal: in.Metal, heightOnly: heightOnly}
	q := scaled(in.P, 1/l.Scale)
	own := q
	if f := in.Own; f != nil {
		d := [3]float64{in.P[0] - f.Origin[0], in.P[1] - f.Origin[1], in.P[2] - f.Origin[2]}
		for a := range own {
			own[a] = (d[0]*f.Axes[a][0]+d[1]*f.Axes[a][1]+d[2]*f.Axes[a][2])/l.Scale + f.Shift[a]
		}
	}
	l.Kind.draw(&s, in, own, l)
	light := 0.0
	if !heightOnly {
		light = Lightness(in.Base)
		if l.Kind.Name != paintedMetal {
			s.Color = l.settle(s.Color, in.Base, light)
		}
	}
	if in.Own != nil {
		l.part(&s, in, own)
	}
	for i := range l.Coats {
		l.Coats[i].lay(&s, in, q, l)
	}
	if l.Vary > 0 && !heightOnly {
		s.Color = vary(s.Color, in.Member*l.Vary, light)
	}
	s.Height *= l.Relief
	s.Rough = clamp01(s.Rough)
	s.Metal = clamp01(s.Metal)
	s.Shade = clamp01(s.Shade) * lerp(1, lightShade, light)
	return s
}

// The look of a piece's joints and rim: the shade of a joint and how dark the piece's colour is there, and how far its rim goes towards the pale colour of fresh breaks, on a surface and on a flat colour, which a strong rim would outline.
const (
	jointShade = 0.8
	jointDark  = 0.2
	rimPale    = 0.9
	rimTint    = 0.35
)

// part sets one piece of a cover off from the next: dirt and shade in the joint between them, and the shoulder of its rim worn pale, both ragged by noise in the piece's own frame.
func (l *Look) part(s *Sample, in *Point, own [3]float64) {
	rag := l.fbm(in, own, 3, 3, 301)
	deep := clamp01(in.Joint * (1 + 0.5*rag))
	s.Shade = max(s.Shade, jointShade*deep)
	if s.heightOnly {
		return
	}
	worn := rimWorn(in.Lean) * (1 - in.Joint) * clamp01(0.7+1.2*rag)
	s.Color = s.Color.toward(s.Color.toward(in.Base, 0.5).times(1.6), rimPale*worn)
	s.Color = s.Color.toward(s.Color.dark(jointDark), deep)
	s.Rough += 0.08 * deep
}

// Part is what part does to the flat colour c of a piece without a surface.
func Part(c RGB, joint, lean float64) RGB {
	c = c.times(1 + rimTint*rimWorn(lean)*(1-joint))
	return c.toward(c.dark(jointDark), clamp01(joint))
}

// rimWorn is how worn a rim is where the surface leans out of the piece's face by lean: most on its shoulder, which sticks out, and not on the side below.
func rimWorn(lean float64) float64 { return step(0.02, 0.22, lean) * step(0.95, 0.5, lean) }

// Along is the frame for a pattern that already follows the piece's grain: moved along it, where turning it would cut across.
func (f *Frame) Along() Frame {
	return Frame{Axes: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, Shift: [3]float64{2: f.Shift[2]}}
}

// Lost names the pattern of which maps of texels this wide show less than half of what ones of texels full wide do, or is empty where there is none or even those hardly show it.
func (l *Look) Lost(texel, full float64) string {
	k := l.Kind
	if shown := l.see(&Point{Texel: full}, k.across); shown < 0.15 || l.see(&Point{Texel: texel}, k.across) >= shown/2 {
		return ""
	}
	return k.pattern
}

// see is how much of a feature of the given size, in units of the look's scale, the texels can hold: all of it from two texels across, none at two thirds of one, for a texel of noise still reads as grain.
func (l *Look) see(in *Point, size float64) float64 {
	if in.Texel <= 0 {
		return 1
	}
	return clamp01((size*l.Scale/in.Texel - 0.7) * 0.8)
}

// fbm sums octaves of noise at q times freq, each twice as fine and half as strong as the one before, leaving out what the texels cannot hold.
func (l *Look) fbm(in *Point, q [3]float64, freq float64, octaves int, seed uint64) float64 {
	sum, w := 0.0, 1.0
	for i := range octaves {
		k := l.see(in, 0.9/freq)
		if k == 0 {
			break
		}
		sum += w * k * noise(scaled(q, freq), l.Seed+seed+uint64(i)*0x5851f42d4c957f2d)
		w *= 0.5
		freq *= 2.03
	}
	return sum
}

// lost is the root mean square of what fbm leaves out of its noise, and gone that of what see leaves out of noise of one frequency.
func (l *Look) lost(in *Point, freq float64, octaves int) float64 {
	sum, w := 0.0, 1.0
	for range octaves {
		k := l.see(in, 0.9/freq)
		sum += w * w * (1 - k*k)
		w *= 0.5
		freq *= 2.03
	}
	return noiseRMS * math.Sqrt(sum)
}

func gone(see float64) float64 { return noiseRMS * math.Sqrt(1-see*see) }

// border is a line of the given half-width along the borders of cells of the given size, at distance d from the nearest one. Texels that hold less of the cells show more of what the lines come to over a patch, which is mean.
func (l *Look) border(in *Point, d, half, size float64) (line, mean float64) {
	// Measured on cells.
	k := half / size
	mean = k * (3.5 - 3.6*k)
	see := l.see(in, 0.3*size)
	return see * l.line(in, d, half), (1 - see) * mean
}

// line is a line of the given half-width at distance d, 1 in its middle, never thinner than the texels can hold but fainter instead.
func (l *Look) line(in *Point, d, half float64) float64 {
	w := max(half, 0.8*in.Texel/l.Scale)
	return step(w, w*0.25, d) * half / w
}

// sharpness of a threshold: edge softened to what the texels can hold.
func (l *Look) soft(in *Point, width float64) float64 { return max(width, 0.5*in.Texel/l.Scale) }

// times is c scaled by k.
func (c RGB) times(k float64) RGB { return RGB{c[0] * k, c[1] * k, c[2] * k} }

// toward is c moved a share t of the way to d.
func (c RGB) toward(d RGB, t float64) RGB {
	return RGB{c[0] + (d[0]-c[0])*t, c[1] + (d[1]-c[1])*t, c[2] + (d[2]-c[2])*t}
}

// mul is c times d, channel by channel.
func (c RGB) mul(d RGB) RGB { return RGB{c[0] * d[0], c[1] * d[1], c[2] * d[2]} }

// luma is c's brightness.
func (c RGB) luma() float64 { return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] }

// dark is the colour of c in a crease: darker and a little more saturated, as dirt and shadow make it.
func (c RGB) dark(k float64) RGB { return RGB{c[0] * k, c[1] * k * 0.95, c[2] * k * 0.88} }
