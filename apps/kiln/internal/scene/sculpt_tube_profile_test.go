package scene

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

func vec3p(x, y, z float64) *[3]float64 { return &[3]float64{x, y, z} }

func f64p(v float64) *float64 { return &v }

// generatedPoints resolves a tube written with from against the built-in profiles and returns the points it generates, with its section and edge filled in.
func generatedPoints(t *testing.T, p SculptPrimitive) SculptPrimitive {
	t.Helper()
	profiles, err := compileSculptProfiles(&SculptDoc{})
	if err != nil {
		t.Fatal(err)
	}
	if err := resolveTubeParams("primitives[0]", &p, profiles); err != nil {
		t.Fatal(err)
	}
	return SculptPrimitive{Shape: "tube", Points: p.Points, Section: p.Section, Edge: p.Edge, Up: p.Up}
}

// compareSDF checks two fields agree to tol at 4,000 random points around want.
func compareSDF(t *testing.T, got, want *SculptField, tol float64) {
	t.Helper()
	rng := rand.New(rand.NewPCG(4, 4))
	for range 4000 {
		p := randomPoint(rng, want)
		if a, b := got.SDF(p[0], p[1], p[2]), want.SDF(p[0], p[1], p[2]); math.Abs(a-b) > tol {
			t.Fatalf("SDF at %v is %.15f, want %.15f", p, a, b)
		}
	}
}

// TestSculptTubeGeneratedMatchesPoints checks that the points a tube written with from, to or dir, bend and profile curves generates lie evenly along the bent curve from from to its bent tip with the curves' values, and that with constant curves it is exactly the tube written with those points, for every section. With keys it differs between the points, where it keeps the keys (TestSculptTubeProfileKeysKept).
func TestSculptTubeGeneratedMatchesPoints(t *testing.T) {
	cases := []SculptPrimitive{
		{Shape: "tube", From: vec3p(0, 0, 0), To: vec3p(0, 0.4, 0.1), Bend: [3]float64{0.1, 0.05, 0}, Segments: 9,
			RadiusIn: keyed([2]float64{0, 0.02}, [2]float64{0.4, 0.03}, [2]float64{1, 0.002}),
			Width:    keyed([2]float64{0, 0}, [2]float64{0.5, 0.05}, [2]float64{1, 0}),
			Twist:    SculptCurve{Num: 0.6, Set: true}, Section: "lens", Edge: f64p(0.3)},
		{Shape: "tube", From: vec3p(0.1, 0, 0), Dir: vec3p(1, 1, 0), Length: 0.5, Profile: "leaf", Up: vec3p(0, 0, 1)},
		{Shape: "tube", From: vec3p(0, 0.1, 0), Dir: vec3p(0, 0, 1), Length: 0.3, Bend: [3]float64{0, 0.12, 0.5}, Profile: "horn"},
		{Shape: "tube", From: vec3p(0, 0, 0), To: vec3p(0.3, 0, 0), Radius: 0.04, Width: SculptCurve{Num: 0.03, Set: true}, Section: "ellipse"},
		{Shape: "tube", From: vec3p(0, 0, 0), To: vec3p(0.3, 0, 0), Radius: 0.04, Width: SculptCurve{Num: 0.03, Set: true}},
	}
	for i, p := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			hand := generatedPoints(t, p)
			n := len(hand.Points)
			if want := max(p.Segments, 8); n != want {
				t.Fatalf("%d points, want %d", n, want)
			}
			if hand.Points[0].Pos != *p.From {
				t.Errorf("first point %v, want from %v", hand.Points[0].Pos, *p.From)
			}
			var gaps []float64
			for j := 1; j < n; j++ {
				gaps = append(gaps, dist3(hand.Points[j].Pos, hand.Points[j-1].Pos))
			}
			for _, g := range gaps {
				if math.Abs(g-gaps[0]) > 0.01*gaps[0] {
					t.Errorf("points %v apart, want even spacing", gaps)
					break
				}
			}
			if p.Profile != "" || p.RadiusIn.Keys != nil || p.Width.Keys != nil || p.Twist.Keys != nil {
				return
			}
			f := compileOne(t, 48, p)
			g := compileOne(t, 48, hand)
			compareSDF(t, f, g, 1e-12)
		})
	}
	// The tip is to moved by the part of bend across the line, and the profile's values are fractions of the length.
	p := cases[0]
	hand := generatedPoints(t, p)
	tip := hand.Points[len(hand.Points)-1]
	if want := [3]float64{0.1, 0.4, 0.1}; dist3(tip.Pos, want) > 1e-12 {
		// bend (0.1, 0.05, 0) less its part along (0, 0.4, 0.1).
		d := unit3([3]float64{0, 0.4, 0.1})
		b := sub3([3]float64{0.1, 0.05, 0}, scale3(d, dot3([3]float64{0.1, 0.05, 0}, d)))
		if want = [3]float64{b[0], 0.4 + b[1], 0.1 + b[2]}; dist3(tip.Pos, want) > 1e-12 {
			t.Errorf("tip at %v, want %v", tip.Pos, want)
		}
	}
	if tip.Radius != 0.002 || hand.Points[0].Radius != 0.02 || tip.Twist != 0.6 {
		t.Errorf("end radii %v and %v and twist %v, want 0.02, 0.002 and 0.6", hand.Points[0].Radius, tip.Radius, tip.Twist)
	}
}

// TestSculptTubeGeneratedFromYAML checks the file syntax: a radius as keys or a number, a width and twist, a profile, and that a sphere still reads its radius.
func TestSculptTubeGeneratedFromYAML(t *testing.T) {
	src := `version: 1
resolution: 32
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.1
  - {shape: tube, from: [0, 0, 0], to: [0, 0.3, 0], radius: [[0, 0.02], [1, 0.004]], width: 0.01, twist: [[0, 0], [1, 0.5]], section: lens}
  - {shape: tube, from: [0, 0, 0], dir: [1, 0, 0], length: 0.2, profile: quill, radius: 0.005}
`
	f := compileSnapSrc(t, src, 0)
	if f.prims[0].r1 != 0.1 {
		t.Errorf("sphere radius %v, want 0.1", f.prims[0].r1)
	}
	if tb := f.prims[1].tube; tb.section != tubeLens || tb.edge != sculptDefaultEdge || tb.tips != [2]float64{0.02, 0.004} {
		t.Errorf("tube 1: section %d, edge %v, tips %v", tb.section, tb.edge, tb.tips)
	}
	if tb := f.prims[2].tube; tb.section != tubeLens || tb.edge != 0.2 || tb.rmax != 0.005 {
		t.Errorf("tube 2: section %d, edge %v, rmax %v; want the quill's lens with its own radius", tb.section, tb.edge, tb.rmax)
	}
}

// TestSculptTubeStadiumUnchanged checks that section: stadium is the tube as before, bit for bit, and that a generated tube with constant radius and width is a point tube with them at every point.
func TestSculptTubeStadiumUnchanged(t *testing.T) {
	pts := []SculptTubePoint{{Pos: [3]float64{0, 0, 0}, Radius: 0.03}, {Pos: [3]float64{0.1, 0.2, 0}, Radius: 0.02, Width: 0.04, Twist: 0.3}, {Pos: [3]float64{0, 0.4, 0.1}, Radius: 0.01}}
	a := compileOne(t, 40, SculptPrimitive{Shape: "tube", Points: pts})
	b := compileOne(t, 40, SculptPrimitive{Shape: "tube", Points: pts, Section: "stadium"})
	compareSDF(t, a, b, 0)
	gen := generatedPoints(t, SculptPrimitive{Shape: "tube", From: vec3p(0, 0, 0), To: vec3p(0, 0.5, 0), Radius: 0.03, Width: SculptCurve{Num: 0.02, Set: true}})
	for j, q := range gen.Points {
		if q.Radius != 0.03 || q.Width != 0.02 || q.Twist != 0 {
			t.Fatalf("point %d: radius %v, width %v, twist %v", j, q.Radius, q.Width, q.Twist)
		}
	}
}

// roundedLens2D is the brute-force distance from (u, v) to the lens of half-width W, centre half-thickness T and rim half-thickness q: the sharp lens of half-width W - q and half-thickness T - q, whose outline is sampled finely on its two arcs, grown by q.
func roundedLens2D(u, v, W, T, q float64) float64 {
	a, b := W-q, T-q
	R := (a*a/b + b) / 2
	d := R - b
	half := math.Asin(a / R)
	best := math.Inf(1)
	const n = 20000
	for k := 0; k <= n; k++ {
		th := -half + 2*half*float64(k)/n
		for _, s := range []float64{1, -1} {
			// The upper arc is the disc centred at (0, -d), the lower the one at (0, d).
			bu, bv := R*math.Sin(th), s*(R*math.Cos(th)-d)
			best = math.Min(best, math.Hypot(u-bu, v-bv))
		}
	}
	inside := math.Hypot(u, v+d) <= R && math.Hypot(u, v-d) <= R
	if inside {
		return -best - q
	}
	return best - q
}

// TestSculptTubeLensExact checks a straight lens ribbon's distance across its middle against the brute-force distance to the rounded lens, its half-width radius + width and centre half-thickness radius, and that a lens and an ellipse change by at most 1 per metre everywhere around them.
func TestSculptTubeLensExact(t *testing.T) {
	const r, w, e = 0.02, 0.06, 0.25
	f := compileOne(t, 48, SculptPrimitive{Shape: "tube", Up: vec3p(0, 1, 0), Section: "lens", Edge: f64p(e),
		Points: []SculptTubePoint{{Pos: [3]float64{0, 0, -0.2}, Radius: r, Width: w}, {Pos: [3]float64{0, 0, 0.2}, Radius: r, Width: w}}})
	if d := f.SDF(r+w, 0, 0); math.Abs(d) > 1e-12 {
		t.Errorf("distance %v at the rim's tip, want 0", d)
	}
	if d := f.SDF(0, r, 0); math.Abs(d) > 1e-12 {
		t.Errorf("distance %v at the centre's face, want 0", d)
	}
	rng := rand.New(rand.NewPCG(8, 1))
	for range 400 {
		u, v := rng.Float64()*0.15-0.075, rng.Float64()*0.08-0.04
		// The side vector is +X or -X: the lens is symmetric, so either gives the same distance.
		got := f.SDF(u, v, rng.Float64()*0.2-0.1)
		want := roundedLens2D(math.Abs(u), math.Abs(v), r+w, r, e*r)
		if math.Abs(got-want) > 2e-5 {
			t.Fatalf("distance at (%v, %v) is %v, brute force %v", u, v, got, want)
		}
	}
	// steepest is the most the field changes per metre at 4,000 random points around it, by forward differences.
	steepest := func(g *SculptField) float64 {
		const hstep = 1e-6
		worst := 0.0
		prng := rand.New(rand.NewPCG(8, 2))
		for range 4000 {
			q := randomPoint(prng, g)
			d0 := g.SDF(q[0], q[1], q[2])
			gx := (g.SDF(q[0]+hstep, q[1], q[2]) - d0) / hstep
			gy := (g.SDF(q[0], q[1]+hstep, q[2]) - d0) / hstep
			gz := (g.SDF(q[0], q[1], q[2]+hstep) - d0) / hstep
			worst = math.Max(worst, math.Sqrt(gx*gx+gy*gy+gz*gz))
		}
		return worst
	}
	leaf := SculptPrimitive{Shape: "tube", From: vec3p(0, 0, 0), Dir: vec3p(0, 1, 0), Length: 0.4, Bend: [3]float64{0.15, 0, 0}, Profile: "leaf", Section: "stadium"}
	// A tube whose width changes along each straight piece tilts its gradient by that slope, a stadium as much as any section.
	stadium := steepest(compileOne(t, 48, leaf))
	for _, sec := range []string{"lens", "ellipse"} {
		straight := SculptPrimitive{Shape: "tube", Up: vec3p(0, 1, 0), Section: sec, Points: []SculptTubePoint{{Pos: [3]float64{0, 0, -0.2}, Radius: r, Width: w}, {Pos: [3]float64{0, 0, 0.2}, Radius: r, Width: w}}}
		if g := steepest(compileOne(t, 48, straight)); g > 1+1e-3 {
			t.Errorf("straight %s: the distance changes by %v per metre, want at most 1", sec, g)
		}
		tapered := leaf
		tapered.Section = sec
		if g := steepest(compileOne(t, 48, tapered)); g > stadium+0.05 {
			t.Errorf("%s leaf: the distance changes by %v per metre, the stadium leaf's by %v", sec, g, stadium)
		}
	}
}

// TestSculptTubeLensRim checks in the extracted mesh that a lens ribbon thins to a rim about edge times its radius thick, where a stadium ribbon keeps its whole thickness.
func TestSculptTubeLensRim(t *testing.T) {
	const r, w, e = 0.03, 0.12, 0.3
	thickAt := func(sec string, x float64) float64 {
		p := SculptPrimitive{Shape: "tube", Up: vec3p(0, 1, 0), Section: sec,
			Points: []SculptTubePoint{{Pos: [3]float64{0, 0, -0.3}, Radius: r, Width: w}, {Pos: [3]float64{0, 0, 0.3}, Radius: r, Width: w}}}
		if sec == "lens" {
			p.Edge = f64p(e)
		}
		m, _, err := compileOne(t, 256, p).Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		top := 0.0
		for _, q := range m.Positions {
			if math.Abs(math.Abs(float64(q.X))-x) < 0.002 && math.Abs(float64(q.Z)) < 0.1 {
				top = math.Max(top, math.Abs(float64(q.Y)))
			}
		}
		return top
	}
	rimX := r + w - e*r
	lens := thickAt("lens", rimX)
	t.Logf("half-thickness at x = %.3f: lens %.4f, edge·radius %.4f", rimX, lens, e*r)
	if math.Abs(lens-e*r) > 0.35*e*r {
		t.Errorf("lens rim half-thickness %v, want about %v", lens, e*r)
	}
	// Where the stadium's rounded edge begins it is still its whole thickness; the lens has thinned to well under it.
	lensW, stadium := thickAt("lens", w), thickAt("stadium", w)
	t.Logf("half-thickness at x = %.3f: lens %.4f, stadium %.4f", w, lensW, stadium)
	if stadium < 0.95*r || lensW > 0.6*stadium {
		t.Errorf("half-thickness at the width: stadium %v (want about its radius %v), lens %v (want well under it)", stadium, r, lensW)
	}
	if centre := thickAt("lens", 0); math.Abs(centre-r) > 0.002 {
		t.Errorf("lens centre half-thickness %v, want its radius %v", centre, r)
	}
}

// TestSculptTubeProfiles checks that a tube's own keys win over its profile's, that the profile's radius and width scale with the tube's length, and that a declared profile replaces the built-in of its name.
func TestSculptTubeProfiles(t *testing.T) {
	src := `version: 1
resolution: 24
profiles:
  - {name: fin, radius: 0.05, width: [[0, 0], [1, 0.2]], twist: 0.4, section: ellipse, edge: 0.5}
  - {name: leaf, radius: 0.01}
primitives:
  - {shape: tube, from: [0, 0, 0], to: [0, 2, 0], profile: fin, width: 0.03, segments: 4}
  - {shape: tube, from: [0, 0, 0], to: [0, 0.5, 0], profile: leaf, segments: 4}
  - {shape: tube, from: [0, 0, 0], to: [0, 0.5, 0], profile: fin, section: lens, segments: 4}
`
	doc, ds := ParseSculpt("p.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	profiles, err := compileSculptProfiles(doc)
	if err != nil {
		t.Fatal(err)
	}
	gen := func(i int) SculptPrimitive {
		p := doc.Primitives[i]
		if err := resolveTubeParams("primitives", &p, profiles); err != nil {
			t.Fatal(err)
		}
		return p
	}
	fin := gen(0)
	last := fin.Points[len(fin.Points)-1]
	if fin.Points[0].Radius != 0.1 || last.Width != 0.03 || last.Twist != 0.4 || fin.Section != "ellipse" || *fin.Edge != 0.5 {
		t.Errorf("fin: radius %v (want 0.05 × 2 m), width %v (own 0.03), twist %v, section %q, edge %v", fin.Points[0].Radius, last.Width, last.Twist, fin.Section, *fin.Edge)
	}
	leaf := gen(1)
	if leaf.Points[2].Radius != 0.005 || leaf.Points[2].Width != 0 || leaf.Section != "" {
		t.Errorf("declared leaf: radius %v, width %v, section %q, want 0.01 × 0.5 m, no width and no section", leaf.Points[2].Radius, leaf.Points[2].Width, leaf.Section)
	}
	lens := gen(2)
	if lens.Section != "lens" || *lens.Edge != 0.5 {
		t.Errorf("own section %q and edge %v, want lens and the profile's 0.5", lens.Section, *lens.Edge)
	}
	// The built-in leaf, when nothing replaces it.
	b := generatedPoints(t, SculptPrimitive{Shape: "tube", From: vec3p(0, 0, 0), To: vec3p(0, 0.5, 0), Profile: "leaf", Segments: 3})
	if b.Points[2].Radius != 0.002*0.5 || b.Section != "lens" || *b.Edge != 0.15 {
		t.Errorf("built-in leaf: tip radius %v, section %q, edge %v", b.Points[2].Radius, b.Section, *b.Edge)
	}
	if _, err := CompileSculpt(doc, 0); err != nil {
		t.Fatal(err)
	}
}

// TestSculptTubeGeneratedRepeatAndSnap checks that a generated tube repeats, scaling its curves, and snaps exactly as the tube of its points does; its curves are constant, so the two agree between the points too.
func TestSculptTubeGeneratedRepeatAndSnap(t *testing.T) {
	body := SculptPrimitive{Shape: "ellipsoid", Pos: [3]float64{0, 0.3, 0}, Radii: [3]float64{0.2, 0.15, 0.3}}
	gen := SculptPrimitive{Shape: "tube", From: vec3p(0.15, 0.35, 0.2), Dir: vec3p(1, 0.2, -0.3), Length: 0.35, Bend: [3]float64{0, -0.08, 0},
		Radius: 0.012, Width: SculptCurve{Num: 0.03, Set: true}, Section: "lens",
		Repeat: &SculptRepeat{Count: 3, Offset: SculptRepeatVec{Vec: [3]float64{0, -0.04, -0.12}, Set: true}, Rot: SculptRepeatVec{Vec: [3]float64{0, 0.3, 0}, Set: true}, Scale: SculptCurve{Num: 0.8, Set: true}}}
	hand := generatedPoints(t, gen)
	hand.Repeat = gen.Repeat
	compareSculpts(t, compileOne(t, 64, body, gen), compileOne(t, 64, body, hand))

	snap := &SculptSnap{Gap: 0.004}
	gen.Repeat, hand.Repeat = nil, nil
	gen.Snap, hand.Snap = snap, snap
	compareSculpts(t, compileOne(t, 64, body, gen), compileOne(t, 64, body, hand))
}

// randomSectionDoc is a random sculpt of a body and lens and ellipse tubes, some written with from, some with points.
func randomSectionDoc(rng *rand.Rand, res int) SculptDoc {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	doc := SculptDoc{Version: SculptVersion, Resolution: res, Smoothness: []float64{0, 0.01, 0.05}[rng.IntN(3)]}
	if rng.IntN(2) == 0 {
		doc.Mirror = "x"
	}
	doc.Primitives = append(doc.Primitives, SculptPrimitive{Shape: "sphere", Pos: [3]float64{u(-0.3, 0.3), u(-0.3, 0.3), u(-0.3, 0.3)}, Radius: u(0.05, 0.3)})
	for i := range 1 + rng.IntN(4) {
		var p SculptPrimitive
		if rng.IntN(2) == 0 {
			p = randomTube(rng, SculptPrimitive{Shape: "tube"})
		} else {
			p = SculptPrimitive{Shape: "tube", From: &[3]float64{u(-0.6, 0.6), u(-0.6, 0.6), u(-0.6, 0.6)}, Dir: &[3]float64{u(-1, 1), u(-1, 1), u(-1, 1)},
				Length: u(0.1, 1), Bend: [3]float64{u(-0.3, 0.3), u(-0.3, 0.3), u(-0.3, 0.3)}, Segments: 3 + rng.IntN(10),
				Profile: []string{"leaf", "quill", "horn", "blade"}[rng.IntN(4)]}
		}
		p.Section = []string{"lens", "ellipse"}[rng.IntN(2)]
		if rng.IntN(2) == 0 {
			p.Edge = f64p(u(0, 1))
		}
		if i > 0 && rng.IntN(3) == 0 {
			p.Op = "subtract"
		}
		doc.Primitives = append(doc.Primitives, p)
	}
	return doc
}

// TestSculptTubeSectionBounds checks the interval bounds and brick culling with lens and ellipse tubes: every tube's distance lies within its bound over random balls, the kept primitives give exactly the whole field, and the sparse extraction equals the dense one.
func TestSculptTubeSectionBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 7))
	meshes := 0
	for n := range 30 {
		doc := randomSectionDoc(rng, 12+rng.IntN(20))
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		for range 20 {
			c := [3]float64{rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5}
			r := []float64{0.002, 0.02, 0.1, 0.5}[rng.IntN(4)]
			keep := &sculptKeep{}
			lo, hi := f.bound(c[0], c[1], c[2], r, keep)
			for range 20 {
				d := [3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}
				s := r * math.Cbrt(rng.Float64()) / norm3(d)
				x, y, z := c[0]+d[0]*s, c[1]+d[1]*s, c[2]+d[2]*s
				for i := range f.prims {
					plo, phi := primInterval(&f.prims[i], c[0], c[1], c[2], r)
					if v := evalPrim(&f.prims[i], x, y, z); v < plo || v > phi {
						t.Fatalf("sculpt %d primitive %d: distance %v outside its bound [%v, %v]", n, i, v, plo, phi)
					}
				}
				whole := f.SDF(x, y, z)
				if whole < lo || whole > hi {
					t.Fatalf("sculpt %d: field %v outside its bound [%v, %v]", n, whole, lo, hi)
				}
				if got := f.sdfOf(keep, x, y, z); got != whole {
					t.Fatalf("sculpt %d: the kept primitives give %v, the whole fold %v", n, got, whole)
				}
			}
		}
		want, wantBox, _, wantErr := densePolygonize(f)
		got, gotBox, gotErr := f.Polygonize()
		if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("sculpt %d: error %v, the dense sweep %v", n, gotErr, wantErr)
		}
		if !reflect.DeepEqual(got, want) || gotBox != wantBox {
			t.Fatalf("sculpt %d: the sparse mesh differs from the dense sweep's", n)
		}
		if wantErr == nil {
			meshes++
		}
	}
	if meshes < 15 {
		t.Fatalf("only %d sculpts gave a mesh", meshes)
	}
}

// TestSculptTubeLensRimInfo checks that a lens whose rim is thinner than two voxels gets a sculpt-thin-feature info, and a stadium of the same size none.
func TestSculptTubeLensRimInfo(t *testing.T) {
	src := `version: 1
resolution: 48
primitives:
  - {shape: tube, closed: true, section: %s, points: [{pos: [0, 0, 0], radius: 0.05, width: 0.1}, {pos: [1, 0, 0], radius: 0.05, width: 0.1}, {pos: [0.5, 0, 0.8], radius: 0.05, width: 0.1}]}
`
	for _, sec := range []string{"lens", "stadium"} {
		data := []byte(fmt.Sprintf(src, sec))
		doc, ds := ParseSculpt("r.sculpt.yaml", data)
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		ds = SculptThinDiagnostics("r.sculpt.yaml", data, f)
		if sec == "stadium" {
			if len(ds) != 0 {
				t.Errorf("stadium: %v, want no diagnostic", ds)
			}
			continue
		}
		if len(ds) != 1 || ds[0].Severity != diag.Info || ds[0].Code != diag.CodeSculptThinFeature || !strings.Contains(ds[0].Message, "lens rim") {
			t.Fatalf("lens: %v, want one sculpt-thin-feature info about its rim", ds)
		}
	}
}

// TestSculptTubeGeneratedErrors checks that every misuse of the generated tube's keys is an error on its field.
func TestSculptTubeGeneratedErrors(t *testing.T) {
	cases := []struct {
		prim, field, msg string
	}{
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, points: [{pos: [0, 0, 0], radius: 0.1}, {pos: [0, 1, 0], radius: 0.1}]}`, "primitives[1].points", "not both"},
		{`{shape: tube, from: [0, 0, 0], dir: [0, 1, 0], radius: 0.1}`, "primitives[1].dir", "needs a length"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], dir: [0, 1, 0], length: 1, radius: 0.1}`, "primitives[1].dir", "not both"},
		{`{shape: tube, from: [0, 0, 0], radius: 0.1}`, "primitives[1].from", "needs where it goes"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: [[0, 0.1], [1.5, 0]]}`, "primitives[1].radius[1]", "between 0 and 1"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: [[0.5, 0.1], [0.5, 0]]}`, "primitives[1].radius[1]", "does not come after"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: -0.1}`, "primitives[1].radius", "non-negative"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, width: [[0, 0.1], [1, -0.1]]}`, "primitives[1].width[1]", "non-negative"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], profile: feather}`, "primitives[1].profile", "unknown profile"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, section: diamond}`, "primitives[1].section", "unknown section"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, section: lens, edge: 1.5}`, "primitives[1].edge", "between 0 and 1"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, edge: 0.5}`, "primitives[1].edge", "no edge"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, segments: 2}`, "primitives[1].segments", "between 3 and 64"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0]}`, "primitives[1].radius", "needs a radius"},
		{`{shape: tube, width: 0.1, points: [{pos: [0, 0, 0], radius: 0.1}, {pos: [0, 1, 0], radius: 0.1}]}`, "primitives[1].width", "from each point"},
		{`{shape: tube, to: [0, 1, 0], points: [{pos: [0, 0, 0], radius: 0.1}, {pos: [0, 1, 0], radius: 0.1}]}`, "primitives[1].to", "has none"},
		{`{shape: sphere, pos: [0, 0, 0], radius: [[0, 0.1], [1, 0.2]]}`, "primitives[1].radius", "[t, value] keys"},
		{`{shape: capsule, a: [0, 0, 0], b: [0, 1, 0], radius: 0.1, from: [0, 0, 0]}`, "primitives[1].from", "only a tube"},
		{`{shape: sphere, pos: [0, 0, 0], radius: 0.1, section: lens}`, "primitives[1].section", "only a tube"},
	}
	for _, c := range cases {
		data := []byte("version: 1\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n  - " + c.prim + "\n")
		doc, ds := ParseSculpt("e.sculpt.yaml", data)
		if len(ds) > 0 {
			t.Fatalf("%s: %v", c.prim, ds)
		}
		_, err := CompileSculpt(doc, 0)
		if err == nil {
			t.Fatalf("%s: no error", c.prim)
		}
		d := SculptDiagnostic("e.sculpt.yaml", data, err)
		if d.Field != c.field || !strings.Contains(d.Message, c.msg) {
			t.Errorf("%s: %s: %s, want %s and %q", c.prim, d.Field, d.Message, c.field, c.msg)
		}
	}
	for _, src := range []string{
		"version: 1\nprofiles:\n  - {name: a, radius: 0.1}\n  - {name: a, radius: 0.2}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n",
		"version: 1\nprofiles:\n  - {name: a, radius: 0.1, section: blob}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n",
	} {
		doc, ds := ParseSculpt("e.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		if _, err := CompileSculpt(doc, 0); err == nil || !strings.Contains(err.Error(), "profiles[1]") && !strings.Contains(err.Error(), "profiles[0].section") {
			t.Errorf("%q: error %v, want one on the profile", src, err)
		}
	}
	// A radius of another shape is a schema error on its line.
	_, ds := ParseSculpt("e.sculpt.yaml", []byte("version: 1\nprimitives:\n  - shape: tube\n    radius: {a: 1}\n"))
	if len(ds) != 1 || ds[0].Code != diag.CodeSchema || ds[0].Line != 4 {
		t.Errorf("radius mapping: %v, want one schema error on line 4", ds)
	}
}

// TestSculptTubeEllipseDist checks the ellipse section's core distance against the distance to 40,000 points on the ellipse, for round to very flat ellipses, inside and out.
func TestSculptTubeEllipseDist(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 9))
	for range 60 {
		b := 0.001 + 0.05*rng.Float64()
		a := b * (1 + 20*rng.Float64()*rng.Float64())
		for range 20 {
			u, v := 3*a*rng.Float64(), 3*b*rng.Float64()+0.5*a*rng.Float64()*rng.Float64()
			best := math.Inf(1)
			const n = 40000
			for k := 0; k <= n; k++ {
				th := math.Pi / 2 * float64(k) / n
				best = math.Min(best, math.Hypot(u-a*math.Cos(th), v-b*math.Sin(th)))
			}
			if sq(u/a)+sq(v/b) < 1 {
				best = -best
			}
			if got := sectionCore(tubeEllipse, u, v, a, b); math.Abs(got-best) > 2e-7*a+1e-8 {
				t.Fatalf("ellipse %v × %v at (%v, %v): %v, brute force %v", a, b, u, v, got, best)
			}
		}
	}
}

// TestSculptTubeBuiltinProfilesDocumented checks that the guide lists the built-in profiles exactly as kiln defines them.
func TestSculptTubeBuiltinProfilesDocumented(t *testing.T) {
	doc, ds := ParseSculpt("p.sculpt.yaml", []byte("version: 1\n"+docsSculptBlock(t, "builtin-profiles.yaml")))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	if !reflect.DeepEqual(doc.Profiles, sculptBuiltinProfiles) {
		t.Errorf("the guide lists %+v, kiln defines %+v", doc.Profiles, sculptBuiltinProfiles)
	}
}

// TestSculptTubeSectionInPlaneBend checks that a ribbon bent within the plane of its width keeps the same distance all along the bend, for every section: the straight sub-segments of a lens or ellipse end flat, so without the wedge each one fills where it turns into the next, a crack opens at every joint on the outside of the bend, wider the farther from the centre line, which serrates the rim of a sideways-curved leaf, feather or blade.
func TestSculptTubeSectionInPlaneBend(t *testing.T) {
	const r, w, R = 0.02, 0.1, 0.3
	var pts []SculptTubePoint
	for j := range 9 {
		a := float64(j) / 8 * math.Pi / 2
		pts = append(pts, SculptTubePoint{Pos: [3]float64{R * math.Cos(a), 0, R * math.Sin(a)}, Radius: r, Width: w})
	}
	for _, sec := range []string{"stadium", "lens", "ellipse"} {
		f := compileOne(t, 48, SculptPrimitive{Shape: "tube", Up: vec3p(0, 1, 0), Section: sec, Points: pts})
		depths := []float64{0.002, 0.03}
		if sec == "stadium" {
			// A stadium's round cones meet without a crack, but deeper than its radius inside they give a little less than the full depth.
			depths = depths[:1]
		}
		// The same section on a straight ribbon along Z, whose side is X, gives the distance across it.
		straight := compileOne(t, 48, SculptPrimitive{Shape: "tube", Up: vec3p(0, 1, 0), Section: sec, Points: []SculptTubePoint{{Pos: [3]float64{0, 0, -0.3}, Radius: r, Width: w}, {Pos: [3]float64{0, 0, 0.3}, Radius: r, Width: w}}})
		for _, delta := range depths {
			want := straight.SDF(r+w-delta, 0, 0)
			for _, side := range []float64{1, -1} {
				lo, hi := math.Inf(1), math.Inf(-1)
				for k := range 401 {
					a := (10 + 70*float64(k)/400) * math.Pi / 180
					rho := R + side*(r+w-delta)
					d := f.SDF(rho*math.Cos(a), 0, rho*math.Sin(a))
					lo, hi = math.Min(lo, d), math.Max(hi, d)
				}
				if lo < want-3e-4 || hi > want+3e-4 {
					t.Errorf("%s, %g m inside the %s rim: the distance ranges over [%.5f, %.5f] along the bend, want %.5f all along", sec, delta, map[float64]string{1: "outer", -1: "inner"}[side], lo, hi, want)
				}
			}
		}
	}
}

// TestSculptTubeProfileKeysKept checks that a generated tube keeps every key of its curves wherever it falls between the points it generates: the leaf's widest point at t = 0.35 at its full width and in its place, at any segments, and a narrow neck a single key wide.
func TestSculptTubeProfileKeysKept(t *testing.T) {
	const L = 0.5
	for _, n := range []int{3, 5, 8} {
		f := compileOne(t, 48, SculptPrimitive{Shape: "tube", From: vec3p(0, 0, 0), To: vec3p(0, L, 0), Profile: "leaf", Segments: n})
		tb := f.prims[0].tube
		widest, at := 0.0, 0.0
		for _, s := range tb.segs {
			if s.wa > widest {
				widest, at = s.wa, s.a[1]
			}
		}
		if math.Abs(widest-0.2*L) > 1e-12 || math.Abs(at-0.35*L) > 1e-9 {
			t.Errorf("segments %d: widest %v at y %v, want %v at %v", n, widest, at, 0.2*L, 0.35*L)
		}
		if math.Abs(tb.rmax-0.02*L) > 1e-12 {
			t.Errorf("segments %d: largest radius %v, want %v", n, tb.rmax, 0.02*L)
		}
	}
	f := compileOne(t, 48, SculptPrimitive{Shape: "tube", From: vec3p(0, 0, 0), To: vec3p(0, 0.4, 0), Bend: [3]float64{0.1, 0, 0},
		RadiusIn: keyed([2]float64{0, 0.03}, [2]float64{0.05, 0.004}, [2]float64{0.1, 0.03}, [2]float64{1, 0.03})})
	thinnest := math.Inf(1)
	for _, s := range f.prims[0].tube.segs {
		thinnest = math.Min(thinnest, math.Min(s.ra, s.rb))
	}
	if math.Abs(thinnest-0.004) > 1e-12 {
		t.Errorf("neck radius %v, want the key's 0.004", thinnest)
	}
}
