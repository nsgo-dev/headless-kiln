package scene

import (
	"bytes"
	"math"
	"testing"
)

// testHairGuides draws straight guides on the default head, each leaving the crown region outward along its surface normal and leaning back.
func testHairGuides() []CurveMeshSpec {
	scalp := newDefaultScalp()
	dirs := [][3]float64{{0, 1, 0.2}, {0.5, 0.8, 0}, {-0.5, 0.8, 0}, {0, 0.8, -0.5}, {0.3, 0.6, 0.4}}
	guides := make([]CurveMeshSpec, len(dirs))
	for i, d := range dirs {
		root, n := scalp.surfacePoint(hcNormalize(d))
		tip := hcAddScaled(hcAddScaled(root, n, 0.15), [3]float64{0, 0, -1}, 0.03)
		guides[i] = CurveMeshSpec{Spline: CurveSplinePolyline, Points: []CurveControlPoint{{Pos: root}, {Pos: tip}}}
	}
	return guides
}

func growTestStrands(t *testing.T, spec HairGuideSpec) ([]hairGuideStrand, hairGuideSet, *scalpSurface) {
	t.Helper()
	if spec.Guides == nil {
		spec.Guides = testHairGuides()
	}
	norm, err := normalizeHairGuideSpec(spec)
	if err != nil {
		t.Fatal(err)
	}
	scalp := newDefaultScalp()
	if norm.ChildRadius == 0 {
		norm.ChildRadius = 0.25 * scalp.meanR
	}
	guides, err := prepareHairGuides(norm.Guides, norm.Segments, scalp)
	if err != nil {
		t.Fatal(err)
	}
	return growHairGuideStrands(norm, guides, scalp), guides, scalp
}

func ellipsoidLevel(s *scalpSurface, p [3]float64) float64 {
	return hcLen([3]float64{(p[0] - s.center[0]) / s.radii[0], (p[1] - s.center[1]) / s.radii[1], (p[2] - s.center[2]) / s.radii[2]})
}

func TestHairGuideChildrenLieBetweenGuides(t *testing.T) {
	strands, guides, scalp := growTestStrands(t, HairGuideSpec{Children: 64, Seed: 3})
	if len(strands) != 64 {
		t.Fatalf("got %d children, want 64", len(strands))
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, g := range guides.points {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], g[0][a]), max(hi[a], g[0][a])
		}
	}
	segs := len(guides.points[0]) - 1
	for i, s := range strands {
		root, tip := s.spine[0], s.spine[segs]
		if d := math.Abs(ellipsoidLevel(scalp, root) - 1); d > 1e-9 {
			t.Fatalf("child %d root is %g off the head surface", i, d)
		}
		for a := range 3 {
			if root[a] < lo[a]-0.01 || root[a] > hi[a]+0.01 {
				t.Fatalf("child %d root %v lies outside the guide roots' bounds %v..%v", i, root, lo, hi)
			}
		}
		sum := 0.0
		var want [3]float64
		for _, w := range s.weights {
			if w.weight <= 0 {
				t.Fatalf("child %d has non-positive weight %+v", i, w)
			}
			sum += w.weight
			want = hcAddScaled(want, sub3(guides.points[w.guide][segs], guides.points[w.guide][0]), w.weight)
		}
		if math.Abs(sum-1) > 1e-12 || len(s.weights) < 2 {
			t.Fatalf("child %d weights %+v do not blend several guides", i, s.weights)
		}
		if d := hcLen(sub3(sub3(tip, root), want)); d > 1e-9 {
			t.Fatalf("child %d tip offset is %g from the weighted guide blend", i, d)
		}
	}
}

func TestHairGuideClumpPullsTipsToGuide(t *testing.T) {
	loose, guides, _ := growTestStrands(t, HairGuideSpec{Children: 40, Seed: 9})
	clumped, _, _ := growTestStrands(t, HairGuideSpec{Children: 40, Seed: 9, Clump: 0.7})
	full, _, _ := growTestStrands(t, HairGuideSpec{Children: 40, Seed: 9, Clump: 1})
	spread, _, _ := growTestStrands(t, HairGuideSpec{Children: 40, Seed: 9, Clump: -0.5})
	segs := len(guides.points[0]) - 1
	for i := range loose {
		g := loose[i].weights[0].guide
		gt := guides.points[g][segs]
		d0 := hcLen(sub3(loose[i].spine[segs], gt))
		d1 := hcLen(sub3(clumped[i].spine[segs], gt))
		if loose[i].spine[0] != clumped[i].spine[0] {
			t.Fatalf("child %d: clump moved the root", i)
		}
		if d0 > 1e-9 && !(d1 < d0) {
			t.Fatalf("child %d: clump 0.7 tip distance %g, not below unclumped %g", i, d1, d0)
		}
		if d := hcLen(sub3(full[i].spine[segs], gt)); d > 1e-9 {
			t.Fatalf("child %d: clump 1 tip is %g from its guide tip", i, d)
		}
		if ds := hcLen(sub3(spread[i].spine[segs], gt)); d0 > 1e-9 && !(ds > d0) {
			t.Fatalf("child %d: clump -0.5 tip distance %g, not above unclumped %g", i, ds, d0)
		}
	}
}

func TestHairGuideSimpleChildrenSurroundGuide(t *testing.T) {
	radius := 0.02
	strands, guides, scalp := growTestStrands(t, HairGuideSpec{Children: 20, ChildMode: HairChildModeSimple, ChildRadius: radius, Seed: 1})
	for i, s := range strands {
		if len(s.weights) != 1 || s.weights[0].guide != i%len(guides.points) {
			t.Fatalf("child %d weights %+v, want guide %d alone", i, s.weights, i%len(guides.points))
		}
		if d := hcLen(sub3(s.spine[0], guides.points[s.weights[0].guide][0])); d > radius*1.05 {
			t.Fatalf("child %d root %g from its guide, beyond radius %g", i, d, radius)
		}
		if d := math.Abs(ellipsoidLevel(scalp, s.spine[0]) - 1); d > 1e-9 {
			t.Fatalf("child %d root is %g off the head surface", i, d)
		}
	}
}

func TestHairGuideKinkRoughnessLength(t *testing.T) {
	base, guides, scalp := growTestStrands(t, HairGuideSpec{Children: 16, Seed: 5})
	shaped, _, _ := growTestStrands(t, HairGuideSpec{Children: 16, Seed: 5, Kink: 0.01, Roughness: 0.02, LengthRandom: 0.5})
	segs := len(guides.points[0]) - 1
	moved := 0
	for i := range base {
		if base[i].spine[0] != shaped[i].spine[0] {
			t.Fatalf("child %d: kink or roughness moved the root", i)
		}
		if hcLen(sub3(base[i].spine[segs], shaped[i].spine[segs])) > 1e-4 {
			moved++
		}
		for k, p := range shaped[i].spine {
			if !scalp.isOutside(p, 1e-9) {
				t.Fatalf("child %d point %d %v is inside the head", i, k, p)
			}
		}
	}
	if moved != len(base) {
		t.Fatalf("kink, roughness and length moved %d of %d tips", moved, len(base))
	}
}

func TestHairGuideNoChildrenUsesGuides(t *testing.T) {
	strands, guides, _ := growTestStrands(t, HairGuideSpec{Segments: 4})
	if len(strands) != len(guides.points) {
		t.Fatalf("got %d strands, want one per guide (%d)", len(strands), len(guides.points))
	}
	if guides.maxSnap > 1e-12 {
		t.Fatalf("guides drawn on the head moved %g to snap", guides.maxSnap)
	}
	for g, s := range strands {
		if len(s.spine) != 5 {
			t.Fatalf("guide %d has %d points, want 5", g, len(s.spine))
		}
		// A straight guide resamples to evenly spaced points on its line.
		mid := cVecLerp(s.spine[0], s.spine[4], 0.5)
		if d := hcLen(sub3(mid, s.spine[2])); d > 1e-9 {
			t.Fatalf("guide %d midpoint is %g off its line", g, d)
		}
	}
}

func TestHairGuideSnapsRootsOntoHead(t *testing.T) {
	guides := testHairGuides()
	for i := range guides {
		for k := range guides[i].Points {
			guides[i].Points[k].Pos[1] += 0.03
		}
	}
	strands, set, scalp := growTestStrands(t, HairGuideSpec{Guides: guides})
	if set.maxSnap < 0.01 {
		t.Fatalf("maxSnap %g, want the 3 cm lift snapped back", set.maxSnap)
	}
	for g, s := range strands {
		if d := math.Abs(ellipsoidLevel(scalp, s.spine[0]) - 1); d > 1e-9 {
			t.Fatalf("guide %d root is %g off the head surface", g, d)
		}
	}
}

func TestHairCardsFromGuidesDeterministic(t *testing.T) {
	build := func(seed int64) []byte {
		t.Helper()
		sc, stats, gstats, err := BuildHairCardsFromGuides(HairGuideSpec{Guides: testHairGuides(), Children: 48, Clump: 0.4, Roughness: 0.01, Kink: 0.004, Seed: seed})
		if err != nil {
			t.Fatal(err)
		}
		if stats.Strands != 48 || stats.Style != hairGuideStyle || gstats.Guides != 5 || gstats.ChildMode != HairChildModeInterpolated {
			t.Fatalf("unexpected stats %+v %+v", stats, gstats)
		}
		if stats.Triangles != 48*DefaultHairCardSegments*4 || !stats.HasTangents {
			t.Fatalf("unexpected mesh stats %+v", stats)
		}
		glb, _, err := ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatal(err)
		}
		return glb
	}
	a, b, c := build(11), build(11), build(12)
	if !bytes.Equal(a, b) {
		t.Fatal("same seed produced different GLB bytes")
	}
	if bytes.Equal(a, c) {
		t.Fatal("different seeds produced identical GLB bytes")
	}
}

func TestHairGuideSpecErrors(t *testing.T) {
	guides := testHairGuides()
	for name, spec := range map[string]HairGuideSpec{
		"no guides":     {},
		"clump":         {Guides: guides, Clump: 1.5},
		"length random": {Guides: guides, LengthRandom: -0.1},
		"child mode":    {Guides: guides, ChildMode: "braid"},
		"children":      {Guides: guides, Children: MaxHairCardStrands + 1},
		"kink":          {Guides: guides, Kink: math.NaN()},
		"short guide":   {Guides: []CurveMeshSpec{{Points: []CurveControlPoint{{}}}}},
	} {
		if _, _, _, err := BuildHairCardsFromGuides(spec); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := ParseHairGuides([]byte("guides:\n  - points: [[0, 0.11, 0], [0, 0.2, 0]]\n    radius: 0.1\n")); err != nil {
		t.Fatalf("curve document as guide: %v", err)
	}
	if _, err := ParseHairGuides([]byte("guide:\n  - points: [[0, 0, 0]]\n")); err == nil {
		t.Fatal("unknown key: expected an error")
	}
}
