package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTempleAllPresets(t *testing.T) {
	presets := []string{"greek", "mayan", "egyptian", "asian", "ruined"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTempleOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshTemple(opts)
			if err != nil {
				t.Fatalf("BuildMeshTemple(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.15 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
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

			if preset == "ruined" {
				accentMat := built.Drawables[0].Parts[3].Material
				if accentMat.Emissive.X <= 0 && accentMat.Emissive.Y <= 0 && accentMat.Emissive.Z <= 0 {
					t.Fatalf("ruined altar accent expected emissive glow, got %v", accentMat.Emissive)
				}
			}
		})
	}
}

func TestBuildTempleParameters(t *testing.T) {
	base := DefaultMeshTempleOptions()
	base.Preset = "greek"
	base.ColumnsX = 4
	base.ColumnsZ = 6
	base.Steps = 2
	base.Segments = 8
	_, repBase, err := BuildMeshTemple(base)
	if err != nil {
		t.Fatalf("base greek: %v", err)
	}

	dense := base
	dense.ColumnsX = 8
	dense.ColumnsZ = 14
	dense.Steps = 6
	dense.Segments = 24
	dense.Width = 16
	dense.Length = 24
	dense.Height = 12
	_, repDense, err := BuildMeshTemple(dense)
	if err != nil {
		t.Fatalf("dense greek: %v", err)
	}
	if repDense.Triangles <= repBase.Triangles {
		t.Fatalf("expected denser temple to have more triangles: dense=%d base=%d", repDense.Triangles, repBase.Triangles)
	}
	if math.Abs(repDense.BoundsMax[1]-12.0) > 0.15 {
		t.Fatalf("dense height mismatch: maxY=%v want ~12", repDense.BoundsMax[1])
	}

	damaged := DefaultMeshTempleOptions()
	damaged.Preset = "greek"
	damaged.Damage = 0.85
	damaged.Seed = 5
	_, repDamaged, err := BuildMeshTemple(damaged)
	if err != nil {
		t.Fatalf("damaged greek: %v", err)
	}
	if repDamaged.Triangles <= 0 {
		t.Fatalf("expected geometry on damaged greek temple")
	}
}

func TestBuildTempleDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "temple_a.glb")
	outB := filepath.Join(dir, "temple_b.glb")
	outC := filepath.Join(dir, "temple_c.glb")

	opts := DefaultMeshTempleOptions()
	opts.Preset = "ruined"
	opts.Damage = 0.7
	opts.StoneColor = "#9aa098"
	opts.RoofColor = "#687066"
	opts.TrimColor = "#3d6b38"
	opts.AccentColor = "#40f0d8"
	opts.Seed = 42

	repA, err := WriteMeshTempleGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTempleGLB A: %v", err)
	}
	repB, err := WriteMeshTempleGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTempleGLB B: %v", err)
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
	if _, err := WriteMeshTempleGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTempleGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct ruined GLB bytes")
	}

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

func TestBuildTempleValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTempleOptions)
	}{
		{"bad preset", func(o *MeshTempleOptions) { o.Preset = "atlantis" }},
		{"zero length", func(o *MeshTempleOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshTempleOptions) { o.Width = -2 }},
		{"nan height", func(o *MeshTempleOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshTempleOptions) { o.Length = math.Inf(1) }},
		{"low columnsX", func(o *MeshTempleOptions) { o.ColumnsX = 1 }},
		{"high columnsX", func(o *MeshTempleOptions) { o.ColumnsX = 17 }},
		{"low columnsZ", func(o *MeshTempleOptions) { o.ColumnsZ = 1 }},
		{"high columnsZ", func(o *MeshTempleOptions) { o.ColumnsZ = 25 }},
		{"low steps", func(o *MeshTempleOptions) { o.Steps = 0 }},
		{"high steps", func(o *MeshTempleOptions) { o.Steps = 13 }},
		{"neg damage", func(o *MeshTempleOptions) { o.Damage = -0.1 }},
		{"high damage", func(o *MeshTempleOptions) { o.Damage = 1.1 }},
		{"nan damage", func(o *MeshTempleOptions) { o.Damage = math.NaN() }},
		{"low segments", func(o *MeshTempleOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshTempleOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshTempleOptions) { o.StoneColor = "marble" }},
		{"bad roof color", func(o *MeshTempleOptions) { o.RoofColor = "#12345" }},
		{"bad trim color", func(o *MeshTempleOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshTempleOptions) { o.AccentColor = "blue" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTempleOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTemple(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTempleGLB("   ", DefaultMeshTempleOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
