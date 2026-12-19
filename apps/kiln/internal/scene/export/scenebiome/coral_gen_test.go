package scenebiome

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCoralAllTypes(t *testing.T) {
	types := CoralTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 coral types, got %d", len(types))
	}

	for _, ct := range types {
		t.Run(ct, func(t *testing.T) {
			sc, stats, err := BuildCoral(CoralSpec{
				Type: ct,
				Zone: CoralZoneTropical,
				Seed: 7,
			})
			if err != nil {
				t.Fatalf("BuildCoral(%s): %v", ct, err)
			}
			if stats.Type != ct {
				t.Errorf("stats.Type = %q, want %q", stats.Type, ct)
			}
			if stats.Zone != CoralZoneTropical {
				t.Errorf("stats.Zone = %q, want %q", stats.Zone, CoralZoneTropical)
			}
			if stats.Vertices < 80 || stats.Triangles < 40 {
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

			// Verify unit normals and matching vertex attribute counts.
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
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", ct, part.Material.Name, l)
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

			// GLB export and round-trip via gltf.Load.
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

func TestBuildCoralAllZones(t *testing.T) {
	zones := CoralZones()
	if len(zones) != 4 {
		t.Fatalf("expected 4 coral zones, got %d", len(zones))
	}

	seenGLB := make(map[string][]byte, len(zones))
	for _, z := range zones {
		sc, stats, err := BuildCoral(CoralSpec{
			Type: CoralTypeReefDiorama,
			Zone: z,
			Seed: 3,
		})
		if err != nil {
			t.Fatalf("BuildCoral(zone=%s): %v", z, err)
		}
		if stats.Zone != z {
			t.Errorf("stats.Zone = %q, want %q", stats.Zone, z)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(zone=%s): %v", z, err)
		}
		for prevZone, prevBytes := range seenGLB {
			if bytes.Equal(glb, prevBytes) {
				t.Errorf("zones %q and %q produced identical GLB", prevZone, z)
			}
		}
		seenGLB[z] = glb
	}
}

func TestBuildCoralGlowVariation(t *testing.T) {
	for _, ct := range []string{CoralTypeAnemone, CoralTypeAbyssalVent} {
		t.Run(ct, func(t *testing.T) {
			zero := 0.0
			scOff, stOff, err := BuildCoral(CoralSpec{
				Type: ct,
				Zone: CoralZoneAbyssal,
				Glow: &zero,
				Seed: 4,
			})
			if err != nil {
				t.Fatalf("BuildCoral(%s, glow=0): %v", ct, err)
			}
			if stOff.Glow != 0 {
				t.Fatalf("stOff.Glow = %v, want 0", stOff.Glow)
			}
			for _, d := range scOff.Built.Drawables {
				for _, p := range d.Parts {
					e := p.Material.Emissive
					if e.X != 0 || e.Y != 0 || e.Z != 0 {
						t.Errorf("%s material %q still has emissive %+v when glow=0", ct, p.Material.Name, e)
					}
				}
			}

			high := 2.5
			scHigh, stHigh, err := BuildCoral(CoralSpec{
				Type: ct,
				Zone: CoralZoneAbyssal,
				Glow: &high,
				Seed: 4,
			})
			if err != nil {
				t.Fatalf("BuildCoral(%s, glow=2.5): %v", ct, err)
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
				t.Fatalf("%s: expected strong emissive with glow=2.5, got max component %v", ct, maxEmissive)
			}
		})
	}
}

func TestBuildCoralDeterminismAndDimensions(t *testing.T) {
	spec := CoralSpec{
		Type:   CoralTypeStaghornCoral,
		Zone:   CoralZoneTropical,
		Width:  3.6,
		Depth:  3.2,
		Height: 3.0,
		Seed:   42,
	}
	sc1, st1, err := BuildCoral(spec)
	if err != nil {
		t.Fatalf("BuildCoral #1: %v", err)
	}
	sc2, st2, err := BuildCoral(spec)
	if err != nil {
		t.Fatalf("BuildCoral #2: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCoral is not deterministic for identical seed and spec")
	}
	if st1.Triangles != st2.Triangles || st1.Vertices != st2.Vertices {
		t.Fatalf("stats mismatch: %+v vs %+v", st1, st2)
	}

	// Different seed produces distinct geometry.
	specDiff := spec
	specDiff.Seed = 99
	sc3, _, err := BuildCoral(specDiff)
	if err != nil {
		t.Fatalf("BuildCoral seed=99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed=99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}
}

func TestBuildCoralSceneDocValidation(t *testing.T) {
	for _, z := range CoralZones() {
		t.Run(z, func(t *testing.T) {
			_, stats, err := BuildCoral(CoralSpec{
				Type: CoralTypeSeaArch,
				Zone: z,
				Seed: 2,
			})
			if err != nil {
				t.Fatalf("BuildCoral(%s): %v", z, err)
			}
			doc, yamlBytes, err := BuildCoralSceneDoc(stats, "sea_arch.glb")
			if err != nil {
				t.Fatalf("BuildCoralSceneDoc(%s): %v", z, err)
			}
			if doc == nil || len(yamlBytes) == 0 {
				t.Fatalf("empty scene doc for zone %s", z)
			}
			parsed, err := sceneformat.Parse(yamlBytes)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", z, err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", z, err)
			}
		})
	}
}

func TestBuildCoralValidationErrors(t *testing.T) {
	negGlow := -0.5
	highGlow := 3.5
	cases := []struct {
		name string
		spec CoralSpec
	}{
		{"invalid type", CoralSpec{Type: "submarine"}},
		{"invalid zone", CoralSpec{Type: CoralTypeStaghornCoral, Zone: "arctic"}},
		{"negative glow", CoralSpec{Type: CoralTypeAnemone, Glow: &negGlow}},
		{"glow too high", CoralSpec{Type: CoralTypeAnemone, Glow: &highGlow}},
		{"negative width", CoralSpec{Type: CoralTypeStaghornCoral, Width: -1}},
		{"negative depth", CoralSpec{Type: CoralTypeStaghornCoral, Depth: -1}},
		{"negative height", CoralSpec{Type: CoralTypeStaghornCoral, Height: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCoral(tc.spec); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
