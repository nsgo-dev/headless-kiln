package scenebiome

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCrystalAllTypes(t *testing.T) {
	types := CrystalTypes()
	if len(types) != 7 {
		t.Fatalf("expected 7 crystal types, got %d", len(types))
	}

	for _, ct := range types {
		t.Run(ct, func(t *testing.T) {
			sc, stats, err := BuildCrystal(CrystalSpec{
				Type:   ct,
				Color:  CrystalColorAmethyst,
				Shards: 7,
				Seed:   5,
			})
			if err != nil {
				t.Fatalf("BuildCrystal(%s): %v", ct, err)
			}
			if stats.Type != ct {
				t.Errorf("stats.Type = %q, want %q", stats.Type, ct)
			}
			if stats.Vertices < 60 || stats.Triangles < 30 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", ct, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs {
				t.Errorf("%s: expected HasUVs=true", ct)
			}
			if !stats.HasTangents {
				t.Errorf("%s: expected HasTangents=true", ct)
			}
			if len(stats.Materials) < 3 {
				t.Errorf("%s: expected >= 3 materials, got %v", ct, stats.Materials)
			}

			// Verify unit normals, attribute lengths, and crisp flat-faceted normals on crystal faces.
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s empty", ct, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", ct, part.Material.Name)
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", ct, part.Material.Name, l)
						}
					}
					if part.Material.Name == "crystal_faceted" {
						for i := 0; i+2 < len(m.Indices); i += 3 {
							n0 := m.Normals[m.Indices[i]]
							n1 := m.Normals[m.Indices[i+1]]
							n2 := m.Normals[m.Indices[i+2]]
							if n0 != n1 || n1 != n2 {
								t.Fatalf("%s crystal_faceted triangle %d does not have crisp flat normals", ct, i/3)
							}
						}
					}
				}
			}

			// Ground alignment check: resting flush on y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", ct, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s maxY = %v, want > 0.5", ct, stats.Bounds.Max[1])
			}

			// Export GLB and round-trip via gltf.Load.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", ct, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", ct)
			}
			if report.Meshes == 0 {
				t.Errorf("%s: expected report.Meshes > 0", ct)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", ct, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty meshes", ct)
			}
		})
	}
}

func TestBuildCrystalAllColors(t *testing.T) {
	colors := CrystalColors()
	if len(colors) != 7 {
		t.Fatalf("expected 7 crystal colors, got %d", len(colors))
	}
	seenGLB := make(map[string][]byte, len(colors))
	for _, col := range colors {
		sc, stats, err := BuildCrystal(CrystalSpec{
			Type:  CrystalTypeCluster,
			Color: col,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildCrystal(color=%s): %v", col, err)
		}
		if stats.Color != col {
			t.Errorf("stats.Color = %q, want %q", stats.Color, col)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(%s): %v", col, err)
		}
		for prevCol, prevBytes := range seenGLB {
			if bytes.Equal(glb, prevBytes) {
				t.Errorf("colors %q and %q produced identical GLB", prevCol, col)
			}
		}
		seenGLB[col] = glb
	}
}

func TestBuildCrystalGlowVariations(t *testing.T) {
	zero := 0.0
	scOff, stOff, err := BuildCrystal(CrystalSpec{
		Type:  CrystalTypeMagicPortal,
		Color: CrystalColorAzure,
		Glow:  &zero,
		Seed:  2,
	})
	if err != nil {
		t.Fatalf("BuildCrystal glow=0: %v", err)
	}
	if stOff.Glow != 0 {
		t.Fatalf("stOff.Glow = %v, want 0", stOff.Glow)
	}
	for _, d := range scOff.Built.Drawables {
		for _, p := range d.Parts {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Errorf("material %q still has emissive %+v when glow=0", p.Material.Name, e)
			}
		}
	}

	high := 2.6
	scHigh, stHigh, err := BuildCrystal(CrystalSpec{
		Type:  CrystalTypeMagicPortal,
		Color: CrystalColorAzure,
		Glow:  &high,
		Seed:  2,
	})
	if err != nil {
		t.Fatalf("BuildCrystal glow=2.6: %v", err)
	}
	if stHigh.Glow != high {
		t.Fatalf("stHigh.Glow = %v, want %v", stHigh.Glow, high)
	}
	maxEmissive := float32(0)
	for _, d := range scHigh.Built.Drawables {
		for _, p := range d.Parts {
			e := p.Material.Emissive
			maxEmissive = max(maxEmissive, max(e.X, max(e.Y, e.Z)))
		}
	}
	if maxEmissive <= 0.5 {
		t.Fatalf("expected strong emissive with glow=2.6, got max component %v", maxEmissive)
	}
}

func TestBuildCrystalShardsVariations(t *testing.T) {
	for _, ct := range []string{CrystalTypeCluster, CrystalTypeGeode, CrystalTypeFloatingObelisk} {
		t.Run(ct, func(t *testing.T) {
			_, stLow, err := BuildCrystal(CrystalSpec{Type: ct, Shards: 3, Seed: 7})
			if err != nil {
				t.Fatalf("BuildCrystal(%s, shards=3): %v", ct, err)
			}
			_, stHigh, err := BuildCrystal(CrystalSpec{Type: ct, Shards: 14, Seed: 7})
			if err != nil {
				t.Fatalf("BuildCrystal(%s, shards=14): %v", ct, err)
			}
			if stHigh.Triangles <= stLow.Triangles {
				t.Errorf("%s: shards=14 tris (%d) should exceed shards=3 tris (%d)", ct, stHigh.Triangles, stLow.Triangles)
			}
		})
	}
}

func TestBuildCrystalHeightOverride(t *testing.T) {
	_, st, err := BuildCrystal(CrystalSpec{
		Type:   CrystalTypeLeyPylon,
		Color:  CrystalColorEmerald,
		Height: 5.0,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("BuildCrystal height=5.0: %v", err)
	}
	if math.Abs(st.Bounds.Min[1]) > 1e-3 {
		t.Errorf("minY = %v, want 0", st.Bounds.Min[1])
	}
	if math.Abs(st.Bounds.Max[1]-5.0) > 1e-2 {
		t.Errorf("maxY = %v, want 5.0", st.Bounds.Max[1])
	}
	if math.Abs(st.Height-5.0) > 1e-2 {
		t.Errorf("stats.Height = %v, want 5.0", st.Height)
	}
}

func TestBuildCrystalDeterminism(t *testing.T) {
	spec := CrystalSpec{
		Type:   CrystalTypeCluster,
		Color:  CrystalColorCrimson,
		Shards: 9,
		Seed:   42,
	}
	sc1, _, err := BuildCrystal(spec)
	if err != nil {
		t.Fatalf("BuildCrystal 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	sc2, _, err := BuildCrystal(spec)
	if err != nil {
		t.Fatalf("BuildCrystal 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCrystal/ExportGLB not deterministic for identical spec")
	}

	specDiff := spec
	specDiff.Seed = 99
	sc3, _, err := BuildCrystal(specDiff)
	if err != nil {
		t.Fatalf("BuildCrystal seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("different seeds produced identical GLB")
	}
}

func TestBuildCrystalSceneYAML(t *testing.T) {
	_, stats, err := BuildCrystal(CrystalSpec{
		Type:  CrystalTypeRunestone,
		Color: CrystalColorVoid,
		Seed:  11,
	})
	if err != nil {
		t.Fatalf("BuildCrystal: %v", err)
	}
	raw, err := BuildCrystalSceneYAML("runestone.glb", stats)
	if err != nil {
		t.Fatalf("BuildCrystalSceneYAML: %v", err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("sceneformat.Parse: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "runestone.glb") {
		t.Errorf("scene YAML missing model reference")
	}
	if !strings.Contains(text, "crystal_glow_light") {
		t.Errorf("scene YAML missing arcane point light")
	}
	theme, _ := crystColorForTheme(CrystalColorVoid)
	if !strings.Contains(strings.ToLower(text), strings.ToLower(theme.lightHex)) {
		t.Errorf("scene YAML missing color-matched point light hex %s", theme.lightHex)
	}
}

func TestBuildCrystalValidationErrors(t *testing.T) {
	negGlow := -0.5
	tooHighGlow := 4.0
	nanGlow := math.NaN()
	cases := []struct {
		name string
		spec CrystalSpec
	}{
		{"bad type", CrystalSpec{Type: "diamond"}},
		{"bad color", CrystalSpec{Color: "neon-pink"}},
		{"negative glow", CrystalSpec{Glow: &negGlow}},
		{"glow above 3", CrystalSpec{Glow: &tooHighGlow}},
		{"NaN glow", CrystalSpec{Glow: &nanGlow}},
		{"negative shards", CrystalSpec{Shards: -2}},
		{"too many shards", CrystalSpec{Shards: 100}},
		{"negative height", CrystalSpec{Height: -1.5}},
		{"NaN height", CrystalSpec{Height: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCrystal(tc.spec); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
