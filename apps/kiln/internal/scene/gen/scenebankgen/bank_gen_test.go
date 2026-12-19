package scenebankgen

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildBankAllPresets(t *testing.T) {
	presets := scenemarina.BankTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 bank presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildBank(scenemarina.BankOptions{
				Type:  preset,
				Style: scenemarina.BankStyleGildedMarble,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBank(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != scenemarina.BankStyleGildedMarble {
				t.Errorf("report.Style = %q, want %q", report.Style, scenemarina.BankStyleGildedMarble)
			}
			if report.Vertices < 48 || report.Triangles < 24 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", preset, report.Vertices, report.Triangles)
			}
			if !report.HasUVs {
				t.Errorf("%s: expected HasUVs=true", preset)
			}
			if !report.HasTangents {
				t.Errorf("%s: expected HasTangents=true", preset)
			}
			if len(report.Materials) < 5 {
				t.Errorf("%s: expected at least 5 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Verify unit normals, finite attributes, matching lengths, and emissive materials.
			hasEmissive := false
			for _, d := range built.Drawables {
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
					for _, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV %+v", preset, part.Material.Name, uv)
						}
					}
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						hasEmissive = true
					}
				}
			}
			if !hasEmissive {
				t.Errorf("%s: expected at least one emissive security material", preset)
			}

			// Verify flush y = 0 grounding.
			if math.Abs(report.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s maxY = %v, want > 0.5", preset, report.Bounds.Max[1])
			}

			// Export GLB and verify gltf.Load round-trip.
			glb, _, err := sceneexportglb.ExportGLB(built, nil)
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
			sceneYAML, err := scenemarina.BuildBankSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildBankSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing bank sky or fog environment", preset)
			}
		})
	}
}

func TestBuildBankAllStyles(t *testing.T) {
	styles := scenemarina.BankStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bank styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildBank(scenemarina.BankOptions{
			Type:  scenemarina.BankTypeVaultDoor,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildBank(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var steel, marble, secRed [3]int
		var foundSteel, foundMarble, foundRed bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "vault_steel":
				foundSteel = true
				steel = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "veined_marble":
				foundMarble = true
				marble = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "security_red":
				foundRed = true
				secRed = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundSteel || !foundMarble || !foundRed {
			t.Fatalf("style=%s missing expected materials (steel=%v marble=%v red=%v)", style, foundSteel, foundMarble, foundRed)
		}
		key := [9]int{steel[0], steel[1], steel[2], marble[0], marble[1], marble[2], secRed[0], secRed[1], secRed[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildBankDeterminismAndDimensions(t *testing.T) {
	opts := scenemarina.BankOptions{
		Type:   scenemarina.BankTypeGrandBankVault,
		Style:  scenemarina.BankStyleModernObsidian,
		Width:  9.2,
		Depth:  7.4,
		Height: 3.9,
		Seed:   42,
	}
	b1, r1, err := BuildBank(opts)
	if err != nil {
		t.Fatalf("BuildBank 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildBank(opts)
	if err != nil {
		t.Fatalf("BuildBank 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildBank output is not deterministic for identical options")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("reports differ between runs: %+v vs %+v", r1, r2)
	}
	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled minY = %v, want 0", r1.Bounds.Min[1])
	}

	// Verify distinct seeds vary procedural geometry (e.g. bullion ingot stacks & vault spoke angles).
	bSeedA, _, err := BuildBank(scenemarina.BankOptions{Type: scenemarina.BankTypeVaultDoor, Seed: 1})
	if err != nil {
		t.Fatalf("BuildBank seed 1: %v", err)
	}
	bSeedB, _, err := BuildBank(scenemarina.BankOptions{Type: scenemarina.BankTypeVaultDoor, Seed: 99})
	if err != nil {
		t.Fatalf("BuildBank seed 99: %v", err)
	}
	glbA, _, _ := sceneexportglb.ExportGLB(bSeedA, nil)
	glbB, _, _ := sceneexportglb.ExportGLB(bSeedB, nil)
	if bytes.Equal(glbA, glbB) {
		t.Errorf("expected distinct seeds to vary vault-door procedural geometry")
	}
}

func TestBuildBankValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts scenemarina.BankOptions
	}{
		{"unknown type", scenemarina.BankOptions{Type: "atm-kiosk"}},
		{"unknown style", scenemarina.BankOptions{Style: "cyber-pink"}},
		{"negative width", scenemarina.BankOptions{Width: -1}},
		{"negative depth", scenemarina.BankOptions{Depth: -0.5}},
		{"negative height", scenemarina.BankOptions{Height: -2}},
		{"NaN width", scenemarina.BankOptions{Width: math.NaN()}},
		{"Inf height", scenemarina.BankOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildBank(tc.opts); err == nil {
				t.Fatalf("BuildBank(%+v) succeeded, want error", tc.opts)
			}
		})
	}
}
