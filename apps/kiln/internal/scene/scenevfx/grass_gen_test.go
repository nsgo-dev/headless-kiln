package scenevfx

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestGrassGenPresetsAndMaterials(t *testing.T) {
	presets := []struct {
		name      string
		wantMats  []string
		wantFlwr  bool
		minHeight float64
		maxHeight float64
	}{
		{GrassPresetTuft, []string{"foliage"}, false, 0.25, 0.75},
		{GrassPresetWheat, []string{"foliage"}, false, 0.55, 1.35},
		{GrassPresetFern, []string{"foliage"}, false, 0.30, 0.90},
		{GrassPresetFlower, []string{"foliage", "flower"}, true, 0.30, 0.85},
		{GrassPresetMoss, []string{"foliage"}, false, 0.05, 0.30},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			sc, stats, err := BuildGrass(GrassSpec{
				Preset:     tc.name,
				Seed:       DefaultGrassSeed,
				WindColors: true,
			})
			if err != nil {
				t.Fatalf("BuildGrass(%s): %v", tc.name, err)
			}
			if stats.Preset != tc.name {
				t.Fatalf("preset = %q, want %q", stats.Preset, tc.name)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents || !stats.HasWindColors {
				t.Fatalf("expected tangents and wind colors: %+v", stats)
			}
			if len(stats.Materials) != len(tc.wantMats) {
				t.Fatalf("materials = %v, want %v", stats.Materials, tc.wantMats)
			}
			for i, want := range tc.wantMats {
				if stats.Materials[i] != want {
					t.Fatalf("materials[%d] = %q, want %q", i, stats.Materials[i], want)
				}
			}
			if tc.wantFlwr {
				if stats.Flowers < 3 || stats.Flowers > 5 {
					t.Fatalf("expected 3-5 flower heads, got %d", stats.Flowers)
				}
			} else if stats.Flowers != 0 {
				t.Fatalf("expected 0 flower heads for %s, got %d", tc.name, stats.Flowers)
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(tc.wantMats) {
				t.Fatalf("parts = %d, want %d", len(parts), len(tc.wantMats))
			}
			for pi, part := range parts {
				if !part.Material.DoubleSided {
					t.Fatalf("part %d (%s) should be double-sided", pi, tc.wantMats[pi])
				}
				if len(part.Mesh.Tangents) != len(part.Mesh.Positions) {
					t.Fatalf("part %d missing glTF tangents", pi)
				}
				if len(part.VertexColors) != len(part.Mesh.Positions) || len(part.Mesh.LinearColors) != len(part.Mesh.Positions) {
					t.Fatalf("part %d missing COLOR_0 wind vertex colors", pi)
				}
				// Verify every UV0 lies within [0,1]^2.
				for vi, uv := range part.Mesh.UVs {
					if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
						t.Fatalf("part %d vert %d UV out of [0,1]^2: %+v", pi, vi, uv)
					}
				}
			}

			// Verify bottom-center pivot at (0,0,0).
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("minY = %.6f, want 0 (bottom pivot)", stats.Bounds.Min[1])
			}
			cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
			cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
			if math.Abs(cx) > 1e-4 || math.Abs(cz) > 1e-4 {
				t.Fatalf("XZ center = (%.6f, %.6f), want (0, 0)", cx, cz)
			}

			h := stats.Bounds.Max[1] - stats.Bounds.Min[1]
			if h < tc.minHeight || h > tc.maxHeight {
				t.Fatalf("height %.3f out of expected range [%.2f, %.2f] (bounds=%+v)", h, tc.minHeight, tc.maxHeight, stats.Bounds)
			}

			// Verify GLB export succeeds cleanly with expected material count.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", tc.name, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestGrassGenCanopyNormalsAndWindColors(t *testing.T) {
	sc, stats, err := BuildGrass(GrassSpec{
		Preset:     GrassPresetTuft,
		Seed:       7,
		Blades:     20,
		WindColors: true,
	})
	if err != nil {
		t.Fatalf("BuildGrass: %v", err)
	}

	part := sc.Built.Drawables[0].Parts[0]
	mesh := part.Mesh
	maxY := stats.Bounds.Max[1]

	var hasRootNormal, hasRootBend, hasTipBend, hasDarkRootAO, hasBrightTipAO bool
	distinctPhases := map[int]bool{}

	for i, p := range mesh.Positions {
		n := mesh.Normals[i]
		nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(nLen-1.0) > 1e-3 {
			t.Fatalf("normal %d not unit length: %.6f", i, nLen)
		}
		// Blended upward/spherical normals must stay upward-biased for terrain blending.
		if n.Y < 0.45 {
			t.Fatalf("normal %d not upward-biased: %+v", i, n)
		}
		// Near-root vertices should blend strongly upward to match flat terrain.
		if float64(p.Y) < 0.02*maxY {
			hasRootNormal = true
			if n.Y < 0.85 {
				t.Fatalf("root vertex %d normal should be strongly upward (>0.85), got %+v", i, n)
			}
		}

		c := part.VertexColors[i]
		if c.X < -1e-5 || c.X > 1+1e-5 || c.Y < -1e-5 || c.Y > 1+1e-5 || c.Z < -1e-5 || c.Z > 1+1e-5 || math.Abs(float64(c.W)-1.0) > 1e-5 {
			t.Fatalf("vertex color %d out of range: %+v", i, c)
		}
		if c.X < 0.02 {
			hasRootBend = true
		}
		if c.X > 0.95 {
			hasTipBend = true
		}
		if c.Z < 0.40 {
			hasDarkRootAO = true
		}
		if c.Z > 0.95 {
			hasBrightTipAO = true
		}
		distinctPhases[int(math.Round(float64(c.Y)*1000))] = true
	}

	if !hasRootNormal || !hasRootBend || !hasTipBend || !hasDarkRootAO || !hasBrightTipAO {
		t.Fatalf("missing expected normal/wind/AO range: rootN=%v rootBend=%v tipBend=%v rootAO=%v tipAO=%v",
			hasRootNormal, hasRootBend, hasTipBend, hasDarkRootAO, hasBrightTipAO)
	}
	if len(distinctPhases) < 8 {
		t.Fatalf("expected varied per-blade wind phases, got %d distinct values", len(distinctPhases))
	}

	// Each tuft blade has 9 vertices (4 segment pairs + 1 tip) sharing one coherent phase in G.
	for base := 0; base+8 < len(part.VertexColors); base += 9 {
		p0 := part.VertexColors[base].Y
		for k := 1; k < 9; k++ {
			if part.VertexColors[base+k].Y != p0 {
				t.Fatalf("blade starting at vert %d has mismatched phase at +%d: %v vs %v",
					base, k, part.VertexColors[base+k].Y, p0)
			}
		}
	}
}

func TestGrassGenDeterminismAndSeedVariation(t *testing.T) {
	specA := GrassSpec{Preset: GrassPresetFern, Seed: 123, Blades: 12, Height: 0.6}
	scA1, statsA1, err := BuildGrass(specA)
	if err != nil {
		t.Fatalf("BuildGrass A1: %v", err)
	}
	scA2, statsA2, err := BuildGrass(specA)
	if err != nil {
		t.Fatalf("BuildGrass A2: %v", err)
	}
	if statsA1.Vertices != statsA2.Vertices || statsA1.Triangles != statsA2.Triangles || statsA1.Bounds != statsA2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", statsA1, statsA2)
	}
	glbA1, _, err := sceneexportglb.ExportGLB(scA1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A1: %v", err)
	}
	glbA2, _, err := sceneexportglb.ExportGLB(scA2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A2: %v", err)
	}
	if !bytes.Equal(glbA1, glbA2) {
		t.Fatalf("expected byte-identical GLB for identical seed")
	}

	scB, _, err := BuildGrass(GrassSpec{Preset: GrassPresetFern, Seed: 456, Blades: 12, Height: 0.6})
	if err != nil {
		t.Fatalf("BuildGrass B: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if bytes.Equal(glbA1, glbB) {
		t.Fatalf("expected different seeds to produce distinct GLB geometry")
	}
}

func TestGrassGenOverridesAndValidation(t *testing.T) {
	zero := 0.0
	sc, stats, err := BuildGrass(GrassSpec{
		Preset:      GrassPresetFlower,
		Seed:        9,
		Blades:      26,
		Height:      0.70,
		Width:       0.05,
		Radius:      0.30,
		Droop:       &zero,
		Color:       "#2e6b22",
		FlowerColor: "#ff5588",
	})
	if err != nil {
		t.Fatalf("BuildGrass with overrides: %v", err)
	}
	if stats.Blades != 26 || stats.Flowers != 5 || len(sc.Built.Drawables[0].Parts) != 2 {
		t.Fatalf("unexpected override stats: %+v parts=%d", stats, len(sc.Built.Drawables[0].Parts))
	}
	for i, part := range sc.Built.Drawables[0].Parts {
		if stats.HasWindColors || len(part.VertexColors) != 0 || len(part.Mesh.LinearColors) != 0 {
			t.Errorf("part %d has wind colors by default", i)
		}
	}

	neg := -0.5
	badCases := []GrassSpec{
		{Preset: "bamboo"},
		{Preset: GrassPresetTuft, Blades: 2},
		{Preset: GrassPresetTuft, Blades: 500},
		{Preset: GrassPresetTuft, Height: -0.2},
		{Preset: GrassPresetTuft, Width: -0.01},
		{Preset: GrassPresetTuft, Radius: -0.1},
		{Preset: GrassPresetTuft, Droop: &neg},
		{Preset: GrassPresetTuft, Color: "not-a-color"},
		{Preset: GrassPresetFlower, FlowerColor: "#123"},
	}
	for i, bad := range badCases {
		if _, _, err := BuildGrass(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
