package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSewerAllPresets(t *testing.T) {
	presets := []string{"victorian", "culvert", "junction", "industrial", "catacomb"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSewerOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSewer(opts)
			if err != nil {
				t.Fatalf("BuildMeshSewer(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], opts.Height*0.95)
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

func TestBuildSewerFeatureTogglesAndSegments(t *testing.T) {
	base := DefaultMeshSewerOptions()
	base.Preset = "victorian"
	_, repFull, err := BuildMeshSewer(base)
	if err != nil {
		t.Fatalf("full victorian: %v", err)
	}

	noGrates := base
	noGrates.Grates = false
	_, repNoGrates, err := BuildMeshSewer(noGrates)
	if err != nil {
		t.Fatalf("no grates: %v", err)
	}
	if repFull.Triangles <= repNoGrates.Triangles {
		t.Fatalf("expected grates to add triangles: full=%d noGrates=%d", repFull.Triangles, repNoGrates.Triangles)
	}

	noLamps := base
	noLamps.Lamps = false
	_, repNoLamps, err := BuildMeshSewer(noLamps)
	if err != nil {
		t.Fatalf("no lamps: %v", err)
	}
	if repNoLamps.Submeshes != 4 {
		t.Fatalf("expected 4 submeshes without lamps, got %d", repNoLamps.Submeshes)
	}

	dry := base
	dry.WaterLevel = 0
	_, repDry, err := BuildMeshSewer(dry)
	if err != nil {
		t.Fatalf("dry sewer: %v", err)
	}
	if repDry.Submeshes != 4 {
		t.Fatalf("expected 4 submeshes when waterLevel=0, got %d", repDry.Submeshes)
	}

	fine := base
	fine.Segments = 36
	_, repFine, err := BuildMeshSewer(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	coarse := base
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshSewer(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildSewerDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sewer_a.glb")
	outB := filepath.Join(dir, "sewer_b.glb")
	outC := filepath.Join(dir, "sewer_c.glb")

	opts := DefaultMeshSewerOptions()
	opts.Preset = "catacomb"
	opts.Length = 10.0
	opts.Width = 5.2
	opts.Height = 4.2
	opts.WallColor = "#5a6052"
	opts.WalkwayColor = "#4c5048"
	opts.WaterColor = "#243b2c"
	opts.MetalColor = "#42342c"
	opts.LightColor = "#ff9030"
	opts.Seed = 42

	repA, err := WriteMeshSewerGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSewerGLB A: %v", err)
	}
	repB, err := WriteMeshSewerGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSewerGLB B: %v", err)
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
	if _, err := WriteMeshSewerGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSewerGLB C: %v", err)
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

func TestBuildSewerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSewerOptions)
	}{
		{"bad preset", func(o *MeshSewerOptions) { o.Preset = "subway" }},
		{"short length", func(o *MeshSewerOptions) { o.Length = 0.5 }},
		{"nan length", func(o *MeshSewerOptions) { o.Length = math.NaN() }},
		{"narrow width", func(o *MeshSewerOptions) { o.Width = 1.0 }},
		{"low height", func(o *MeshSewerOptions) { o.Height = 1.0 }},
		{"neg channel width", func(o *MeshSewerOptions) { o.ChannelWidth = -0.2 }},
		{"wide channel", func(o *MeshSewerOptions) { o.ChannelWidth = o.Width * 0.9 }},
		{"neg water level", func(o *MeshSewerOptions) { o.WaterLevel = -0.1 }},
		{"high water level", func(o *MeshSewerOptions) { o.WaterLevel = 1.2 }},
		{"low segments", func(o *MeshSewerOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSewerOptions) { o.Segments = 65 }},
		{"bad wall color", func(o *MeshSewerOptions) { o.WallColor = "brick" }},
		{"bad walkway color", func(o *MeshSewerOptions) { o.WalkwayColor = "#12345" }},
		{"bad water color", func(o *MeshSewerOptions) { o.WaterColor = "#zzzzzz" }},
		{"bad metal color", func(o *MeshSewerOptions) { o.MetalColor = "rust" }},
		{"bad light color", func(o *MeshSewerOptions) { o.LightColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSewerOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSewer(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSewerGLB("   ", DefaultMeshSewerOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
