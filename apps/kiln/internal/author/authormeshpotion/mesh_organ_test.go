package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildOrganAllPresets(t *testing.T) {
	presets := []string{"cathedral", "hammond", "baroque", "haunted", "theater"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshOrganOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshOrgan(opts)
			if err != nil {
				t.Fatalf("BuildMeshOrgan(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=5 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-rep.Height) > 0.05 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], rep.Height)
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
		})
	}
}

func TestBuildOrganParameterControls(t *testing.T) {
	// Bench toggle adds geometry.
	withBench := DefaultMeshOrganOptions()
	withBench.Preset = "cathedral"
	withBench.Bench = true
	_, repWith, err := BuildMeshOrgan(withBench)
	if err != nil {
		t.Fatalf("with bench: %v", err)
	}
	noBench := withBench
	noBench.Bench = false
	_, repNo, err := BuildMeshOrgan(noBench)
	if err != nil {
		t.Fatalf("without bench: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected bench to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// More manuals and more pipes add geometry.
	small := DefaultMeshOrganOptions()
	small.Preset = "baroque"
	small.PipeCount = 11
	small.Manuals = 1
	small.Segments = 8
	_, repSmall, err := BuildMeshOrgan(small)
	if err != nil {
		t.Fatalf("small baroque: %v", err)
	}

	large := small
	large.PipeCount = 45
	large.Manuals = 4
	large.Segments = 24
	large.Width = 3.2
	large.Depth = 1.6
	large.Height = 4.5
	_, repLarge, err := BuildMeshOrgan(large)
	if err != nil {
		t.Fatalf("large baroque: %v", err)
	}
	if repLarge.Triangles <= repSmall.Triangles {
		t.Fatalf("expected larger pipe/manual/segment counts to yield more triangles: large=%d small=%d",
			repLarge.Triangles, repSmall.Triangles)
	}
	if math.Abs(repLarge.BoundsMax[1]-4.5) > 0.05 {
		t.Fatalf("custom height mismatch: boundsMax.Y=%v, want ~4.5", repLarge.BoundsMax[1])
	}
}

func TestBuildOrganDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "organ_a.glb")
	outB := filepath.Join(dir, "organ_b.glb")
	outC := filepath.Join(dir, "organ_c.glb")

	opts := DefaultMeshOrganOptions()
	opts.Preset = "haunted"
	opts.WoodColor = "#241816"
	opts.PipeColor = "#5a6068"
	opts.GoldColor = "#886a3a"
	opts.KeyColor = "#ede4ce"
	opts.GlowColor = "#ff7a20"
	opts.Seed = 42

	repA, err := WriteMeshOrganGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshOrganGLB A: %v", err)
	}
	repB, err := WriteMeshOrganGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshOrganGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshOrganGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshOrganGLB C: %v", err)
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
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildOrganValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshOrganOptions)
	}{
		{"bad preset", func(o *MeshOrganOptions) { o.Preset = "harpsichord" }},
		{"neg width", func(o *MeshOrganOptions) { o.Width = -1 }},
		{"nan width", func(o *MeshOrganOptions) { o.Width = math.NaN() }},
		{"neg depth", func(o *MeshOrganOptions) { o.Depth = -0.5 }},
		{"inf height", func(o *MeshOrganOptions) { o.Height = math.Inf(1) }},
		{"low pipe count", func(o *MeshOrganOptions) { o.PipeCount = 3 }},
		{"high pipe count", func(o *MeshOrganOptions) { o.PipeCount = 97 }},
		{"high manuals", func(o *MeshOrganOptions) { o.Manuals = 6 }},
		{"low segments", func(o *MeshOrganOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshOrganOptions) { o.Segments = 49 }},
		{"bad wood color", func(o *MeshOrganOptions) { o.WoodColor = "oak" }},
		{"bad pipe color", func(o *MeshOrganOptions) { o.PipeColor = "#12345" }},
		{"bad gold color", func(o *MeshOrganOptions) { o.GoldColor = "#zzzzzz" }},
		{"bad key color", func(o *MeshOrganOptions) { o.KeyColor = "ivory" }},
		{"bad glow color", func(o *MeshOrganOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshOrganOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshOrgan(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshOrganGLB("   ", DefaultMeshOrganOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
