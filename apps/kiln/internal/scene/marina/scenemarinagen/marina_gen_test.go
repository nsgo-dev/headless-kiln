package scenemarinagen

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildMarinaStylesAndMaterials(t *testing.T) {
	styles := scenemarina.MarinaStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 marina styles, got %d: %v", len(styles), styles)
	}

	seenHull := make(map[[3]float32]string)
	seenLantern := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildMarina(scenemarina.MarinaOptions{
			Type:  scenemarina.MarinaTypeMarinaCove,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildMarina(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s marina-cove expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "hull_paint":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenHull[key]; dup {
					t.Errorf("style %q shares hull_paint color with %q", style, prev)
				}
				seenHull[key] = style
			case "lantern_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenLantern[key]; dup {
					t.Errorf("style %q shares lantern_glow emissive with %q", style, prev)
				}
				seenLantern[key] = style
			}
		}
	}

	// Spot-check key materials per signature preset.
	_, stallRep, err := BuildMarina(scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeFishStall, Style: scenemarina.MarinaStyleMediterraneanWhite, Seed: 2})
	if err != nil {
		t.Fatalf("fish-stall: %v", err)
	}
	for _, want := range []string{"awning_stripe", "ice_shimmer", "fish_catch", "brass_hardware"} {
		if !slices.Contains(stallRep.Materials, want) {
			t.Errorf("fish-stall missing expected material %q: %v", want, stallRep.Materials)
		}
	}

	_, rackRep, err := BuildMarina(scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeNetRack, Style: scenemarina.MarinaStyleNordicRed, Seed: 3})
	if err != nil {
		t.Fatalf("net-rack: %v", err)
	}
	for _, want := range []string{"rope_fiber", "glass_float", "pier_timber"} {
		if !slices.Contains(rackRep.Materials, want) {
			t.Errorf("net-rack missing expected material %q: %v", want, rackRep.Materials)
		}
	}

	_, fuelRep, err := BuildMarina(scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeFuelDock, Style: scenemarina.MarinaStyleFoggyHarbor, Seed: 4})
	if err != nil {
		t.Fatalf("fuel-dock: %v", err)
	}
	if !fuelRep.HasEmissive || !slices.Contains(fuelRep.Materials, "rubber_fender") || !slices.Contains(fuelRep.Materials, "lantern_glow") {
		t.Errorf("fuel-dock missing expected emissive/hose materials: %+v", fuelRep)
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildMarina(scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeBoathouse, Seed: 4})
	if err != nil {
		t.Fatalf("boathouse default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildMarina(scenemarina.MarinaOptions{
		Type:   scenemarina.MarinaTypeBoathouse,
		Width:  9.6,
		Depth:  11.1,
		Height: 10.4,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("boathouse scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled boathouse height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	for _, p := range scaledBuilt.Drawables[0].Parts {
		for _, n := range p.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("non-uniform scaled normal not unit length: %.6f", nLen)
			}
		}
	}
}

func TestBuildMarinaSceneYAML(t *testing.T) {
	for _, style := range scenemarina.MarinaStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildMarina(scenemarina.MarinaOptions{
				Type:  scenemarina.MarinaTypeFishingTrawler,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildMarina(%s): %v", style, err)
			}
			raw, err := scenemarina.BuildMarinaSceneYAML("fishing_trawler.glb", rep)
			if err != nil {
				t.Fatalf("BuildMarinaSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected coastal environment in %s scene", style)
			}
		})
	}
}

func TestBuildMarinaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts scenemarina.MarinaOptions
	}{
		{"bad type", scenemarina.MarinaOptions{Type: "aircraft-carrier"}},
		{"bad style", scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeWoodenPier, Style: "tropical-neon"}},
		{"negative width", scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeWoodenPier, Width: -1.0}},
		{"negative depth", scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeWoodenPier, Depth: -1.0}},
		{"negative height", scenemarina.MarinaOptions{Type: scenemarina.MarinaTypeWoodenPier, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMarina(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
