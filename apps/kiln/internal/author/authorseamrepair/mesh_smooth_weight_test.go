package authorseamrepair

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestParseSmoothWeight(t *testing.T) {
	for in, want := range map[string]SmoothWeight{"": SmoothWeightCotangent, "cotangent": SmoothWeightCotangent, " Uniform ": SmoothWeightUniform} {
		if got, err := ParseSmoothWeight(in); err != nil || got != want {
			t.Fatalf("ParseSmoothWeight(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseSmoothWeight("umbrella"); err == nil {
		t.Fatal("ParseSmoothWeight(umbrella) succeeded")
	}
	opts := DefaultSmoothOptions()
	opts.Weight = "bogus"
	if _, _, err := SmoothMesh(makeTestNoisyIcosphere(1, 1, 0.1), opts); err == nil {
		t.Fatal("SmoothMesh accepted weight bogus")
	}
}

// TestSmoothUniformLaplacianStep checks one uniform laplacian iteration against the umbrella average p + factor*(mean(neighbours) - p).
func TestSmoothUniformLaplacianStep(t *testing.T) {
	grid := makeTestDisplacedGrid(4, 4, 2, 0.2)
	opts := DefaultSmoothOptions()
	opts.Mode = SmoothLaplacian
	opts.Weight = SmoothWeightUniform
	opts.Iterations = 1
	opts.Factor = 0.4
	opts.RecalcNormals = false
	out, _, err := SmoothMesh(grid, opts)
	if err != nil {
		t.Fatalf("SmoothMesh uniform: %v", err)
	}

	adj := make([]map[uint32]bool, len(grid.Positions))
	for i := range adj {
		adj[i] = map[uint32]bool{}
	}
	for i := 0; i+2 < len(grid.Indices); i += 3 {
		tri := grid.Indices[i : i+3]
		for a := range 3 {
			for b := range 3 {
				if a != b {
					adj[tri[a]][tri[b]] = true
				}
			}
		}
	}
	checked := 0
	for i, p := range grid.Positions {
		if math.Abs(float64(p.X)) > 0.99 || math.Abs(float64(p.Z)) > 0.99 {
			if out.Positions[i] != p {
				t.Fatalf("pinned border vertex %d moved", i)
			}
			continue
		}
		var mean [3]float64
		for nb := range adj[i] {
			q := grid.Positions[nb]
			mean[0] += float64(q.X)
			mean[1] += float64(q.Y)
			mean[2] += float64(q.Z)
		}
		k := float64(len(adj[i]))
		want := [3]float64{
			float64(p.X) + 0.4*(mean[0]/k-float64(p.X)),
			float64(p.Y) + 0.4*(mean[1]/k-float64(p.Y)),
			float64(p.Z) + 0.4*(mean[2]/k-float64(p.Z)),
		}
		got := out.Positions[i]
		if math.Abs(float64(got.X)-want[0]) > 1e-5 || math.Abs(float64(got.Y)-want[1]) > 1e-5 || math.Abs(float64(got.Z)-want[2]) > 1e-5 {
			t.Fatalf("vertex %d: got %v, want %v", i, got, want)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no interior vertex checked")
	}

	opts.Weight = SmoothWeightCotangent
	cot, _, err := SmoothMesh(grid, opts)
	if err != nil {
		t.Fatalf("SmoothMesh cotangent: %v", err)
	}
	same := true
	for i := range cot.Positions {
		if cot.Positions[i] != out.Positions[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("uniform and cotangent laplacian gave the same result")
	}
}

// TestSmoothUniformLaplacianShrinksMoreThanTaubin ports kiln meshrelax's comparison: both remove the spikes, but the uniform laplacian shrinks a closed sphere where Taubin keeps its radius.
func TestSmoothUniformLaplacianShrinksMoreThanTaubin(t *testing.T) {
	noisy := makeTestNoisyIcosphere(2, 1.0, 0.12)
	origMean, origStd := radialStats(noisy.Positions)
	run := func(mode SmoothMode, weight SmoothWeight) (float64, float64) {
		opts := DefaultSmoothOptions()
		opts.Mode, opts.Weight, opts.Iterations, opts.Factor = mode, weight, 12, 0.5
		m, rep, err := SmoothMesh(noisy, opts)
		if err != nil {
			t.Fatalf("SmoothMesh %s %s: %v", mode, weight, err)
		}
		if rep.BoundaryVerticesPinned != 0 {
			t.Fatalf("closed sphere pinned %d vertices", rep.BoundaryVerticesPinned)
		}
		return radialStats(m.Positions)
	}
	taubinMean, taubinStd := run(SmoothTaubin, "")
	lapMean, lapStd := run(SmoothLaplacian, SmoothWeightUniform)
	if taubinStd >= origStd*0.5 || lapStd >= origStd*0.5 {
		t.Fatalf("spikes not removed: orig=%.4f taubin=%.4f uniform=%.4f", origStd, taubinStd, lapStd)
	}
	if math.Abs(taubinMean-origMean) >= math.Abs(lapMean-origMean)*0.25 {
		t.Fatalf("taubin drift %.4f not well below uniform laplacian drift %.4f", math.Abs(taubinMean-origMean), math.Abs(lapMean-origMean))
	}
}

func TestSmoothSmoothsLODs(t *testing.T) {
	makeBuilt := func(withLOD bool) *scenemodel.Built {
		p := scenemodel.Part{Mesh: makeTestNoisyIcosphere(2, 1.0, 0.12)}
		if withLOD {
			p.LODs = []scenemodel.PartLOD{{Mesh: makeTestNoisyIcosphere(1, 1.0, 0.12)}}
		}
		return &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("rock"), Parts: []scenemodel.Part{p}}}}
	}
	opts := DefaultSmoothOptions()
	opts.Iterations = 8

	plain := makeBuilt(false)
	repPlain, err := SmoothBuilt(plain, opts)
	if err != nil {
		t.Fatal(err)
	}
	lodded := makeBuilt(true)
	repLOD, err := SmoothBuilt(lodded, opts)
	if err != nil {
		t.Fatal(err)
	}
	if repLOD != repPlain {
		t.Fatalf("a level of detail changed the report:\n%+v\n%+v", repLOD, repPlain)
	}
	if !smoothTestSamePositions(lodded.Drawables[0].Parts[0].Mesh, plain.Drawables[0].Parts[0].Mesh) {
		t.Fatal("a level of detail changed the primary mesh")
	}
	before := makeTestNoisyIcosphere(1, 1.0, 0.12)
	_, stdBefore := radialStats(before.Positions)
	_, stdAfter := radialStats(lodded.Drawables[0].Parts[0].LODs[0].Mesh.Positions)
	if stdAfter >= stdBefore*0.75 {
		t.Fatalf("the level of detail was not smoothed: radial std %.4f -> %.4f", stdBefore, stdAfter)
	}
}

func smoothTestSamePositions(a, b render3d.Mesh) bool {
	if len(a.Positions) != len(b.Positions) {
		return false
	}
	for i := range a.Positions {
		if a.Positions[i] != b.Positions[i] {
			return false
		}
	}
	return true
}
