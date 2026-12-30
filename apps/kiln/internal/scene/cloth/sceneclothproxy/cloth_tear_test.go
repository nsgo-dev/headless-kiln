package sceneclothproxy

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func tearTestOptions(tear *ClothTear) ClothSimOptions {
	return ClothSimOptions{
		Preset:  ClothPresetBanner,
		SizeW:   1,
		SizeH:   1,
		ResX:    10,
		ResY:    10,
		Pin:     ClothPinTopCorners,
		Gravity: clothSimF64(-60),
		Wind:    [3]float64{0, 0, 25},
		Frames:  30,
		Tear:    tear,
	}
}

// clothBoundaryEdges counts mesh edges used by one triangle; an intact sheet has only its outline, a torn one also its rips.
func clothBoundaryEdges(indices []uint32) int {
	type edge struct{ a, b uint32 }
	count := make(map[edge]int)
	for t := 0; t+2 < len(indices); t += 3 {
		for k := range 3 {
			a, b := indices[t+k], indices[t+(k+1)%3]
			if a > b {
				a, b = b, a
			}
			count[edge{a, b}]++
		}
	}
	n := 0
	for _, c := range count {
		if c == 1 {
			n++
		}
	}
	return n
}

func TestClothTearSplitsPinnedSheet(t *testing.T) {
	plain, err := SimulateCloth(tearTestOptions(nil))
	if err != nil {
		t.Fatal(err)
	}
	torn, err := SimulateCloth(tearTestOptions(&ClothTear{Threshold: 1.1}))
	if err != nil {
		t.Fatal(err)
	}
	st := torn.Stats.Tear
	if st == nil || st.TornEdges == 0 || st.SplitVertices == 0 {
		t.Fatalf("sheet did not tear: %+v", st)
	}
	if torn.Stats.Vertices <= plain.Stats.Vertices || torn.Stats.Particles != plain.Stats.Particles+st.SplitVertices {
		t.Fatalf("vertices %d (particles %d), untorn %d (%d), split %d", torn.Stats.Vertices, torn.Stats.Particles, plain.Stats.Vertices, plain.Stats.Particles, st.SplitVertices)
	}
	if torn.Stats.Triangles != plain.Stats.Triangles {
		t.Fatalf("tearing changed the triangle count: %d, want %d", torn.Stats.Triangles, plain.Stats.Triangles)
	}
	mesh := func(r *ClothSimResult) []uint32 { return r.Scene.Built.Drawables[0].Parts[0].Mesh.Indices }
	if a, b := clothBoundaryEdges(mesh(torn)), clothBoundaryEdges(mesh(plain)); a <= b {
		t.Fatalf("torn sheet has %d boundary edges, intact %d", a, b)
	}

	again, err := SimulateCloth(tearTestOptions(&ClothTear{Threshold: 1.1}))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(torn.GLB, again.GLB) {
		t.Fatal("torn cloth GLB is not deterministic")
	}
}

func TestClothTearUnreachedThresholdTearsNothing(t *testing.T) {
	plain, err := SimulateCloth(tearTestOptions(nil))
	if err != nil {
		t.Fatal(err)
	}
	if plain.Stats.Tear != nil {
		t.Fatalf("tear stats without tearing: %+v", plain.Stats.Tear)
	}
	// A threshold also lets the tethers give as far, so two that are never reached, and leave the tethers slack, must give the same cloth with nothing torn.
	never, err := SimulateCloth(tearTestOptions(&ClothTear{Threshold: 1e6}))
	if err != nil {
		t.Fatal(err)
	}
	later, err := SimulateCloth(tearTestOptions(&ClothTear{Threshold: 1e7}))
	if err != nil {
		t.Fatal(err)
	}
	if never.Stats.Tear.BrokenSprings != 0 || never.Stats.Vertices != plain.Stats.Vertices || !bytes.Equal(later.GLB, never.GLB) {
		t.Fatalf("a threshold that is never reached changed the output (broken %d, %d vertices, untorn %d)", never.Stats.Tear.BrokenSprings, never.Stats.Vertices, plain.Stats.Vertices)
	}
}

func TestClothTearMaxPerFrame(t *testing.T) {
	opts := tearTestOptions(&ClothTear{Threshold: 1.1, MaxPerFrame: 1})
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	if n := res.Stats.Tear.BrokenSprings; n == 0 || n > opts.Frames {
		t.Fatalf("broke %d springs over %d frames with at most 1 per frame", n, opts.Frames)
	}
	free, err := SimulateCloth(tearTestOptions(&ClothTear{Threshold: 1.1}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Tear.BrokenSprings >= free.Stats.Tear.BrokenSprings {
		t.Fatalf("capped run broke %d springs, uncapped %d", res.Stats.Tear.BrokenSprings, free.Stats.Tear.BrokenSprings)
	}
}

func TestClothTearAnimatedKeepsSplitCopiesOnTheirParent(t *testing.T) {
	opts := tearTestOptions(&ClothTear{Threshold: 1.1})
	opts.Animate = true
	opts.Frames = 20
	// Few substeps, with which the sheet holds through its first frame.
	opts.Substeps = 4
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Tear.SplitVertices == 0 || res.Stats.MorphTargets != opts.Frames {
		t.Fatalf("animated tear: %+v, %d morph targets", res.Stats.Tear, res.Stats.MorphTargets)
	}
	part := res.Scene.Built.Drawables[0].Parts[0]
	// Frame 0 is before any tear, so every split copy starts on top of a vertex of the intact sheet.
	seen := make(map[[3]int64]bool)
	key := func(x, y, z float32) [3]int64 {
		return [3]int64{int64(math.Round(float64(x) * 1e5)), int64(math.Round(float64(y) * 1e5)), int64(math.Round(float64(z) * 1e5))}
	}
	for _, p := range part.Mesh.Positions {
		seen[key(p.X, p.Y, p.Z)] = true
	}
	if len(seen) != (opts.ResX+1)*(opts.ResY+1) {
		t.Fatalf("frame 0 has %d distinct positions, want %d", len(seen), (opts.ResX+1)*(opts.ResY+1))
	}
}

func TestClothTearInputMesh(t *testing.T) {
	base, err := SimulateCloth(ClothSimOptions{Preset: ClothPresetBanner, ResX: 8, ResY: 8, Frames: 1, Gravity: clothSimF64(0)})
	if err != nil {
		t.Fatal(err)
	}
	res, err := SimulateCloth(ClothSimOptions{
		InputScene: base.Scene,
		Pin:        ClothPinTopCorners,
		Gravity:    clothSimF64(-60),
		Wind:       [3]float64{0, 0, 25},
		Frames:     30,
		Tear:       &ClothTear{Threshold: 1.1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Tear.SplitVertices == 0 || res.Stats.Vertices <= base.Stats.Vertices {
		t.Fatalf("input mesh did not tear: %+v, %d vertices", res.Stats.Tear, res.Stats.Vertices)
	}
}

func TestClothTearValidation(t *testing.T) {
	for _, tc := range []struct {
		tear *ClothTear
		loop bool
		want string
	}{
		{&ClothTear{Threshold: 1}, false, "threshold"},
		{&ClothTear{Threshold: 0.5}, false, "threshold"},
		{&ClothTear{Threshold: math.NaN()}, false, "threshold"},
		{&ClothTear{Threshold: math.Inf(1)}, false, "threshold"},
		{&ClothTear{Threshold: 1.5, MaxPerFrame: -1}, false, "max per frame"},
		{&ClothTear{Threshold: 1.5}, true, "loop"},
	} {
		opts := tearTestOptions(tc.tear)
		opts.Animate, opts.Loop = tc.loop, tc.loop
		_, err := SimulateCloth(opts)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%+v loop=%v: got %v, want an error about %s", tc.tear, tc.loop, err, tc.want)
		}
	}
	opts := tearTestOptions(&ClothTear{Threshold: 1.5})
	opts.Pressure = &scenevertex.ClothPressure{Uniform: 1}
	if _, err := SimulateCloth(opts); err == nil || !strings.Contains(err.Error(), "pressure") {
		t.Fatalf("tearing with pressure: got %v, want an error about pressure", err)
	}
}
