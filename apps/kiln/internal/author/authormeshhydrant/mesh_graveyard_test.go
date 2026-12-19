package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildGraveyardAllPresets(t *testing.T) {
	presets := []string{"gothic", "medieval", "haunted", "japanese", "memorial"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshGraveyardOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshGraveyard(opts)
			if err != nil {
				t.Fatalf("BuildMeshGraveyard(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] < -0.15 || rep.BoundsMin[1] > 0.05 {
				t.Fatalf("%s not grounded near Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "graveyard_glow" && part.Material.Emissive != (math3d.Vec3{}) {
					foundEmissive = true
				}
				m := part.Mesh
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
				t.Fatalf("%s missing emissive graveyard_glow material", preset)
			}
		})
	}
}

func TestBuildGraveyardOptionsVariation(t *testing.T) {
	base := DefaultMeshGraveyardOptions()
	base.Preset = "gothic"
	_, repBase, err := BuildMeshGraveyard(base)
	if err != nil {
		t.Fatalf("base gothic: %v", err)
	}

	noFence := base
	noFence.Fence = false
	_, repNoFence, err := BuildMeshGraveyard(noFence)
	if err != nil {
		t.Fatalf("no fence: %v", err)
	}
	if repBase.Triangles <= repNoFence.Triangles {
		t.Fatalf("expected fence to add triangles: with=%d without=%d", repBase.Triangles, repNoFence.Triangles)
	}

	noGate := base
	noGate.Gate = false
	_, repNoGate, err := BuildMeshGraveyard(noGate)
	if err != nil {
		t.Fatalf("no gate: %v", err)
	}
	if repBase.Triangles <= repNoGate.Triangles {
		t.Fatalf("expected gate to add triangles: with=%d without=%d", repBase.Triangles, repNoGate.Triangles)
	}

	moreGraves := base
	moreGraves.Graves = 24
	_, repMore, err := BuildMeshGraveyard(moreGraves)
	if err != nil {
		t.Fatalf("more graves: %v", err)
	}
	if repMore.Triangles <= repBase.Triangles {
		t.Fatalf("expected more graves to add triangles: 24=%d 12=%d", repMore.Triangles, repBase.Triangles)
	}

	larger := base
	larger.Width = 20.0
	larger.Depth = 18.0
	_, repLarge, err := BuildMeshGraveyard(larger)
	if err != nil {
		t.Fatalf("larger plot: %v", err)
	}
	if repLarge.BoundsMax[0]-repLarge.BoundsMin[0] < 19.5 || repLarge.BoundsMax[2]-repLarge.BoundsMin[2] < 17.5 {
		t.Fatalf("unexpected larger bounds: min=%v max=%v", repLarge.BoundsMin, repLarge.BoundsMax)
	}

	highSeg := base
	highSeg.Segments = 24
	_, repHighSeg, err := BuildMeshGraveyard(highSeg)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	lowSeg := base
	lowSeg.Segments = 6
	_, repLowSeg, err := BuildMeshGraveyard(lowSeg)
	if err != nil {
		t.Fatalf("low segments: %v", err)
	}
	if repHighSeg.Triangles <= repLowSeg.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg24=%d seg6=%d", repHighSeg.Triangles, repLowSeg.Triangles)
	}
}

func TestBuildGraveyardDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "graveyard_a.glb")
	outB := filepath.Join(dir, "graveyard_b.glb")
	outC := filepath.Join(dir, "graveyard_c.glb")

	opts := DefaultMeshGraveyardOptions()
	opts.Preset = "haunted"
	opts.Graves = 10
	opts.Leaning = 0.75
	opts.StoneColor = "#666b70"
	opts.IronColor = "#1f2226"
	opts.GroundColor = "#2c2824"
	opts.MossColor = "#2f4b38"
	opts.GlowColor = "#33ffbb"
	opts.Seed = 42

	repA, err := WriteMeshGraveyardGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGraveyardGLB A: %v", err)
	}
	repB, err := WriteMeshGraveyardGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGraveyardGLB B: %v", err)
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

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshGraveyardGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshGraveyardGLB C: %v", err)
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
	if len(g.Materials) < 4 {
		t.Fatalf("expected >=4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildGraveyardValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGraveyardOptions)
	}{
		{"bad preset", func(o *MeshGraveyardOptions) { o.Preset = "crypt" }},
		{"narrow width", func(o *MeshGraveyardOptions) { o.Width = 2.0 }},
		{"huge width", func(o *MeshGraveyardOptions) { o.Width = 80.0 }},
		{"nan width", func(o *MeshGraveyardOptions) { o.Width = math.NaN() }},
		{"narrow depth", func(o *MeshGraveyardOptions) { o.Depth = 1.0 }},
		{"inf depth", func(o *MeshGraveyardOptions) { o.Depth = math.Inf(1) }},
		{"low graves", func(o *MeshGraveyardOptions) { o.Graves = 1 }},
		{"high graves", func(o *MeshGraveyardOptions) { o.Graves = 65 }},
		{"neg leaning", func(o *MeshGraveyardOptions) { o.Leaning = -0.1 }},
		{"high leaning", func(o *MeshGraveyardOptions) { o.Leaning = 1.2 }},
		{"low segments", func(o *MeshGraveyardOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshGraveyardOptions) { o.Segments = 33 }},
		{"bad stone color", func(o *MeshGraveyardOptions) { o.StoneColor = "gray" }},
		{"bad iron color", func(o *MeshGraveyardOptions) { o.IronColor = "#12345" }},
		{"bad ground color", func(o *MeshGraveyardOptions) { o.GroundColor = "#zzzzzz" }},
		{"bad moss color", func(o *MeshGraveyardOptions) { o.MossColor = "green" }},
		{"bad glow color", func(o *MeshGraveyardOptions) { o.GlowColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGraveyardOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGraveyard(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGraveyardGLB("   ", DefaultMeshGraveyardOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
