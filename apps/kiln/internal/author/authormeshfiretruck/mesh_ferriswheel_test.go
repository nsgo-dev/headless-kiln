package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildFerrisWheelAllPresets(t *testing.T) {
	presets := []string{"carnival", "observation", "vintage", "abandoned", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshFerrisWheelOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshFerrisWheel(opts)
			if err != nil {
				t.Fatalf("BuildMeshFerrisWheel(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if len(rep.Materials) != 6 {
				t.Fatalf("expected 6 materials for %s, got %v", preset, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.HubHeight+rep.Radius-0.1 {
				t.Fatalf("%s top height too low: boundsMax.Y=%v, hubHeight+radius=%v",
					preset, rep.BoundsMax[1], rep.HubHeight+rep.Radius)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}

			if preset == "abandoned" {
				if hasEmissive {
					t.Fatalf("abandoned preset should have unlit/non-emissive lights")
				}
			} else {
				if !hasEmissive {
					t.Fatalf("%s preset should have emissive lights", preset)
				}
			}
		})
	}
}

func TestBuildFerrisWheelOptionsAndScaling(t *testing.T) {
	base := DefaultMeshFerrisWheelOptions()
	base.Preset = "carnival"
	base.Radius = 8.0
	base.HubHeight = 10.5
	base.Gondolas = 8
	base.Spokes = 8
	base.Segments = 10
	_, repBase, err := BuildMeshFerrisWheel(base)
	if err != nil {
		t.Fatalf("base carnival: %v", err)
	}
	if repBase.Radius != 8.0 || repBase.HubHeight != 10.5 || repBase.Gondolas != 8 || repBase.Spokes != 8 {
		t.Fatalf("unexpected base report: %+v", repBase)
	}

	dense := base
	dense.Gondolas = 18
	dense.Spokes = 18
	dense.Segments = 20
	_, repDense, err := BuildMeshFerrisWheel(dense)
	if err != nil {
		t.Fatalf("dense carnival: %v", err)
	}
	if repDense.Triangles <= repBase.Triangles {
		t.Fatalf("expected denser options to produce more triangles: dense=%d base=%d", repDense.Triangles, repBase.Triangles)
	}

	// WheelAngle rotates spokes and gondola attachment points while remaining grounded.
	rot := base
	rot.WheelAngle = 15.0
	b0, _, err := BuildMeshFerrisWheel(base)
	if err != nil {
		t.Fatalf("rot base: %v", err)
	}
	b1, repRot, err := BuildMeshFerrisWheel(rot)
	if err != nil {
		t.Fatalf("rot 15deg: %v", err)
	}
	if math.Abs(repRot.BoundsMin[1]) > 1e-4 {
		t.Fatalf("rotated wheel not grounded: boundsMin=%v", repRot.BoundsMin)
	}
	if b0.Drawables[0].Parts[2].Mesh.Positions[0] == b1.Drawables[0].Parts[2].Mesh.Positions[0] {
		t.Fatalf("expected wheel-angle to move gondola vertices")
	}
}

func TestBuildFerrisWheelDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "wheel_a.glb")
	outB := filepath.Join(dir, "wheel_b.glb")
	outC := filepath.Join(dir, "wheel_c.glb")

	opts := DefaultMeshFerrisWheelOptions()
	opts.Preset = "abandoned"
	opts.FrameColor = "#554433"
	opts.RimColor = "#774422"
	opts.GondolaColor = "#ccaa33"
	opts.LightColor = "#444444"
	opts.DeckColor = "#666655"
	opts.Seed = 42

	repA, err := WriteMeshFerrisWheelGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshFerrisWheelGLB A: %v", err)
	}
	repB, err := WriteMeshFerrisWheelGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshFerrisWheelGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	// Different seed changes abandoned decay pattern deterministically.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshFerrisWheelGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshFerrisWheelGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed on abandoned preset to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildFerrisWheelValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshFerrisWheelOptions)
	}{
		{"bad preset", func(o *MeshFerrisWheelOptions) { o.Preset = "carousel" }},
		{"tiny radius", func(o *MeshFerrisWheelOptions) { o.Radius = 1.0 }},
		{"huge radius", func(o *MeshFerrisWheelOptions) { o.Radius = 90.0 }},
		{"nan radius", func(o *MeshFerrisWheelOptions) { o.Radius = math.NaN() }},
		{"low hub height", func(o *MeshFerrisWheelOptions) { o.Radius = 10.0; o.HubHeight = 10.5 }},
		{"huge hub height", func(o *MeshFerrisWheelOptions) { o.HubHeight = 120.0 }},
		{"inf wheel angle", func(o *MeshFerrisWheelOptions) { o.WheelAngle = math.Inf(1) }},
		{"low gondolas", func(o *MeshFerrisWheelOptions) { o.Gondolas = 2 }},
		{"high gondolas", func(o *MeshFerrisWheelOptions) { o.Gondolas = 60 }},
		{"low spokes", func(o *MeshFerrisWheelOptions) { o.Spokes = 3 }},
		{"high spokes", func(o *MeshFerrisWheelOptions) { o.Spokes = 60 }},
		{"low segments", func(o *MeshFerrisWheelOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshFerrisWheelOptions) { o.Segments = 40 }},
		{"bad frame color", func(o *MeshFerrisWheelOptions) { o.FrameColor = "white" }},
		{"bad rim color", func(o *MeshFerrisWheelOptions) { o.RimColor = "#12345" }},
		{"bad gondola color", func(o *MeshFerrisWheelOptions) { o.GondolaColor = "#zzzzzz" }},
		{"bad light color", func(o *MeshFerrisWheelOptions) { o.LightColor = "warm" }},
		{"bad deck color", func(o *MeshFerrisWheelOptions) { o.DeckColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFerrisWheelOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshFerrisWheel(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshFerrisWheelGLB("   ", DefaultMeshFerrisWheelOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
