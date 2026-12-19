package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPowerplantAllPresets(t *testing.T) {
	presets := []string{"nuclear", "thermal", "geothermal", "solar", "fusion"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPowerplantOptions()
			opts.Preset = preset
			built, rep, err := BuildPowerplant(opts)
			if err != nil {
				t.Fatalf("BuildPowerplant(%s): %v", preset, err)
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
			if rep.BoundsMax[1] < opts.TowerHeight*0.85 || rep.BoundsMax[1] > opts.TowerHeight*1.25 {
				t.Fatalf("%s unexpected height: boundsMax.Y=%v, towerHeight=%v", preset, rep.BoundsMax[1], opts.TowerHeight)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d position[%d] non-finite: %v", preset, pi, i, p)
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
				t.Fatalf("%s expected at least one emissive glow material", preset)
			}
		})
	}
}

func TestBuildPowerplantOptions(t *testing.T) {
	base := DefaultMeshPowerplantOptions()
	base.Preset = "nuclear"
	base.Towers = 1
	base.Segments = 16
	_, repBase, err := BuildPowerplant(base)
	if err != nil {
		t.Fatalf("base nuclear: %v", err)
	}

	moreTowers := base
	moreTowers.Towers = 3
	_, repMore, err := BuildPowerplant(moreTowers)
	if err != nil {
		t.Fatalf("3-tower nuclear: %v", err)
	}
	if repMore.Triangles <= repBase.Triangles {
		t.Fatalf("expected more cooling towers to increase triangles: 3=%d vs 1=%d", repMore.Triangles, repBase.Triangles)
	}

	highSeg := base
	highSeg.Segments = 36
	_, repSeg, err := BuildPowerplant(highSeg)
	if err != nil {
		t.Fatalf("high-segment nuclear: %v", err)
	}
	if repSeg.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to increase triangles: seg36=%d vs seg16=%d", repSeg.Triangles, repBase.Triangles)
	}

	thermal1 := DefaultMeshPowerplantOptions()
	thermal1.Preset = "thermal"
	thermal1.Stacks = 1
	_, repT1, err := BuildPowerplant(thermal1)
	if err != nil {
		t.Fatalf("thermal 1 stack: %v", err)
	}

	thermal3 := thermal1
	thermal3.Stacks = 3
	_, repT3, err := BuildPowerplant(thermal3)
	if err != nil {
		t.Fatalf("thermal 3 stacks: %v", err)
	}
	if repT3.Triangles <= repT1.Triangles {
		t.Fatalf("expected more smokestacks to increase triangles: 3=%d vs 1=%d", repT3.Triangles, repT1.Triangles)
	}
}

func TestBuildPowerplantDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "plant_a.glb")
	outB := filepath.Join(dir, "plant_b.glb")
	outC := filepath.Join(dir, "plant_c.glb")

	opts := DefaultMeshPowerplantOptions()
	opts.Preset = "fusion"
	opts.ConcreteColor = "#38404c"
	opts.SteelColor = "#607080"
	opts.TrimColor = "#1f2630"
	opts.WarningColor = "#e58e20"
	opts.GlowColor = "#22e5ff"
	opts.Seed = 42

	repA, err := WriteMeshPowerplantGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPowerplantGLB A: %v", err)
	}
	repB, err := WriteMeshPowerplantGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPowerplantGLB B: %v", err)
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
	if _, err := WriteMeshPowerplantGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPowerplantGLB C: %v", err)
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

func TestBuildPowerplantValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPowerplantOptions)
	}{
		{"bad preset", func(o *MeshPowerplantOptions) { o.Preset = "hydro" }},
		{"zero length", func(o *MeshPowerplantOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshPowerplantOptions) { o.Width = -10 }},
		{"nan height", func(o *MeshPowerplantOptions) { o.TowerHeight = math.NaN() }},
		{"inf height", func(o *MeshPowerplantOptions) { o.TowerHeight = math.Inf(1) }},
		{"low towers", func(o *MeshPowerplantOptions) { o.Towers = 0 }},
		{"high towers", func(o *MeshPowerplantOptions) { o.Towers = 5 }},
		{"low stacks", func(o *MeshPowerplantOptions) { o.Stacks = 0 }},
		{"high stacks", func(o *MeshPowerplantOptions) { o.Stacks = 5 }},
		{"low segments", func(o *MeshPowerplantOptions) { o.Segments = 11 }},
		{"high segments", func(o *MeshPowerplantOptions) { o.Segments = 65 }},
		{"bad concrete color", func(o *MeshPowerplantOptions) { o.ConcreteColor = "grey" }},
		{"bad steel color", func(o *MeshPowerplantOptions) { o.SteelColor = "#12345" }},
		{"bad trim color", func(o *MeshPowerplantOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad warning color", func(o *MeshPowerplantOptions) { o.WarningColor = "red" }},
		{"bad glow color", func(o *MeshPowerplantOptions) { o.GlowColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPowerplantOptions()
			tc.mod(&opts)
			if _, _, err := BuildPowerplant(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPowerplantGLB("   ", DefaultMeshPowerplantOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
