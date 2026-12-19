package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildMausoleumAllPresets(t *testing.T) {
	presets := []string{"classical", "gothic", "egyptian", "rotunda", "ruined"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshMausoleumOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMausoleum(opts)
			if err != nil {
				t.Fatalf("BuildMeshMausoleum(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.25 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "mausoleum_glow" && part.Material.Emissive != (math3d.Vec3{}) {
					foundEmissive = true
				}
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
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
			if !foundEmissive {
				t.Fatalf("%s expected emissive mausoleum_glow material", preset)
			}
		})
	}
}

func TestBuildMausoleumParameters(t *testing.T) {
	base := DefaultMeshMausoleumOptions()
	base.Preset = "classical"
	base.Steps = 2
	base.Columns = 2
	base.Segments = 10
	_, repBase, err := BuildMeshMausoleum(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	rich := base
	rich.Steps = 5
	rich.Columns = 6
	rich.Segments = 24
	rich.DoorOpen = 0.75
	rich.Width = 7.4
	rich.Depth = 9.0
	rich.Height = 6.8
	_, repRich, err := BuildMeshMausoleum(rich)
	if err != nil {
		t.Fatalf("rich: %v", err)
	}

	if repRich.Triangles <= repBase.Triangles || repRich.Vertices <= repBase.Vertices {
		t.Fatalf("expected more steps/columns/segments to increase geometry: rich=(%d,%d) base=(%d,%d)",
			repRich.Vertices, repRich.Triangles, repBase.Vertices, repBase.Triangles)
	}
	if math.Abs(repRich.BoundsMax[1]-6.8) > 0.25 {
		t.Fatalf("rich height mismatch: got %v, want ~6.8", repRich.BoundsMax[1])
	}
}

func TestBuildMausoleumDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "ruined_a.glb")
	outB := filepath.Join(dir, "ruined_b.glb")
	outC := filepath.Join(dir, "ruined_c.glb")

	opts := DefaultMeshMausoleumOptions()
	opts.Preset = "ruined"
	opts.StoneColor = "#757870"
	opts.RoofColor = "#33383e"
	opts.MetalColor = "#423228"
	opts.AccentColor = "#446635"
	opts.GlowColor = "#55ffaa"
	opts.Seed = 42

	repA, err := WriteMeshMausoleumGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMausoleumGLB A: %v", err)
	}
	repB, err := WriteMeshMausoleumGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMausoleumGLB B: %v", err)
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
	optsDiff.Seed = 1337
	if _, err := WriteMeshMausoleumGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMausoleumGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes for ruined preset")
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

func TestBuildMausoleumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMausoleumOptions)
	}{
		{"bad preset", func(o *MeshMausoleumOptions) { o.Preset = "pyramid" }},
		{"zero width", func(o *MeshMausoleumOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshMausoleumOptions) { o.Depth = -3 }},
		{"nan height", func(o *MeshMausoleumOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshMausoleumOptions) { o.Height = math.Inf(1) }},
		{"low steps", func(o *MeshMausoleumOptions) { o.Steps = 0 }},
		{"high steps", func(o *MeshMausoleumOptions) { o.Steps = 9 }},
		{"low columns", func(o *MeshMausoleumOptions) { o.Columns = 1 }},
		{"high columns", func(o *MeshMausoleumOptions) { o.Columns = 17 }},
		{"neg door open", func(o *MeshMausoleumOptions) { o.DoorOpen = -0.1 }},
		{"high door open", func(o *MeshMausoleumOptions) { o.DoorOpen = 1.1 }},
		{"low segments", func(o *MeshMausoleumOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshMausoleumOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshMausoleumOptions) { o.StoneColor = "marble" }},
		{"bad roof color", func(o *MeshMausoleumOptions) { o.RoofColor = "#12345" }},
		{"bad metal color", func(o *MeshMausoleumOptions) { o.MetalColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshMausoleumOptions) { o.AccentColor = "gold" }},
		{"bad glow color", func(o *MeshMausoleumOptions) { o.GlowColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMausoleumOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMausoleum(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMausoleumGLB("   ", DefaultMeshMausoleumOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
