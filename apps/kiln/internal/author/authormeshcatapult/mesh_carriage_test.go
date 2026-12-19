package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildCarriageAllPresets(t *testing.T) {
	for _, preset := range MeshCarriagePresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCarriageOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCarriage(opts)
			if err != nil {
				t.Fatalf("BuildMeshCarriage(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s expected at least 5 PBR submeshes, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s empty geometry: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly low height: boundsMax=%v", preset, rep.BoundsMax)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d position[%d] non-finite: %v", preset, pi, i, p)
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
				if part.Material.Emissive != (math3d.Vec3{}) {
					foundEmissive = true
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected emissive carriage_light material when lanterns=true", preset)
			}
		})
	}
}

func TestBuildCarriageParameters(t *testing.T) {
	// Lanterns toggle reduces triangles and removes emissive lamp mesh on landau.
	withLanterns := DefaultMeshCarriageOptions()
	withLanterns.Preset = MeshCarriagePresetLandau
	withLanterns.Lanterns = true
	_, repWith, err := BuildMeshCarriage(withLanterns)
	if err != nil {
		t.Fatalf("with lanterns: %v", err)
	}

	noLanterns := withLanterns
	noLanterns.Lanterns = false
	_, repNo, err := BuildMeshCarriage(noLanterns)
	if err != nil {
		t.Fatalf("without lanterns: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected lanterns to add geometry: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}
	if repWith.Submeshes <= repNo.Submeshes {
		t.Fatalf("expected lanterns=false on landau to omit carriage_light submesh: with=%d without=%d", repWith.Submeshes, repNo.Submeshes)
	}

	// Spokes and segments increase triangle count.
	coarse := DefaultMeshCarriageOptions()
	coarse.Preset = MeshCarriagePresetImperial
	coarse.Spokes = 8
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshCarriage(coarse)
	if err != nil {
		t.Fatalf("coarse imperial: %v", err)
	}

	dense := coarse
	dense.Spokes = 20
	dense.Segments = 24
	_, repDense, err := BuildMeshCarriage(dense)
	if err != nil {
		t.Fatalf("dense imperial: %v", err)
	}
	if repDense.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher spokes/segments to yield more triangles: dense=%d coarse=%d", repDense.Triangles, repCoarse.Triangles)
	}

	// HoodOpen changes bounds/geometry on hansom doors.
	closed := DefaultMeshCarriageOptions()
	closed.Preset = MeshCarriagePresetHansom
	closed.HoodOpen = 0.0
	bClosed, _, err := BuildMeshCarriage(closed)
	if err != nil {
		t.Fatalf("closed hansom: %v", err)
	}
	opened := closed
	opened.HoodOpen = 1.0
	bOpened, _, err := BuildMeshCarriage(opened)
	if err != nil {
		t.Fatalf("opened hansom: %v", err)
	}
	posClosed := bClosed.Drawables[0].Parts[0].Mesh.Positions
	posOpened := bOpened.Drawables[0].Parts[0].Mesh.Positions
	changed := len(posClosed) != len(posOpened)
	if !changed {
		for i := range posClosed {
			if posClosed[i] != posOpened[i] {
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatalf("expected hood-open=0 and hood-open=1 to alter hansom door geometry")
	}

	// Custom dimensions and wheel radii are respected.
	custom := DefaultMeshCarriageOptions()
	custom.Preset = MeshCarriagePresetNoble
	custom.Length = 4.5
	custom.Width = 2.3
	custom.Height = 2.8
	custom.RearWheelRadius = 0.85
	custom.FrontWheelRadius = 0.58
	_, repCustom, err := BuildMeshCarriage(custom)
	if err != nil {
		t.Fatalf("custom noble: %v", err)
	}
	if repCustom.Length != 4.5 || repCustom.Width != 2.3 || repCustom.Height != 2.8 ||
		repCustom.RearWheelRadius != 0.85 || repCustom.FrontWheelRadius != 0.58 {
		t.Fatalf("unexpected custom report dimensions: %+v", repCustom)
	}
}

func TestBuildCarriageDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "carriage_a.glb")
	outB := filepath.Join(dir, "carriage_b.glb")
	outC := filepath.Join(dir, "carriage_c.glb")

	opts := DefaultMeshCarriageOptions()
	opts.Preset = MeshCarriagePresetFairytale
	opts.BodyColor = "#fff8ee"
	opts.TrimColor = "#f0c84b"
	opts.SeatColor = "#2a4ca0"
	opts.WoodColor = "#d0a840"
	opts.IronColor = "#c49e38"
	opts.LightColor = "#ffea99"
	opts.Seed = 42

	repA, err := WriteMeshCarriageGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCarriageGLB A: %v", err)
	}
	repB, err := WriteMeshCarriageGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCarriageGLB B: %v", err)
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

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshCarriageGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCarriageGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in fairytale GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCarriageValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCarriageOptions)
	}{
		{"bad preset", func(o *MeshCarriageOptions) { o.Preset = "sports" }},
		{"low length", func(o *MeshCarriageOptions) { o.Length = 0.5 }},
		{"high length", func(o *MeshCarriageOptions) { o.Length = 15.0 }},
		{"low width", func(o *MeshCarriageOptions) { o.Width = 0.4 }},
		{"high width", func(o *MeshCarriageOptions) { o.Width = 6.0 }},
		{"low height", func(o *MeshCarriageOptions) { o.Height = 0.5 }},
		{"high height", func(o *MeshCarriageOptions) { o.Height = 8.0 }},
		{"low rear wheel", func(o *MeshCarriageOptions) { o.RearWheelRadius = 0.1 }},
		{"high rear wheel", func(o *MeshCarriageOptions) { o.RearWheelRadius = 2.0 }},
		{"low front wheel", func(o *MeshCarriageOptions) { o.FrontWheelRadius = 0.1 }},
		{"high front wheel", func(o *MeshCarriageOptions) { o.FrontWheelRadius = 2.0 }},
		{"low spokes", func(o *MeshCarriageOptions) { o.Spokes = 4 }},
		{"high spokes", func(o *MeshCarriageOptions) { o.Spokes = 30 }},
		{"neg hood open", func(o *MeshCarriageOptions) { o.HoodOpen = -0.1 }},
		{"high hood open", func(o *MeshCarriageOptions) { o.HoodOpen = 1.2 }},
		{"low segments", func(o *MeshCarriageOptions) { o.Segments = 6 }},
		{"high segments", func(o *MeshCarriageOptions) { o.Segments = 64 }},
		{"bad body color", func(o *MeshCarriageOptions) { o.BodyColor = "navy" }},
		{"bad trim color", func(o *MeshCarriageOptions) { o.TrimColor = "#12345" }},
		{"bad seat color", func(o *MeshCarriageOptions) { o.SeatColor = "#gggggg" }},
		{"bad wood color", func(o *MeshCarriageOptions) { o.WoodColor = "oak" }},
		{"bad iron color", func(o *MeshCarriageOptions) { o.IronColor = "black" }},
		{"bad light color", func(o *MeshCarriageOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCarriageOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCarriage(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCarriageGLB("   ", DefaultMeshCarriageOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
