package scenespline

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// testHairGuides draws straight guides on the default head, each leaving the crown region outward along its surface normal and leaning back.
func testHairGuides() []scenescatter.CurveMeshSpec {
	scalp := scenescatter.NewDefaultScalp()
	dirs := [][3]float64{{0, 1, 0.2}, {0.5, 0.8, 0}, {-0.5, 0.8, 0}, {0, 0.8, -0.5}, {0.3, 0.6, 0.4}}
	guides := make([]scenescatter.CurveMeshSpec, len(dirs))
	for i, d := range dirs {
		root, n := scalp.SurfacePoint(scenescatter.HcNormalize(d))
		tip := scenescatter.HcAddScaled(scenescatter.HcAddScaled(root, n, 0.15), [3]float64{0, 0, -1}, 0.03)
		guides[i] = scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplinePolyline, Points: []scenescatter.CurveControlPoint{{Pos: root}, {Pos: tip}}}
	}
	return guides
}

func growTestStrands(t *testing.T, spec scenescatter.HairGuideSpec) ([]scenescatter.HairGuideStrand, scenescatter.HairGuideSet, *scenescatter.ScalpSurface) {
	t.Helper()
	if spec.Guides == nil {
		spec.Guides = testHairGuides()
	}
	norm, err := scenescatter.NormalizeHairGuideSpec(spec)
	if err != nil {
		t.Fatal(err)
	}
	scalp := scenescatter.NewDefaultScalp()
	if norm.ChildRadius == 0 {
		norm.ChildRadius = 0.25 * scalp.MeanR
	}
	guides, err := scenescatter.PrepareHairGuides(norm.Guides, norm.Segments, scalp)
	if err != nil {
		t.Fatal(err)
	}
	return scenescatter.GrowHairGuideStrands(norm, guides, scalp), guides, scalp
}

func ellipsoidLevel(s *scenescatter.ScalpSurface, p [3]float64) float64 {
	return scenescatter.HcLen([3]float64{(p[0] - s.Center[0]) / s.Radii[0], (p[1] - s.Center[1]) / s.Radii[1], (p[2] - s.Center[2]) / s.Radii[2]})
}

func TestHairGuideChildrenLieBetweenGuides(t *testing.T) {
	strands, guides, scalp := growTestStrands(t, scenescatter.HairGuideSpec{Children: 64, Seed: 3})
	if len(strands) != 64 {
		t.Fatalf("got %d children, want 64", len(strands))
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, g := range guides.Points {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], g[0][a]), max(hi[a], g[0][a])
		}
	}
	segs := len(guides.Points[0]) - 1
	for i, s := range strands {
		root, tip := s.Spine[0], s.Spine[segs]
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
		for _, w := range s.Weights {
			if w.Weight <= 0 {
				t.Fatalf("child %d has non-positive weight %+v", i, w)
			}
			sum += w.Weight
			want = scenescatter.HcAddScaled(want, scenecore3.Sub3(guides.Points[w.Guide][segs], guides.Points[w.Guide][0]), w.Weight)
		}
		if math.Abs(sum-1) > 1e-12 || len(s.Weights) < 2 {
			t.Fatalf("child %d weights %+v do not blend several guides", i, s.Weights)
		}
		if d := scenescatter.HcLen(scenecore3.Sub3(scenecore3.Sub3(tip, root), want)); d > 1e-9 {
			t.Fatalf("child %d tip offset is %g from the weighted guide blend", i, d)
		}
	}
}

func TestHairGuideClumpPullsTipsToGuide(t *testing.T) {
	loose, guides, _ := growTestStrands(t, scenescatter.HairGuideSpec{Children: 40, Seed: 9})
	clumped, _, _ := growTestStrands(t, scenescatter.HairGuideSpec{Children: 40, Seed: 9, Clump: 0.7})
	full, _, _ := growTestStrands(t, scenescatter.HairGuideSpec{Children: 40, Seed: 9, Clump: 1})
	spread, _, _ := growTestStrands(t, scenescatter.HairGuideSpec{Children: 40, Seed: 9, Clump: -0.5})
	segs := len(guides.Points[0]) - 1
	for i := range loose {
		g := loose[i].Weights[0].Guide
		gt := guides.Points[g][segs]
		d0 := scenescatter.HcLen(scenecore3.Sub3(loose[i].Spine[segs], gt))
		d1 := scenescatter.HcLen(scenecore3.Sub3(clumped[i].Spine[segs], gt))
		if loose[i].Spine[0] != clumped[i].Spine[0] {
			t.Fatalf("child %d: clump moved the root", i)
		}
		if d0 > 1e-9 && !(d1 < d0) {
			t.Fatalf("child %d: clump 0.7 tip distance %g, not below unclumped %g", i, d1, d0)
		}
		if d := scenescatter.HcLen(scenecore3.Sub3(full[i].Spine[segs], gt)); d > 1e-9 {
			t.Fatalf("child %d: clump 1 tip is %g from its guide tip", i, d)
		}
		if ds := scenescatter.HcLen(scenecore3.Sub3(spread[i].Spine[segs], gt)); d0 > 1e-9 && !(ds > d0) {
			t.Fatalf("child %d: clump -0.5 tip distance %g, not above unclumped %g", i, ds, d0)
		}
	}
}

func TestHairGuideSimpleChildrenSurroundGuide(t *testing.T) {
	radius := 0.02
	strands, guides, scalp := growTestStrands(t, scenescatter.HairGuideSpec{Children: 20, ChildMode: scenescatter.HairChildModeSimple, ChildRadius: radius, Seed: 1})
	for i, s := range strands {
		if len(s.Weights) != 1 || s.Weights[0].Guide != i%len(guides.Points) {
			t.Fatalf("child %d weights %+v, want guide %d alone", i, s.Weights, i%len(guides.Points))
		}
		if d := scenescatter.HcLen(scenecore3.Sub3(s.Spine[0], guides.Points[s.Weights[0].Guide][0])); d > radius*1.05 {
			t.Fatalf("child %d root %g from its guide, beyond radius %g", i, d, radius)
		}
		if d := math.Abs(ellipsoidLevel(scalp, s.Spine[0]) - 1); d > 1e-9 {
			t.Fatalf("child %d root is %g off the head surface", i, d)
		}
	}
}

func TestHairGuideKinkRoughnessLength(t *testing.T) {
	base, guides, scalp := growTestStrands(t, scenescatter.HairGuideSpec{Children: 16, Seed: 5})
	shaped, _, _ := growTestStrands(t, scenescatter.HairGuideSpec{Children: 16, Seed: 5, Kink: 0.01, Roughness: 0.02, LengthRandom: 0.5})
	segs := len(guides.Points[0]) - 1
	moved := 0
	for i := range base {
		if base[i].Spine[0] != shaped[i].Spine[0] {
			t.Fatalf("child %d: kink or roughness moved the root", i)
		}
		if scenescatter.HcLen(scenecore3.Sub3(base[i].Spine[segs], shaped[i].Spine[segs])) > 1e-4 {
			moved++
		}
		for k, p := range shaped[i].Spine {
			if !scalp.IsOutside(p, 1e-9) {
				t.Fatalf("child %d point %d %v is inside the head", i, k, p)
			}
		}
	}
	if moved != len(base) {
		t.Fatalf("kink, roughness and length moved %d of %d tips", moved, len(base))
	}
}

func TestHairGuideNoChildrenUsesGuides(t *testing.T) {
	strands, guides, _ := growTestStrands(t, scenescatter.HairGuideSpec{Segments: 4})
	if len(strands) != len(guides.Points) {
		t.Fatalf("got %d strands, want one per guide (%d)", len(strands), len(guides.Points))
	}
	if guides.MaxSnap > 1e-12 {
		t.Fatalf("guides drawn on the head moved %g to snap", guides.MaxSnap)
	}
	for g, s := range strands {
		if len(s.Spine) != 5 {
			t.Fatalf("guide %d has %d points, want 5", g, len(s.Spine))
		}
		// A straight guide resamples to evenly spaced points on its line.
		mid := scenecore1.CVecLerp(s.Spine[0], s.Spine[4], 0.5)
		if d := scenescatter.HcLen(scenecore3.Sub3(mid, s.Spine[2])); d > 1e-9 {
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
	strands, set, scalp := growTestStrands(t, scenescatter.HairGuideSpec{Guides: guides})
	if set.MaxSnap < 0.01 {
		t.Fatalf("maxSnap %g, want the 3 cm lift snapped back", set.MaxSnap)
	}
	for g, s := range strands {
		if d := math.Abs(ellipsoidLevel(scalp, s.Spine[0]) - 1); d > 1e-9 {
			t.Fatalf("guide %d root is %g off the head surface", g, d)
		}
	}
}

func TestHairCardsFromGuidesDeterministic(t *testing.T) {
	build := func(seed int64) []byte {
		t.Helper()
		sc, stats, gstats, err := BuildHairCardsFromGuides(scenescatter.HairGuideSpec{Guides: testHairGuides(), Children: 48, Clump: 0.4, Roughness: 0.01, Kink: 0.004, Seed: seed})
		if err != nil {
			t.Fatal(err)
		}
		if stats.Strands != 48 || stats.Style != scenescatter.HairGuideStyle || gstats.Guides != 5 || gstats.ChildMode != scenescatter.HairChildModeInterpolated {
			t.Fatalf("unexpected stats %+v %+v", stats, gstats)
		}
		if stats.Triangles != 48*scenescatter.DefaultHairCardSegments*4 || !stats.HasTangents {
			t.Fatalf("unexpected mesh stats %+v", stats)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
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
	for name, spec := range map[string]scenescatter.HairGuideSpec{
		"no guides":     {},
		"clump":         {Guides: guides, Clump: 1.5},
		"length random": {Guides: guides, LengthRandom: -0.1},
		"child mode":    {Guides: guides, ChildMode: "braid"},
		"children":      {Guides: guides, Children: scenescatter.MaxHairCardStrands + 1},
		"kink":          {Guides: guides, Kink: math.NaN()},
		"short guide":   {Guides: []scenescatter.CurveMeshSpec{{Points: []scenescatter.CurveControlPoint{{}}}}},
	} {
		if _, _, _, err := BuildHairCardsFromGuides(spec); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := scenescatter.ParseHairGuides([]byte("guides:\n  - points: [[0, 0.11, 0], [0, 0.2, 0]]\n    radius: 0.1\n")); err != nil {
		t.Fatalf("curve document as guide: %v", err)
	}
	if _, err := scenescatter.ParseHairGuides([]byte("guide:\n  - points: [[0, 0, 0]]\n")); err == nil {
		t.Fatal("unknown key: expected an error")
	}
}
