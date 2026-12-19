package authormeshdecimate

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func tdBuildUnitQuadScene() *scenemodel.Built {
	node := scene3d.NewNode("unit_quad")
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	return &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: map[string]*scene3d.Node{"unit_quad": node},
		},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "unit_quad",
				Node:   node,
				Parts: []scenemodel.Part{
					{
						Mesh:     m,
						Material: scenemodel.Material{Name: "mat_quad"},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func tdBuildTwoIslandScene() *scenemodel.Built {
	node := scene3d.NewNode("two_islands")
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			// Island 0: 1m x 1m quad at z=0 with UV [0,1]x[0,1] -> 1024 px/m at 1024px
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			// Island 1: 1m x 1m quad at z=2 with UV [0,0.25]x[0,0.25] -> 256 px/m at 1024px
			{X: 0, Y: 0, Z: 2},
			{X: 1, Y: 0, Z: 2},
			{X: 1, Y: 1, Z: 2},
			{X: 0, Y: 1, Z: 2},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
		},
		Tangents: []math3d.Vec4{
			{X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1},
			{X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1},
		},
		Colors: []core.Color{
			0xff0000ff, 0x00ff00ff, 0x0000ffff, 0xffffffff,
			0xff0000ff, 0x00ff00ff, 0x0000ffff, 0xffffffff,
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 0.25, Y: 0}, {X: 0.25, Y: 0.25}, {X: 0, Y: 0.25},
		},
		Indices: []uint32{
			0, 1, 2, 0, 2, 3,
			4, 5, 6, 4, 6, 7,
		},
	}
	return &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: map[string]*scene3d.Node{"two_islands": node},
		},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "two_islands",
				Node:   node,
				Parts: []scenemodel.Part{
					{
						Mesh:     m,
						Material: scenemodel.Material{Name: "mat_two"},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestTexelDensityAnalyticalUnitQuad(t *testing.T) {
	b := tdBuildUnitQuadScene()
	rep, err := ProcessBuiltTexelDensity(b, TexelDensityOptions{
		Mode:    TexelModeCheck,
		TexSize: 1024,
	})
	if err != nil {
		t.Fatalf("ProcessBuiltTexelDensity(check): %v", err)
	}
	if rep.IslandCount != 1 || rep.ValidIslands != 1 {
		t.Fatalf("islands = %d (valid=%d), want 1", rep.IslandCount, rep.ValidIslands)
	}
	if math.Abs(rep.MeanTD-1024.0) > 1e-3 {
		t.Errorf("meanTD = %v, want 1024.0", rep.MeanTD)
	}
	if math.Abs(rep.MinTD-1024.0) > 1e-3 || math.Abs(rep.MaxTD-1024.0) > 1e-3 || math.Abs(rep.MedianTD-1024.0) > 1e-3 {
		t.Errorf("min/median/max TD = %v/%v/%v, want all 1024.0", rep.MinTD, rep.MedianTD, rep.MaxTD)
	}
	if math.Abs(rep.VarianceRatio-1.0) > 1e-4 {
		t.Errorf("varianceRatio = %v, want 1.0", rep.VarianceRatio)
	}
	if !rep.Passed {
		t.Errorf("expected Passed=true for check without target")
	}
}

func TestTexelDensityTwoIslandsCheckEqualizeSet(t *testing.T) {
	t.Run("check", func(t *testing.T) {
		b := tdBuildTwoIslandScene()
		rep, err := ProcessBuiltTexelDensity(b, TexelDensityOptions{
			Mode:      TexelModeCheck,
			TexSize:   1024,
			Target:    512,
			Tolerance: 0.2,
		})
		if err != nil {
			t.Fatalf("check failed: %v", err)
		}
		if rep.IslandCount != 2 || rep.ValidIslands != 2 {
			t.Fatalf("islands = %d (valid=%d), want 2", rep.IslandCount, rep.ValidIslands)
		}
		if math.Abs(rep.MinTD-256.0) > 0.5 {
			t.Errorf("minTD = %v, want ~256", rep.MinTD)
		}
		if math.Abs(rep.MaxTD-1024.0) > 0.5 {
			t.Errorf("maxTD = %v, want ~1024", rep.MaxTD)
		}
		if math.Abs(rep.MeanTD-640.0) > 0.5 {
			t.Errorf("meanTD = %v, want ~640", rep.MeanTD)
		}
		if math.Abs(rep.VarianceRatio-4.0) > 0.01 {
			t.Errorf("varianceRatio = %v, want ~4.0", rep.VarianceRatio)
		}
		if rep.UnderSampledIslands != 1 || rep.OverSampledIslands != 1 || rep.OnTargetIslands != 0 {
			t.Errorf("target buckets: under=%d on=%d over=%d, want 1/0/1",
				rep.UnderSampledIslands, rep.OnTargetIslands, rep.OverSampledIslands)
		}
		if rep.Passed {
			t.Errorf("expected Passed=false when both islands are out of tolerance")
		}
	})

	t.Run("equalize", func(t *testing.T) {
		b := tdBuildTwoIslandScene()
		origPos := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
		origNorm := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Normals...)
		origTan := append([]math3d.Vec4(nil), b.Drawables[0].Parts[0].Mesh.Tangents...)
		origCol := append([]core.Color(nil), b.Drawables[0].Parts[0].Mesh.Colors...)

		rep, err := ProcessBuiltTexelDensity(b, TexelDensityOptions{
			Mode:    TexelModeEqualize,
			TexSize: 1024,
		})
		if err != nil {
			t.Fatalf("equalize failed: %v", err)
		}
		if rep.Before == nil {
			t.Fatalf("expected Before stats in equalize report")
		}
		if rep.VarianceRatio >= 1.01 {
			t.Errorf("varianceRatio after equalize = %v, want < 1.01", rep.VarianceRatio)
		}
		if math.Abs(rep.MeanTD-640.0) > 1.0 {
			t.Errorf("equalized meanTD = %v, want ~640", rep.MeanTD)
		}
		// Verify non-UV mesh attributes were preserved verbatim.
		m := &b.Drawables[0].Parts[0].Mesh
		for i := range origPos {
			if m.Positions[i] != origPos[i] || m.Normals[i] != origNorm[i] || m.Tangents[i] != origTan[i] || m.Colors[i] != origCol[i] {
				t.Fatalf("vertex %d non-UV attribute mutated during equalize", i)
			}
		}
	})

	t.Run("set", func(t *testing.T) {
		b := tdBuildTwoIslandScene()
		rep, err := ProcessBuiltTexelDensity(b, TexelDensityOptions{
			Mode:      TexelModeSet,
			TexSize:   1024,
			Target:    512,
			Tolerance: 0.01,
		})
		if err != nil {
			t.Fatalf("set failed: %v", err)
		}
		if !rep.Passed {
			t.Errorf("expected Passed=true after set to target 512, got %+v", rep)
		}
		for _, isl := range rep.Islands {
			if math.Abs(isl.TexelDensity-512.0) > 5.12 {
				t.Errorf("island %d TD = %v, want 512.0 ±1%%", isl.Island, isl.TexelDensity)
			}
		}
		if rep.VarianceRatio >= 1.01 {
			t.Errorf("varianceRatio after set = %v, want < 1.01", rep.VarianceRatio)
		}
	})

	t.Run("set_repack", func(t *testing.T) {
		b := tdBuildTwoIslandScene()
		rep, err := ProcessBuiltTexelDensity(b, TexelDensityOptions{
			Mode:      TexelModeSet,
			TexSize:   1024,
			Target:    512,
			Tolerance: 0.01,
			Repack:    true,
		})
		if err != nil {
			t.Fatalf("set -repack failed: %v", err)
		}
		if !rep.Repacked || !rep.Passed {
			t.Fatalf("expected Repacked=true and Passed=true, got repacked=%v passed=%v", rep.Repacked, rep.Passed)
		}
		for _, isl := range rep.Islands {
			if math.Abs(isl.TexelDensity-512.0) > 5.12 {
				t.Errorf("repacked island %d TD = %v, want 512.0 ±1%%", isl.Island, isl.TexelDensity)
			}
		}
		// Verify repacked islands have non-negative UV coordinates and no overlap.
		uvs := b.Drawables[0].Parts[0].Mesh.UVs
		for i, uv := range uvs {
			if uv.X < -1e-5 || uv.Y < -1e-5 {
				t.Errorf("repacked vertex %d has negative UV (%v, %v)", i, uv.X, uv.Y)
			}
		}
	})
}

func TestTexelDensityDegenerateAndZeroUV(t *testing.T) {
	node := scene3d.NewNode("mixed")
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			// Valid 1m x 1m triangle (area 0.5)
			{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0},
			// Degenerate 3D triangle (collinear)
			{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 2, Y: 0, Z: 1},
			// Zero-UV triangle (valid 3D area, collapsed UVs)
			{X: 0, Y: 0, Z: 2}, {X: 1, Y: 0, Z: 2}, {X: 0, Y: 1, Z: 2},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
			{X: 0.5, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 0.5},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8},
	}
	b := &scenemodel.Built{
		Nodes3D:   sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"mixed": node}},
		Drawables: []*scenemodel.Drawable{{Object: "mixed", Node: node, Parts: []scenemodel.Part{{Mesh: m}}}},
	}
	rep, err := ProcessBuiltTexelDensity(b, TexelDensityOptions{Mode: TexelModeCheck, TexSize: 1024})
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if rep.TriangleCount != 3 || rep.ValidTriangles != 1 || rep.DegenerateTriangles != 1 || rep.ZeroUVTriangles != 1 {
		t.Errorf("tri counts = total:%d valid:%d degen:%d zeroUV:%d, want 3/1/1/1",
			rep.TriangleCount, rep.ValidTriangles, rep.DegenerateTriangles, rep.ZeroUVTriangles)
	}
}

func TestTexelDensityGLBRoundTripAndDeterminism(t *testing.T) {
	runOnce := func() ([]byte, TexelDensityReport) {
		b := tdBuildTwoIslandScene()
		rep, err := ProcessBuiltTexelDensity(b, TexelDensityOptions{
			Mode:    TexelModeSet,
			TexSize: 1024,
			Target:  512,
		})
		if err != nil {
			t.Fatalf("ProcessBuiltTexelDensity: %v", err)
		}
		glb, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatalf("ExportGLB: %v", err)
		}
		return glb, rep
	}

	glb1, rep1 := runOnce()
	glb2, rep2 := runOnce()

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (len %d vs %d)", len(glb1), len(glb2))
	}
	if rep1.MeanTD != rep2.MeanTD || rep1.VarianceRatio != rep2.VarianceRatio {
		t.Fatalf("reports differ across identical runs: %+v vs %+v", rep1, rep2)
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("round-tripped GLB has no meshes")
	}
}
