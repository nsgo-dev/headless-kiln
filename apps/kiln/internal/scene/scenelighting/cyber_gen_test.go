package scenelighting

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCyberAllPresets(t *testing.T) {
	presets := CyberTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 cyber presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildCyber(CyberSpec{
				Type: preset,
				Neon: CyberNeonDuo,
				Seed: 7,
			})
			if err != nil {
				t.Fatalf("BuildCyber(%s): %v", preset, err)
			}
			if stats.Type != preset {
				t.Errorf("stats.Type = %q, want %q", stats.Type, preset)
			}
			if stats.Neon != CyberNeonDuo {
				t.Errorf("stats.Neon = %q, want %q", stats.Neon, CyberNeonDuo)
			}
			if stats.Glow != DefaultCyberGlow {
				t.Errorf("stats.Glow = %v, want %v", stats.Glow, DefaultCyberGlow)
			}
			if stats.Vertices < 24 || stats.Triangles < 12 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", preset, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs {
				t.Errorf("%s: expected HasUVs=true", preset)
			}
			if !stats.HasTangents {
				t.Errorf("%s: expected HasTangents=true", preset)
			}
			if len(stats.Materials) < 4 {
				t.Errorf("%s: expected at least 4 distinct PBR materials, got %v", preset, stats.Materials)
			}

			// Verify unit normals, finite attributes, matching lengths, and emissive neon materials.
			hasEmissive := false
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s is empty", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", preset, part.Material.Name)
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", preset, part.Material.Name, l)
						}
					}
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						hasEmissive = true
					}
				}
			}
			if !hasEmissive {
				t.Errorf("%s: expected at least one emissive neon/hologram material", preset)
			}

			// Verify flush y = 0 grounding.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s maxY = %v, want > 0.5", preset, stats.Bounds.Max[1])
			}

			// Export GLB and verify gltf.Load round-trip.
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", preset)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", preset, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty meshes", preset)
			}

			// Build and validate companion NSGo Game v4 .scene.yaml.
			sceneYAML, err := BuildCyberSceneYAML(preset+".glb", stats)
			if err != nil {
				t.Fatalf("BuildCyberSceneYAML(%s): %v", preset, err)
			}
			parsed, err := sceneformat.ParseWith(sceneYAML, sceneformat.ParseOptions{File: preset + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", preset, err)
			}
			if parsed.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version = %d, want %d", preset, parsed.Version, sceneformat.CurrentVersion)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", preset, err)
			}
			if parsed.Environment == nil || parsed.Environment.Fog == nil || parsed.Environment.Sky == nil {
				t.Errorf("%s scene missing neon-night sky or fog environment", preset)
			}
		})
	}
}

func TestBuildCyberAllNeons(t *testing.T) {
	neons := CyberNeons()
	if len(neons) != 6 {
		t.Fatalf("expected 6 cyber neon palettes, got %d: %v", len(neons), neons)
	}

	seenPairs := make(map[[6]int]string)
	for _, neon := range neons {
		sc, stats, err := BuildCyber(CyberSpec{
			Type: CyberTypeNeonBillboard,
			Neon: neon,
			Seed: 3,
		})
		if err != nil {
			t.Fatalf("BuildCyber(neon=%s): %v", neon, err)
		}
		if stats.Neon != neon {
			t.Fatalf("stats.Neon = %q, want %q", stats.Neon, neon)
		}
		var pri, sec [3]int
		var foundPri, foundSec bool
		for _, part := range sc.Built.Drawables[0].Parts {
			switch part.Material.Name {
			case "neon_primary":
				foundPri = true
				pri = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			case "neon_secondary":
				foundSec = true
				sec = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundPri || !foundSec {
			t.Fatalf("neon=%s missing primary or secondary neon material", neon)
		}
		key := [6]int{pri[0], pri[1], pri[2], sec[0], sec[1], sec[2]}
		if prev, dup := seenPairs[key]; dup {
			t.Errorf("neon=%s emissive pair collides with %s: %v", neon, prev, key)
		}
		seenPairs[key] = neon
	}
}

func TestBuildCyberGlowVariation(t *testing.T) {
	scOff, stOff, err := BuildCyber(CyberSpec{
		Type:         CyberTypeHoloTerminal,
		Neon:         CyberNeonCyan,
		Glow:         0.0,
		GlowExplicit: true,
		Seed:         11,
	})
	if err != nil {
		t.Fatalf("BuildCyber glow=0: %v", err)
	}
	scHigh, stHigh, err := BuildCyber(CyberSpec{
		Type:         CyberTypeHoloTerminal,
		Neon:         CyberNeonCyan,
		Glow:         3.5,
		GlowExplicit: true,
		Seed:         11,
	})
	if err != nil {
		t.Fatalf("BuildCyber glow=3.5: %v", err)
	}
	if stOff.Glow != 0 || stHigh.Glow != 3.5 {
		t.Fatalf("unexpected glow stats: off=%v high=%v", stOff.Glow, stHigh.Glow)
	}

	emissiveMag := func(sc *sceneclothedit1.Scene, name string) float64 {
		for _, part := range sc.Built.Drawables[0].Parts {
			if part.Material.Name == name {
				e := part.Material.Emissive
				return math.Sqrt(float64(e.X*e.X + e.Y*e.Y + e.Z*e.Z))
			}
		}
		return -1
	}

	if mag := emissiveMag(scOff, "neon_primary"); mag != 0 {
		t.Errorf("glow=0 neon_primary emissive magnitude = %v, want 0", mag)
	}
	if mag := emissiveMag(scHigh, "neon_primary"); mag <= 2.5 {
		t.Errorf("glow=3.5 neon_primary emissive magnitude = %v, want > 2.5", mag)
	}

	glbOff, _, err := sceneexportglb.ExportGLB(scOff.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB glow=0: %v", err)
	}
	glbHigh, _, err := sceneexportglb.ExportGLB(scHigh.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB glow=3.5: %v", err)
	}
	if bytes.Equal(glbOff, glbHigh) {
		t.Errorf("expected glow 0 and 3.5 to produce distinct GLB output")
	}
}

func TestBuildCyberDeterminismAndDimensions(t *testing.T) {
	spec := CyberSpec{
		Type:         CyberTypeNeonAlley,
		Neon:         CyberNeonDuo,
		Glow:         2.2,
		GlowExplicit: true,
		Width:        8.4,
		Depth:        7.2,
		Height:       6.0,
		Seed:         42,
	}
	sc1, st1, err := BuildCyber(spec)
	if err != nil {
		t.Fatalf("BuildCyber 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	sc2, _, err := BuildCyber(spec)
	if err != nil {
		t.Fatalf("BuildCyber 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCyber/ExportGLB is not deterministic for identical spec")
	}

	if math.Abs(st1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled alley minY = %v, want 0", st1.Bounds.Min[1])
	}
	if !slices.Contains(st1.Materials, "brushed_steel") || !slices.Contains(st1.Materials, "wet_asphalt") || !slices.Contains(st1.Materials, "copper_hazard") {
		t.Errorf("neon-alley missing expected core materials: %v", st1.Materials)
	}

	// Different seed should vary geometry.
	spec2 := spec
	spec2.Seed = 99
	sc3, _, err := BuildCyber(spec2)
	if err != nil {
		t.Fatalf("BuildCyber seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("expected different seeds to produce distinct GLB output")
	}
}

func TestBuildCyberValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec CyberSpec
	}{
		{"unknown type", CyberSpec{Type: "flying-car"}},
		{"unknown neon", CyberSpec{Neon: "ultraviolet"}},
		{"negative glow", CyberSpec{Glow: -0.1, GlowExplicit: true}},
		{"glow too high", CyberSpec{Glow: 4.5, GlowExplicit: true}},
		{"negative width", CyberSpec{Width: -1}},
		{"negative depth", CyberSpec{Depth: -2}},
		{"negative height", CyberSpec{Height: -3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCyber(tc.spec); err == nil {
				t.Errorf("expected error for %s (%+v), got nil", tc.name, tc.spec)
			}
		})
	}
}
