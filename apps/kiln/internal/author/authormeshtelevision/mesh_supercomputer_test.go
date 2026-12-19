package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSupercomputerAllPresets(t *testing.T) {
	presets := []string{"cray", "quantum", "exascale", "aicore", "nasa"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSupercomputerOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSupercomputer(opts)
			if err != nil {
				t.Fatalf("BuildMeshSupercomputer(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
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

func TestBuildSupercomputerParameters(t *testing.T) {
	// More cables on quantum chandelier increases geometry.
	qLo := DefaultMeshSupercomputerOptions()
	qLo.Preset = "quantum"
	qLo.Cables = 0
	qLo.Stages = 3
	_, repLo, err := BuildMeshSupercomputer(qLo)
	if err != nil {
		t.Fatalf("quantum low: %v", err)
	}

	qHi := qLo
	qHi.Cables = 24
	qHi.Stages = 7
	_, repHi, err := BuildMeshSupercomputer(qHi)
	if err != nil {
		t.Fatalf("quantum high: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles || repHi.Vertices <= repLo.Vertices {
		t.Fatalf("expected more stages/cables to add geometry: hi=(%d,%d) lo=(%d,%d)",
			repHi.Vertices, repHi.Triangles, repLo.Vertices, repLo.Triangles)
	}

	// Higher columns and segments on Cray-1 increases geometry and respects radius/height.
	cCoarse := DefaultMeshSupercomputerOptions()
	cCoarse.Preset = "cray"
	cCoarse.Columns = 6
	cCoarse.Segments = 12
	cCoarse.Radius = 1.8
	cCoarse.Height = 2.6
	_, repCoarse, err := BuildMeshSupercomputer(cCoarse)
	if err != nil {
		t.Fatalf("cray coarse: %v", err)
	}
	if math.Abs(repCoarse.BoundsMin[1]) > 1e-4 || math.Abs(repCoarse.BoundsMax[1]-2.6) > 1e-3 {
		t.Fatalf("cray height mismatch: min=%v max=%v", repCoarse.BoundsMin, repCoarse.BoundsMax)
	}

	cFine := cCoarse
	cFine.Columns = 16
	cFine.Segments = 36
	_, repFine, err := BuildMeshSupercomputer(cFine)
	if err != nil {
		t.Fatalf("cray fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more columns/segments to yield more triangles: fine=%d coarse=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildSupercomputerDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "super_a.glb")
	outB := filepath.Join(dir, "super_b.glb")
	outC := filepath.Join(dir, "super_c.glb")

	opts := DefaultMeshSupercomputerOptions()
	opts.Preset = "aicore"
	opts.ChassisColor = "#1a1f28"
	opts.AccentColor = "#c83232"
	opts.GoldColor = "#e0b440"
	opts.BenchColor = "#2a221d"
	opts.GlowColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshSupercomputerGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSupercomputerGLB A: %v", err)
	}
	repB, err := WriteMeshSupercomputerGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSupercomputerGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshSupercomputerGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSupercomputerGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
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

func TestBuildSupercomputerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSupercomputerOptions)
	}{
		{"bad preset", func(o *MeshSupercomputerOptions) { o.Preset = "abacus" }},
		{"zero radius", func(o *MeshSupercomputerOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshSupercomputerOptions) { o.Radius = -1 }},
		{"nan radius", func(o *MeshSupercomputerOptions) { o.Radius = math.NaN() }},
		{"zero height", func(o *MeshSupercomputerOptions) { o.Height = 0 }},
		{"inf height", func(o *MeshSupercomputerOptions) { o.Height = math.Inf(1) }},
		{"low columns", func(o *MeshSupercomputerOptions) { o.Columns = 3 }},
		{"high columns", func(o *MeshSupercomputerOptions) { o.Columns = 25 }},
		{"low stages", func(o *MeshSupercomputerOptions) { o.Stages = 1 }},
		{"high stages", func(o *MeshSupercomputerOptions) { o.Stages = 11 }},
		{"neg cables", func(o *MeshSupercomputerOptions) { o.Cables = -1 }},
		{"high cables", func(o *MeshSupercomputerOptions) { o.Cables = 49 }},
		{"low segments", func(o *MeshSupercomputerOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSupercomputerOptions) { o.Segments = 65 }},
		{"bad chassis color", func(o *MeshSupercomputerOptions) { o.ChassisColor = "black" }},
		{"bad accent color", func(o *MeshSupercomputerOptions) { o.AccentColor = "#12345" }},
		{"bad gold color", func(o *MeshSupercomputerOptions) { o.GoldColor = "#zzzzzz" }},
		{"bad bench color", func(o *MeshSupercomputerOptions) { o.BenchColor = "123456" }},
		{"bad glow color", func(o *MeshSupercomputerOptions) { o.GlowColor = "#" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSupercomputerOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSupercomputer(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSupercomputerGLB("   ", DefaultMeshSupercomputerOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
