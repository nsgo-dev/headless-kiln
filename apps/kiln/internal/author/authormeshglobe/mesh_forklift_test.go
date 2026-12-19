package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildForkliftAllPresets(t *testing.T) {
	for _, preset := range MeshForkliftPresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshForkliftOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshForklift(opts)
			if err != nil {
				t.Fatalf("BuildMeshForklift(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly low boundsMax.Y=%v", preset, rep.BoundsMax[1])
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

func TestBuildForkliftParameters(t *testing.T) {
	low := DefaultMeshForkliftOptions()
	low.Preset = "warehouse"
	low.ForkHeight = 0.15
	low.Segments = 10
	_, repLow, err := BuildMeshForklift(low)
	if err != nil {
		t.Fatalf("low warehouse: %v", err)
	}

	high := low
	high.ForkHeight = 1.85
	high.MastHeight = 2.80
	high.TiltAngle = 5.0
	high.ForkSpread = 0.72
	high.Segments = 32
	_, repHigh, err := BuildMeshForklift(high)
	if err != nil {
		t.Fatalf("high warehouse: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d",
			repHigh.Triangles, repLow.Triangles)
	}
	if repHigh.BoundsMax[1] <= repLow.BoundsMax[1] {
		t.Fatalf("expected taller mast/raised forks to increase max Y: high=%v low=%v",
			repHigh.BoundsMax[1], repLow.BoundsMax[1])
	}
	if repHigh.TiltAngle != 5.0 || repHigh.ForkSpread != 0.72 {
		t.Fatalf("unexpected report fields: %+v", repHigh)
	}
}

func TestBuildForkliftDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "forklift_a.glb")
	outB := filepath.Join(dir, "forklift_b.glb")
	outC := filepath.Join(dir, "forklift_c.glb")

	opts := DefaultMeshForkliftOptions()
	opts.Preset = "terrain"
	opts.PaintColor = "#e08010"
	opts.SteelColor = "#22262c"
	opts.TireColor = "#16181a"
	opts.SeatColor = "#302820"
	opts.LightColor = "#ffbb22"
	opts.Seed = 42

	repA, err := WriteMeshForkliftGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshForkliftGLB A: %v", err)
	}
	repB, err := WriteMeshForkliftGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshForkliftGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshForkliftGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshForkliftGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildForkliftValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshForkliftOptions)
	}{
		{"bad preset", func(o *MeshForkliftOptions) { o.Preset = "crane" }},
		{"neg length", func(o *MeshForkliftOptions) { o.Length = -1 }},
		{"nan width", func(o *MeshForkliftOptions) { o.Width = math.NaN() }},
		{"inf height", func(o *MeshForkliftOptions) { o.Height = math.Inf(1) }},
		{"neg mast height", func(o *MeshForkliftOptions) { o.MastHeight = -0.5 }},
		{"neg fork height", func(o *MeshForkliftOptions) { o.ForkHeight = -0.1 }},
		{"neg fork spread", func(o *MeshForkliftOptions) { o.ForkSpread = -0.2 }},
		{"low tilt", func(o *MeshForkliftOptions) { o.TiltAngle = -25 }},
		{"high tilt", func(o *MeshForkliftOptions) { o.TiltAngle = 25 }},
		{"nan tilt", func(o *MeshForkliftOptions) { o.TiltAngle = math.NaN() }},
		{"low segments", func(o *MeshForkliftOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshForkliftOptions) { o.Segments = 65 }},
		{"bad paint color", func(o *MeshForkliftOptions) { o.PaintColor = "yellow" }},
		{"bad steel color", func(o *MeshForkliftOptions) { o.SteelColor = "#12345" }},
		{"bad tire color", func(o *MeshForkliftOptions) { o.TireColor = "#zzzzzz" }},
		{"bad seat color", func(o *MeshForkliftOptions) { o.SeatColor = "black" }},
		{"bad light color", func(o *MeshForkliftOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshForkliftOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshForklift(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshForkliftGLB("   ", DefaultMeshForkliftOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
