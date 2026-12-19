package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildKayakAllPresets(t *testing.T) {
	presets := []string{"touring", "whitewater", "tandem", "inuit", "fishing"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshKayakOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshKayak(opts)
			if err != nil {
				t.Fatalf("BuildMeshKayak(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s with paddle, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanZ < rep.Length*0.98 {
				t.Fatalf("%s Z length mismatch: spanZ=%v, want >= %v", preset, spanZ, rep.Length*0.98)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < rep.Width*0.95 {
				t.Fatalf("%s X width mismatch: spanX=%v, want >= %v", preset, spanX, rep.Width*0.95)
			}
			if preset == "tandem" && rep.Cockpits != 2 {
				t.Fatalf("tandem default cockpits = %d, want 2", rep.Cockpits)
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

func TestBuildKayakOptions(t *testing.T) {
	// Paddle toggle removes the 5th submesh and reduces triangle count.
	withPaddle := DefaultMeshKayakOptions()
	withPaddle.Preset = "touring"
	withPaddle.Paddle = true
	_, repWith, err := BuildMeshKayak(withPaddle)
	if err != nil {
		t.Fatalf("with paddle: %v", err)
	}
	noPaddle := withPaddle
	noPaddle.Paddle = false
	_, repNo, err := BuildMeshKayak(noPaddle)
	if err != nil {
		t.Fatalf("without paddle: %v", err)
	}
	if repNo.Submeshes != 4 {
		t.Fatalf("expected 4 submeshes without paddle, got %d", repNo.Submeshes)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected paddle to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// Higher rocker lifts bow/stern higher than flat rocker=0.
	flat := DefaultMeshKayakOptions()
	flat.Preset = "whitewater"
	flat.Rocker = 0.0
	flat.Paddle = false
	_, repFlat, err := BuildMeshKayak(flat)
	if err != nil {
		t.Fatalf("flat rocker: %v", err)
	}
	highRocker := flat
	highRocker.Rocker = 0.45
	_, repHigh, err := BuildMeshKayak(highRocker)
	if err != nil {
		t.Fatalf("high rocker: %v", err)
	}
	if repHigh.BoundsMax[1] <= repFlat.BoundsMax[1] {
		t.Fatalf("expected higher rocker to increase max Y: high=%v flat=%v", repHigh.BoundsMax[1], repFlat.BoundsMax[1])
	}

	// Segments control mesh density.
	coarse := DefaultMeshKayakOptions()
	coarse.Preset = "inuit"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshKayak(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	fine := coarse
	fine.Segments = 36
	_, repFine, err := BuildMeshKayak(fine)
	if err != nil {
		t.Fatalf("fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}

	// Custom dimensions and 2 cockpits on touring hull.
	custom := DefaultMeshKayakOptions()
	custom.Preset = "touring"
	custom.Length = 6.2
	custom.Width = 0.78
	custom.Depth = 0.42
	custom.Cockpits = 2
	_, repCustom, err := BuildMeshKayak(custom)
	if err != nil {
		t.Fatalf("custom: %v", err)
	}
	if repCustom.Length != 6.2 || repCustom.Width != 0.78 || repCustom.Depth != 0.42 || repCustom.Cockpits != 2 {
		t.Fatalf("unexpected custom report: %+v", repCustom)
	}
}

func TestBuildKayakDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "kayak_a.glb")
	outB := filepath.Join(dir, "kayak_b.glb")
	outC := filepath.Join(dir, "kayak_c.glb")

	opts := DefaultMeshKayakOptions()
	opts.Preset = "touring"
	opts.HullColor = "#f5a623"
	opts.DeckColor = "#e65c00"
	opts.TrimColor = "#1a1d20"
	opts.SeatColor = "#2d3238"
	opts.PaddleColor = "#22252a"
	opts.Seed = 42

	repA, err := WriteMeshKayakGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshKayakGLB A: %v", err)
	}
	repB, err := WriteMeshKayakGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshKayakGLB B: %v", err)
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
	if _, err := WriteMeshKayakGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshKayakGLB C: %v", err)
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

func TestBuildKayakValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshKayakOptions)
	}{
		{"bad preset", func(o *MeshKayakOptions) { o.Preset = "canoe" }},
		{"short length", func(o *MeshKayakOptions) { o.Length = 0.8 }},
		{"long length", func(o *MeshKayakOptions) { o.Length = 12.0 }},
		{"nan length", func(o *MeshKayakOptions) { o.Length = math.NaN() }},
		{"narrow width", func(o *MeshKayakOptions) { o.Width = 0.2 }},
		{"wide width", func(o *MeshKayakOptions) { o.Width = 2.0 }},
		{"shallow depth", func(o *MeshKayakOptions) { o.Depth = 0.1 }},
		{"deep depth", func(o *MeshKayakOptions) { o.Depth = 1.0 }},
		{"high rocker", func(o *MeshKayakOptions) { o.Rocker = 0.8 }},
		{"inf rocker", func(o *MeshKayakOptions) { o.Rocker = math.Inf(1) }},
		{"too many cockpits", func(o *MeshKayakOptions) { o.Cockpits = 3 }},
		{"neg cockpits", func(o *MeshKayakOptions) { o.Cockpits = -1 }},
		{"low segments", func(o *MeshKayakOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshKayakOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshKayakOptions) { o.HullColor = "yellow" }},
		{"bad deck color", func(o *MeshKayakOptions) { o.DeckColor = "#12345" }},
		{"bad trim color", func(o *MeshKayakOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad seat color", func(o *MeshKayakOptions) { o.SeatColor = "123" }},
		{"bad paddle color", func(o *MeshKayakOptions) { o.PaddleColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshKayakOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshKayak(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshKayakGLB("   ", DefaultMeshKayakOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
