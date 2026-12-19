package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildShrineAllPresets(t *testing.T) {
	presets := []string{"shinto", "wayside", "waypoint", "forest", "oasis"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshShrineOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshShrine(opts)
			if err != nil {
				t.Fatalf("BuildMeshShrine(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.05 {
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

			// Verify emissive glow material has non-zero emissive output.
			glowPart := built.Drawables[0].Parts[3]
			if glowPart.Material.Name != "shrine_glow" {
				t.Fatalf("%s expected 4th part to be shrine_glow, got %q", preset, glowPart.Material.Name)
			}
			em := glowPart.Material.Emissive
			if em.X+em.Y+em.Z <= 0 {
				t.Fatalf("%s expected positive emissive on shrine_glow, got %v", preset, em)
			}
		})
	}
}

func TestBuildShrineParametersAffectGeometry(t *testing.T) {
	base := DefaultMeshShrineOptions()
	base.Preset = "shinto"
	base.Steps = 0
	base.LanternCount = 0
	base.Segments = 8
	_, repBase, err := BuildMeshShrine(base)
	if err != nil {
		t.Fatalf("base shinto: %v", err)
	}

	moreSteps := base
	moreSteps.Steps = 5
	_, repSteps, err := BuildMeshShrine(moreSteps)
	if err != nil {
		t.Fatalf("more steps: %v", err)
	}
	if repSteps.Triangles <= repBase.Triangles {
		t.Fatalf("expected steps to add geometry: base=%d steps=%d", repBase.Triangles, repSteps.Triangles)
	}

	moreLanterns := base
	moreLanterns.LanternCount = 4
	_, repLanterns, err := BuildMeshShrine(moreLanterns)
	if err != nil {
		t.Fatalf("more lanterns: %v", err)
	}
	if repLanterns.Triangles <= repBase.Triangles {
		t.Fatalf("expected lanterns to add geometry: base=%d lanterns=%d", repBase.Triangles, repLanterns.Triangles)
	}

	moreSegs := base
	moreSegs.Segments = 28
	_, repSegs, err := BuildMeshShrine(moreSegs)
	if err != nil {
		t.Fatalf("more segments: %v", err)
	}
	if repSegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to add geometry: seg8=%d seg28=%d", repBase.Triangles, repSegs.Triangles)
	}
}

func TestBuildShrineDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "shrine_a.glb")
	outB := filepath.Join(dir, "shrine_b.glb")
	outC := filepath.Join(dir, "shrine_c.glb")

	opts := DefaultMeshShrineOptions()
	opts.Preset = "forest"
	opts.StoneColor = "#7e8078"
	opts.WoodColor = "#5a3d28"
	opts.RoofColor = "#3c5f34"
	opts.GlowColor = "#66ffcc"
	opts.Seed = 42

	repA, err := WriteMeshShrineGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshShrineGLB A: %v", err)
	}
	repB, err := WriteMeshShrineGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshShrineGLB B: %v", err)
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
	if _, err := WriteMeshShrineGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshShrineGLB C: %v", err)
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
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildShrineValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshShrineOptions)
	}{
		{"bad preset", func(o *MeshShrineOptions) { o.Preset = "cathedral" }},
		{"zero width", func(o *MeshShrineOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshShrineOptions) { o.Depth = -1 }},
		{"nan height", func(o *MeshShrineOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshShrineOptions) { o.Height = math.Inf(1) }},
		{"neg steps", func(o *MeshShrineOptions) { o.Steps = -1 }},
		{"high steps", func(o *MeshShrineOptions) { o.Steps = 9 }},
		{"neg lanterns", func(o *MeshShrineOptions) { o.LanternCount = -1 }},
		{"high lanterns", func(o *MeshShrineOptions) { o.LanternCount = 7 }},
		{"low segments", func(o *MeshShrineOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshShrineOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshShrineOptions) { o.StoneColor = "gray" }},
		{"bad wood color", func(o *MeshShrineOptions) { o.WoodColor = "#12345" }},
		{"bad roof color", func(o *MeshShrineOptions) { o.RoofColor = "#zzzzzz" }},
		{"bad glow color", func(o *MeshShrineOptions) { o.GlowColor = "gold" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshShrineOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshShrine(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshShrineGLB("   ", DefaultMeshShrineOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
