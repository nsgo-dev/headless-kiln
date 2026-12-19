package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPierAllPresets(t *testing.T) {
	presets := []string{"fishing", "boardwalk", "wharf", "boathouse", "stone"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPierOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPier(opts)
			if err != nil {
				t.Fatalf("BuildMeshPier(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] > -opts.PilingDepth+0.05 {
				t.Fatalf("%s pilings/foundation should reach -pilingDepth (%v): boundsMin=%v", preset, -opts.PilingDepth, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.DeckHeight {
				t.Fatalf("%s boundsMax.Y (%v) should exceed deckHeight (%v)", preset, rep.BoundsMax[1], opts.DeckHeight)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					foundEmissive = true
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected an emissive light/beacon material", preset)
			}
		})
	}
}

func TestBuildPierParameterOptions(t *testing.T) {
	base := DefaultMeshPierOptions()
	base.Preset = "fishing"
	base.Bays = 3
	base.LanternCount = 0
	base.Segments = 8
	_, repBase, err := BuildMeshPier(base)
	if err != nil {
		t.Fatalf("base fishing: %v", err)
	}
	if repBase.Submeshes != 4 {
		t.Fatalf("expected 4 submeshes when lanternCount=0 on fishing pier, got %d", repBase.Submeshes)
	}

	rich := base
	rich.Bays = 8
	rich.LanternCount = 4
	rich.Segments = 20
	rich.Length = 20.0
	rich.Width = 5.0
	rich.DeckHeight = 2.0
	rich.PilingDepth = 3.2
	_, repRich, err := BuildMeshPier(rich)
	if err != nil {
		t.Fatalf("rich fishing: %v", err)
	}
	if repRich.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes when lanternCount=4, got %d", repRich.Submeshes)
	}
	if repRich.Triangles <= repBase.Triangles || repRich.Vertices <= repBase.Vertices {
		t.Fatalf("expected richer parameters to yield more geometry: rich=(%d,%d) base=(%d,%d)",
			repRich.Vertices, repRich.Triangles, repBase.Vertices, repBase.Triangles)
	}
	if repRich.BoundsMax[2] <= repBase.BoundsMax[2] {
		t.Fatalf("expected longer pier to extend further along Z: rich=%v base=%v", repRich.BoundsMax, repBase.BoundsMax)
	}
}

func TestBuildPierDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "pier_a.glb")
	outB := filepath.Join(dir, "pier_b.glb")
	outC := filepath.Join(dir, "pier_c.glb")

	opts := DefaultMeshPierOptions()
	opts.Preset = "wharf"
	opts.WoodColor = "#7d8287"
	opts.PilingColor = "#3a4044"
	opts.MetalColor = "#42484e"
	opts.RopeColor = "#e0b020"
	opts.LightColor = "#f0f8ff"
	opts.Seed = 42

	repA, err := WriteMeshPierGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPierGLB A: %v", err)
	}
	repB, err := WriteMeshPierGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPierGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	// Different seed produces distinct deterministic geometry on fishing preset (plank jitter).
	optsFishA := DefaultMeshPierOptions()
	optsFishA.Preset = "fishing"
	optsFishA.Seed = 11
	if _, err := WriteMeshPierGLB(outA, optsFishA); err != nil {
		t.Fatalf("WriteMeshPierGLB fish A: %v", err)
	}
	optsFishC := optsFishA
	optsFishC.Seed = 99
	if _, err := WriteMeshPierGLB(outC, optsFishC); err != nil {
		t.Fatalf("WriteMeshPierGLB fish C: %v", err)
	}
	fishBytesA, _ := os.ReadFile(outA)
	fishBytesC, _ := os.ReadFile(outC)
	if bytes.Equal(fishBytesA, fishBytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	g, err := gltf.Load(bytesB, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildPierValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPierOptions)
	}{
		{"bad preset", func(o *MeshPierOptions) { o.Preset = "marina" }},
		{"zero length", func(o *MeshPierOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshPierOptions) { o.Width = -2 }},
		{"nan deckHeight", func(o *MeshPierOptions) { o.DeckHeight = math.NaN() }},
		{"neg pilingDepth", func(o *MeshPierOptions) { o.PilingDepth = -0.1 }},
		{"low bays", func(o *MeshPierOptions) { o.Bays = 1 }},
		{"high bays", func(o *MeshPierOptions) { o.Bays = 25 }},
		{"neg lanterns", func(o *MeshPierOptions) { o.LanternCount = -1 }},
		{"high lanterns", func(o *MeshPierOptions) { o.LanternCount = 17 }},
		{"low segments", func(o *MeshPierOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshPierOptions) { o.Segments = 49 }},
		{"bad wood color", func(o *MeshPierOptions) { o.WoodColor = "oak" }},
		{"bad piling color", func(o *MeshPierOptions) { o.PilingColor = "#123" }},
		{"bad metal color", func(o *MeshPierOptions) { o.MetalColor = "#zzzzzz" }},
		{"bad rope color", func(o *MeshPierOptions) { o.RopeColor = "tan" }},
		{"bad light color", func(o *MeshPierOptions) { o.LightColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPierOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPier(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPierGLB("   ", DefaultMeshPierOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
