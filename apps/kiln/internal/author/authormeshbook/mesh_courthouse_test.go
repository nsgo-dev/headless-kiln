package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCourthouseAllPresets(t *testing.T) {
	presets := []string{"classical", "colonial", "artdeco", "victorian", "courtroom"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCourthouseOptions()
			opts.Preset = preset
			built, rep, err := BuildCourthouse(opts)
			if err != nil {
				t.Fatalf("BuildCourthouse(%s): %v", preset, err)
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
			if rep.BoundsMax[1] <= 2.0 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildCourthouseParameters(t *testing.T) {
	base := DefaultMeshCourthouseOptions()
	base.Preset = "classical"
	base.Columns = 4
	base.Steps = 4
	base.Segments = 10
	base.TowerHeight = 0
	_, repBase, err := BuildCourthouse(base)
	if err != nil {
		t.Fatalf("base classical: %v", err)
	}

	grand := base
	grand.Columns = 8
	grand.Steps = 10
	grand.Segments = 24
	grand.TowerHeight = 14.0
	_, repGrand, err := BuildCourthouse(grand)
	if err != nil {
		t.Fatalf("grand classical: %v", err)
	}
	if repGrand.Triangles <= repBase.Triangles {
		t.Fatalf("expected more columns/steps/segments/tower to add triangles: grand=%d base=%d",
			repGrand.Triangles, repBase.Triangles)
	}
	if repGrand.BoundsMax[1] <= repBase.BoundsMax[1]+8.0 {
		t.Fatalf("expected tower to raise total height: grand=%v base=%v",
			repGrand.BoundsMax[1], repBase.BoundsMax[1])
	}
}

func TestBuildCourthouseDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "courthouse_a.glb")
	outB := filepath.Join(dir, "courthouse_b.glb")
	outC := filepath.Join(dir, "courthouse_c.glb")

	opts := DefaultMeshCourthouseOptions()
	opts.Preset = "victorian"
	opts.StoneColor = "#a87958"
	opts.RoofColor = "#343b44"
	opts.TrimColor = "#cbb090"
	opts.ClockColor = "#d4a840"
	opts.GlassColor = "#2a4156"
	opts.Seed = 42

	repA, err := WriteCourthouseGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteCourthouseGLB A: %v", err)
	}
	repB, err := WriteCourthouseGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteCourthouseGLB B: %v", err)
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
	if _, err := WriteCourthouseGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteCourthouseGLB C: %v", err)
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

func TestBuildCourthouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCourthouseOptions)
	}{
		{"bad preset", func(o *MeshCourthouseOptions) { o.Preset = "cathedral" }},
		{"zero length", func(o *MeshCourthouseOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshCourthouseOptions) { o.Width = -4 }},
		{"nan height", func(o *MeshCourthouseOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshCourthouseOptions) { o.Height = math.Inf(1) }},
		{"neg tower", func(o *MeshCourthouseOptions) { o.TowerHeight = -1 }},
		{"low columns", func(o *MeshCourthouseOptions) { o.Columns = 1 }},
		{"high columns", func(o *MeshCourthouseOptions) { o.Columns = 13 }},
		{"low steps", func(o *MeshCourthouseOptions) { o.Steps = 0 }},
		{"high steps", func(o *MeshCourthouseOptions) { o.Steps = 17 }},
		{"low segments", func(o *MeshCourthouseOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshCourthouseOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshCourthouseOptions) { o.StoneColor = "gray" }},
		{"bad roof color", func(o *MeshCourthouseOptions) { o.RoofColor = "#12345" }},
		{"bad trim color", func(o *MeshCourthouseOptions) { o.TrimColor = "#gggggg" }},
		{"bad clock color", func(o *MeshCourthouseOptions) { o.ClockColor = "gold" }},
		{"bad glass color", func(o *MeshCourthouseOptions) { o.GlassColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCourthouseOptions()
			tc.mod(&opts)
			if _, _, err := BuildCourthouse(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteCourthouseGLB("   ", DefaultMeshCourthouseOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
