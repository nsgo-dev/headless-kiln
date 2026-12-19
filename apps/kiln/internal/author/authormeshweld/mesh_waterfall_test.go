package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildWaterfallAllPresets(t *testing.T) {
	presets := []string{"cliff", "tiered", "cave", "frozen", "arcane"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshWaterfallOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshWaterfall(opts)
			if err != nil {
				t.Fatalf("BuildMeshWaterfall(%s): %v", preset, err)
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
			if rep.BoundsMax[1] < opts.Height*0.85 || rep.BoundsMax[1] > opts.Height*1.20 {
				t.Fatalf("%s height out of expected range: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
			}

			// Verify material distinctiveness and per-vertex integrity.
			matNames := make(map[string]bool)
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "" {
					t.Fatalf("%s part %d has empty material name", preset, pi)
				}
				if matNames[part.Material.Name] {
					t.Fatalf("%s duplicate material name %q", preset, part.Material.Name)
				}
				matNames[part.Material.Name] = true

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
					if !mwflIsFinite(float64(p.X)) || !mwflIsFinite(float64(p.Y)) || !mwflIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %d pos[%d] non-finite: %v", preset, pi, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if !mwflIsFinite(float64(uv.X)) || !mwflIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}

			if preset == "arcane" {
				// Arcane water and rune trim should emit glow.
				waterPart := built.Drawables[0].Parts[1]
				trimPart := built.Drawables[0].Parts[3]
				if waterPart.Material.Emissive.X+waterPart.Material.Emissive.Y+waterPart.Material.Emissive.Z <= 0 {
					t.Fatalf("expected arcane water to have emissive glow")
				}
				if trimPart.Material.Emissive.X+trimPart.Material.Emissive.Y+trimPart.Material.Emissive.Z <= 0 {
					t.Fatalf("expected arcane trim to have emissive glow")
				}
			}
		})
	}
}

func TestBuildWaterfallParameters(t *testing.T) {
	// Tiers control cascading steps in tiered preset.
	t2 := DefaultMeshWaterfallOptions()
	t2.Preset = "tiered"
	t2.Tiers = 2
	_, rep2, err := BuildMeshWaterfall(t2)
	if err != nil {
		t.Fatalf("tiers=2: %v", err)
	}
	t5 := t2
	t5.Tiers = 5
	_, rep5, err := BuildMeshWaterfall(t5)
	if err != nil {
		t.Fatalf("tiers=5: %v", err)
	}
	if rep5.Triangles <= rep2.Triangles {
		t.Fatalf("expected more tiers to add geometry: tiers5=%d tiers2=%d", rep5.Triangles, rep2.Triangles)
	}

	// FoamAmount = 0 omits foam submesh; FoamAmount = 1 produces more foam than 0.2.
	noFoam := DefaultMeshWaterfallOptions()
	noFoam.FoamAmount = 0
	_, repNoFoam, err := BuildMeshWaterfall(noFoam)
	if err != nil {
		t.Fatalf("foam=0: %v", err)
	}
	if repNoFoam.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes with foam=0, got %d", repNoFoam.Submeshes)
	}

	lowFoam := DefaultMeshWaterfallOptions()
	lowFoam.FoamAmount = 0.2
	_, repLowFoam, err := BuildMeshWaterfall(lowFoam)
	if err != nil {
		t.Fatalf("foam=0.2: %v", err)
	}
	highFoam := DefaultMeshWaterfallOptions()
	highFoam.FoamAmount = 1.0
	_, repHighFoam, err := BuildMeshWaterfall(highFoam)
	if err != nil {
		t.Fatalf("foam=1.0: %v", err)
	}
	if repHighFoam.Triangles <= repLowFoam.Triangles {
		t.Fatalf("expected higher foamAmount to add foam geometry: high=%d low=%d", repHighFoam.Triangles, repLowFoam.Triangles)
	}

	// Segments increase tessellation.
	coarse := DefaultMeshWaterfallOptions()
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshWaterfall(coarse)
	if err != nil {
		t.Fatalf("segments=10: %v", err)
	}
	fine := DefaultMeshWaterfallOptions()
	fine.Segments = 32
	_, repFine, err := BuildMeshWaterfall(fine)
	if err != nil {
		t.Fatalf("segments=32: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// PoolRadius expands forward Z extent.
	smallPool := DefaultMeshWaterfallOptions()
	smallPool.PoolRadius = 1.2
	_, repSmallPool, err := BuildMeshWaterfall(smallPool)
	if err != nil {
		t.Fatalf("small pool: %v", err)
	}
	bigPool := DefaultMeshWaterfallOptions()
	bigPool.PoolRadius = 3.5
	_, repBigPool, err := BuildMeshWaterfall(bigPool)
	if err != nil {
		t.Fatalf("big pool: %v", err)
	}
	if repBigPool.BoundsMax[2] <= repSmallPool.BoundsMax[2] {
		t.Fatalf("expected larger poolRadius to extend +Z bounds: big=%v small=%v", repBigPool.BoundsMax, repSmallPool.BoundsMax)
	}
}

func TestBuildWaterfallDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "waterfall_a.glb")
	outB := filepath.Join(dir, "waterfall_b.glb")
	outC := filepath.Join(dir, "waterfall_c.glb")

	opts := DefaultMeshWaterfallOptions()
	opts.Preset = "cave"
	opts.RockColor = "#3a4046"
	opts.WaterColor = "#2490b8"
	opts.FoamColor = "#eef7fc"
	opts.MossColor = "#2e6a32"
	opts.Seed = 42

	repA, err := WriteMeshWaterfallGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshWaterfallGLB A: %v", err)
	}
	repB, err := WriteMeshWaterfallGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshWaterfallGLB B: %v", err)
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
	if _, err := WriteMeshWaterfallGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshWaterfallGLB C: %v", err)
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

func TestBuildWaterfallValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshWaterfallOptions)
	}{
		{"bad preset", func(o *MeshWaterfallOptions) { o.Preset = "geyser" }},
		{"zero width", func(o *MeshWaterfallOptions) { o.Width = 0 }},
		{"neg height", func(o *MeshWaterfallOptions) { o.Height = -2 }},
		{"nan height", func(o *MeshWaterfallOptions) { o.Height = math.NaN() }},
		{"inf depth", func(o *MeshWaterfallOptions) { o.Depth = math.Inf(1) }},
		{"zero depth", func(o *MeshWaterfallOptions) { o.Depth = 0 }},
		{"low tiers", func(o *MeshWaterfallOptions) { o.Tiers = 0 }},
		{"high tiers", func(o *MeshWaterfallOptions) { o.Tiers = 9 }},
		{"zero pool radius", func(o *MeshWaterfallOptions) { o.PoolRadius = 0 }},
		{"neg foam", func(o *MeshWaterfallOptions) { o.FoamAmount = -0.1 }},
		{"high foam", func(o *MeshWaterfallOptions) { o.FoamAmount = 1.1 }},
		{"low segments", func(o *MeshWaterfallOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshWaterfallOptions) { o.Segments = 65 }},
		{"bad rock color", func(o *MeshWaterfallOptions) { o.RockColor = "gray" }},
		{"bad water color", func(o *MeshWaterfallOptions) { o.WaterColor = "#12345" }},
		{"bad foam color", func(o *MeshWaterfallOptions) { o.FoamColor = "#gggggg" }},
		{"bad moss color", func(o *MeshWaterfallOptions) { o.MossColor = "green" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWaterfallOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshWaterfall(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWaterfallGLB("   ", DefaultMeshWaterfallOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
