package sceneperf

import (
	"bytes"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func floatPtr(v float64) *float64 { return &v }

func TestRuinsGenAllTypes(t *testing.T) {
	for _, rt := range RuinTypes() {
		t.Run(rt, func(t *testing.T) {
			sc, stats, err := BuildRuins(RuinsSpec{
				Type:       rt,
				Era:        RuinEraMedieval,
				Damage:     floatPtr(0.5),
				Moss:       floatPtr(0.75),
				Seed:       7,
				MossVColor: true,
			})
			if err != nil {
				t.Fatalf("BuildRuins(%s): %v", rt, err)
			}
			if stats.Type != rt {
				t.Fatalf("type = %q, want %q", stats.Type, rt)
			}
			if stats.Vertices == 0 || stats.Triangles == 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs || !stats.HasTangents || !stats.HasVertexColors {
				t.Fatalf("missing attributes: uv=%v tangents=%v vcolor=%v", stats.HasUVs, stats.HasTangents, stats.HasVertexColors)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s not grounded at Y=0: minY=%v", rt, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.3 {
				t.Errorf("%s unexpectedly flat: maxY=%v", rt, stats.Bounds.Max[1])
			}

			for pi, part := range sc.Built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d tan=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
				}
				if len(part.VertexColors) != len(m.Positions) || len(m.LinearColors) != len(m.Positions) {
					t.Fatalf("part %d vertex color length mismatch: pos=%d vc=%d lc=%d",
						pi, len(m.Positions), len(part.VertexColors), len(m.LinearColors))
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) {
						t.Fatalf("NaN position at part %d vert %d", pi, i)
					}
					n := m.Normals[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("non-unit normal at part %d vert %d: len=%v", pi, i, nl)
					}
					vc := part.VertexColors[i]
					if vc.X < 0 || vc.X > 1 || vc.Y < 0 || vc.Y > 1 || vc.Z < 0 || vc.Z > 1 || vc.W < 0 || vc.W > 1 {
						t.Fatalf("COLOR_0 out of [0,1] at part %d vert %d: %+v", pi, i, vc)
					}
				}
			}

			glb, rep, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", rt, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" || rep.Meshes == 0 {
				t.Fatalf("invalid GLB for %s: bytes=%d meshes=%d", rt, len(glb), rep.Meshes)
			}
		})
	}
}

func TestRuinsGenAllEras(t *testing.T) {
	stoneColors := make(map[string]struct{})
	for _, era := range RuinEras() {
		t.Run(era, func(t *testing.T) {
			sc, stats, err := BuildRuins(RuinsSpec{
				Type:   RuinTypeBrokenPillar,
				Era:    era,
				Damage: floatPtr(0.5),
				Moss:   floatPtr(0.5),
				Seed:   3,
			})
			if err != nil {
				t.Fatalf("BuildRuins(era=%s): %v", era, err)
			}
			for i, part := range sc.Built.Drawables[0].Parts {
				if stats.HasVertexColors || len(part.VertexColors) != 0 || len(part.Mesh.LinearColors) != 0 {
					t.Errorf("part %d has a weathering mask by default", i)
				}
			}
			if stats.Era != era {
				t.Fatalf("era = %q, want %q", stats.Era, era)
			}
			if len(sc.Built.Drawables[0].Parts) == 0 {
				t.Fatal("expected at least one mesh part")
			}
			c := sc.Built.Drawables[0].Parts[0].Material.BaseColor
			key := string(rune(int(c.X*255))) + ":" + string(rune(int(c.Y*255))) + ":" + string(rune(int(c.Z*255)))
			stoneColors[key] = struct{}{}

			// Obsidian era should include an emissive lava-crack part even on broken-pillar.
			if era == RuinEraObsidian {
				hasEmissive := false
				for _, m := range stats.Materials {
					if m == "emissive" {
						hasEmissive = true
					}
				}
				if !hasEmissive {
					t.Error("obsidian era expected emissive glowing cracks material")
				}
			}
		})
	}
	if len(stoneColors) < len(RuinEras()) {
		t.Errorf("expected distinct primary stone colors across eras, got %d unique", len(stoneColors))
	}
}

func TestRuinsGenDamageVariation(t *testing.T) {
	_, lowStats, err := BuildRuins(RuinsSpec{
		Type:   RuinTypeBrokenPillar,
		Era:    RuinEraGreek,
		Damage: floatPtr(0.0),
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("BuildRuins(damage=0): %v", err)
	}
	_, highStats, err := BuildRuins(RuinsSpec{
		Type:   RuinTypeBrokenPillar,
		Era:    RuinEraGreek,
		Damage: floatPtr(0.95),
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("BuildRuins(damage=0.95): %v", err)
	}

	if highStats.RubbleCount <= lowStats.RubbleCount {
		t.Errorf("expected more rubble at high damage: low=%d high=%d", lowStats.RubbleCount, highStats.RubbleCount)
	}
	if highStats.Bounds.Max[1] >= lowStats.Bounds.Max[1] {
		t.Errorf("expected shorter surviving pillar at high damage: lowH=%v highH=%v", lowStats.Bounds.Max[1], highStats.Bounds.Max[1])
	}
}

func TestRuinsGenVertexColorsMossAndDirt(t *testing.T) {
	sc, _, err := BuildRuins(RuinsSpec{
		Type:       RuinTypeAltar,
		Era:        RuinEraJungle,
		Damage:     floatPtr(0.4),
		Moss:       floatPtr(0.9),
		Seed:       5,
		MossVColor: true,
	})
	if err != nil {
		t.Fatalf("BuildRuins: %v", err)
	}

	var upSum, sideSum float64
	var upCount, sideCount int
	var lowDirtSum, highDirtSum float64
	var lowDirtCount, highDirtCount int

	maxY := 0.0
	for _, part := range sc.Built.Drawables[0].Parts {
		for _, p := range part.Mesh.Positions {
			if float64(p.Y) > maxY {
				maxY = float64(p.Y)
			}
		}
	}

	for _, part := range sc.Built.Drawables[0].Parts {
		for i, n := range part.Mesh.Normals {
			vc := part.VertexColors[i]
			y := float64(part.Mesh.Positions[i].Y)
			if n.Y > 0.7 {
				upSum += float64(vc.X)
				upCount++
			} else if n.Y < 0.1 {
				sideSum += float64(vc.X)
				sideCount++
			}
			if y < maxY*0.15 {
				lowDirtSum += float64(vc.Y)
				lowDirtCount++
			} else if y > maxY*0.75 {
				highDirtSum += float64(vc.Y)
				highDirtCount++
			}
		}
	}

	if upCount == 0 || sideCount == 0 {
		t.Fatalf("expected both upward (%d) and non-upward (%d) vertices", upCount, sideCount)
	}
	upAvg := upSum / float64(upCount)
	sideAvg := sideSum / float64(sideCount)
	if upAvg <= sideAvg+0.25 {
		t.Errorf("expected upward-facing moss R (%v) significantly higher than non-upward (%v)", upAvg, sideAvg)
	}

	if lowDirtCount > 0 && highDirtCount > 0 {
		lowAvg := lowDirtSum / float64(lowDirtCount)
		highAvg := highDirtSum / float64(highDirtCount)
		if lowAvg <= highAvg+0.20 {
			t.Errorf("expected ground-contact dirt G near Y=0 (%v) higher than near top (%v)", lowAvg, highAvg)
		}
	}

	// Moss=0 must produce zero R channel everywhere.
	scZero, _, err := BuildRuins(RuinsSpec{
		Type:       RuinTypeObelisk,
		Moss:       floatPtr(0.0),
		Seed:       5,
		MossVColor: true,
	})
	if err != nil {
		t.Fatalf("BuildRuins(moss=0): %v", err)
	}
	for _, part := range scZero.Built.Drawables[0].Parts {
		for i, vc := range part.VertexColors {
			if vc.X > 1e-6 {
				t.Fatalf("moss=0 expected R=0, got %v at vert %d", vc.X, i)
			}
		}
	}
}

func TestRuinsGenGLBRoundTripAndDeterminism(t *testing.T) {
	spec := RuinsSpec{
		Type:       RuinTypeRuinedArch,
		Era:        RuinEraDesert,
		Damage:     floatPtr(0.55),
		Moss:       floatPtr(0.40),
		Height:     4.5,
		Scale:      1.2,
		Seed:       42,
		MossVColor: true,
	}
	sc1, stats1, err := BuildRuins(spec)
	if err != nil {
		t.Fatalf("BuildRuins 1: %v", err)
	}
	sc2, _, err := BuildRuins(spec)
	if err != nil {
		t.Fatalf("BuildRuins 2: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatal("identical RuinsSpec should produce byte-identical GLB")
	}

	// Reload exported GLB via LoadModelFS to verify full round-trip.
	fsys := fstest.MapFS{"ruin.glb": {Data: glb1}}
	reloaded, _, err := sceneclothedit1.LoadModelFS(fsys, "ruin.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS round-trip: %v", err)
	}
	reloadedVerts := 0
	hasReloadedVC := false
	for _, d := range reloaded.Built.Drawables {
		for _, p := range d.Parts {
			reloadedVerts += len(p.Mesh.Positions)
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.VertexColors) > 0 {
				hasReloadedVC = true
			}
		}
	}
	if reloadedVerts != stats1.Vertices {
		t.Errorf("round-trip vertex count = %d, want %d", reloadedVerts, stats1.Vertices)
	}
	if !hasReloadedVC {
		t.Error("expected COLOR_0 vertex colors to survive GLB round-trip")
	}

	// Different seed should differ.
	specDiff := spec
	specDiff.Seed = 99
	sc3, _, err := BuildRuins(specDiff)
	if err != nil {
		t.Fatalf("BuildRuins diff seed: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 3: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Fatal("different seeds should produce different GLB output")
	}
}

func TestRuinsGenValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec RuinsSpec
	}{
		{"bad type", RuinsSpec{Type: "castle"}},
		{"bad era", RuinsSpec{Era: "cyberpunk"}},
		{"negative damage", RuinsSpec{Damage: floatPtr(-0.1)}},
		{"damage > 1", RuinsSpec{Damage: floatPtr(1.2)}},
		{"negative moss", RuinsSpec{Moss: floatPtr(-0.2)}},
		{"moss > 1", RuinsSpec{Moss: floatPtr(1.5)}},
		{"negative height", RuinsSpec{Height: -2}},
		{"negative scale", RuinsSpec{Scale: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildRuins(tc.spec); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
