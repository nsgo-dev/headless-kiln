package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildOilrigAllPresets(t *testing.T) {
	for _, preset := range MeshOilrigPresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshOilrigOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshOilrig(opts)
			if err != nil {
				t.Fatalf("BuildMeshOilrig(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive flame/beacon material for %s", preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.DeckHeight {
				t.Fatalf("%s boundsMax.Y=%v should exceed deckHeight=%v", preset, rep.BoundsMax[1], rep.DeckHeight)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Emissive != (math3d.Vec3{}) {
					foundEmissive = true
				}
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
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
			}
			if !foundEmissive {
				t.Fatalf("%s missing emissive material part", preset)
			}
		})
	}
}

func TestBuildOilrigFeatureTogglesAndDimensions(t *testing.T) {
	base := DefaultMeshOilrigOptions()
	base.Preset = "offshore"
	_, repBase, err := BuildMeshOilrig(base)
	if err != nil {
		t.Fatalf("offshore base: %v", err)
	}

	noFlare := base
	noFlare.Flare = false
	_, repNoFlare, err := BuildMeshOilrig(noFlare)
	if err != nil {
		t.Fatalf("offshore no flare: %v", err)
	}
	if repBase.Triangles <= repNoFlare.Triangles {
		t.Fatalf("expected flare to add triangles: with=%d without=%d", repBase.Triangles, repNoFlare.Triangles)
	}

	noHeli := base
	noHeli.Helipad = false
	_, repNoHeli, err := BuildMeshOilrig(noHeli)
	if err != nil {
		t.Fatalf("offshore no helipad: %v", err)
	}
	if repBase.Triangles <= repNoHeli.Triangles {
		t.Fatalf("expected helipad to add triangles: with=%d without=%d", repBase.Triangles, repNoHeli.Triangles)
	}

	moreLegs := base
	moreLegs.Legs = 6
	_, repLegs, err := BuildMeshOilrig(moreLegs)
	if err != nil {
		t.Fatalf("offshore 6 legs: %v", err)
	}
	if repLegs.Legs != 6 || repLegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected 6 legs to add geometry: legs=%d tris=%d vs base=%d", repLegs.Legs, repLegs.Triangles, repBase.Triangles)
	}

	highSeg := base
	highSeg.Segments = 20
	_, repHighSeg, err := BuildMeshOilrig(highSeg)
	if err != nil {
		t.Fatalf("offshore high segments: %v", err)
	}
	if repHighSeg.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to add triangles: seg20=%d seg12=%d", repHighSeg.Triangles, repBase.Triangles)
	}

	tall := base
	tall.DeckHeight = 24
	tall.DerrickHeight = 32
	_, repTall, err := BuildMeshOilrig(tall)
	if err != nil {
		t.Fatalf("offshore tall: %v", err)
	}
	if repTall.BoundsMax[1] <= repBase.BoundsMax[1]+10 {
		t.Fatalf("expected taller deck+derrick to increase boundsMax.Y: tall=%v base=%v", repTall.BoundsMax[1], repBase.BoundsMax[1])
	}
}

func TestBuildOilrigDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "rig_a.glb")
	outB := filepath.Join(dir, "rig_b.glb")
	outC := filepath.Join(dir, "rig_c.glb")

	opts := DefaultMeshOilrigOptions()
	opts.Preset = "fortress"
	opts.SteelColor = "#604234"
	opts.HullColor = "#75503a"
	opts.DeckColor = "#484440"
	opts.WarningColor = "#c88820"
	opts.FlameColor = "#ff7018"
	opts.Seed = 42

	repA, err := WriteMeshOilrigGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshOilrigGLB A: %v", err)
	}
	repB, err := WriteMeshOilrigGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshOilrigGLB B: %v", err)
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
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bytes != len(bytesA) {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshOilrigGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshOilrigGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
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

func TestBuildOilrigValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshOilrigOptions)
	}{
		{"bad preset", func(o *MeshOilrigOptions) { o.Preset = "refinery" }},
		{"neg length", func(o *MeshOilrigOptions) { o.Length = -1 }},
		{"nan length", func(o *MeshOilrigOptions) { o.Length = math.NaN() }},
		{"neg width", func(o *MeshOilrigOptions) { o.Width = -2 }},
		{"inf deckHeight", func(o *MeshOilrigOptions) { o.DeckHeight = math.Inf(1) }},
		{"neg derrickHeight", func(o *MeshOilrigOptions) { o.DerrickHeight = -5 }},
		{"low legs", func(o *MeshOilrigOptions) { o.Legs = 2 }},
		{"high legs", func(o *MeshOilrigOptions) { o.Legs = 9 }},
		{"low segments", func(o *MeshOilrigOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshOilrigOptions) { o.Segments = 33 }},
		{"bad steel color", func(o *MeshOilrigOptions) { o.SteelColor = "steel" }},
		{"bad hull color", func(o *MeshOilrigOptions) { o.HullColor = "#12345" }},
		{"bad deck color", func(o *MeshOilrigOptions) { o.DeckColor = "#zzzzzz" }},
		{"bad warning color", func(o *MeshOilrigOptions) { o.WarningColor = "yellow" }},
		{"bad flame color", func(o *MeshOilrigOptions) { o.FlameColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshOilrigOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshOilrig(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshOilrigGLB("   ", DefaultMeshOilrigOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
