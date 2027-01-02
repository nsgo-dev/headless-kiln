package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// SculptCurve is a value along a tube written with from: a number, the same all along it, or Keys, [t, value] pairs at increasing t in [0, 1] (the fraction of the tube's length from its from), interpolated between them without overshoot and held at the first and last key's value beyond them. Set is whether the file or the code gives it at all.
type SculptCurve struct {
	Num  float64
	Keys [][2]float64
	Set  bool
}

// UnmarshalYAML reads a number or a list of [t, value] pairs. A value of another shape is a type error on its line, which ParseSculpt reports with the document's other schema errors.
func (c *SculptCurve) UnmarshalYAML(n *yaml.Node) error {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	bad := &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: cannot read %s as a number or a list of [t, value] keys", n.Line, strings.TrimSpace(n.Value))}}
	if n.Value == "" {
		bad.Errors[0] = fmt.Sprintf("line %d: must be a number or a list of [t, value] keys", n.Line)
	}
	switch n.Kind {
	case yaml.ScalarNode:
		var v float64
		if n.Decode(&v) != nil {
			return bad
		}
		*c = SculptCurve{Num: v, Set: true}
	case yaml.SequenceNode:
		var raw [][]float64
		if n.Decode(&raw) != nil || len(raw) == 0 {
			return bad
		}
		keys := make([][2]float64, len(raw))
		for i, k := range raw {
			if len(k) != 2 {
				return bad
			}
			keys[i] = [2]float64{k[0], k[1]}
		}
		*c = SculptCurve{Keys: keys, Set: true}
	default:
		return bad
	}
	return nil
}

// SculptTubeProfile is one named entry of a SculptDoc's profiles: the radius, width and twist curves, section and edge a tube written with from takes for the keys it leaves out. Radius and width are fractions of the tube's length, so one profile fits a tube of any size; twist is in radians.
type SculptTubeProfile struct {
	Name    string      `yaml:"name"`
	Radius  SculptCurve `yaml:"radius"`
	Width   SculptCurve `yaml:"width"`
	Twist   SculptCurve `yaml:"twist"`
	Section string      `yaml:"section"`
	Edge    *float64    `yaml:"edge"`
}

// SculptMaxProfiles is the most profiles a sculpt declares.
const SculptMaxProfiles = 256

// Generated tube limits: the control points kiln places along a tube written with from, and how many when the tube does not say.
const (
	SculptTubeMinGenerated    = 3
	SculptTubeMaxGenerated    = 64
	sculptTubeDefaultSegments = 8
)

// sculptDefaultEdge is the rim half-thickness of a lens or ellipse section, as a fraction of its radius, when neither the tube nor its profile sets edge.
const SculptDefaultEdge = 0.2

// Tube cross-sections: a stadium (a segment rounded by the radius), an ellipse, a lens (biconvex, thinning to a rim) and a crescent, a stadium bent so its edges curl towards -up by edge times the half-width, as a lock of hair cups the head. compileTube turns a crescent into a stadium with a curl.
const (
	tubeStadium uint8 = iota
	tubeEllipse
	TubeLens
	tubeCrescent
)

// keyed is a curve of the given [t, value] keys, for the built-in profiles.
func Keyed(keys ...[2]float64) SculptCurve { return SculptCurve{Keys: keys, Set: true} }

func edgeOf(v float64) *float64 { return &v }

// sculptBuiltinProfiles are the profiles every sculpt has unless it declares one of the same name; docs/public/en/authoring.md lists them as the profiles entries they are.
var SculptBuiltinProfiles = []SculptTubeProfile{
	{Name: "leaf", Section: "lens", Edge: edgeOf(0.15),
		Radius: Keyed([2]float64{0, 0.008}, [2]float64{0.35, 0.02}, [2]float64{1, 0.002}),
		Width:  Keyed([2]float64{0, 0.01}, [2]float64{0.35, 0.2}, [2]float64{1, 0})},
	{Name: "quill", Section: "lens", Edge: edgeOf(0.2),
		Radius: Keyed([2]float64{0, 0.012}, [2]float64{1, 0.004}),
		Width:  Keyed([2]float64{0, 0.02}, [2]float64{0.2, 0.07}, [2]float64{0.75, 0.06}, [2]float64{1, 0})},
	{Name: "horn",
		Radius: Keyed([2]float64{0, 0.14}, [2]float64{0.5, 0.08}, [2]float64{1, 0.008})},
	{Name: "blade", Section: "lens", Edge: edgeOf(0.05),
		Radius: Keyed([2]float64{0, 0.03}, [2]float64{0.8, 0.025}, [2]float64{1, 0.004}),
		Width:  Keyed([2]float64{0, 0.06}, [2]float64{0.8, 0.07}, [2]float64{1, 0})},
}

// compileSculptProfiles validates doc.Profiles and returns every profile a tube can name: the built-in ones, each replaced by a declared profile of its name, and the declared ones.
func CompileSculptProfiles(doc *SculptDoc) (map[string]*SculptTubeProfile, error) {
	if len(doc.Profiles) > SculptMaxProfiles {
		return nil, SculptFieldErr("profiles", "a sculpt declares at most %d profiles, got %d", SculptMaxProfiles, len(doc.Profiles))
	}
	out := make(map[string]*SculptTubeProfile, len(SculptBuiltinProfiles)+len(doc.Profiles))
	for i := range SculptBuiltinProfiles {
		out[SculptBuiltinProfiles[i].Name] = &SculptBuiltinProfiles[i]
	}
	declared := map[string]bool{}
	for i := range doc.Profiles {
		pr := &doc.Profiles[i]
		field := func(key string) string { return loaderr.Path("profiles", i, key) }
		name := strings.TrimSpace(pr.Name)
		if name == "" {
			return nil, SculptFieldErr(field("name"), "a profile needs a name")
		}
		if declared[name] {
			return nil, SculptFieldErr(field("name"), "profile %q is declared twice", name)
		}
		declared[name] = true
		for _, c := range []struct {
			key    string
			curve  SculptCurve
			nonNeg bool
		}{{"radius", pr.Radius, true}, {"width", pr.Width, true}, {"twist", pr.Twist, false}} {
			if err := checkCurve(field(c.key), c.curve, c.nonNeg); err != nil {
				return nil, err
			}
		}
		if _, err := tubeSection(field("section"), pr.Section); err != nil {
			return nil, err
		}
		if err := checkEdge(field("edge"), pr.Edge); err != nil {
			return nil, err
		}
		cp := *pr
		cp.Name = name
		out[name] = &cp
	}
	return out, nil
}

// checkCurve validates a curve: finite values, non-negative when nonNeg, and keys at increasing t within [0, 1].
func checkCurve(field string, c SculptCurve, nonNeg bool) error {
	if !c.Set {
		return nil
	}
	if c.Keys == nil {
		if err := CheckFinite(field, c.Num); err != nil {
			return err
		}
		if nonNeg && c.Num < 0 {
			return SculptFieldErr(field, "must be non-negative, got %v", c.Num)
		}
		return nil
	}
	for k, key := range c.Keys {
		if err := CheckFinite(SubPath(field, k), key[0], key[1]); err != nil {
			return err
		}
		if key[0] < 0 || key[0] > 1 {
			return SculptFieldErrFix(SubPath(field, k), "give each key's t as the fraction of the tube's length, from 0 at from to 1 at its tip", "key t must be between 0 and 1, got %v", key[0])
		}
		if k > 0 && key[0] <= c.Keys[k-1][0] {
			return SculptFieldErrFix(SubPath(field, k), "list the keys in increasing t, each t once", "key t %v does not come after the previous key's %v", key[0], c.Keys[k-1][0])
		}
		if nonNeg && key[1] < 0 {
			return SculptFieldErr(SubPath(field, k), "must be non-negative, got %v", key[1])
		}
	}
	return nil
}

// checkEdge validates an optional edge, a fraction between 0 and 1.
func checkEdge(field string, v *float64) error {
	if v == nil {
		return nil
	}
	if err := CheckFinite(field, *v); err != nil {
		return err
	}
	if *v < 0 || *v > 1 {
		return SculptFieldErr(field, "must be between 0 and 1 (a lens or ellipse rim's half-thickness as a fraction of the radius, a crescent's curl as one of the half-width), got %v", *v)
	}
	return nil
}

// tubeSection parses a section name, the stadium when empty.
func tubeSection(field, s string) (uint8, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "stadium":
		return tubeStadium, nil
	case "ellipse":
		return tubeEllipse, nil
	case "lens":
		return TubeLens, nil
	case "crescent":
		return tubeCrescent, nil
	}
	return 0, SculptFieldErr(field, "unknown section %q (want stadium, ellipse, lens or crescent)", s)
}

// tubeCurve is a set curve ready to evaluate along a tube written with from: a constant num, or the monotone cubic through its keys, each span between two keys parametrised linearly in t, as the tube's own radius, width and twist are between points. mul scales every value: the profile's fractions of the length, and a repeated copy's scale.
type tubeCurve struct {
	set  bool
	num  float64
	t    []float64
	prof tubeProfile
	mul  float64
}

// newTubeCurve readies c with its values multiplied by scale.
func newTubeCurve(c SculptCurve, scale float64) tubeCurve {
	tc := tubeCurve{set: c.Set, num: c.Num, mul: scale}
	if c.Keys == nil {
		return tc
	}
	pts := make([]SculptTubePoint, len(c.Keys))
	tc.t = make([]float64, len(c.Keys))
	for k, key := range c.Keys {
		tc.t[k], pts[k].Radius = key[0], key[1]
	}
	tc.prof = monotoneProfile(pts, false, func(q SculptTubePoint) float64 { return q.Radius })
	return tc
}

// at is the curve at t in [0, 1], held at the first and last key's value beyond them, or 0 when the curve is not set.
func (c *tubeCurve) At(t float64) float64 {
	if !c.set {
		return 0
	}
	if c.t == nil {
		return c.num * c.mul
	}
	n := len(c.t)
	switch {
	case n == 1 || t <= c.t[0]:
		return c.prof.y[0] * c.mul
	case t >= c.t[n-1]:
		return c.prof.y[n-1] * c.mul
	}
	s := 0
	for s+1 < n-1 && t >= c.t[s+1] {
		s++
	}
	u := (t - c.t[s]) / (c.t[s+1] - c.t[s])
	return c.prof.At(s, u) * c.mul
}

// tubeCurves are a tube written with from's radius, width and twist as curves of t, the fraction of its length, which compileTube evaluates at the end of every sub-segment, with a sub-segment ending at each key, rather than only at the points it generates.
type tubeCurves struct {
	radius, width, twist tubeCurve
}

// scaled is the curves with radius and width multiplied by f, for a repeated copy's scale.
func (c *tubeCurves) Scaled(f float64) *tubeCurves {
	out := *c
	out.radius.mul *= f
	out.width.mul *= f
	return &out
}

// keysIn appends to out each key t of the curves that falls strictly inside (lo, hi), mapped to the span's own parameter (t - lo) / (hi - lo).
func (c *tubeCurves) keysIn(lo, hi float64, out []float64) []float64 {
	for _, tc := range []*tubeCurve{&c.radius, &c.width, &c.twist} {
		for _, t := range tc.t {
			if u := (t - lo) / (hi - lo); u > 1e-9 && u < 1-1e-9 {
				out = append(out, u)
			}
		}
	}
	return out
}

// radiusCurve is the primitive's own radius as a curve: its keys, or its number when it sets one.
func (p *SculptPrimitive) radiusCurve() SculptCurve {
	if p.RadiusIn.Keys != nil {
		return p.RadiusIn
	}
	if p.Sets("radius", p.Radius != 0) {
		return SculptCurve{Num: p.Radius, Set: true}
	}
	return SculptCurve{}
}

// generatedTubeKeys are the keys that write a tube with from rather than points, for the checks that refuse them elsewhere.
func (p *SculptPrimitive) generatedTubeKeys() []string {
	var keys []string
	for _, k := range []struct {
		key string
		set bool
	}{
		{"from", p.From != nil}, {"to", p.To != nil}, {"dir", p.Dir != nil}, {"length", p.Sets("length", p.Length != 0)},
		{"bend", p.Sets("bend", p.Bend != [3]float64{})}, {"segments", p.Sets("segments", p.Segments != 0)},
		{"width", p.Width.Set}, {"twist", p.Twist.Set}, {"profile", strings.TrimSpace(p.Profile) != ""},
	} {
		if k.set {
			keys = append(keys, k.key)
		}
	}
	return keys
}

// resolveTubeParams checks the keys of a tube written with from and turns it into the tube of the control points it generates, as if written with them; the profile it names fills its radius, width, twist, section and edge where it leaves them out. Every other primitive is left alone, after refusing those keys on a primitive that is not a tube.
func ResolveTubeParams(path string, p *SculptPrimitive, profiles map[string]*SculptTubeProfile) error {
	field := func(parts ...any) string { return SubPath(path, parts...) }
	gen := p.generatedTubeKeys()
	if shape := strings.ToLower(strings.TrimSpace(p.Shape)); shape != "tube" {
		if shape == "band" {
			// A band's width is how wide the strap is.
			gen = slices.DeleteFunc(gen, func(k string) bool { return k == "width" })
		}
		if slices.Contains(sceneplume.Shapes, shape) {
			// Feathers have a length and point somewhere.
			gen = slices.DeleteFunc(gen, func(k string) bool { return k == "length" || k == "dir" })
		}
		switch {
		case len(gen) > 0 && (gen[0] == "from" || gen[0] == "to") && strings.EqualFold(strings.TrimSpace(p.Shape), "capsule"):
			return SculptFieldErrFix(field(gen[0]), "write a: and b: for the ends of a capsule", "only a tube has %s, not a %s", gen[0], p.Shape)
		case len(gen) > 0:
			return SculptFieldErr(field(gen[0]), "only a tube has %s, not a %s", gen[0], p.Shape)
		case p.RadiusIn.Keys != nil:
			return SculptFieldErrFix(field("radius"), "give the radius as one number", "only a tube written with from takes a radius as [t, value] keys, not a %s", p.Shape)
		case p.Sets("section", p.Section != ""):
			return SculptFieldErr(field("section"), "only a tube has a section, not a %s", p.Shape)
		case p.Edge != nil:
			return SculptFieldErr(field("edge"), "only a tube has an edge, not a %s", p.Shape)
		}
		return nil
	}
	if p.From == nil {
		if len(gen) == 1 && gen[0] == "segments" && len(p.Points) > 0 {
			// A tube through points is divided as finely as its curve needs, so there is nothing to ask for.
			gen = nil
		}
		switch {
		case len(gen) > 0 && (gen[0] == "width" || gen[0] == "twist"):
			return SculptFieldErrFix(field(gen[0]), fmt.Sprintf("set %s on each point, or write the tube with from instead of points", gen[0]), "a tube written with points takes its %s from each point", gen[0])
		case len(gen) > 0:
			return SculptFieldErrFix(field(gen[0]), "add from, the point the tube starts at, or drop "+gen[0], "%s shapes a tube written with from, and this tube has none", gen[0])
		case p.RadiusIn.Keys != nil:
			return SculptFieldErrFix(field("radius"), "set radius on each point, or write the tube with from instead of points", "a tube written with points takes its radius from each point")
		}
		return nil
	}
	if p.Sets("points", len(p.Points) > 0) {
		return SculptFieldErrFix(field("points"), "keep points or from, to and dir, and drop the other", "a tube is written with points or with from, not both")
	}
	if err := CheckFinite(field("from"), p.From[:]...); err != nil {
		return err
	}
	if err := CheckFinite(field("bend"), p.Bend[:]...); err != nil {
		return err
	}
	from := *p.From
	var d [3]float64
	switch {
	case p.To != nil && p.Dir != nil:
		return SculptFieldErrFix(field("dir"), "keep to, or dir and length", "a tube runs to a point or along a dir, not both")
	case p.To != nil:
		if p.Sets("length", p.Length != 0) {
			return SculptFieldErrFix(field("length"), "drop length: to fixes it", "a tube that runs to a point takes its length from it")
		}
		if err := CheckFinite(field("to"), p.To[:]...); err != nil {
			return err
		}
		d = scenecore3.Sub3(*p.To, from)
		if Norm3(d) < 1e-9 {
			return SculptFieldErr(field("to"), "is where from is, so the tube has no length")
		}
	case p.Dir != nil:
		if err := CheckFinite(field("dir"), p.Dir[:]...); err != nil {
			return err
		}
		if err := CheckFinite(field("length"), p.Length); err != nil {
			return err
		}
		if !p.Sets("length", p.Length != 0) {
			return SculptFieldErrFix(field("dir"), "add length, the tube's length in metres along dir", "a tube that runs along a dir needs a length")
		}
		if p.Length <= 0 {
			return SculptFieldErr(field("length"), "must be positive, got %v", p.Length)
		}
		if Norm3(*p.Dir) < 1e-12 {
			return SculptFieldErr(field("dir"), "must not be zero length")
		}
		d = Scale3(Unit3(*p.Dir), p.Length)
	default:
		return SculptFieldErrFix(field("from"), "add to, the point the tube ends at, or dir and length", "a tube written with from needs where it goes")
	}
	n := sculptTubeDefaultSegments
	if p.Sets("segments", p.Segments != 0) {
		if p.Segments < SculptTubeMinGenerated || p.Segments > SculptTubeMaxGenerated {
			return SculptFieldErr(field("segments"), "must be between %d and %d, got %d", SculptTubeMinGenerated, SculptTubeMaxGenerated, p.Segments)
		}
		n = p.Segments
	}
	var prof *SculptTubeProfile
	if name := strings.TrimSpace(p.Profile); name != "" {
		var ok bool
		if prof, ok = profiles[name]; !ok {
			return SculptFieldErrFix(field("profile"), "use leaf, quill, horn or blade, or declare it under profiles", "unknown profile %q", p.Profile)
		}
	}
	radius, width, twist := p.radiusCurve(), p.Width, p.Twist
	for _, c := range []struct {
		key    string
		curve  SculptCurve
		nonNeg bool
	}{{"radius", radius, true}, {"width", width, true}, {"twist", twist, false}} {
		if err := checkCurve(field(c.key), c.curve, c.nonNeg); err != nil {
			return err
		}
	}

	// The centre line is c(t) = from + d·t + b·t², b the part of bend across d, so the tip lies bend's perpendicular part away from to; the points are spaced evenly along its length, which a table of 256 chords measures.
	dn := Unit3(d)
	b := scenecore3.Sub3(p.Bend, Scale3(dn, scenecore3.Dot3(p.Bend, dn)))
	at := func(t float64) [3]float64 {
		return [3]float64{from[0] + d[0]*t + b[0]*t*t, from[1] + d[1]*t + b[1]*t*t, from[2] + d[2]*t + b[2]*t*t}
	}
	const table = 256
	lens := make([]float64, table+1)
	prev := at(0)
	for k := 1; k <= table; k++ {
		q := at(float64(k) / table)
		lens[k] = lens[k-1] + Dist3(prev, q)
		prev = q
	}
	total := lens[table]
	paramAt := func(s float64) float64 {
		target := s * total
		k := 1
		for k < table && lens[k] < target {
			k++
		}
		span := lens[k] - lens[k-1]
		if span <= 0 {
			return float64(k) / table
		}
		return (float64(k-1) + (target-lens[k-1])/span) / table
	}

	fill := func(own, inherited SculptCurve, scale float64) (SculptCurve, float64) {
		if own.Set {
			return own, 1
		}
		return inherited, scale
	}
	rScale, wScale, twScale := 1.0, 1.0, 1.0
	if prof != nil {
		radius, rScale = fill(radius, prof.Radius, total)
		width, wScale = fill(width, prof.Width, total)
		twist, twScale = fill(twist, prof.Twist, 1)
	}
	if !radius.Set {
		return SculptFieldErrFix(field("radius"), "set radius, a number or [t, value] keys, or a profile that gives one", "a tube written with from needs a radius")
	}
	curves := &tubeCurves{radius: newTubeCurve(radius, rScale), width: newTubeCurve(width, wScale), twist: newTubeCurve(twist, twScale)}
	pts := make([]SculptTubePoint, n)
	for j := range n {
		s := float64(j) / float64(n-1)
		pts[j] = SculptTubePoint{Pos: at(paramAt(s)), Radius: curves.radius.At(s), Width: curves.width.At(s), Twist: curves.twist.At(s)}
	}
	if prof != nil {
		if !p.Sets("section", p.Section != "") {
			p.Section = prof.Section
		}
		if p.Edge == nil {
			if sec, _ := tubeSection("", p.Section); sec != tubeStadium {
				p.Edge = prof.Edge
			}
		}
	}
	p.Points = pts
	p.generated = true
	p.curves = curves
	return nil
}

// sectionCore is the signed distance in a cross-section's plane from (u, v), u ≥ 0 along the side vector and v ≥ 0 across it, to the core a lens or ellipse section rounds by its edge: a sharp lens (the intersection of two discs) or an ellipse a wide on either side and b thick on either side, a ≥ b, or the segment a long on either side when b is 0. Both are distances, which change by at most 1 per metre and by at most as fast as a and b do along the tube.
func sectionCore(sec uint8, u, v, a, b float64) float64 {
	if b <= 1e-12 {
		return hyp(max(u-a, 0), v)
	}
	if sec == tubeEllipse {
		return ellipseDist(u, v, a, b)
	}
	// The lens is bounded on the +v side by the arc of the disc of radius rr centred at (0, -dd), which passes through (±a, 0) and (0, b), and its tips at (±a, 0) are nearest wherever the normal of that arc no longer reaches the point (Inigo Quilez's vesica).
	rr := (a*a/b + b) / 2
	dd := rr - b
	if (u-a)*dd > v*a {
		return hyp(u-a, v)
	}
	// |(u, v + dd)| - rr, written so a nearly flat lens, whose disc is huge, keeps its precision.
	return (u*u + v*v + 2*v*dd - a*a) / (hyp(u, v+dd) + rr)
}

// ellipseDist is the signed distance from (u, v), both ≥ 0, to the ellipse of half-axes a along u and b along v: the nearest point is found by five fixed steps of the evolute iteration, each moving the candidate along the ellipse by the arc that the circle of curvature at it subtends towards the point, which lands within 2e-7 of a of the true distance for ellipses up to 20 times as wide as thick (TestSculptTubeEllipseDist). The distance to the inscribed circle of radius b caps it, so it never exceeds the distance of what the ellipse surely holds.
func ellipseDist(u, v, a, b float64) float64 {
	tx, ty := math.Sqrt2/2, math.Sqrt2/2
	c := a*a - b*b
	for range 5 {
		x, y := a*tx, b*ty
		ex, ey := c*tx*tx*tx/a, -c*ty*ty*ty/b
		rx, ry := x-ex, y-ey
		qx, qy := u-ex, v-ey
		q := hyp(qx, qy)
		if q < 1e-300 {
			break
		}
		r := hyp(rx, ry)
		tx = ClampF64((qx*r/q+ex)/a, 0, 1)
		ty = ClampF64((qy*r/q+ey)/b, 0, 1)
		t := hyp(tx, ty)
		tx, ty = tx/t, ty/t
	}
	d := hyp(u-a*tx, v-b*ty)
	if Sq(u/a)+Sq(v/b) < 1 {
		d = -d
	}
	return min(d, hyp(u, v)-b)
}

// distSection is the sub-segment's distance for a lens or ellipse section: the point's offset from the centre line, taken where it projects onto the segment, gives the distance dc to the section's core in the plane across the segment, which is then extruded along it and rounded by the edge q, all lerped along the segment as the stadium's radius and width are.
// Where the sub-segment meets a neighbour, it ends at the mitre plane halfway between their directions instead of flat, and has no face there: within its mitred length it is the extrusion alone, so neither a crack opens on the outside of a turn (flat ends meeting at an angle leave a wedge, wider the farther from the centre line, which would serrate the rim of a ribbon curved in the plane of its width) nor does the distance inside rise to 0 at every joint. The lerp runs from one end plane to the other, so both neighbours give the same section on their shared plane. Beyond a mitre plane the point belongs to the neighbour, and the flat-ended extrusion (prismDist), which lies within the tube, gives a distance no lower than the tube's. Its end there has no rounded rim, which would reach past the plane and, where the tube gets thinner, stand out of the neighbour as a ring.
func (s *tubeSeg) distSection(x, y, z, lose float64) float64 {
	if !s.mitreA && !s.mitreB {
		return s.prismDist(x, y, z, lose, false)
	}
	pax, pay, paz := x-s.A[0], y-s.A[1], z-s.A[2]
	bax, bay, baz := s.Ba[0], s.Ba[1], s.Ba[2]
	b2 := s.B2
	l := math.Sqrt(b2)
	t := (pax*bax + pay*bay + paz*baz) / b2
	// dS and dE are how far the point is past the start plane and short of the end plane.
	dS, dE := t*l, (1-t)*l
	if s.mitreA {
		if dS = pax*s.na[0] + pay*s.na[1] + paz*s.na[2]; dS < 0 {
			return s.prismDist(x, y, z, lose, true)
		}
	}
	if s.mitreB {
		if dE = -((x-s.B[0])*s.nb[0] + (y-s.B[1])*s.nb[1] + (z-s.B[2])*s.nb[2]); dE < 0 {
			return s.prismDist(x, y, z, lose, true)
		}
	}
	h := ClampF64(t, 0, 1)
	if sum := dS + dE; sum > 1e-12 {
		h = ClampF64(dS/sum, 0, 1)
	}
	dx, dy, dz := pax-bax*t, pay-bay*t, paz-baz*t
	rho2 := dx*dx + dy*dy + dz*dz
	var u float64
	sx, sy, sz := s.Sa[0]+s.ds[0]*h, s.Sa[1]+s.ds[1]*h, s.Sa[2]+s.ds[2]*h
	k := (sx*bax + sy*bay + sz*baz) / b2
	sx, sy, sz = sx-bax*k, sy-bay*k, sz-baz*k
	if n := math.Sqrt(sx*sx + sy*sy + sz*sz); n >= 1e-12 {
		u = math.Abs(dx*sx+dy*sy+dz*sz) / n
	}
	v := math.Sqrt(max(rho2-u*u, 0))
	r := s.Ra + (s.Rb-s.Ra)*h
	w := s.Wa + (s.Wb-s.Wa)*h
	q := s.qa + (s.qb-s.qa)*h
	dc := sectionCore(s.sec, u, v, r+w-q, r-q)
	// Only a flat end, an open tube's tip, has a face.
	da := math.Inf(-1)
	if !s.mitreA {
		da = -dS
	}
	if !s.mitreB {
		da = max(da, -dE)
	}
	if math.IsInf(da, -1) {
		return dc - q
	}
	ox, oy := max(dc, 0), max(da, 0)
	return math.Sqrt(ox*ox+oy*oy) + min(max(dc, da), 0) - q
}

// mitre joins a lens or ellipse sub-segment's end to next's start at the plane halfway between their directions, when both have one and they turn by less than a right angle; otherwise both keep their flat ends there. A point within a's mitred length past its end is at most tan(θ/2) of its distance from the centre line along it, θ the turn, so its distance from the segment is at most 1/cos(θ/2) of that: cosh records the cosine for interval's bound.
func mitre(a, next *tubeSeg) {
	if a.B2 <= 1e-12 || next.B2 <= 1e-12 {
		return
	}
	t0, t1 := Unit3(a.Ba), Unit3(next.Ba)
	if scenecore3.Dot3(t0, t1) <= 1e-9 {
		return
	}
	n := Unit3([3]float64{t0[0] + t1[0], t0[1] + t1[1], t0[2] + t1[2]})
	a.mitreB, a.nb = true, n
	next.mitreA, next.na = true, n
	c := scenecore3.Dot3(n, t0)
	a.cosh, next.cosh = min(a.cosh, c), min(next.cosh, c)
}

// prismDist is the distance to the sub-segment's lens or ellipse with flat ends: the point's offset from the centre line, taken where it projects onto the segment, gives the distance dc to the section's core in the plane across the segment, which is then extruded along it, its ends flat, and rounded by the edge q, along the segment alone where the end is sharp. Like distUnder it is +Inf where it is certain to be above lose.
func (s *tubeSeg) prismDist(x, y, z, lose float64, sharp bool) float64 {
	pax, pay, paz := x-s.A[0], y-s.A[1], z-s.A[2]
	bax, bay, baz := s.Ba[0], s.Ba[1], s.Ba[2]
	b2 := s.B2
	if b2 <= 1e-12 {
		return math.Sqrt(pax*pax+pay*pay+paz*paz) - max(s.Ra, s.Rb)
	}
	t := (pax*bax + pay*bay + paz*baz) / b2
	h := ClampF64(t, 0, 1)
	dx, dy, dz := pax-bax*t, pay-bay*t, paz-baz*t
	rho2 := dx*dx + dy*dy + dz*dz
	if s.beyond(rho2, t, lose) {
		return math.Inf(1)
	}
	var u float64
	sx, sy, sz := s.Sa[0]+s.ds[0]*h, s.Sa[1]+s.ds[1]*h, s.Sa[2]+s.ds[2]*h
	// Rounding the second product spells out which of the first two arm64 fuses into the sum, which the compiler otherwise picks by the code around it.
	k := (sx*bax + float64(sy*bay) + sz*baz) / b2
	sx, sy, sz = sx-bax*k, sy-bay*k, sz-baz*k
	if n := math.Sqrt(sx*sx + sy*sy + sz*sz); n >= 1e-12 {
		u = math.Abs(dx*sx+dy*sy+dz*sz) / n
	}
	v := math.Sqrt(max(rho2-u*u, 0))
	r := s.Ra + (s.Rb-s.Ra)*h
	w := s.Wa + (s.Wb-s.Wa)*h
	q := s.qa + (s.qb-s.qa)*h
	da := max(-t, t-1) * math.Sqrt(b2)
	// The core lies within its half-axes, so outside them it is at least as far as they are, which costs far less than the core's own distance.
	if off := max(u-(r+w-q), v-(r-q), da); off > 0 && off-q > lose+SculptMargin(lose) {
		return math.Inf(1)
	}
	dc := sectionCore(s.sec, u, v, r+w-q, r-q)
	if sharp {
		dc, q = dc-q, 0
	}
	ox, oy := max(dc, 0), max(da, 0)
	return math.Sqrt(ox*ox+oy*oy) + min(max(dc, da), 0) - q
}

// ellipseFlattest is how many times as wide as thick an ellipse may be for ellipseDist's error to be known.
const ellipseFlattest = 20

// flat reports whether the sub-segment's core, somewhere along it, is wider for its thickness than that.
func (s *tubeSeg) flat() bool {
	a, b := s.Ra-s.qa, s.Rb-s.qb
	return max(a, b) > 1e-12 && (a+s.Wa > ellipseFlattest*a || b+s.Wb > ellipseFlattest*b)
}

// misses reports whether an ellipse sub-segment is certain to be farther than lose, from the flat-ended section past its ends alone (prismDist): a point between its mitre planes it does not judge.
func (s *tubeSeg) misses(x, y, z, lose float64) bool {
	if s.B2 <= 1e-12 {
		return false
	}
	p := [3]float64{x, y, z}
	pa := scenecore3.Sub3(p, s.A)
	if (!s.mitreA || scenecore3.Dot3(pa, s.na) >= 0) && (!s.mitreB || scenecore3.Dot3(scenecore3.Sub3(p, s.B), s.nb) <= 0) {
		return false
	}
	t := scenecore3.Dot3(pa, s.Ba) / s.B2
	h := ClampF64(t, 0, 1)
	off := scenecore3.Sub3(pa, Scale3(s.Ba, t))
	side := [3]float64{s.Sa[0] + s.ds[0]*h, s.Sa[1] + s.ds[1]*h, s.Sa[2] + s.ds[2]*h}
	side = scenecore3.Sub3(side, Scale3(s.Ba, scenecore3.Dot3(side, s.Ba)/s.B2))
	u := 0.0
	if n := Norm3(side); n >= 1e-12 {
		u = math.Abs(scenecore3.Dot3(off, side)) / n
	}
	v := math.Sqrt(max(scenecore3.Dot3(off, off)-u*u, 0))
	r, w, q := s.Ra+(s.Rb-s.Ra)*h, s.Wa+(s.Wb-s.Wa)*h, s.qa+(s.qb-s.qa)*h
	da := max(-t, t-1, 0) * math.Sqrt(s.B2)
	least := hyp(ellipseLeast(u, v, r+w-q, r-q), da)
	// Inside the section and between its ends the distance is negative, which least does not tell.
	return least > 0 && least-q > lose+SculptMargin(lose)
}

// ellipseLeast is a distance (u, v) is at least from the ellipse of half-axes a and b, 0 inside it: that to the line which touches the ellipse square to the slope of |(u/a, v/b)| at the point. Near the ellipse it is the distance but for a term in its square, at a fraction of ellipseDist's cost. It is 0 too for an ellipse so thin that ellipseDist's own error is not known.
func ellipseLeast(u, v, a, b float64) float64 {
	if b <= 1e-12 || a > ellipseFlattest*b {
		return 0
	}
	x, y := u/a, v/b
	k := hyp(x, y)
	if k <= 1 {
		return 0
	}
	return max(k*(k-1)/hyp(x/a, y/b)-1e-6*a, 0)
}

// sectionHi is an upper bound of a lens or ellipse sub-segment's distance over the ball of radius r about (x, y, z), seg being the distance to its centre line: the section holds the disc of its smaller radius (the core holds the disc of its thickness, which the edge rounds out to the radius) all along the segment, and the capsule of its smaller edge, and each of their distances changes by at most 1 per metre.
func (s *tubeSeg) sectionHi(x, y, z, r, seg float64) float64 {
	hi := seg + r - min(s.qa, s.qb)
	if s.B2 <= 1e-12 {
		return seg + r - min(s.Ra, s.Rb)
	}
	pax, pay, paz := x-s.A[0], y-s.A[1], z-s.A[2]
	t := (pax*s.Ba[0] + pay*s.Ba[1] + paz*s.Ba[2]) / s.B2
	dx, dy, dz := pax-s.Ba[0]*t, pay-s.Ba[1]*t, paz-s.Ba[2]*t
	e1 := math.Sqrt(dx*dx+dy*dy+dz*dz) - min(s.Ra, s.Rb)
	e2 := max(-t, t-1) * math.Sqrt(s.B2)
	ox, oy := max(e1, 0), max(e2, 0)
	cyl := math.Sqrt(ox*ox+oy*oy) + min(max(e1, e2), 0)
	if s.mitreA || s.mitreB {
		// Past a mitre the section ends flat and does not hold the end of that capsule.
		hi = math.Inf(1)
	}
	// The two bounds are computed in another order than the distance, so a hair of slack keeps rounding from putting the distance above them.
	return min(hi, cyl+r) + 1e-12*(1+math.Abs(seg))
}

// hyp is |(x, y)| without math.Hypot's guard against overflow, which a sculpt's lengths never come near, as the hot loop of sampling a section.
func hyp(x, y float64) float64 { return math.Sqrt(x*x + y*y) }
