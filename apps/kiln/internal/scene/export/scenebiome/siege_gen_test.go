package scenebiome

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSiegeAllPresetsStatesAndPalettes(t *testing.T) {
	types := SiegeTypes()
	states := SiegeStates()
	palettes := SiegePalettes()
	if len(types) != 7 {
		t.Fatalf("expected 7 siege presets, got %d: %v", len(types), types)
	}
	if len(states) != 3 {
		t.Fatalf("expected 3 siege states, got %d: %v", len(states), states)
	}
	if len(palettes) != 4 {
		t.Fatalf("expected 4 siege palettes, got %d: %v", len(palettes), palettes)
	}

	for ti, sType := range types {
		for pi, pal := range palettes {
			state := states[(ti+pi)%len(states)]
			t.Run(sType+"/"+state+"/"+pal, func(t *testing.T) {
				sc, stats, err := BuildSiege(SiegeSpec{
					Type:    sType,
					State:   state,
					Palette: pal,
					Seed:    int64(1 + ti*5 + pi),
				})
				if err != nil {
					t.Fatalf("BuildSiege(%s, %s, %s): %v", sType, state, pal, err)
				}
				if stats.Type != sType || stats.State != state || stats.Palette != pal {
					t.Fatalf("unexpected stats header: %+v", stats)
				}
				if stats.Vertices <= 0 || stats.Triangles <= 0 {
					t.Fatalf("expected non-empty geometry: %+v", stats)
				}
				if !stats.HasUVs || !stats.HasTangents {
					t.Fatalf("expected UVs and tangents on %s/%s/%s: %+v", sType, state, pal, stats)
				}
				if len(stats.Materials) < 3 {
					t.Fatalf("expected at least 3 distinct PBR materials on %s, got %v", sType, stats.Materials)
				}

				// Ground alignment: bottom must rest flush on Y = 0.
				if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
					t.Errorf("%s/%s/%s MinY = %.6f, want 0", sType, state, pal, stats.Bounds.Min[1])
				}

				// Preset-specific material presence checks.
				for _, m := range []string{"timber_oak", "iron_forged"} {
					if !slices.Contains(stats.Materials, m) {
						t.Errorf("%s missing material %q (got %v)", sType, m, stats.Materials)
					}
				}
				switch sType {
				case SiegeTypeCatapult, SiegeTypeTrebuchet:
					for _, m := range []string{"hemp_rope", "stone_boulder", "banner_cloth"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s missing material %q (got %v)", sType, m, stats.Materials)
						}
					}
				case SiegeTypeCannonBattery:
					if !slices.Contains(stats.Materials, "bronze_cast") {
						t.Errorf("%s missing bronze_cast material (got %v)", sType, stats.Materials)
					}
				}

				// Verify unit normals, UVs, and tangents on every part.
				parts := sc.Built.Drawables[0].Parts
				if len(parts) != len(stats.Materials) {
					t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
				}
				for i, p := range parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("part %d normals mismatch", i)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("part %d UVs mismatch", i)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("part %d tangents mismatch", i)
					}
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("part %d normal %d not unit length: %.6f", i, vi, nLen)
						}
					}
				}

				// Verify GLB export and gltf.Load round-trip.
				if pi == 0 || sType == SiegeTypeCatapult {
					glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
					if err != nil {
						t.Fatalf("ExportGLB(%s/%s/%s): %v", sType, state, pal, err)
					}
					if len(glb) == 0 || report.Materials != len(parts) {
						t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
					}
					doc, err := gltf.Load(glb, nil)
					if err != nil {
						t.Fatalf("gltf.Load(%s/%s/%s): %v", sType, state, pal, err)
					}
					if len(doc.Meshes) == 0 || len(doc.Materials) != len(parts) {
						t.Fatalf("gltf.Load(%s/%s/%s) meshes=%d materials=%d (want %d)", sType, state, pal, len(doc.Meshes), len(doc.Materials), len(parts))
					}
				}
			})
		}
	}
}

func TestBuildSiegeStatesDistinctGeometry(t *testing.T) {
	for _, sType := range SiegeTypes() {
		t.Run(sType, func(t *testing.T) {
			glbs := make(map[string][]byte, 3)
			for _, state := range SiegeStates() {
				sc, stats, err := BuildSiege(SiegeSpec{
					Type:    sType,
					State:   state,
					Palette: SiegePaletteOak,
					Seed:    11,
				})
				if err != nil {
					t.Fatalf("BuildSiege(%s, %s): %v", sType, state, err)
				}
				if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
					t.Errorf("%s/%s MinY = %.6f, want 0", sType, state, stats.Bounds.Min[1])
				}
				glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
				if err != nil {
					t.Fatalf("ExportGLB(%s, %s): %v", sType, state, err)
				}
				glbs[state] = glb
			}
			if bytes.Equal(glbs[SiegeStateArmed], glbs[SiegeStateFired]) {
				t.Errorf("%s: armed and fired states produced identical GLB", sType)
			}
			if bytes.Equal(glbs[SiegeStateArmed], glbs[SiegeStateResting]) {
				t.Errorf("%s: armed and resting states produced identical GLB", sType)
			}
			if bytes.Equal(glbs[SiegeStateFired], glbs[SiegeStateResting]) {
				t.Errorf("%s: fired and resting states produced identical GLB", sType)
			}
		})
	}
}

func TestBuildSiegePalettesDistinctMaterials(t *testing.T) {
	seen := make(map[string]struct{})
	for _, pal := range SiegePalettes() {
		sc, _, err := BuildSiege(SiegeSpec{
			Type:    SiegeTypeCatapult,
			State:   SiegeStateArmed,
			Palette: pal,
			Seed:    3,
		})
		if err != nil {
			t.Fatalf("BuildSiege(%s): %v", pal, err)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(%s): %v", pal, err)
		}
		key := string(glb)
		if _, dup := seen[key]; dup {
			t.Errorf("palette %q produced duplicate GLB bytes", pal)
		}
		seen[key] = struct{}{}
	}
}

func TestBuildSiegeDeterminism(t *testing.T) {
	spec := SiegeSpec{
		Type:    SiegeTypeTrebuchet,
		State:   SiegeStateArmed,
		Scale:   1.15,
		Palette: SiegePaletteRoyal,
		Seed:    42,
	}
	scA, statsA, err := BuildSiege(spec)
	if err != nil {
		t.Fatalf("BuildSiege A: %v", err)
	}
	scB, statsB, err := BuildSiege(spec)
	if err != nil {
		t.Fatalf("BuildSiege B: %v", err)
	}
	if statsA.Vertices != statsB.Vertices || statsA.Triangles != statsB.Triangles {
		t.Fatalf("stats mismatch: A=%+v B=%+v", statsA, statsB)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("BuildSiege GLB output is not deterministic")
	}
}

func TestBuildSiegeScale(t *testing.T) {
	_, st1, err := BuildSiege(SiegeSpec{Type: SiegeTypeSiegeTower, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, st2, err := BuildSiege(SiegeSpec{Type: SiegeTypeSiegeTower, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	h1 := st1.Bounds.Max[1] - st1.Bounds.Min[1]
	h2 := st2.Bounds.Max[1] - st2.Bounds.Min[1]
	if math.Abs(h2-2*h1) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", 2*h1, h2)
	}
	if math.Abs(st2.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("scaled MinY = %.6f, want 0", st2.Bounds.Min[1])
	}
}

func TestBuildSiegeSceneYAMLValidation(t *testing.T) {
	for _, pal := range []string{SiegePaletteOak, SiegePaletteBurnt} {
		_, stats, err := BuildSiege(SiegeSpec{
			Type:    SiegeTypeCatapult,
			State:   SiegeStateArmed,
			Palette: pal,
			Seed:    5,
		})
		if err != nil {
			t.Fatalf("BuildSiege(%s): %v", pal, err)
		}
		raw, err := BuildSiegeSceneYAML("catapult.glb", stats)
		if err != nil {
			t.Fatalf("BuildSiegeSceneYAML(%s): %v", pal, err)
		}
		doc, err := sceneformat.Parse(raw)
		if err != nil {
			t.Fatalf("sceneformat.Parse(%s): %v\n%s", pal, err, string(raw))
		}
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("sceneformat.Validate(%s): %v", pal, err)
		}
	}
}

func TestBuildSiegeErrors(t *testing.T) {
	badSpecs := []SiegeSpec{
		{Type: "death-star"},
		{State: "exploding"},
		{Palette: "neon"},
		{Scale: -1.5},
		{Scale: math.NaN()},
		{Scale: math.Inf(1)},
	}
	for _, sp := range badSpecs {
		if _, _, err := BuildSiege(sp); err == nil {
			t.Errorf("BuildSiege(%+v): expected error, got nil", sp)
		}
	}
}
