package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCraterAllPresets(t *testing.T) {
	presets := []string{"lunar", "meteor", "bomb", "caldera", "alien"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCraterOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCrater(opts)
			if err != nil {
				t.Fatalf("BuildMeshCrater(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			// Crater basin must dip below Y=0 and rim must rise above Y=0.
			if rep.BoundsMin[1] >= 0 {
				t.Fatalf("%s expected crater depression below Y=0, boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0 {
				t.Fatalf("%s expected raised crater rim above Y=0, boundsMax=%v", preset, rep.BoundsMax)
			}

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

			// Verify alien and caldera presets emit glow on floor material, while lunar does not.
			floorMat := built.Drawables[0].Parts[2].Material
			hasFloorGlow := floorMat.Emissive.X > 0 || floorMat.Emissive.Y > 0 || floorMat.Emissive.Z > 0
			if (preset == "alien" || preset == "caldera" || preset == "meteor") && !hasFloorGlow {
				t.Fatalf("%s expected emissive floor material, got %v", preset, floorMat.Emissive)
			}
			if (preset == "lunar" || preset == "bomb") && hasFloorGlow {
				t.Fatalf("%s expected non-emissive floor material, got %v", preset, floorMat.Emissive)
			}
		})
	}
}

func TestBuildCraterParametersAndGeometryScaling(t *testing.T) {
	// Zero ejecta removes accent boulders on lunar preset (leaving 3 terrain submeshes).
	noEjecta := DefaultMeshCraterOptions()
	noEjecta.Preset = "lunar"
	noEjecta.EjectaCount = 0
	_, repNoEjecta, err := BuildMeshCrater(noEjecta)
	if err != nil {
		t.Fatalf("no ejecta: %v", err)
	}
	if repNoEjecta.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes with ejecta=0 on lunar, got %d", repNoEjecta.Submeshes)
	}

	withEjecta := noEjecta
	withEjecta.EjectaCount = 24
	_, repWithEjecta, err := BuildMeshCrater(withEjecta)
	if err != nil {
		t.Fatalf("with ejecta: %v", err)
	}
	if repWithEjecta.Submeshes != 4 || repWithEjecta.Triangles <= repNoEjecta.Triangles {
		t.Fatalf("expected ejecta to add submesh and triangles: with=(%d,%d) without=(%d,%d)",
			repWithEjecta.Submeshes, repWithEjecta.Triangles, repNoEjecta.Submeshes, repNoEjecta.Triangles)
	}

	// Higher rings/segments produce more triangles.
	fine := DefaultMeshCraterOptions()
	fine.Rings = 40
	fine.Segments = 64
	_, repFine, err := BuildMeshCrater(fine)
	if err != nil {
		t.Fatalf("fine grid: %v", err)
	}

	coarse := fine
	coarse.Rings = 12
	coarse.Segments = 16
	_, repCoarse, err := BuildMeshCrater(coarse)
	if err != nil {
		t.Fatalf("coarse grid: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected finer grid to have more triangles: fine=%d coarse=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// Larger radius scales horizontal footprint.
	wide := DefaultMeshCraterOptions()
	wide.Radius = 8.0
	_, repWide, err := BuildMeshCrater(wide)
	if err != nil {
		t.Fatalf("wide crater: %v", err)
	}
	if repWide.BoundsMax[0] <= repCoarse.BoundsMax[0]*1.5 {
		t.Fatalf("expected wider radius to expand X bounds: wide=%v coarse=%v", repWide.BoundsMax[0], repCoarse.BoundsMax[0])
	}
}

func TestBuildCraterDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "crater_a.glb")
	outB := filepath.Join(dir, "crater_b.glb")
	outC := filepath.Join(dir, "crater_c.glb")

	opts := DefaultMeshCraterOptions()
	opts.Preset = "alien"
	opts.Radius = 5.0
	opts.Depth = 1.6
	opts.RimHeight = 0.7
	opts.CentralPeak = 0.6
	opts.EjectaCount = 16
	opts.NoiseAmp = 0.3
	opts.GroundColor = "#2a2e3f"
	opts.RimColor = "#1a1d2b"
	opts.FloorColor = "#00e5ff"
	opts.AccentColor = "#9d4edd"
	opts.Seed = 42

	repA, err := WriteMeshCraterGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCraterGLB A: %v", err)
	}
	repB, err := WriteMeshCraterGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCraterGLB B: %v", err)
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

	// Different seed yields distinct deterministic output.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshCraterGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCraterGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCraterValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCraterOptions)
	}{
		{"bad preset", func(o *MeshCraterOptions) { o.Preset = "sinkhole" }},
		{"zero radius", func(o *MeshCraterOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshCraterOptions) { o.Radius = -2 }},
		{"nan radius", func(o *MeshCraterOptions) { o.Radius = math.NaN() }},
		{"zero depth", func(o *MeshCraterOptions) { o.Depth = 0 }},
		{"neg depth", func(o *MeshCraterOptions) { o.Depth = -1 }},
		{"neg rim height", func(o *MeshCraterOptions) { o.RimHeight = -0.1 }},
		{"central peak low", func(o *MeshCraterOptions) { o.CentralPeak = -0.1 }},
		{"central peak high", func(o *MeshCraterOptions) { o.CentralPeak = 1.5 }},
		{"neg ejecta", func(o *MeshCraterOptions) { o.EjectaCount = -1 }},
		{"high ejecta", func(o *MeshCraterOptions) { o.EjectaCount = 201 }},
		{"low rings", func(o *MeshCraterOptions) { o.Rings = 7 }},
		{"high rings", func(o *MeshCraterOptions) { o.Rings = 97 }},
		{"low segments", func(o *MeshCraterOptions) { o.Segments = 11 }},
		{"high segments", func(o *MeshCraterOptions) { o.Segments = 129 }},
		{"neg noise", func(o *MeshCraterOptions) { o.NoiseAmp = -0.2 }},
		{"high noise", func(o *MeshCraterOptions) { o.NoiseAmp = 1.2 }},
		{"bad ground color", func(o *MeshCraterOptions) { o.GroundColor = "gray" }},
		{"bad rim color", func(o *MeshCraterOptions) { o.RimColor = "#12345" }},
		{"bad floor color", func(o *MeshCraterOptions) { o.FloorColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshCraterOptions) { o.AccentColor = "blue" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCraterOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCrater(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCraterGLB("   ", DefaultMeshCraterOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
