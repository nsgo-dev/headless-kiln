package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildObeliskAllPresets(t *testing.T) {
	presets := []string{"egyptian", "runic", "scifi", "ruined", "pylon"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshObeliskOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshObelisk(opts)
			if err != nil {
				t.Fatalf("BuildMeshObelisk(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if preset == "ruined" {
				if rep.BoundsMax[1] <= 0 || rep.BoundsMax[1] > opts.Height {
					t.Fatalf("ruined standing height out of range: boundsMax.Y=%v (target=%v)", rep.BoundsMax[1], opts.Height)
				}
			} else {
				if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-2 {
					t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
				}
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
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
			if !foundEmissive {
				t.Fatalf("%s expected at least one emissive material group", preset)
			}
		})
	}
}

func TestBuildObeliskParameterVariations(t *testing.T) {
	base := DefaultMeshObeliskOptions()
	base.Preset = "egyptian"
	base.RuneBands = 2
	_, repLow, err := BuildMeshObelisk(base)
	if err != nil {
		t.Fatalf("low rune bands: %v", err)
	}

	moreBands := base
	moreBands.RuneBands = 6
	_, repHigh, err := BuildMeshObelisk(moreBands)
	if err != nil {
		t.Fatalf("high rune bands: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more rune bands to add triangles: 6=%d vs 2=%d", repHigh.Triangles, repLow.Triangles)
	}

	// Custom dimensions and colors on pylon.
	custom := DefaultMeshObeliskOptions()
	custom.Preset = "pylon"
	custom.Height = 9.5
	custom.BaseWidth = 1.6
	custom.TopWidth = 0.85
	custom.PedestalHeight = 1.4
	custom.PyramidionRatio = 0.18
	custom.Damage = 0.25
	custom.StoneColor = "#202430"
	custom.CapColor = "#e8c050"
	custom.GlowColor = "#ff40a0"
	custom.PedestalColor = "#383c48"
	_, repCustom, err := BuildMeshObelisk(custom)
	if err != nil {
		t.Fatalf("custom pylon: %v", err)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-3 || math.Abs(repCustom.BoundsMax[1]-9.5) > 1e-2 {
		t.Fatalf("custom pylon bounds mismatch: min=%v max=%v", repCustom.BoundsMin, repCustom.BoundsMax)
	}

	// Ruined preset with zero pedestal and maximum damage stays grounded at Y=0.
	ruinedMax := DefaultMeshObeliskOptions()
	ruinedMax.Preset = "ruined"
	ruinedMax.PedestalHeight = 0
	ruinedMax.Damage = 1.0
	_, repRuined, err := BuildMeshObelisk(ruinedMax)
	if err != nil {
		t.Fatalf("ruined max damage: %v", err)
	}
	if math.Abs(repRuined.BoundsMin[1]) > 1e-3 {
		t.Fatalf("ruined max damage not grounded at Y=0: min=%v", repRuined.BoundsMin)
	}
}

func TestBuildObeliskDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "obelisk_a.glb")
	outB := filepath.Join(dir, "obelisk_b.glb")
	outC := filepath.Join(dir, "obelisk_c.glb")

	opts := DefaultMeshObeliskOptions()
	opts.Preset = "runic"
	opts.Damage = 0.4
	opts.Seed = 42

	repA, err := WriteMeshObeliskGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshObeliskGLB A: %v", err)
	}
	repB, err := WriteMeshObeliskGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshObeliskGLB B: %v", err)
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
	if _, err := WriteMeshObeliskGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshObeliskGLB C: %v", err)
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

func TestBuildObeliskValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshObeliskOptions)
	}{
		{"bad preset", func(o *MeshObeliskOptions) { o.Preset = "mayan" }},
		{"zero height", func(o *MeshObeliskOptions) { o.Height = 0 }},
		{"neg height", func(o *MeshObeliskOptions) { o.Height = -2 }},
		{"nan height", func(o *MeshObeliskOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshObeliskOptions) { o.Height = math.Inf(1) }},
		{"zero base width", func(o *MeshObeliskOptions) { o.BaseWidth = 0 }},
		{"zero top width", func(o *MeshObeliskOptions) { o.TopWidth = 0 }},
		{"top wider than base", func(o *MeshObeliskOptions) { o.TopWidth = o.BaseWidth + 0.2 }},
		{"neg pedestal", func(o *MeshObeliskOptions) { o.PedestalHeight = -0.1 }},
		{"tall pedestal", func(o *MeshObeliskOptions) { o.PedestalHeight = o.Height * 0.7 }},
		{"low pyramidion", func(o *MeshObeliskOptions) { o.PyramidionRatio = 0.02 }},
		{"high pyramidion", func(o *MeshObeliskOptions) { o.PyramidionRatio = 0.5 }},
		{"neg rune bands", func(o *MeshObeliskOptions) { o.RuneBands = -1 }},
		{"too many rune bands", func(o *MeshObeliskOptions) { o.RuneBands = 17 }},
		{"neg damage", func(o *MeshObeliskOptions) { o.Damage = -0.1 }},
		{"high damage", func(o *MeshObeliskOptions) { o.Damage = 1.2 }},
		{"bad stone color", func(o *MeshObeliskOptions) { o.StoneColor = "granite" }},
		{"bad cap color", func(o *MeshObeliskOptions) { o.CapColor = "#12345" }},
		{"bad glow color", func(o *MeshObeliskOptions) { o.GlowColor = "#zzzzzz" }},
		{"bad pedestal color", func(o *MeshObeliskOptions) { o.PedestalColor = "00" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshObeliskOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshObelisk(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshObeliskGLB("   ", DefaultMeshObeliskOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
