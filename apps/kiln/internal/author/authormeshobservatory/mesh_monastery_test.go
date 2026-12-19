package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMonasteryAllPresets(t *testing.T) {
	presets := []string{"abbey", "tibetan", "zen", "meteora", "ruined"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshMonasteryOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMonastery(opts)
			if err != nil {
				t.Fatalf("BuildMeshMonastery(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.WallHeight {
				t.Fatalf("%s unexpectedly short: boundsMax.Y=%v, wallHeight=%v", preset, rep.BoundsMax[1], opts.WallHeight)
			}

			for pi, part := range built.Drawables[0].Parts {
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
		})
	}
}

func TestBuildMonasteryParametersAffectGeometry(t *testing.T) {
	base := DefaultMeshMonasteryOptions()
	base.Preset = "abbey"
	base.Bays = 3
	base.Segments = 10
	_, repBase, err := BuildMeshMonastery(base)
	if err != nil {
		t.Fatalf("base abbey: %v", err)
	}

	detailed := base
	detailed.Bays = 7
	detailed.Segments = 24
	detailed.TowerHeight = 20.0
	_, repDet, err := BuildMeshMonastery(detailed)
	if err != nil {
		t.Fatalf("detailed abbey: %v", err)
	}
	if repDet.Triangles <= repBase.Triangles {
		t.Fatalf("expected more bays/segments to increase triangles: det=%d base=%d", repDet.Triangles, repBase.Triangles)
	}
	if repDet.BoundsMax[1] <= repBase.BoundsMax[1] {
		t.Fatalf("expected taller towerHeight to raise boundsMax.Y: det=%v base=%v", repDet.BoundsMax[1], repBase.BoundsMax[1])
	}
}

func TestBuildMonasteryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "monastery_a.glb")
	outB := filepath.Join(dir, "monastery_b.glb")
	outC := filepath.Join(dir, "monastery_c.glb")

	opts := DefaultMeshMonasteryOptions()
	opts.Preset = "meteora"
	opts.Width = 16.0
	opts.Depth = 15.0
	opts.WallHeight = 4.2
	opts.TowerHeight = 16.0
	opts.Bays = 4
	opts.RoofPitch = 28.0
	opts.Segments = 16
	opts.WallColor = "#d2c4aa"
	opts.RoofColor = "#aa4c35"
	opts.TrimColor = "#6f6960"
	opts.WoodColor = "#593b24"
	opts.AccentColor = "#cfa648"
	opts.Seed = 42

	repA, err := WriteMeshMonasteryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMonasteryGLB A: %v", err)
	}
	repB, err := WriteMeshMonasteryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMonasteryGLB B: %v", err)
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
	if _, err := WriteMeshMonasteryGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMonasteryGLB C: %v", err)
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

func TestBuildMonasteryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMonasteryOptions)
	}{
		{"bad preset", func(o *MeshMonasteryOptions) { o.Preset = "citadel" }},
		{"zero width", func(o *MeshMonasteryOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshMonasteryOptions) { o.Depth = -4 }},
		{"nan wall height", func(o *MeshMonasteryOptions) { o.WallHeight = math.NaN() }},
		{"inf tower height", func(o *MeshMonasteryOptions) { o.TowerHeight = math.Inf(1) }},
		{"low bays", func(o *MeshMonasteryOptions) { o.Bays = 1 }},
		{"high bays", func(o *MeshMonasteryOptions) { o.Bays = 11 }},
		{"low roof pitch", func(o *MeshMonasteryOptions) { o.RoofPitch = 5 }},
		{"high roof pitch", func(o *MeshMonasteryOptions) { o.RoofPitch = 75 }},
		{"low segments", func(o *MeshMonasteryOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshMonasteryOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshMonasteryOptions) { o.WallColor = "stone" }},
		{"bad roof color", func(o *MeshMonasteryOptions) { o.RoofColor = "#12345" }},
		{"bad trim color", func(o *MeshMonasteryOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad wood color", func(o *MeshMonasteryOptions) { o.WoodColor = "oak" }},
		{"bad accent color", func(o *MeshMonasteryOptions) { o.AccentColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMonasteryOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMonastery(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMonasteryGLB("   ", DefaultMeshMonasteryOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
