package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBankAllPresets(t *testing.T) {
	presets := []string{"classical", "frontier", "artdeco", "vault", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			w, d, h, cols, steps := MeshBankPresetDefaults(preset)
			opts := DefaultMeshBankOptions()
			opts.Preset = preset
			opts.Width = w
			opts.Depth = d
			opts.Height = h
			opts.Columns = cols
			opts.Steps = steps

			built, rep, err := BuildMeshBank(opts)
			if err != nil {
				t.Fatalf("BuildMeshBank(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 material submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < h*0.95 {
				t.Fatalf("%s height too short: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], h*0.95)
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

func TestBuildBankParametersAndVaultOpen(t *testing.T) {
	// More columns and segments should increase classical bank geometry.
	base := DefaultMeshBankOptions()
	base.Preset = "classical"
	base.Columns = 4
	base.Steps = 3
	base.Segments = 12
	_, repBase, err := BuildMeshBank(base)
	if err != nil {
		t.Fatalf("base classical: %v", err)
	}

	detailed := base
	detailed.Columns = 8
	detailed.Steps = 7
	detailed.Segments = 32
	_, repDet, err := BuildMeshBank(detailed)
	if err != nil {
		t.Fatalf("detailed classical: %v", err)
	}
	if repDet.Triangles <= repBase.Triangles || repDet.Vertices <= repBase.Vertices {
		t.Fatalf("expected more columns/steps/segments to add geometry: base=(%d,%d) det=(%d,%d)",
			repBase.Vertices, repBase.Triangles, repDet.Vertices, repDet.Triangles)
	}

	// Swinging vault door open should extend the +Z bounding box compared to closed.
	w, d, h, cols, steps := MeshBankPresetDefaults("vault")
	closed := DefaultMeshBankOptions()
	closed.Preset = "vault"
	closed.Width, closed.Depth, closed.Height = w, d, h
	closed.Columns, closed.Steps = cols, steps
	closed.VaultOpen = 0.0
	_, repClosed, err := BuildMeshBank(closed)
	if err != nil {
		t.Fatalf("vault closed: %v", err)
	}

	opened := closed
	opened.VaultOpen = 0.85
	_, repOpen, err := BuildMeshBank(opened)
	if err != nil {
		t.Fatalf("vault open: %v", err)
	}
	if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.5 {
		t.Fatalf("expected open vault door to swing forward in +Z: closed=%v open=%v",
			repClosed.BoundsMax, repOpen.BoundsMax)
	}
}

func TestBuildBankDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bank_a.glb")
	outB := filepath.Join(dir, "bank_b.glb")
	outC := filepath.Join(dir, "bank_c.glb")

	opts := DefaultMeshBankOptions()
	opts.Preset = "cyberpunk"
	opts.StoneColor = "#20242c"
	opts.MetalColor = "#3c4654"
	opts.GoldColor = "#e2ad32"
	opts.GlassColor = "#1a3c4d"
	opts.AccentColor = "#1ce8ff"
	opts.Seed = 42

	repA, err := WriteMeshBankGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBankGLB A: %v", err)
	}
	repB, err := WriteMeshBankGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBankGLB B: %v", err)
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
	if _, err := WriteMeshBankGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBankGLB C: %v", err)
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildBankValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBankOptions)
	}{
		{"bad preset", func(o *MeshBankOptions) { o.Preset = "castle" }},
		{"zero width", func(o *MeshBankOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshBankOptions) { o.Depth = -2 }},
		{"nan height", func(o *MeshBankOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshBankOptions) { o.Height = math.Inf(1) }},
		{"low columns", func(o *MeshBankOptions) { o.Columns = 1 }},
		{"high columns", func(o *MeshBankOptions) { o.Columns = 17 }},
		{"low steps", func(o *MeshBankOptions) { o.Steps = 0 }},
		{"high steps", func(o *MeshBankOptions) { o.Steps = 13 }},
		{"neg vault open", func(o *MeshBankOptions) { o.VaultOpen = -0.1 }},
		{"over vault open", func(o *MeshBankOptions) { o.VaultOpen = 1.2 }},
		{"low segments", func(o *MeshBankOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshBankOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshBankOptions) { o.StoneColor = "marble" }},
		{"bad metal color", func(o *MeshBankOptions) { o.MetalColor = "#12345" }},
		{"bad gold color", func(o *MeshBankOptions) { o.GoldColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshBankOptions) { o.GlassColor = "blue" }},
		{"bad accent color", func(o *MeshBankOptions) { o.AccentColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBankOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBank(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBankGLB("   ", DefaultMeshBankOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
