package scenesculpt

import (
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// SculptStrands turns a tube into Count strands filling the sheet its Guides span, for hair, fur and fringes. Each guide is a centre line from root to tip; strand i lies a fraction of the way across the guides, interpolated by a Catmull-Rom spline through them (around a loop when Closed), so a few guides drawn over a scalp make a whole head of hair. Clumps strands share a clump centre each, and Clump pulls them towards it by Clump·t along their length, so roots stay spread and tips meet in locks. Length scales each strand's length by a fraction drawn from its range, Flyaway[0] of the strands stray by up to Flyaway[1] metres towards their tips, and Jitter moves every strand by up to that many metres, growing from the root. Seed, with the document's seed, picks each strand's draws.
type SculptStrands struct {
	Guides  [][][3]float64 `yaml:"guides"`
	Count   int            `yaml:"count"`
	Closed  bool           `yaml:"closed"`
	Clumps  int            `yaml:"clumps"`
	Clump   *float64       `yaml:"clump"`
	Length  *[2]float64    `yaml:"length"`
	Flyaway [2]float64     `yaml:"flyaway"`
	Jitter  float64        `yaml:"jitter"`
	Seed    int64          `yaml:"seed"`
}

// Strand limits: the strands one tube makes, and its guides.
const (
	SculptStrandsMaxCount = SculptRepeatMaxCount
	SculptStrandsMaxGuide = 64
	sculptStrandsDefClump = 0.6
)

// strandRand is a strand's draw in [0, 1) for component c.
func strandRand(key [3]uint64, j, c int) float64 {
	return (sculptHash(key[0], key[1], key[2], uint64(j), uint64(c)) + 1) / 2
}

// expandStrands validates primitive i's strands and returns its strands, each a tube of its own with Segments control points spaced evenly along its length, its radius, width and twist read from the primitive's curves (or profile, as fractions of the strand's length) at their fraction of it. The strands keep the primitive's other keys; frame is the primitive's frame transform.
func expandStrands(x *expandContext, i int, p *SculptPrimitive, frame *RepeatXform) ([]expandedPrim, error) {
	st := p.Strands
	path := loaderr.Path("primitives", i)
	field := func(parts ...any) string { return SubPath(path, parts...) }
	sf := func(parts ...any) string { return SubPath(field("strands"), parts...) }
	if strings.ToLower(strings.TrimSpace(p.Shape)) != "tube" {
		return nil, SculptFieldErr(field("strands"), "only a tube makes strands, not a %s", p.Shape)
	}
	for _, k := range []struct {
		key string
		set bool
	}{
		{"points", p.Sets("points", len(p.Points) > 0)}, {"from", p.From != nil}, {"to", p.To != nil}, {"dir", p.Dir != nil}, {"length", p.Sets("length", p.Length != 0)},
		{"bend", p.Sets("bend", p.Bend != [3]float64{})}, {"repeat", p.Repeat != nil}, {"snap", p.Snap != nil}, {"rot", p.Rot != [3]float64{}}, {"closed", p.Closed},
	} {
		if k.set {
			return nil, SculptFieldErrFix(field(k.key), "drop "+k.key+": the guides place the strands", "a tube that makes strands takes its centre lines from its guides, so it has no %s", k.key)
		}
	}
	m := len(st.Guides)
	if m < 2 || m > SculptStrandsMaxGuide {
		return nil, SculptFieldErrFix(sf("guides"), "draw at least two guides, each a list of points from root to tip", "strands need 2 to %d guides, got %d", SculptStrandsMaxGuide, m)
	}
	if st.Count < 2 || st.Count > SculptStrandsMaxCount {
		return nil, SculptFieldErr(sf("count"), "must be between 2 and %d, got %d", SculptStrandsMaxCount, st.Count)
	}
	if st.Closed && m < 3 {
		return nil, SculptFieldErr(sf("closed"), "a loop of guides needs at least 3, got %d", m)
	}
	gen, err := newTubeGen(x, p, field, "strands", sculptTubeDefaultSegments)
	if err != nil {
		return nil, err
	}
	segs := gen.segs
	clump := sculptStrandsDefClump
	if st.Clump != nil {
		clump = *st.Clump
	}
	lmin, lmax := 1.0, 1.0
	if st.Length != nil {
		lmin, lmax = st.Length[0], st.Length[1]
	}
	for _, v := range []struct {
		Key string    `json:"-" yaml:"-" xml:"-"`
		Vs  []float64 `json:"-" yaml:"-" xml:"-"`
	}{{"clump", []float64{clump}}, {"length", []float64{lmin, lmax}}, {"flyaway", st.Flyaway[:]}, {"jitter", []float64{st.Jitter}}} {
		if err := CheckFinite(sf(v.Key), v.Vs...); err != nil {
			return nil, err
		}
	}
	switch {
	case clump < 0 || clump > 1:
		return nil, SculptFieldErr(sf("clump"), "must be between 0 and 1, got %v", clump)
	case st.Clumps < 0 || st.Clumps > st.Count:
		return nil, SculptFieldErr(sf("clumps"), "must be between 0 and the count, %d, got %d", st.Count, st.Clumps)
	case !(lmin > 0) || lmin > lmax || lmax > 1:
		return nil, SculptFieldErrFix(sf("length"), "give [min, max] fractions of each strand's length, 0 < min <= max <= 1", "got [%v, %v]", lmin, lmax)
	case st.Flyaway[0] < 0 || st.Flyaway[0] > 1 || st.Flyaway[1] < 0:
		return nil, SculptFieldErrFix(sf("flyaway"), "give [fraction of strands, metres], the fraction between 0 and 1", "got [%v, %v]", st.Flyaway[0], st.Flyaway[1])
	case st.Jitter < 0:
		return nil, SculptFieldErr(sf("jitter"), "must be non-negative, got %v", st.Jitter)
	}

	// Each guide resampled at dense points evenly along its length, so every strand is a blend of points at the same fraction of each guide.
	dense := 4 * segs
	guides := make([][][3]float64, m)
	for g, pts := range st.Guides {
		if len(pts) < 2 || len(pts) > SculptTubeMaxPoints {
			return nil, SculptFieldErr(sf("guides", g), "a guide needs 2 to %d points, got %d", SculptTubeMaxPoints, len(pts))
		}
		for k := range pts {
			if err := CheckFinite(sf("guides", g, k), pts[k][:]...); err != nil {
				return nil, err
			}
			if k > 0 && Dist3(pts[k], pts[k-1]) < sculptTubeMinGap {
				return nil, SculptFieldErr(sf("guides", g, k), "is within %g m of the point before it; drop the repeated point", sculptTubeMinGap)
			}
		}
		c := NewAlongCurve(pts, false)
		guides[g] = make([][3]float64, dense)
		for k := range dense {
			guides[g][k], _ = c.FrameAt(float64(k) / float64(dense-1))
		}
	}
	// across is the sheet at u in guide units, a uniform Catmull-Rom spline through the guides, sample k.
	across := func(u float64, k int) [3]float64 {
		span := m - 1
		if st.Closed {
			span = m
		}
		u = ClampF64(u, 0, float64(span))
		s := min(int(math.Floor(u)), span-1)
		t := u - float64(s)
		g := func(j int) [3]float64 {
			if st.Closed {
				return guides[((j%m)+m)%m][k]
			}
			switch {
			case j < 0:
				return scenecore3.Sub3(Scale3(guides[0][k], 2), guides[1][k])
			case j >= m:
				return scenecore3.Sub3(Scale3(guides[m-1][k], 2), guides[m-2][k])
			}
			return guides[j][k]
		}
		p0, p1, p2, p3 := g(s-1), g(s), g(s+1), g(s+2)
		t2, t3 := t*t, t*t*t
		var out [3]float64
		for c := range 3 {
			out[c] = 0.5 * (2*p1[c] + (p2[c]-p0[c])*t + (2*p0[c]-5*p1[c]+4*p2[c]-p3[c])*t2 + (3*p1[c]-p0[c]-3*p2[c]+p3[c])*t3)
		}
		return out
	}
	n := st.Count
	uOf := func(f float64) float64 {
		if st.Closed {
			return f * float64(m)
		}
		return f * float64(m-1)
	}
	strandU := func(j int) float64 {
		if st.Closed {
			return uOf(float64(j) / float64(n))
		}
		return uOf(float64(j) / float64(n-1))
	}
	sheet := func(u float64) [][3]float64 {
		out := make([][3]float64, dense)
		for k := range out {
			out[k] = across(u, k)
		}
		return out
	}
	clumpOf := func(j int) [][3]float64 {
		if st.Clumps == 0 || clump == 0 {
			return nil
		}
		f := float64(j) / float64(n-1)
		if st.Closed {
			f = float64(j) / float64(n)
		}
		c := min(int(f*float64(st.Clumps)), st.Clumps-1)
		return sheet(uOf((float64(c) + 0.5) / float64(st.Clumps)))
	}

	key := [3]uint64{uint64(x.doc.Seed), uint64(st.Seed), uint64(i)}
	out := make([]expandedPrim, 0, n)
	for j := range n {
		u := strandU(j)
		pts := sheet(u)
		if cen := clumpOf(j); cen != nil {
			for k := range pts {
				t := float64(k) / float64(dense-1)
				for c := range 3 {
					pts[k][c] += clump * t * (cen[k][c] - pts[k][c])
				}
			}
		}
		// A strand's own draws: a direction for its jitter, whether and where it flies away, and its length.
		dir := func(c0 int) [3]float64 {
			z := 2*strandRand(key, j, c0) - 1
			a := 2 * math.Pi * strandRand(key, j, c0+1)
			r := math.Sqrt(math.Max(0, 1-z*z))
			return [3]float64{r * math.Cos(a), r * math.Sin(a), z}
		}
		jd := Scale3(dir(0), st.Jitter*strandRand(key, j, 2))
		var fd [3]float64
		if strandRand(key, j, 3) < st.Flyaway[0] {
			fd = Scale3(dir(4), st.Flyaway[1]*(0.5+0.5*strandRand(key, j, 6)))
		}
		for k := range pts {
			t := float64(k) / float64(dense-1)
			for c := range 3 {
				pts[k][c] += jd[c]*t + fd[c]*t*t
			}
		}
		lf := lmin + (lmax-lmin)*strandRand(key, j, 7)
		for k := 1; k < len(pts); k++ {
			if Dist3(pts[k], pts[k-1]) < sculptTubeMinGap {
				return nil, SculptFieldErrFix(sf("guides"), "keep the guides apart and each one longer than a millimetre", "strand %d has no length where the guides meet", j)
			}
		}
		curve := NewAlongCurve(pts, false)
		cp := gen.tube(p, curve, lf)
		if p.Up == nil {
			// The ribbon lies across the sheet: its width runs from this strand towards its neighbours, so a head of strands overlaps like shingles instead of standing edge-on.
			ua, ub := u-0.25, u+0.25
			if st.Closed {
				ua, ub = math.Mod(ua+float64(m), float64(m)), math.Mod(ub, float64(m))
			}
			a, b := across(ua, 0), across(ub, 0)
			_, f0 := curve.FrameAt(0)
			t0 := [3]float64{f0[0][0], f0[1][0], f0[2][0]}
			up := scenecore3.Cross3(scenecore3.Sub3(b, a), t0)
			if Norm3(up) > 1e-9 {
				cp.Up = &up
			}
		}
		e := expandedPrim{P: cp, Path: path + "#" + strconv.Itoa(j), Src: i, J: j, Xf: frame, frame: frame}
		e.scalePoints()
		out = append(out, e)
	}
	return out, nil
}

// tubeGen makes the tubes strands and locks generate from one primitive: its radius, width and twist curves (or its profile's, as fractions of each tube's length), section and edge, and the control points each tube takes.
type tubeGen struct {
	radius, width, twist SculptCurve
	prof                 *SculptTubeProfile
	section              string
	edge                 *float64
	segs                 int
}

// newTubeGen validates the keys of tube p that the tubes it generates for what (strands or locks) take, with segs control points each unless p sets segments.
func newTubeGen(x *expandContext, p *SculptPrimitive, field func(parts ...any) string, what string, segs int) (*tubeGen, error) {
	if p.Sets("segments", p.Segments != 0) {
		if p.Segments < SculptTubeMinGenerated || p.Segments > SculptTubeMaxGenerated {
			return nil, SculptFieldErr(field("segments"), "must be between %d and %d, got %d", SculptTubeMinGenerated, SculptTubeMaxGenerated, p.Segments)
		}
		segs = p.Segments
	}
	g := &tubeGen{radius: p.radiusCurve(), width: p.Width, twist: p.Twist, segs: segs}
	for _, c := range []struct {
		key    string
		curve  SculptCurve
		nonNeg bool
	}{{"radius", g.radius, true}, {"width", g.width, true}, {"twist", g.twist, false}} {
		if err := checkCurve(field(c.key), c.curve, c.nonNeg); err != nil {
			return nil, err
		}
	}
	if name := strings.TrimSpace(p.Profile); name != "" {
		var ok bool
		if g.prof, ok = x.profiles[name]; !ok {
			return nil, SculptFieldErrFix(field("profile"), "use leaf, quill, horn or blade, or declare it under profiles", "unknown profile %q", p.Profile)
		}
	}
	if !g.radius.Set && (g.prof == nil || !g.prof.Radius.Set) {
		return nil, SculptFieldErrFix(field("radius"), "set radius, a number or [t, value] keys, or a profile that gives one", "%s need a radius", what)
	}
	g.section, g.edge = p.Section, p.Edge
	if g.prof != nil {
		if !p.Sets("section", p.Section != "") {
			g.section = g.prof.Section
		}
		if g.edge == nil {
			if sec, _ := tubeSection("", g.section); sec != tubeStadium {
				g.edge = g.prof.Edge
			}
		}
	}
	return g, nil
}

// tube is a copy of p that is the tube along the first lf of curve's length, its control points spaced evenly along it with the radius, width and twist of the curves at their fraction of it.
func (g *tubeGen) tube(p *SculptPrimitive, curve *alongCurve, lf float64) SculptPrimitive {
	total := curve.InternalLength() * lf
	rScale, wScale, twScale := 1.0, 1.0, 1.0
	rad, wid, tw := g.radius, g.width, g.twist
	if g.prof != nil {
		if !rad.Set {
			rad, rScale = g.prof.Radius, total
		}
		if !wid.Set {
			wid, wScale = g.prof.Width, total
		}
		if !tw.Set {
			tw, twScale = g.prof.Twist, 1
		}
	}
	curves := &tubeCurves{radius: newTubeCurve(rad, rScale), width: newTubeCurve(wid, wScale), twist: newTubeCurve(tw, twScale)}
	sp := make([]SculptTubePoint, g.segs)
	for k := range g.segs {
		t := float64(k) / float64(g.segs-1)
		sp[k] = SculptTubePoint{Radius: curves.radius.At(t), Width: curves.width.At(t), Twist: curves.twist.At(t)}
		sp[k].Pos, _ = curve.FrameAt(t * lf)
	}
	cp := *p
	cp.Strands, cp.Locks = nil, nil
	cp.Points, cp.generated, cp.curves = sp, true, curves
	cp.Section, cp.Edge = g.section, g.edge
	cp.Width, cp.Twist, cp.RadiusIn, cp.Radius, cp.Profile, cp.Segments = SculptCurve{}, SculptCurve{}, SculptCurve{}, 0, "", 0
	return cp
}
