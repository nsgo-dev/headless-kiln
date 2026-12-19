package sceneprojectbake

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestCageBuildUniformSmoothNormals(t *testing.T) {
	white := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}

	// Explicit offset on a hard-edge box (24 split vertices, 8 unique corners).
	low := makeBoxBuilt("low", 0.5, 0.5, 0.5, white)
	rep, err := sceneassembly.BuildBakeCage(low, sceneassembly.BakeCageOptions{Offset: 0.05})
	if err != nil {
		t.Fatalf("BuildBakeCage: %v", err)
	}
	if rep.Parts != 1 || rep.Vertices != 24 || rep.WeldedVertices != 8 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.EnclosedHighVertsPct != nil {
		t.Fatalf("expected nil EnclosedHighVertsPct without High, got %v", *rep.EnclosedHighVertsPct)
	}
	if math.Abs(rep.MinOffset-0.05) > 1e-6 || math.Abs(rep.MaxOffset-0.05) > 1e-6 || math.Abs(rep.MeanOffset-0.05) > 1e-6 {
		t.Fatalf("expected uniform offset 0.05, got min=%g max=%g mean=%g", rep.MinOffset, rep.MaxOffset, rep.MeanOffset)
	}

	// Verify split corner vertices pushed along the exact same averaged smooth normal (±1,±1,±1)/sqrt(3)
	// with zero split seam separation.
	wantCoord := 0.5 + 0.05/math.Sqrt(3)
	pos := low.Drawables[0].Parts[0].Mesh.Positions
	if len(pos) != 24 {
		t.Fatalf("expected 24 vertices preserved, got %d", len(pos))
	}
	for i, p := range pos {
		if math.Abs(math.Abs(float64(p.X))-wantCoord) > 1e-5 ||
			math.Abs(math.Abs(float64(p.Y))-wantCoord) > 1e-5 ||
			math.Abs(math.Abs(float64(p.Z))-wantCoord) > 1e-5 {
			t.Errorf("vert %d: got (%v, %v, %v), want |coord|=%.6f", i, p.X, p.Y, p.Z, wantCoord)
		}
	}

	// Default offset (0.02 * diagonal).
	lowDef := makeBoxBuilt("low_def", 0.5, 0.5, 0.5, white)
	repDef, err := sceneassembly.BuildBakeCage(lowDef, sceneassembly.BakeCageOptions{})
	if err != nil {
		t.Fatalf("BuildBakeCage default: %v", err)
	}
	wantDef := 0.02 * math.Sqrt(3) // 1x1x1 box diagonal is sqrt(3)
	if math.Abs(repDef.MeanOffset-wantDef) > 1e-5 {
		t.Fatalf("expected default offset %.6f, got %.6f", wantDef, repDef.MeanOffset)
	}
}

func TestCageBuildAutoFitHighPolyEnvelope(t *testing.T) {
	white := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	low := makeBoxBuilt("low", 0.50, 0.50, 0.50, white)
	high := makeBoxBuilt("high", 0.58, 0.58, 0.58, white)

	rep, err := sceneassembly.BuildBakeCage(low, sceneassembly.BakeCageOptions{
		High:    high,
		Padding: 0.005,
		Smooth:  2,
	})
	if err != nil {
		t.Fatalf("BuildBakeCage auto-fit: %v", err)
	}
	if rep.EnclosedHighVertsPct == nil {
		t.Fatal("expected EnclosedHighVertsPct to be reported when High is given")
	}
	if *rep.EnclosedHighVertsPct < 99.99 {
		t.Fatalf("expected 100%% high-poly enclosure, got %.2f%%", *rep.EnclosedHighVertsPct)
	}

	// Every cage corner must strictly clear 0.58 on all axes.
	for i, p := range low.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.X)) <= 0.58 || math.Abs(float64(p.Y)) <= 0.58 || math.Abs(float64(p.Z)) <= 0.58 {
			t.Errorf("cage vert %d (%v,%v,%v) did not clear high-poly extent 0.58", i, p.X, p.Y, p.Z)
		}
	}

	// Determinism check.
	low2 := makeBoxBuilt("low", 0.50, 0.50, 0.50, white)
	rep2, err := sceneassembly.BuildBakeCage(low2, sceneassembly.BakeCageOptions{
		High:    high,
		Padding: 0.005,
		Smooth:  2,
	})
	if err != nil {
		t.Fatalf("BuildBakeCage run 2: %v", err)
	}
	if rep2.MinOffset != rep.MinOffset || rep2.MaxOffset != rep.MaxOffset || rep2.MeanOffset != rep.MeanOffset {
		t.Fatalf("non-deterministic offsets: %+v vs %+v", rep, rep2)
	}
	p1 := low.Drawables[0].Parts[0].Mesh.Positions
	p2 := low2.Drawables[0].Parts[0].Mesh.Positions
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("non-deterministic vertex %d: %v vs %v", i, p1[i], p2[i])
		}
	}
}

func TestCageBuildEndToEndBakeMaps(t *testing.T) {
	highMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.75, Y: 0.35, Z: 0.25, W: 1},
		Roughness: 0.4,
		Metallic:  0.1,
	}
	white := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}

	high := makeBoxBuilt("high", 0.58, 0.58, 0.58, highMat)
	low := makeBoxBuilt("low", 0.50, 0.50, 0.50, white)
	cage := makeBoxBuilt("low", 0.50, 0.50, 0.50, white)

	rep, err := sceneassembly.BuildBakeCage(cage, sceneassembly.BakeCageOptions{
		High:    high,
		Padding: 0.01,
		Smooth:  2,
	})
	if err != nil {
		t.Fatalf("BuildBakeCage: %v", err)
	}
	if rep.EnclosedHighVertsPct == nil || *rep.EnclosedHighVertsPct < 99.99 {
		t.Fatalf("expected 100%% enclosure, got %v", rep.EnclosedHighVertsPct)
	}

	res, err := sceneassembly.BakeMaps(high, low, sceneassembly.BakeMapsOptions{
		Size:       64,
		Maps:       sceneassembly.BakeMapSet{Normal: true, BaseColor: true, Height: true},
		AA:         1,
		CageOffset: 0.002, // deliberately too small without the generated cage
		Cage:       cage,
		Name:       "auto_cage",
	})
	if err != nil {
		t.Fatalf("BakeMaps with generated cage: %v", err)
	}
	if !res.CustomCage {
		t.Fatal("expected CustomCage=true")
	}
	if res.RayHitRate < 0.99 || res.Misses > 0 {
		t.Fatalf("expected 100%% hit rate with generated cage, got hitRate=%.4f misses=%d", res.RayHitRate, res.Misses)
	}
}

func TestCageBuildMultiPartWithTransform(t *testing.T) {
	white := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	root := scene3d.NewNode("main")

	n1 := scene3d.NewNode("part_a")
	n1.SetLocal(math3d.Transform{
		Pos:   math3d.Vec3{X: 2, Y: 0, Z: 0},
		Rot:   math3d.QuatIdentity(),
		Scale: math3d.Vec3{X: 2, Y: 1, Z: 1},
	})
	_ = root.AddChild(n1)

	n2 := scene3d.NewNode("part_b")
	n2.SetLocal(math3d.Transform{
		Pos:   math3d.Vec3{X: -2, Y: 0, Z: 0},
		Rot:   math3d.QuatIdentity(),
		Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
	})
	_ = root.AddChild(n2)

	low := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "part_a", Parts: []scenemodel.Part{{Mesh: makeUnitBoxMesh(0.5, 0.5, 0.5), Material: white}}},
			{Node: n2, Object: "part_b", Parts: []scenemodel.Part{{Mesh: makeUnitBoxMesh(0.5, 0.5, 0.5), Material: white}}},
		},
	}

	rep, err := sceneassembly.BuildBakeCage(low, sceneassembly.BakeCageOptions{Offset: 0.05})
	if err != nil {
		t.Fatalf("BuildBakeCage multi-part: %v", err)
	}
	if rep.Parts != 2 || rep.Vertices != 48 || rep.WeldedVertices != 16 {
		t.Fatalf("unexpected multi-part counts: %+v", rep)
	}
	// Non-uniformly scaled part_a (scale X=2) must still extrude uniformly in world space,
	// meaning local X offset is half of local Y/Z offset.
	p0 := low.Drawables[0].Parts[0].Mesh.Positions[0]
	wantLocalX := 0.5 + (0.05/math.Sqrt(3))/2.0
	wantLocalY := 0.5 + (0.05 / math.Sqrt(3))
	if math.Abs(math.Abs(float64(p0.X))-wantLocalX) > 1e-5 || math.Abs(math.Abs(float64(p0.Y))-wantLocalY) > 1e-5 {
		t.Fatalf("part_a world-space extrusion mismatch: local (%v, %v, %v), want |X|=%.6f |Y|=%.6f",
			p0.X, p0.Y, p0.Z, wantLocalX, wantLocalY)
	}
}

func TestCageBuildValidationErrors(t *testing.T) {
	white := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	if _, err := sceneassembly.BuildBakeCage(nil, sceneassembly.BakeCageOptions{}); err == nil {
		t.Error("expected error for nil scene")
	}
	if _, err := sceneassembly.BuildBakeCage(&scenemodel.Built{}, sceneassembly.BakeCageOptions{}); err == nil {
		t.Error("expected error for empty scene")
	}
	if _, err := sceneassembly.BuildBakeCage(makeBoxBuilt("low", 0.5, 0.5, 0.5, white), sceneassembly.BakeCageOptions{Offset: -0.1}); err == nil {
		t.Error("expected error for negative offset")
	}
	if _, err := sceneassembly.BuildBakeCage(makeBoxBuilt("low", 0.5, 0.5, 0.5, white), sceneassembly.BakeCageOptions{Offset: math.NaN()}); err == nil {
		t.Error("expected error for NaN offset")
	}
	if _, err := sceneassembly.BuildBakeCage(makeBoxBuilt("low", 0.5, 0.5, 0.5, white), sceneassembly.BakeCageOptions{Padding: -0.01}); err == nil {
		t.Error("expected error for negative padding")
	}
	if _, err := sceneassembly.BuildBakeCage(makeBoxBuilt("low", 0.5, 0.5, 0.5, white), sceneassembly.BakeCageOptions{Smooth: -1}); err == nil {
		t.Error("expected error for negative smooth")
	}
}
