package scenewaterbody

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildStarshipAllPresets(t *testing.T) {
	types := StarshipTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 starship presets, got %d: %v", len(types), types)
	}

	wantMats := []string{
		"hull_armor",
		"secondary_trim",
		"titanium_frame",
		"cockpit_glass",
		"ion_thruster",
		"beacon_light",
		"hazard_yellow",
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildStarship(StarshipSpec{
				Type:    preset,
				Faction: StarshipFactionVanguard,
				Seed:    1,
			})
			if err != nil {
				t.Fatalf("BuildStarship(%s): %v", preset, err)
			}
			if stats.Type != preset || stats.Faction != StarshipFactionVanguard || !stats.Landed {
				t.Fatalf("unexpected stats metadata: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", preset, stats)
			}
			if !stats.HasUVs || !stats.HasTangents || !stats.HasEmissive {
				t.Fatalf("expected UVs, tangents, and emissive on %s: %+v", preset, stats)
			}

			// Verify Y = 0 grounding.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s MinY = %.6f, want 0", preset, stats.Bounds.Min[1])
			}
			// Verify primary horizontal length matches default.
			wantLen := DefaultStarshipLength(preset)
			spanX := stats.Bounds.Max[0] - stats.Bounds.Min[0]
			spanZ := stats.Bounds.Max[2] - stats.Bounds.Min[2]
			gotLen := spanZ
			if preset == StarshipTypeLandingPad || preset == StarshipTypeHangarBay {
				gotLen = max(spanX, spanZ)
			}
			if math.Abs(gotLen-wantLen) > 1e-2 {
				t.Errorf("%s length = %.4f, want %.2f", preset, gotLen, wantLen)
			}

			// Verify outward unit normals, UVs, and tangents on every part.
			for _, d := range sc.Built.Drawables {
				for pi, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d normals mismatch", preset, pi)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d UVs mismatch", preset, pi)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d tangents mismatch", preset, pi)
					}
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length: %.6f", preset, pi, vi, nLen)
						}
					}
				}
			}

			// Verify all 7 PBR materials are present.
			for _, matName := range wantMats {
				if !slices.Contains(stats.Materials, matName) {
					t.Errorf("%s missing material %q in %v", preset, matName, stats.Materials)
				}
			}

			// Export to GLB and round-trip with gltf.Load.
			glb, report, err := ExportStarshipGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportStarshipGLB(%s): %v", preset, err)
			}
			if len(glb) == 0 || report.Meshes <= 0 {
				t.Fatalf("unexpected GLB export report for %s: bytes=%d report=%+v", preset, len(glb), report)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) < 7 {
				t.Fatalf("%s gltf.Load expected >=7 materials, got meshes=%d mats=%d", preset, len(doc.Meshes), len(doc.Materials))
			}
		})
	}
}

func TestBuildStarshipAllFactions(t *testing.T) {
	factions := StarshipFactions()
	if len(factions) != 5 {
		t.Fatalf("expected 5 factions, got %d: %v", len(factions), factions)
	}

	hullColors := make(map[math3d.Vec4]string)
	for _, fac := range factions {
		t.Run(fac, func(t *testing.T) {
			sc, stats, err := BuildStarship(StarshipSpec{
				Type:    StarshipTypeStarfighter,
				Faction: fac,
				Seed:    1,
			})
			if err != nil {
				t.Fatalf("BuildStarship faction %s: %v", fac, err)
			}
			if stats.Faction != fac {
				t.Fatalf("stats.Faction = %q, want %q", stats.Faction, fac)
			}
			var hullCol math3d.Vec4
			found := false
			for _, d := range sc.Built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "hull_armor" {
						hullCol = p.Material.BaseColor
						found = true
						break
					}
				}
			}
			if !found {
				t.Fatalf("faction %s missing hull_armor material", fac)
			}
			if prev, dup := hullColors[hullCol]; dup {
				t.Errorf("faction %s shares identical hull_armor BaseColor with %s", fac, prev)
			}
			hullColors[hullCol] = fac
		})
	}
}

func TestBuildStarshipLandedVsInFlight(t *testing.T) {
	for _, preset := range []string{StarshipTypeStarfighter, StarshipTypeDropship} {
		t.Run(preset, func(t *testing.T) {
			tTrue, tFalse := true, false
			scLanded, statsLanded, err := BuildStarship(StarshipSpec{
				Type:    preset,
				Faction: StarshipFactionCrimson,
				Landed:  &tTrue,
				Seed:    5,
			})
			if err != nil {
				t.Fatalf("BuildStarship(%s landed=true): %v", preset, err)
			}
			scFlight, statsFlight, err := BuildStarship(StarshipSpec{
				Type:    preset,
				Faction: StarshipFactionCrimson,
				Landed:  &tFalse,
				Seed:    5,
			})
			if err != nil {
				t.Fatalf("BuildStarship(%s landed=false): %v", preset, err)
			}
			if !statsLanded.Landed || statsFlight.Landed {
				t.Fatalf("landed flag mismatch: landed=%v flight=%v", statsLanded.Landed, statsFlight.Landed)
			}
			if math.Abs(statsLanded.Bounds.Min[1]) > 1e-3 || math.Abs(statsFlight.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s expected y=0 grounding in both modes: landed=%.5f flight=%.5f",
					preset, statsLanded.Bounds.Min[1], statsFlight.Bounds.Min[1])
			}
			if statsLanded.Triangles == statsFlight.Triangles {
				t.Errorf("%s expected distinct triangle count for landed (%d) vs in-flight (%d)",
					preset, statsLanded.Triangles, statsFlight.Triangles)
			}
			glbLanded, _, err := ExportStarshipGLB(scLanded, statsLanded)
			if err != nil {
				t.Fatalf("ExportStarshipGLB landed: %v", err)
			}
			glbFlight, _, err := ExportStarshipGLB(scFlight, statsFlight)
			if err != nil {
				t.Fatalf("ExportStarshipGLB flight: %v", err)
			}
			if bytes.Equal(glbLanded, glbFlight) {
				t.Errorf("%s expected distinct GLB bytes for landed vs in-flight", preset)
			}
		})
	}
}

func TestBuildStarshipDeterminismLengthAndSceneYAML(t *testing.T) {
	spec := StarshipSpec{
		Type:    StarshipTypeFreighter,
		Faction: StarshipFactionIndustrial,
		Length:  36.0,
		Seed:    42,
	}
	scA, statsA, err := BuildStarship(spec)
	if err != nil {
		t.Fatalf("BuildStarship A: %v", err)
	}
	glbA, _, err := ExportStarshipGLB(scA, statsA)
	if err != nil {
		t.Fatalf("ExportStarshipGLB A: %v", err)
	}

	scB, statsB, err := BuildStarship(spec)
	if err != nil {
		t.Fatalf("BuildStarship B: %v", err)
	}
	glbB, _, err := ExportStarshipGLB(scB, statsB)
	if err != nil {
		t.Fatalf("ExportStarshipGLB B: %v", err)
	}

	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("BuildStarship/ExportStarshipGLB output is not deterministic")
	}

	gotLen := statsA.Bounds.Max[2] - statsA.Bounds.Min[2]
	if math.Abs(gotLen-36.0) > 1e-2 {
		t.Errorf("freighter length = %.4f, want 36.0", gotLen)
	}

	yamlBytes, err := BuildStarshipSceneYAML("freighter.glb", statsA)
	if err != nil {
		t.Fatalf("BuildStarshipSceneYAML: %v", err)
	}
	doc, err := sceneformat.ParseWith(yamlBytes, sceneformat.ParseOptions{File: "freighter.scene.yaml"})
	if err != nil {
		t.Fatalf("sceneformat.ParseWith: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
}

func TestBuildStarshipValidationErrors(t *testing.T) {
	cases := []StarshipSpec{
		{Type: "unknown-ship"},
		{Type: StarshipTypeStarfighter, Faction: "unknown-faction"},
		{Type: StarshipTypeStarfighter, Length: -5.0},
		{Type: StarshipTypeStarfighter, Length: 500.0},
	}
	for _, spec := range cases {
		if _, _, err := BuildStarship(spec); err == nil {
			t.Errorf("expected error for spec %+v, got nil", spec)
		}
	}
}
