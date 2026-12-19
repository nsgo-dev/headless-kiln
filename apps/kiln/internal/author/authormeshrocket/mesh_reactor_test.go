package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildReactorAllPresets(t *testing.T) {
	presets := []string{"tokamak", "warp", "fission", "arcane", "compact"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshReactorOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshReactor(opts)
			if err != nil {
				t.Fatalf("BuildMeshReactor(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-2 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
			}

			sawEmissiveCore := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "reactor_core" {
					e := part.Material.Emissive
					if e.X > 0 || e.Y > 0 || e.Z > 0 {
						sawEmissiveCore = true
					}
				}
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d (%s) is empty", preset, pi, part.Material.Name)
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
			if !sawEmissiveCore {
				t.Fatalf("%s missing emissive reactor_core material", preset)
			}
		})
	}
}

func TestBuildReactorParameters(t *testing.T) {
	base := DefaultMeshReactorOptions()
	base.Preset = "tokamak"
	base.CoilCount = 8
	base.PipeCount = 4
	base.Rings = 3
	base.Segments = 16
	_, repBase, err := BuildMeshReactor(base)
	if err != nil {
		t.Fatalf("base tokamak: %v", err)
	}

	moreCoils := base
	moreCoils.CoilCount = 18
	_, repCoils, err := BuildMeshReactor(moreCoils)
	if err != nil {
		t.Fatalf("more coils: %v", err)
	}
	if repCoils.Triangles <= repBase.Triangles {
		t.Fatalf("expected more coils to increase triangles: coils18=%d coils8=%d", repCoils.Triangles, repBase.Triangles)
	}

	morePipes := base
	morePipes.PipeCount = 10
	_, repPipes, err := BuildMeshReactor(morePipes)
	if err != nil {
		t.Fatalf("more pipes: %v", err)
	}
	if repPipes.Triangles <= repBase.Triangles {
		t.Fatalf("expected more pipes to increase triangles: pipes10=%d pipes4=%d", repPipes.Triangles, repBase.Triangles)
	}

	moreRings := base
	moreRings.Rings = 8
	_, repRings, err := BuildMeshReactor(moreRings)
	if err != nil {
		t.Fatalf("more rings: %v", err)
	}
	if repRings.Triangles <= repBase.Triangles {
		t.Fatalf("expected more rings to increase triangles: rings8=%d rings3=%d", repRings.Triangles, repBase.Triangles)
	}

	scaled := DefaultMeshReactorOptions()
	scaled.Preset = "warp"
	scaled.Radius = 2.4
	scaled.Height = 5.5
	scaled.Segments = 32
	_, repScaled, err := BuildMeshReactor(scaled)
	if err != nil {
		t.Fatalf("scaled warp: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 || math.Abs(repScaled.BoundsMax[1]-5.5) > 1e-2 {
		t.Fatalf("scaled warp height mismatch: min=%v max=%v", repScaled.BoundsMin, repScaled.BoundsMax)
	}
	if repScaled.BoundsMax[0] < 2.0 {
		t.Fatalf("expected scaled warp radius to expand X bounds, got max.X=%v", repScaled.BoundsMax[0])
	}
}

func TestBuildReactorDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "reactor_a.glb")
	outB := filepath.Join(dir, "reactor_b.glb")
	outC := filepath.Join(dir, "reactor_c.glb")

	opts := DefaultMeshReactorOptions()
	opts.Preset = "arcane"
	opts.MetalColor = "#2c303a"
	opts.CoreColor = "#a855f7"
	opts.TrimColor = "#c9963e"
	opts.HazardColor = "#f5c542"
	opts.Seed = 42

	repA, err := WriteMeshReactorGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshReactorGLB A: %v", err)
	}
	repB, err := WriteMeshReactorGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshReactorGLB B: %v", err)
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
	if _, err := WriteMeshReactorGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshReactorGLB C: %v", err)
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildReactorValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshReactorOptions)
	}{
		{"bad preset", func(o *MeshReactorOptions) { o.Preset = "solar" }},
		{"zero radius", func(o *MeshReactorOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshReactorOptions) { o.Radius = -1 }},
		{"nan radius", func(o *MeshReactorOptions) { o.Radius = math.NaN() }},
		{"zero height", func(o *MeshReactorOptions) { o.Height = 0 }},
		{"inf height", func(o *MeshReactorOptions) { o.Height = math.Inf(1) }},
		{"low coils", func(o *MeshReactorOptions) { o.CoilCount = 3 }},
		{"high coils", func(o *MeshReactorOptions) { o.CoilCount = 33 }},
		{"low pipes", func(o *MeshReactorOptions) { o.PipeCount = 1 }},
		{"high pipes", func(o *MeshReactorOptions) { o.PipeCount = 17 }},
		{"low rings", func(o *MeshReactorOptions) { o.Rings = 1 }},
		{"high rings", func(o *MeshReactorOptions) { o.Rings = 17 }},
		{"low segments", func(o *MeshReactorOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshReactorOptions) { o.Segments = 65 }},
		{"bad metal color", func(o *MeshReactorOptions) { o.MetalColor = "steel" }},
		{"bad core color", func(o *MeshReactorOptions) { o.CoreColor = "#12345" }},
		{"bad trim color", func(o *MeshReactorOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad hazard color", func(o *MeshReactorOptions) { o.HazardColor = "yellow" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshReactorOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshReactor(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshReactorGLB("   ", DefaultMeshReactorOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
