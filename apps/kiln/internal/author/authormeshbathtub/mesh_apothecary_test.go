package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildApothecaryAllPresets(t *testing.T) {
	presets := []string{"medieval", "victorian", "witch", "herbalist", "alchemist"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshApothecaryOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshApothecary(opts)
			if err != nil {
				t.Fatalf("BuildMeshApothecary(%s): %v", preset, err)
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
			if rep.BoundsMax[1] <= opts.Height {
				t.Fatalf("%s roof should rise above wall height %.2f, got boundsMax=%v", preset, opts.Height, rep.BoundsMax)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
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
			if !hasEmissive {
				t.Fatalf("%s expected an emissive potion/elixir glow material", preset)
			}
		})
	}
}

func TestBuildApothecaryOptions(t *testing.T) {
	base := DefaultMeshApothecaryOptions()
	base.Preset = "medieval"
	base.Chimney = true
	_, repWithChimney, err := BuildMeshApothecary(base)
	if err != nil {
		t.Fatalf("with chimney: %v", err)
	}

	noChimney := base
	noChimney.Chimney = false
	_, repNoChimney, err := BuildMeshApothecary(noChimney)
	if err != nil {
		t.Fatalf("without chimney: %v", err)
	}
	if repWithChimney.Triangles <= repNoChimney.Triangles {
		t.Fatalf("expected chimney to add triangles: with=%d without=%d", repWithChimney.Triangles, repNoChimney.Triangles)
	}

	noVials := base
	noVials.Vials = 0
	_, repNoVials, err := BuildMeshApothecary(noVials)
	if err != nil {
		t.Fatalf("vials=0: %v", err)
	}
	manyVials := base
	manyVials.Vials = 14
	_, repManyVials, err := BuildMeshApothecary(manyVials)
	if err != nil {
		t.Fatalf("vials=14: %v", err)
	}
	if repManyVials.Triangles <= repNoVials.Triangles {
		t.Fatalf("expected more vials to add triangles: 14=%d 0=%d", repManyVials.Triangles, repNoVials.Triangles)
	}

	lowPitch := base
	lowPitch.Chimney = false
	lowPitch.RoofPitch = 20
	_, repLowPitch, err := BuildMeshApothecary(lowPitch)
	if err != nil {
		t.Fatalf("low pitch: %v", err)
	}
	highPitch := lowPitch
	highPitch.RoofPitch = 55
	_, repHighPitch, err := BuildMeshApothecary(highPitch)
	if err != nil {
		t.Fatalf("high pitch: %v", err)
	}
	if repHighPitch.BoundsMax[1] <= repLowPitch.BoundsMax[1] {
		t.Fatalf("expected steeper roof pitch to increase peak height: high=%v low=%v", repHighPitch.BoundsMax[1], repLowPitch.BoundsMax[1])
	}

	coarse := DefaultMeshApothecaryOptions()
	coarse.Preset = "alchemist"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshApothecary(coarse)
	if err != nil {
		t.Fatalf("coarse alchemist: %v", err)
	}
	fine := coarse
	fine.Segments = 28
	_, repFine, err := BuildMeshApothecary(fine)
	if err != nil {
		t.Fatalf("fine alchemist: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildApothecaryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "apothecary_a.glb")
	outB := filepath.Join(dir, "apothecary_b.glb")
	outC := filepath.Join(dir, "apothecary_c.glb")

	opts := DefaultMeshApothecaryOptions()
	opts.Preset = "witch"
	opts.WallColor = "#c8bda8"
	opts.WoodColor = "#3d281a"
	opts.RoofColor = "#3c5238"
	opts.GlassColor = "#9ad8e8"
	opts.GlowColor = "#88ff44"
	opts.Seed = 42

	repA, err := WriteMeshApothecaryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshApothecaryGLB A: %v", err)
	}
	repB, err := WriteMeshApothecaryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshApothecaryGLB B: %v", err)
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
	if _, err := WriteMeshApothecaryGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshApothecaryGLB C: %v", err)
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

func TestBuildApothecaryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshApothecaryOptions)
	}{
		{"bad preset", func(o *MeshApothecaryOptions) { o.Preset = "smithy" }},
		{"zero width", func(o *MeshApothecaryOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshApothecaryOptions) { o.Depth = -2 }},
		{"nan height", func(o *MeshApothecaryOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshApothecaryOptions) { o.Height = math.Inf(1) }},
		{"low stories", func(o *MeshApothecaryOptions) { o.Stories = 0 }},
		{"high stories", func(o *MeshApothecaryOptions) { o.Stories = 5 }},
		{"low pitch", func(o *MeshApothecaryOptions) { o.RoofPitch = 5 }},
		{"high pitch", func(o *MeshApothecaryOptions) { o.RoofPitch = 75 }},
		{"neg vials", func(o *MeshApothecaryOptions) { o.Vials = -1 }},
		{"high vials", func(o *MeshApothecaryOptions) { o.Vials = 25 }},
		{"low segments", func(o *MeshApothecaryOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshApothecaryOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshApothecaryOptions) { o.WallColor = "stone" }},
		{"bad wood color", func(o *MeshApothecaryOptions) { o.WoodColor = "#12345" }},
		{"bad roof color", func(o *MeshApothecaryOptions) { o.RoofColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshApothecaryOptions) { o.GlassColor = "clear" }},
		{"bad glow color", func(o *MeshApothecaryOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshApothecaryOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshApothecary(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshApothecaryGLB("   ", DefaultMeshApothecaryOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
