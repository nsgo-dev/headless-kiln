package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func maltBoolPtr(v bool) *bool { return &v }

func TestMeshAltarAllStylesBuildGroundAndRoundTrip(t *testing.T) {
	styles := MeshAltarStyles()
	if len(styles) != 5 {
		t.Fatalf("MeshAltarStyles len = %d, want 5", len(styles))
	}

	for _, style := range styles {
		t.Run(string(style), func(t *testing.T) {
			built, rep, err := BuildMeshAltar(MeshAltarOptions{
				Style: style,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMeshAltar(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildMeshAltar(%s) returned empty built scene", style)
			}
			if rep.Style != style {
				t.Errorf("Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 4 {
				t.Errorf("expected at least 4 PBR materials for %s, got %v", style, rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Errorf("missing UVs or tangents: hasUVs=%v hasTangents=%v", rep.HasUVs, rep.HasTangents)
			}
			if !rep.HasEmissive {
				t.Errorf("expected HasEmissive=true by default for %s", style)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-3 {
				t.Errorf("altar not grounded on y=0: minY=%f", rep.Bounds.Min[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("normal count mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("UV count mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("tangent count mismatch in %s", p.Material.Name)
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %s[%d]: len=%f", p.Material.Name, i, l)
						}
					}
				}
			}

			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty document", style)
			}
		})
	}
}

func TestMeshAltarToggles(t *testing.T) {
	// Default: steps=true, candles=true, glow=true.
	_, defRep, err := BuildMeshAltar(MeshAltarOptions{
		Style: MeshAltarTemple,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("default build: %v", err)
	}
	if !defRep.Steps || !defRep.Candles || !defRep.Glow {
		t.Fatalf("unexpected defaults: steps=%v candles=%v glow=%v", defRep.Steps, defRep.Candles, defRep.Glow)
	}
	if !slices.Contains(defRep.Materials, "altar_wax") {
		t.Errorf("expected altar_wax material when candles=true, got %v", defRep.Materials)
	}
	if !defRep.HasEmissive {
		t.Errorf("expected HasEmissive=true when glow=true")
	}

	// steps=false should reduce overall footprint & still be grounded at y=0.
	_, noStepsRep, err := BuildMeshAltar(MeshAltarOptions{
		Style: MeshAltarTemple,
		Steps: maltBoolPtr(false),
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("no-steps build: %v", err)
	}
	if noStepsRep.Steps {
		t.Errorf("expected Steps=false")
	}
	if math.Abs(noStepsRep.Bounds.Min[1]) > 1e-3 {
		t.Errorf("no-steps altar not grounded: minY=%f", noStepsRep.Bounds.Min[1])
	}
	defFootprintX := defRep.Bounds.Max[0] - defRep.Bounds.Min[0]
	noStepsFootprintX := noStepsRep.Bounds.Max[0] - noStepsRep.Bounds.Min[0]
	if noStepsFootprintX >= defFootprintX {
		t.Errorf("expected steps=false to reduce X footprint: %f >= %f", noStepsFootprintX, defFootprintX)
	}

	// candles=false should omit wax material and reduce triangle count.
	_, noCandlesRep, err := BuildMeshAltar(MeshAltarOptions{
		Style:   MeshAltarTemple,
		Candles: maltBoolPtr(false),
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("no-candles build: %v", err)
	}
	if noCandlesRep.Candles {
		t.Errorf("expected Candles=false")
	}
	if slices.Contains(noCandlesRep.Materials, "altar_wax") {
		t.Errorf("unexpected altar_wax material when candles=false")
	}
	if noCandlesRep.Triangles >= defRep.Triangles {
		t.Errorf("expected candles=false to reduce triangles: %d >= %d", noCandlesRep.Triangles, defRep.Triangles)
	}

	// glow=false should produce zero emissive materials across all styles.
	for _, style := range MeshAltarStyles() {
		built, rep, err := BuildMeshAltar(MeshAltarOptions{
			Style: style,
			Glow:  maltBoolPtr(false),
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("no-glow build (%s): %v", style, err)
		}
		if rep.Glow || rep.HasEmissive {
			t.Errorf("style %s: expected Glow=false and HasEmissive=false, got glow=%v hasEmissive=%v", style, rep.Glow, rep.HasEmissive)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				em := p.Material.Emissive
				if em.X != 0 || em.Y != 0 || em.Z != 0 {
					t.Errorf("style %s: material %s has non-zero emissive %+v with glow=false", style, p.Material.Name, em)
				}
			}
		}
	}
}

func TestMeshAltarDeterminismAndColors(t *testing.T) {
	opts := MeshAltarOptions{
		Style:       MeshAltarRunic,
		StoneColor:  "#4A5568",
		ClothColor:  "2B1B3D",
		AccentColor: "#0CF",
		Seed:        42,
	}
	b1, r1, err := BuildMeshAltar(opts)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	b2, r2, err := BuildMeshAltar(opts)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	if r1.StoneColor != "#4A5568" || r1.ClothColor != "#2B1B3D" || r1.AccentColor != "#00CCFF" {
		t.Errorf("unexpected canonical colors: stone=%s cloth=%s accent=%s", r1.StoneColor, r1.ClothColor, r1.AccentColor)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", r1, r2)
	}
	g1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export first GLB: %v", err)
	}
	g2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export second GLB: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("GLB bytes differ for identical seed (%d vs %d bytes)", len(g1), len(g2))
	}

	// Different seed should yield different GLB bytes (organic rune/candle variation).
	optsDiff := opts
	optsDiff.Seed = 99
	b3, _, err := BuildMeshAltar(optsDiff)
	if err != nil {
		t.Fatalf("diff seed build: %v", err)
	}
	g3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("export diff seed GLB: %v", err)
	}
	if bytes.Equal(g1, g3) {
		t.Errorf("expected different seed to produce distinct geometry bytes")
	}
}

func TestMeshAltarDimensionOverridesAndWriteGLB(t *testing.T) {
	_, baseRep, err := BuildMeshAltar(MeshAltarOptions{Style: MeshAltarGothic, Seed: 3})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	outPath := filepath.Join(t.TempDir(), "gothic_altar.glb")
	scaledRep, nBytes, err := WriteMeshAltarGLB(outPath, MeshAltarOptions{
		Style:  MeshAltarGothic,
		Width:  baseRep.Width * 1.5,
		Depth:  baseRep.Depth * 1.25,
		Height: baseRep.Height * 1.2,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("WriteMeshAltarGLB: %v", err)
	}
	if nBytes <= 0 {
		t.Fatalf("expected positive GLB byte count, got %d", nBytes)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read written GLB: %v", err)
	}
	if len(raw) != nBytes {
		t.Errorf("file size = %d, reported = %d", len(raw), nBytes)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load written GLB: %v", err)
	}

	baseDX := baseRep.Bounds.Max[0] - baseRep.Bounds.Min[0]
	scaledDX := scaledRep.Bounds.Max[0] - scaledRep.Bounds.Min[0]
	if math.Abs(scaledDX/baseDX-1.5) > 0.02 {
		t.Errorf("scaled X ratio = %f, want ~1.5", scaledDX/baseDX)
	}
	baseDY := baseRep.Bounds.Max[1] - baseRep.Bounds.Min[1]
	scaledDY := scaledRep.Bounds.Max[1] - scaledRep.Bounds.Min[1]
	if math.Abs(scaledDY/baseDY-1.2) > 0.02 {
		t.Errorf("scaled Y ratio = %f, want ~1.2", scaledDY/baseDY)
	}
}

func TestMeshAltarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshAltarOptions
	}{
		{name: "bad style", opts: MeshAltarOptions{Style: "invalid-style"}},
		{name: "negative width", opts: MeshAltarOptions{Width: -1.0}},
		{name: "negative depth", opts: MeshAltarOptions{Depth: -0.5}},
		{name: "nan height", opts: MeshAltarOptions{Height: math.NaN()}},
		{name: "bad stone color", opts: MeshAltarOptions{StoneColor: "#GGGGGG"}},
		{name: "bad cloth color", opts: MeshAltarOptions{ClothColor: "not-a-color"}},
		{name: "bad accent color", opts: MeshAltarOptions{AccentColor: "#12345"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshAltar(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
