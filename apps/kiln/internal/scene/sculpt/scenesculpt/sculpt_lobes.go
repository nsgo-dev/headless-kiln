package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/coverlay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenemotif"
	"go.yaml.in/yaml/v3"
)

// SculptLobes divides an ellipsoid, a sphere or a tube into Count panels about its own Y axis or its centre line, which meet in grooves (scenemotif.Lobes), written as the count alone or as a mapping. Depth is how deep the grooves are at the widest place, in metres, a sixth of a panel's width when nil and less than 0 for hollow panels between ridges; the panels' middles keep the size the shape is written with.
type SculptLobes struct {
	Count int      `yaml:"count"`
	Depth *float64 `yaml:"depth"`
	Sharp *float64 `yaml:"sharp"`
	Phase float64  `yaml:"phase"`
}

// SculptRibs makes a tube the ribs of the body On: one along each groove of its lobes, or Count of them, from the fraction From to To of the way over the body from its lower end to its upper.
type SculptRibs struct {
	On    string   `yaml:"on"`
	Count int      `yaml:"count"`
	Phase *float64 `yaml:"phase"`
	From  *float64 `yaml:"from"`
	To    *float64 `yaml:"to"`
}

// SculptJoints swells a tube at Count knots spaced evenly along it, as bamboo does, written as the count alone or as a mapping: Size is how much thicker the knot is than the tube, .2 when nil, and Width how long it is in metres, 1.2 times the tube's radius when nil.
type SculptJoints struct {
	Count int      `yaml:"count"`
	Size  *float64 `yaml:"size"`
	Width *float64 `yaml:"width"`
}

// SculptEdge is what a gradient fades to at the edges of its wearer's lobes: a colour, the light given off there, or both, as in one of its stops. Written as a colour alone it dims the stops' light too.
type SculptEdge struct {
	Color    string   `yaml:"color"`
	Emissive string   `yaml:"emissive"`
	Strength *float64 `yaml:"strength"`
}

// The keys of the mappings above.
var (
	SculptLobesKeys  = []string{"count", "depth", "sharp", "phase"}
	SculptRibsKeys   = []string{"on", "count", "phase", "from", "to"}
	SculptJointsKeys = []string{"count", "size", "width"}
	SculptEdgeKeys   = []string{"color", "emissive", "strength"}
)

func (*SculptLobes) yamlKeys() []string  { return SculptLobesKeys }
func (*SculptRibs) yamlKeys() []string   { return SculptRibsKeys }
func (*SculptJoints) yamlKeys() []string { return SculptJointsKeys }
func (*SculptEdge) yamlKeys() []string   { return SculptEdgeKeys }

// shortForm decodes n, a mapping into full or a scalar into short, or says what it should have been.
func shortForm(n *yaml.Node, full, short any, want string) error {
	n = yamlDeref(n)
	switch n.Kind {
	case yaml.MappingNode:
		return n.Decode(full)
	case yaml.ScalarNode:
		if n.ShortTag() != "!!null" && n.Decode(short) == nil {
			return nil
		}
	}
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: %s", n.Line, want)}}
}

// UnmarshalYAML reads the count or the mapping.
func (l *SculptLobes) UnmarshalYAML(n *yaml.Node) error {
	type plain SculptLobes
	*l = SculptLobes{}
	return shortForm(n, (*plain)(l), &l.Count, "lobes is how many panels, such as 14, or a mapping of count, depth, sharp and phase")
}

// UnmarshalYAML reads the body's name or the mapping.
func (r *SculptRibs) UnmarshalYAML(n *yaml.Node) error {
	type plain SculptRibs
	*r = SculptRibs{}
	return shortForm(n, (*plain)(r), &r.On, "ribs names the body they run over, or is a mapping of on, count, phase, from and to")
}

// UnmarshalYAML reads the count or the mapping.
func (j *SculptJoints) UnmarshalYAML(n *yaml.Node) error {
	type plain SculptJoints
	*j = SculptJoints{}
	return shortForm(n, (*plain)(j), &j.Count, "joints is how many knots, such as 6, or a mapping of count, size and width")
}

// UnmarshalYAML reads the colour or the mapping.
func (e *SculptEdge) UnmarshalYAML(n *yaml.Node) error {
	type plain SculptEdge
	*e = SculptEdge{}
	return shortForm(n, (*plain)(e), &e.Color, "edge is the colour at the lobes' edges, such as '#a5140e', or a mapping of color, emissive and strength")
}

const (
	sculptMaxLobes  = 128
	sculptMaxJoints = 64
)

// CompileLobes divides cp, whose shape, size and place are compiled, into the panels l asks for. scale is the repeat's or frame's.
func CompileLobes(field func(parts ...any) string, l *SculptLobes, cp *CompiledPrim, scale float64) error {
	if l == nil {
		return nil
	}
	var wide, narrow float64
	switch {
	case cp.Shape == "sphere":
		wide, narrow = cp.R1, cp.R1
	case cp.Shape == "ellipsoid":
		wide, narrow = (cp.Radii[0]+cp.Radii[2])/2, min(cp.Radii[0], cp.Radii[2])
	case cp.Tube != nil && cp.Tube.Gather == nil && cp.Tube.curl == 0:
		for _, s := range cp.Tube.Segs {
			wide = max(wide, s.Ra+s.Wa/2, s.Rb+s.Wb/2)
		}
		narrow = cp.Tube.Rmax
		if narrow <= 0 {
			return SculptFieldErrFix(field("lobes"), "give the tube a radius", "the tube is flat, so there is nothing to divide into lobes")
		}
	default:
		return SculptFieldErrFix(field("lobes"), "use an ellipsoid, a sphere or a tube for the body", "only an ellipsoid, a sphere or a tube has lobes, not a %s", cp.Shape)
	}
	if l.Count < 2 || l.Count > sculptMaxLobes {
		return SculptFieldErrFix(field("lobes", "count"), "set how many panels go round the body, such as 14", "must be between 2 and %d, got %d", sculptMaxLobes, l.Count)
	}
	out := &scenemotif.Lobes{Count: l.Count, Depth: 2 * math.Pi * wide / float64(l.Count) / 6, Sharp: .85, Phase: l.Phase, Narrow: narrow}
	// A few wide panels would otherwise cut the body in two.
	out.Depth = min(out.Depth, .2*narrow)
	if err := CheckFinite(field("lobes", "phase"), l.Phase); err != nil {
		return err
	}
	if l.Depth != nil {
		if err := CheckFinite(field("lobes", "depth"), *l.Depth); err != nil {
			return err
		}
		if out.Depth = *l.Depth * scale; math.Abs(out.Depth) > .6*narrow {
			return SculptFieldErrFix(field("lobes", "depth"), fmt.Sprintf("give a depth up to about %.3g", .3*narrow/scale), "the grooves would cut %v m into a body %.3g m thick from its axis", *l.Depth, narrow/scale)
		}
	}
	if l.Sharp != nil {
		s, err := SculptUnit(field("lobes", "sharp"), l.Sharp, 1)
		if err != nil {
			return err
		}
		out.Sharp = float64(s)
	}
	out.Set()
	if cp.Tube != nil {
		t := *cp.Tube
		t.lobes = out
		cp.Tube = &t
	} else {
		cp.Lobes = out
	}
	return nil
}

// Panels are the lobes the primitive is divided into, nil for none.
func (cp *CompiledPrim) Panels() *scenemotif.Lobes {
	if cp.Tube != nil {
		return cp.Tube.lobes
	}
	return cp.Lobes
}

// Turn is where (x, y, z) lies among the primitive's panels (scenemotif.Lobes.Turn), which must have some.
func (cp *CompiledPrim) Turn(x, y, z float64) float64 {
	if t := cp.Tube; t != nil {
		best, _ := t.Nearest(x, y, z)
		if best < 0 {
			return 0
		}
		a, _ := t.around(best, x, y, z)
		return t.lobes.Turn(a)
	}
	a, _ := cp.around(x, y, z)
	return cp.Lobes.Turn(a)
}

// around is the angle of (x, y, z) about a sphere's or ellipsoid's Y axis, from +Z towards +X on its round section, and its distance from it as a fraction of the body's half-width at its widest.
func (cp *CompiledPrim) around(x, y, z float64) (angle, wide float64) {
	px, _, pz := cp.Local(x, y, z)
	rx, rz := cp.R1, cp.R1
	if cp.Shape == "ellipsoid" {
		rx, rz = cp.Radii[0], cp.Radii[2]
	}
	u, v := px/rx, pz/rz
	return math.Atan2(u, v), math.Sqrt(u*u + v*v)
}

// lobed is the distance d of a sphere or an ellipsoid at (x, y, z) with its grooves.
func (cp *CompiledPrim) lobed(d, x, y, z float64) float64 {
	a, wide := cp.around(x, y, z)
	return (d + cp.Lobes.At(a, wide)) * cp.Lobes.Inv()
}

// lobedInterval turns the bounds of the plain shape's distance within r of (x, y, z) into those with its grooves.
func (cp *CompiledPrim) lobedInterval(lo, hi, x, y, z, r float64) (float64, float64) {
	a, wide := cp.around(x, y, z)
	glo, ghi := cp.Lobes.Interval(cp.Lobes.At(a, wide), r)
	return (lo + glo) * cp.Lobes.Inv(), (hi + ghi) * cp.Lobes.Inv()
}

// around is the angle of (x, y, z) about the centre line of sub-segment j, 0 a quarter turn from its side vector and growing towards it, and how wide the tube is there as a fraction of its widest, less near the centre line.
func (t *compiledTube) around(j int, x, y, z float64) (angle, wide float64) {
	s := &t.Segs[j]
	p := scenecore3.Sub3([3]float64{x, y, z}, s.A)
	h := 0.0
	if s.B2 > 1e-12 {
		h = ClampF64(scenecore3.Dot3(p, s.Ba)/s.B2, 0, 1)
	}
	tan := Unit3(s.Ba)
	side := scenecore1.Add3(s.Sa, Scale3(s.ds, h))
	side = Unit3(scenecore3.Sub3(side, Scale3(tan, scenecore3.Dot3(side, tan))))
	r, w := s.Ra+(s.Rb-s.Ra)*h, s.Wa+(s.Wb-s.Wa)*h
	if r <= 1e-9 {
		return 0, 0
	}
	u, v := scenecore3.Dot3(p, side)/(r+w), scenecore3.Dot3(p, scenecore3.Cross3(side, tan))/r
	return math.Atan2(u, v), min(math.Sqrt(u*u+v*v), 1) * r / t.Rmax
}

// evalLobed is the tube's distance with its grooves, over the sub-segments segs lists, all of them when nil.
func (t *compiledTube) evalLobed(segs []int32, x, y, z float64) float64 {
	best, d := -1, math.Inf(1)
	if segs == nil {
		best, d = t.Nearest(x, y, z)
	}
	for _, j := range segs {
		if v := t.Segs[j].distUnder(x, y, z, d); v < d {
			best, d = int(j), v
		}
	}
	if best < 0 {
		return d
	}
	a, wide := t.around(best, x, y, z)
	return (d + t.lobes.At(a, wide)) * t.lobes.Inv()
}

// tubeJoints are the knots along a tube: where their middles lie, as fractions of its length, half how long they are there and how much they swell.
type tubeJoints struct {
	at         []float64
	half, size float64
}

// compileJoints places the knots j asks for along a tube length metres long and rmax thick.
func compileJoints(field func(parts ...any) string, j *SculptJoints, length, rmax float64, closed bool) (*tubeJoints, error) {
	if j.Count < 1 || j.Count > sculptMaxJoints {
		return nil, SculptFieldErrFix(field("joints", "count"), "set how many knots the tube has, such as 6", "must be between 1 and %d, got %d", sculptMaxJoints, j.Count)
	}
	out := &tubeJoints{size: .2}
	width := 1.2 * rmax
	for _, v := range []struct {
		key string
		set *float64
		to  *float64
		max float64
	}{{"size", j.Size, &out.size, 4}, {"width", j.Width, &width, math.Inf(1)}} {
		if v.set == nil {
			continue
		}
		if err := CheckFinite(field("joints", v.key), *v.set); err != nil {
			return nil, err
		}
		if *v.set <= 0 || *v.set > v.max {
			return nil, SculptFieldErr(field("joints", v.key), "must be above 0 and at most %v, got %v", v.max, *v.set)
		}
		*v.to = *v.set
	}
	// The knots of a pole stand in from its ends, as far as from one another.
	step, from := 1/float64(j.Count+1), 1/float64(j.Count+1)
	if closed {
		step, from = 1/float64(j.Count), .5/float64(j.Count)
	}
	for k := range j.Count {
		out.at = append(out.at, from+step*float64(k))
	}
	out.half = min(width/2/max(length, 1e-9), .48*step)
	return out, nil
}

// swell is how many times as thick the tube is at t as without its knots.
func (j *tubeJoints) swell(t float64) float64 {
	k, _ := slices.BinarySearchFunc(j.at, t-j.half, func(a, b float64) int {
		switch {
		case a < b:
			return -1
		case a > b:
			return 1
		}
		return 0
	})
	if k == len(j.at) {
		return 1
	}
	x := (t - j.at[k]) / j.half
	if x <= -1 || x >= 1 {
		return 1
	}
	q := 1 - x*x
	return 1 + j.size*q*q
}

// breaks appends to out the ends and middles of the knots inside (from, to), as fractions of that stretch.
func (j *tubeJoints) breaks(from, to float64, out []float64) []float64 {
	for _, at := range j.at {
		for _, t := range [3]float64{at - j.half, at, at + j.half} {
			if u := (t - from) / (to - from); u > 1e-6 && u < 1-1e-6 {
				out = append(out, u)
			}
		}
	}
	return out
}

// edgeLight is the strength a colour alone gives a gradient's light at the lobes' edges.
const edgeLight = .25

// compileEdge reads the gradient's edge into its ramps of colour and light, either nil.
func compileEdge(field func(parts ...any) string, e *SculptEdge, tint, light *SculptRamp, xf *RepeatXform) error {
	if e == nil {
		return nil
	}
	color, emissive := strings.TrimSpace(e.Color), strings.TrimSpace(e.Emissive)
	if color == "" && emissive == "" {
		return SculptFieldErrFix(field("edge"), "give it a color, such as edge: '#a5140e'", "the edge sets no color and no light")
	}
	if color != "" {
		c, err := ParseSculptColor(field("edge", "color"), color)
		if err != nil {
			return err
		}
		if xf != nil {
			c = xf.Color(c)
		}
		if tint != nil {
			tint.edge = &[3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
		}
	}
	if light == nil {
		if emissive != "" || e.Strength != nil {
			return SculptFieldErrFix(field("edge"), "give the stops a strength too, or drop the edge's", "the gradient gives off no light, so its edge has none to change")
		}
		return nil
	}
	from, key, s := emissive, "emissive", e.Strength
	if emissive == "" {
		from, key = color, "color"
	}
	if s == nil && emissive == "" {
		v := edgeLight
		s = &v
	}
	l, err := lightColor(field("edge", key), field("edge", "strength"), from, s)
	if err != nil {
		return err
	}
	light.edge = &l
	return nil
}

// Edged reports whether the ramp changes across its wearer's lobes.
func (r *SculptRamp) Edged() bool { return r != nil && r.edge != nil }

// Across is the ramp's value v as it is at the turn t of a wearer's lobes: v in the middle of one, falling to the edge's towards its groove.
func (r *SculptRamp) Across(v [3]float64, t float64) [3]float64 {
	u := scenemotif.Across(t)
	u = u * u * (3 - 2*u)
	for c := range 3 {
		v[c] += (r.edge[c] - v[c]) * u
	}
	return v
}

// ribPoints is how many points a rib runs through, and ribKnot and ribKnotWidth how much thicker than the rib its knots are and how many times as long as it is thick from its middle.
const (
	ribPoints    = 13
	ribKnot      = .45
	ribKnotWidth = 1.8
)

// LayRibs are the ribs e asks for over bodies, primitives already compiled: a tube for each groove of each. bone is the one a rib follows that names none, for each body, and pair whether they are one of a mirrored pair, whose ribs are then mirrored with them.
func LayRibs(doc *SculptDoc, e *expandedPrim, bodies []*CompiledPrim, bone []string, pair bool) ([]expandedPrim, error) {
	rb := e.P.Ribs
	field := func(parts ...any) string { return SubPath(e.Sub("ribs"), parts...) }
	for _, k := range []struct {
		key string
		set bool
	}{
		{"points", e.P.Sets("points", len(e.P.Points) > 0)}, {"from", e.P.From != nil}, {"to", e.P.To != nil}, {"dir", e.P.Dir != nil}, {"length", e.P.Sets("length", e.P.Length != 0)},
		{"bend", e.P.Sets("bend", e.P.Bend != [3]float64{})}, {"segments", e.P.Sets("segments", e.P.Segments != 0)}, {"up", e.P.Up != nil}, {"repeat", e.P.Repeat != nil}, {"strands", e.P.Strands != nil}, {"locks", e.P.Locks != nil},
		{"snap", e.P.Snap != nil && !e.P.Snap.Off}, {"rot", e.P.Rot != [3]float64{}}, {"closed", e.P.Closed},
	} {
		if k.set {
			return nil, SculptFieldErrFix(e.Sub(k.key), "drop "+k.key+": the body places the ribs, and radius and joints shape them", "a tube that makes ribs takes its centre lines from its body, so it has no %s", k.key)
		}
	}
	lo, hi := .04, .96
	for _, v := range []struct {
		key string
		set *float64
		to  *float64
	}{{"from", rb.From, &lo}, {"to", rb.To, &hi}} {
		if v.set != nil {
			if err := CheckFinite(field(v.key), *v.set); err != nil {
				return nil, err
			}
			*v.to = *v.set
		}
	}
	if lo < 0 || hi > 1 || hi-lo < .01 {
		return nil, SculptFieldErrFix(field("from"), "give from and to as fractions, 0 at the body's lower end and 1 at its upper", "the ribs run from %v to %v of the way over the body", lo, hi)
	}
	profiles, err := CompileSculptProfiles(doc)
	if err != nil {
		return nil, err
	}
	var out []expandedPrim
	for b, body := range bodies {
		l := body.Panels()
		n := rb.Count
		if n == 0 && l != nil {
			n = l.Count
		}
		if n < 1 || n > sculptMaxLobes {
			return nil, SculptFieldErrFix(field("count"), "give the body lobes, which the ribs then run between, or set count", "the body has no lobes, so the ribs need a count from 1 to %d", sculptMaxLobes)
		}
		first := 0.0
		if l != nil {
			first = l.Angle(.5)
		}
		if rb.Phase != nil {
			if err := CheckFinite(field("phase"), *rb.Phase); err != nil {
				return nil, err
			}
			first = 2 * math.Pi * *rb.Phase / float64(n)
		}
		for k := range n {
			p := e.P
			p.Ribs = nil
			if p.Joints != nil {
				// On a thin rib seen from afar a knot has to be thicker than on a pole.
				j := *p.Joints
				size, width := ribKnot, ribKnotWidth*p.Radius
				if j.Size == nil {
					j.Size = &size
				}
				if j.Width == nil && width > 0 {
					j.Width = &width
				}
				p.Joints = &j
			}
			line, up := body.meridian(first+2*math.Pi*float64(k)/float64(n), lo, hi)
			if p.Radius == 0 && p.RadiusIn.Keys == nil && p.Profile == "" {
				return nil, SculptFieldErrFix(e.Sub("radius"), "set radius, such as 0.004", "the ribs need a radius")
			}
			p.From, p.To, p.Segments = &line[0], &line[len(line)-1], len(line)
			if Dist3(line[0], line[len(line)-1]) < 1e-6 {
				return nil, SculptFieldErr(field("to"), "the ribs end where they start")
			}
			if err := ResolveTubeParams(e.Path, &p, profiles); err != nil {
				return nil, err
			}
			if p.Section == "" {
				// A rib is too thin to show the flat ends and short knots joints give a tube, which cost far more to sample.
				p.Section = "stadium"
			}
			c := expandedPrim{P: p, Path: e.Path, Src: e.Src, J: k, Xf: e.Xf, frame: e.frame}
			c.scalePoints()
			c.Xf = nil
			for j := range line {
				c.P.Points[j].Pos = line[j]
			}
			c.P.Up = &up
			if c.P.K == nil {
				var hard float64
				c.P.K = &hard
			}
			if c.P.Bone == "" && len(c.P.Bones) == 0 {
				c.P.Bone = bone[b]
			}
			if !pair && c.P.Mirror == nil {
				var whole bool
				c.P.Mirror = &whole
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// meridian is ribPoints points evenly along the body's surface at angle a about its axis, from the fraction lo to hi of the way up, and the surface's normal at the first.
func (cp *CompiledPrim) meridian(a, lo, hi float64) ([][3]float64, [3]float64) {
	const fine = 96
	pts, out := make([][3]float64, fine+1), make([][3]float64, fine+1)
	s, c := math.Sincos(a)
	var sts []TubeStation
	var at []float64
	if cp.Tube != nil {
		sts = cp.Tube.Stations(cp.Tube.Length() / fine)
		at = make([]float64, len(sts))
		for k := 1; k < len(sts); k++ {
			at[k] = at[k-1] + Dist3(sts[k].Pos, sts[k-1].Pos)
		}
	}
	for k := range pts {
		u := float64(k) / fine
		// The middle of the body at the point: on the way to it the angle about the axis stays.
		mid := cp.Pos
		if sts != nil {
			want := u * at[len(at)-1]
			j := 1
			for j < len(sts)-1 && at[j] < want {
				j++
			}
			h := ClampF64((want-at[j-1])/max(at[j]-at[j-1], 1e-12), 0, 1)
			p, q := &sts[j-1], &sts[j]
			tan := Unit3(scenecore3.Sub3(q.Pos, p.Pos))
			side := Unit3(coverlay.Lerp(p.Side, q.Side, h))
			bin := scenecore3.Cross3(side, tan)
			r, w := p.R+(q.R-p.R)*h, p.W+(q.W-p.W)*h
			out[k] = scenecore1.Add3(Scale3(side, s), Scale3(bin, c))
			mid = coverlay.Lerp(p.Pos, q.Pos, h)
			pts[k] = scenecore1.Add3(mid, scenecore1.Add3(Scale3(side, s*(r+w)), Scale3(bin, c*r)))
		} else {
			rad := cp.Radii
			if cp.Shape == "sphere" {
				rad = [3]float64{cp.R1, cp.R1, cp.R1}
			}
			sy, cy := math.Sincos(math.Pi * (u - .5))
			p := [3]float64{rad[0] * cy * s, rad[1] * sy, rad[2] * cy * c}
			n := Unit3([3]float64{p[0] / (rad[0] * rad[0]), p[1] / (rad[1] * rad[1]), p[2] / (rad[2] * rad[2])})
			if cp.Rotated {
				p, n = RotateAbout(cp.Rot, [3]float64{}, p), RotateAbout(cp.Rot, [3]float64{}, n)
			}
			pts[k], out[k] = scenecore1.Add3(cp.Pos, p), n
		}
		// Down into the groove.
		in := Unit3(scenecore3.Sub3(mid, pts[k]))
		for range 24 {
			d := EvalPrim(cp, pts[k][0], pts[k][1], pts[k][2])
			if math.Abs(d) < 1e-7 {
				break
			}
			pts[k] = scenecore1.Add3(pts[k], Scale3(in, d))
		}
	}
	cum := make([]float64, fine+1)
	for k := 1; k <= fine; k++ {
		cum[k] = cum[k-1] + Dist3(pts[k], pts[k-1])
	}
	line := make([][3]float64, ribPoints)
	for k := range line {
		line[k] = coverlay.AlongLine(pts, cum, cum[fine]*(lo+(hi-lo)*float64(k)/(ribPoints-1)))
	}
	return line, out[min(int(lo*fine), fine)]
}
