package scenewaterbody

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildVolcanoAllTypes(t *testing.T) {
	types := VolcanoTypes()
	if len(types) != 7 {
		t.Fatalf("expected 7 volcano types, got %d", len(types))
	}

	for _, vt := range types {
		t.Run(vt, func(t *testing.T) {
			sc, stats, err := BuildVolcano(VolcanoSpec{
				Type:    vt,
				Palette: VolcanoPaletteMagma,
				Seed:    5,
			})
			if err != nil {
				t.Fatalf("BuildVolcano(%s): %v", vt, err)
			}
			if stats.Type != vt {
				t.Errorf("stats.Type = %q, want %q", stats.Type, vt)
			}
			if stats.Vertices < 80 || stats.Triangles < 40 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", vt, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs {
				t.Errorf("%s: expected HasUVs=true", vt)
			}
			if !stats.HasTangents {
				t.Errorf("%s: expected HasTangents=true", vt)
			}
			if len(stats.Materials) < 4 {
				t.Errorf("%s: expected >= 4 materials, got %v", vt, stats.Materials)
			}

			// Verify unit normals and attribute lengths on every part.
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s empty", vt, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", vt, part.Material.Name)
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", vt, part.Material.Name, l)
						}
					}
				}
			}

			// Ground alignment check: resting flush on y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", vt, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s maxY = %v, want > 0.5", vt, stats.Bounds.Max[1])
			}

			// Export GLB and round-trip via gltf.Load.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", vt, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", vt)
			}
			if report.Meshes == 0 {
				t.Errorf("%s: expected report.Meshes > 0", vt)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", vt, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty meshes", vt)
			}
		})
	}
}

func TestBuildVolcanoAllPalettes(t *testing.T) {
	palettes := VolcanoPalettes()
	if len(palettes) != 4 {
		t.Fatalf("expected 4 volcano palettes, got %d", len(palettes))
	}
	seenGLB := make(map[string][]byte, len(palettes))
	for _, pal := range palettes {
		sc, stats, err := BuildVolcano(VolcanoSpec{
			Type:    VolcanoTypeVolcanoDiorama,
			Palette: pal,
			Seed:    3,
		})
		if err != nil {
			t.Fatalf("BuildVolcano(palette=%s): %v", pal, err)
		}
		if stats.Palette != pal {
			t.Errorf("stats.Palette = %q, want %q", stats.Palette, pal)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(%s): %v", pal, err)
		}
		for prevPal, prevBytes := range seenGLB {
			if bytes.Equal(glb, prevBytes) {
				t.Errorf("palettes %q and %q produced identical GLB", prevPal, pal)
			}
		}
		seenGLB[pal] = glb
	}
}

func TestBuildVolcanoGlowVariations(t *testing.T) {
	zero := 0.0
	scOff, stOff, err := BuildVolcano(VolcanoSpec{
		Type:    VolcanoTypeLavaPool,
		Palette: VolcanoPaletteMagma,
		Glow:    &zero,
		Seed:    2,
	})
	if err != nil {
		t.Fatalf("BuildVolcano glow=0: %v", err)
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

	high := 3.5
	scHigh, stHigh, err := BuildVolcano(VolcanoSpec{
		Type:    VolcanoTypeLavaPool,
		Palette: VolcanoPaletteBlueFire,
		Glow:    &high,
		Seed:    2,
	})
	if err != nil {
		t.Fatalf("BuildVolcano glow=3.5: %v", err)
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
	if maxEmissive <= 1.0 {
		t.Fatalf("expected strong emissive with glow=3.5, got max component %v", maxEmissive)
	}
}

func TestBuildVolcanoDimensionOverrides(t *testing.T) {
	sc, st, err := BuildVolcano(VolcanoSpec{
		Type:    VolcanoTypeLavaBridge,
		Palette: VolcanoPaletteSulfur,
		Width:   9.0,
		Depth:   4.5,
		Height:  5.0,
		Seed:    4,
	})
	if err != nil {
		t.Fatalf("BuildVolcano overrides: %v", err)
	}
	if math.Abs(st.Bounds.Min[1]) > 1e-3 {
		t.Errorf("minY = %v, want 0", st.Bounds.Min[1])
	}
	if math.Abs(st.Width-9.0) > 1e-2 {
		t.Errorf("Width = %v, want 9.0", st.Width)
	}
	if math.Abs(st.Depth-4.5) > 1e-2 {
		t.Errorf("Depth = %v, want 4.5", st.Depth)
	}
	if math.Abs(st.Height-5.0) > 1e-2 {
		t.Errorf("Height = %v, want 5.0", st.Height)
	}
	for _, d := range sc.Built.Drawables {
		for _, part := range d.Parts {
			for _, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale: len=%v", l)
				}
			}
		}
	}
}

func TestBuildVolcanoDeterminism(t *testing.T) {
	spec := VolcanoSpec{
		Type:    VolcanoTypeBasaltColumns,
		Palette: VolcanoPaletteMagma,
		Seed:    42,
	}
	sc1, _, err := BuildVolcano(spec)
	if err != nil {
		t.Fatalf("BuildVolcano 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	sc2, _, err := BuildVolcano(spec)
	if err != nil {
		t.Fatalf("BuildVolcano 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildVolcano/ExportGLB not deterministic for identical spec")
	}

	specOther := spec
	specOther.Seed = 99
	sc3, _, err := BuildVolcano(specOther)
	if err != nil {
		t.Fatalf("BuildVolcano seed=99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed=99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Fatalf("different seeds produced identical GLB")
	}
}

func TestBuildVolcanoSceneYAML(t *testing.T) {
	for _, pal := range VolcanoPalettes() {
		t.Run(pal, func(t *testing.T) {
			_, stats, err := BuildVolcano(VolcanoSpec{
				Type:    VolcanoTypeCalderaVent,
				Palette: pal,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("BuildVolcano(%s): %v", pal, err)
			}
			raw, err := BuildVolcanoSceneYAML("vent.glb", stats)
			if err != nil {
				t.Fatalf("BuildVolcanoSceneYAML(%s): %v", pal, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", pal, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", pal, err)
			}
			if !strings.Contains(string(raw), "vent.glb") {
				t.Errorf("scene YAML missing glb reference")
			}
		})
	}
}

func TestBuildVolcanoErrors(t *testing.T) {
	negGlow := -0.5
	highGlow := 4.5
	nanGlow := math.NaN()
	cases := []struct {
		name string
		spec VolcanoSpec
	}{
		{"unknown type", VolcanoSpec{Type: "iceberg"}},
		{"unknown palette", VolcanoSpec{Palette: "neon"}},
		{"negative glow", VolcanoSpec{Glow: &negGlow}},
		{"glow too high", VolcanoSpec{Glow: &highGlow}},
		{"nan glow", VolcanoSpec{Glow: &nanGlow}},
		{"negative width", VolcanoSpec{Width: -1}},
		{"negative depth", VolcanoSpec{Depth: -2}},
		{"negative height", VolcanoSpec{Height: -3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildVolcano(tc.spec); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
