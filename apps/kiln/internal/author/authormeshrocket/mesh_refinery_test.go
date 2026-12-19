package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildRefineryAllPresets(t *testing.T) {
	presets := []string{"petrochem", "offshore", "scifi", "smelter", "rusted"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshRefineryOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshRefinery(opts)
			if err != nil {
				t.Fatalf("BuildMeshRefinery(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.TowerHeight) > 0.25 {
				t.Fatalf("%s tower height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.TowerHeight)
			}

			hasEmissive := false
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
				if part.Material.Name == "refinery_flame" {
					em := part.Material.Emissive
					if em.X > 0 || em.Y > 0 || em.Z > 0 {
						hasEmissive = true
					}
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected positive emissive on refinery_flame material", preset)
			}
		})
	}
}

func TestBuildRefineryParamVariations(t *testing.T) {
	base := DefaultMeshRefineryOptions()
	base.Towers = 1
	base.Tanks = 1
	base.PipeCount = 1
	base.Segments = 10
	_, repBase, err := BuildMeshRefinery(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	moreTowers := base
	moreTowers.Towers = 4
	_, repTowers, err := BuildMeshRefinery(moreTowers)
	if err != nil {
		t.Fatalf("moreTowers: %v", err)
	}
	if repTowers.Triangles <= repBase.Triangles {
		t.Fatalf("expected more towers to add triangles: 4=%d vs 1=%d", repTowers.Triangles, repBase.Triangles)
	}

	moreTanks := base
	moreTanks.Tanks = 4
	_, repTanks, err := BuildMeshRefinery(moreTanks)
	if err != nil {
		t.Fatalf("moreTanks: %v", err)
	}
	if repTanks.Triangles <= repBase.Triangles {
		t.Fatalf("expected more tanks to add triangles: 4=%d vs 1=%d", repTanks.Triangles, repBase.Triangles)
	}

	morePipes := base
	morePipes.PipeCount = 6
	_, repPipes, err := BuildMeshRefinery(morePipes)
	if err != nil {
		t.Fatalf("morePipes: %v", err)
	}
	if repPipes.Triangles <= repBase.Triangles {
		t.Fatalf("expected more pipes to add triangles: 6=%d vs 1=%d", repPipes.Triangles, repBase.Triangles)
	}

	fineSegs := base
	fineSegs.Segments = 32
	_, repFine, err := BuildMeshRefinery(fineSegs)
	if err != nil {
		t.Fatalf("fineSegs: %v", err)
	}
	if repFine.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to add triangles: 32=%d vs 10=%d", repFine.Triangles, repBase.Triangles)
	}
}

func TestBuildRefineryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "refinery_a.glb")
	outB := filepath.Join(dir, "refinery_b.glb")
	outC := filepath.Join(dir, "refinery_c.glb")

	opts := DefaultMeshRefineryOptions()
	opts.Preset = "petrochem"
	opts.SteelColor = "#8894a0"
	opts.TankColor = "#e0e4e8"
	opts.PipeColor = "#3d5a73"
	opts.AccentColor = "#f5b800"
	opts.FlameColor = "#ff6410"
	opts.Seed = 42

	repA, err := WriteMeshRefineryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshRefineryGLB A: %v", err)
	}
	repB, err := WriteMeshRefineryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshRefineryGLB B: %v", err)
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
	if _, err := WriteMeshRefineryGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshRefineryGLB C: %v", err)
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

func TestBuildRefineryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshRefineryOptions)
	}{
		{"bad preset", func(o *MeshRefineryOptions) { o.Preset = "nuclear" }},
		{"zero length", func(o *MeshRefineryOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshRefineryOptions) { o.Width = -5 }},
		{"nan tower height", func(o *MeshRefineryOptions) { o.TowerHeight = math.NaN() }},
		{"inf tower height", func(o *MeshRefineryOptions) { o.TowerHeight = math.Inf(1) }},
		{"low towers", func(o *MeshRefineryOptions) { o.Towers = 0 }},
		{"high towers", func(o *MeshRefineryOptions) { o.Towers = 9 }},
		{"low tanks", func(o *MeshRefineryOptions) { o.Tanks = 0 }},
		{"high tanks", func(o *MeshRefineryOptions) { o.Tanks = 9 }},
		{"low pipe count", func(o *MeshRefineryOptions) { o.PipeCount = 0 }},
		{"high pipe count", func(o *MeshRefineryOptions) { o.PipeCount = 13 }},
		{"low segments", func(o *MeshRefineryOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshRefineryOptions) { o.Segments = 65 }},
		{"bad steel color", func(o *MeshRefineryOptions) { o.SteelColor = "gray" }},
		{"bad tank color", func(o *MeshRefineryOptions) { o.TankColor = "#12345" }},
		{"bad pipe color", func(o *MeshRefineryOptions) { o.PipeColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshRefineryOptions) { o.AccentColor = "yellow" }},
		{"bad flame color", func(o *MeshRefineryOptions) { o.FlameColor = "#ff" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRefineryOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshRefinery(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRefineryGLB("   ", DefaultMeshRefineryOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
