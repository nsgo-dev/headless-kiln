package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildWatertowerAllPresets(t *testing.T) {
	for _, preset := range MeshWatertowerPresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshWatertowerOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshWatertower(opts)
			if err != nil {
				t.Fatalf("BuildMeshWatertower(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			minExpectedTop := rep.TowerHeight + rep.TankHeight
			if rep.BoundsMax[1] < minExpectedTop {
				t.Fatalf("%s boundsMax.Y=%.3f shorter than tower+tank=%.3f", preset, rep.BoundsMax[1], minExpectedTop)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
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
			if !hasEmissive {
				t.Fatalf("%s missing emissive beacon material", preset)
			}
		})
	}
}

func TestBuildWatertowerOptionsEffect(t *testing.T) {
	withLadder := DefaultMeshWatertowerOptions()
	withLadder.Preset = "rooftop"
	withLadder.Ladder = true
	_, repWith, err := BuildMeshWatertower(withLadder)
	if err != nil {
		t.Fatalf("with ladder: %v", err)
	}

	noLadder := withLadder
	noLadder.Ladder = false
	_, repNo, err := BuildMeshWatertower(noLadder)
	if err != nil {
		t.Fatalf("without ladder: %v", err)
	}
	if repWith.Vertices <= repNo.Vertices || repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected ladder to add geometry: with=(%d,%d) without=(%d,%d)",
			repWith.Vertices, repWith.Triangles, repNo.Vertices, repNo.Triangles)
	}

	custom := DefaultMeshWatertowerOptions()
	custom.Preset = "municipal"
	custom.TankRadius = 4.2
	custom.TankHeight = 6.0
	custom.TowerHeight = 15.0
	custom.Legs = 8
	custom.Bands = 6
	custom.Segments = 32
	_, repHigh, err := BuildMeshWatertower(custom)
	if err != nil {
		t.Fatalf("custom municipal: %v", err)
	}
	if repHigh.Legs != 8 || repHigh.Bands != 6 || repHigh.Segments != 32 {
		t.Fatalf("unexpected custom report: %+v", repHigh)
	}

	coarse := custom
	coarse.Segments = 10
	coarse.Legs = 4
	coarse.Bands = 2
	_, repLow, err := BuildMeshWatertower(coarse)
	if err != nil {
		t.Fatalf("coarse municipal: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more segments/legs/bands to yield more triangles: high=%d low=%d",
			repHigh.Triangles, repLow.Triangles)
	}
}

func TestBuildWatertowerDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tower_a.glb")
	outB := filepath.Join(dir, "tower_b.glb")
	outC := filepath.Join(dir, "tower_c.glb")

	opts := DefaultMeshWatertowerOptions()
	opts.Preset = "railway"
	opts.TankColor = "#8a5a3a"
	opts.SteelColor = "#4e3622"
	opts.RoofColor = "#3d2f24"
	opts.PipeColor = "#2f3338"
	opts.BeaconColor = "#ffaa22"
	opts.Seed = 42

	repA, err := WriteMeshWatertowerGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshWatertowerGLB A: %v", err)
	}
	repB, err := WriteMeshWatertowerGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshWatertowerGLB B: %v", err)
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
	if _, err := WriteMeshWatertowerGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshWatertowerGLB C: %v", err)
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

func TestBuildWatertowerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshWatertowerOptions)
	}{
		{"bad preset", func(o *MeshWatertowerOptions) { o.Preset = "silo" }},
		{"neg tank radius", func(o *MeshWatertowerOptions) { o.TankRadius = -1 }},
		{"nan tank radius", func(o *MeshWatertowerOptions) { o.TankRadius = math.NaN() }},
		{"neg tank height", func(o *MeshWatertowerOptions) { o.TankHeight = -2 }},
		{"inf tower height", func(o *MeshWatertowerOptions) { o.TowerHeight = math.Inf(1) }},
		{"low legs", func(o *MeshWatertowerOptions) { o.Legs = 2 }},
		{"high legs", func(o *MeshWatertowerOptions) { o.Legs = 17 }},
		{"neg bands", func(o *MeshWatertowerOptions) { o.Bands = -1 }},
		{"high bands", func(o *MeshWatertowerOptions) { o.Bands = 25 }},
		{"low segments", func(o *MeshWatertowerOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshWatertowerOptions) { o.Segments = 65 }},
		{"bad tank color", func(o *MeshWatertowerOptions) { o.TankColor = "wood" }},
		{"bad steel color", func(o *MeshWatertowerOptions) { o.SteelColor = "#12345" }},
		{"bad roof color", func(o *MeshWatertowerOptions) { o.RoofColor = "#zzzzzz" }},
		{"bad pipe color", func(o *MeshWatertowerOptions) { o.PipeColor = "gray" }},
		{"bad beacon color", func(o *MeshWatertowerOptions) { o.BeaconColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWatertowerOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshWatertower(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWatertowerGLB("   ", DefaultMeshWatertowerOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
