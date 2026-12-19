package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshFenceAllStyles(t *testing.T) {
	styles := []string{"picket", "iron", "rail", "stone", "barrier"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFenceOptions()
			opts.Style = style
			opts.Length = 3.0
			opts.Height = 1.4

			built, rep, err := BuildMeshFence(opts)
			if err != nil {
				t.Fatalf("BuildMeshFence(%s) failed: %v", style, err)
			}
			if built == nil || len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %+v", built)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Submeshes != 2 {
				t.Fatalf("submeshes = %d, want 2", rep.Submeshes)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("boundsMin.Y = %v, want 0", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
				t.Fatalf("boundsMax.Y = %v, want %v", rep.BoundsMax[1], opts.Height)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(spanX-opts.Length) > 1e-4 {
				t.Fatalf("X span = %v, want %v (min=%v max=%v)", spanX, opts.Length, rep.BoundsMin[0], rep.BoundsMax[0])
			}
			if math.Abs(rep.TotalLength-opts.Length) > 1e-9 {
				t.Fatalf("TotalLength = %v, want %v", rep.TotalLength, opts.Length)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 2 {
				t.Fatalf("parts = %d, want 2", len(parts))
			}
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid mesh: verts=%d indices=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] = %v has non-unit length %v", pi, ni, n, l)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index %d out of range [0, %d)", pi, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshFenceMultiSegmentSpan(t *testing.T) {
	styles := []string{"picket", "iron", "rail", "stone", "barrier"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFenceOptions()
			opts.Style = style
			opts.Length = 2.5
			opts.Height = 1.2
			opts.Segments = 3

			_, rep, err := BuildMeshFence(opts)
			if err != nil {
				t.Fatalf("BuildMeshFence(%s, seg=3) failed: %v", style, err)
			}
			wantTotal := 3.0 * opts.Length
			if math.Abs(rep.TotalLength-wantTotal) > 1e-9 {
				t.Fatalf("TotalLength = %v, want %v", rep.TotalLength, wantTotal)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(spanX-wantTotal) > 1e-4 {
				t.Fatalf("X span = %v, want exact 3x %v (min=%v max=%v)", spanX, wantTotal, rep.BoundsMin[0], rep.BoundsMax[0])
			}
			if math.Abs(rep.BoundsMin[0]+wantTotal*0.5) > 1e-4 || math.Abs(rep.BoundsMax[0]-wantTotal*0.5) > 1e-4 {
				t.Fatalf("expected X centered at [-%v, +%v], got [%v, %v]",
					wantTotal*0.5, wantTotal*0.5, rep.BoundsMin[0], rep.BoundsMax[0])
			}
		})
	}
}

func TestMeshFenceDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "fence_a.glb")
	outB := filepath.Join(dir, "fence_b.glb")

	opts := DefaultMeshFenceOptions()
	opts.Style = "iron"
	opts.Length = 3.0
	opts.Height = 1.6
	opts.Segments = 2
	opts.Pickets = 12
	opts.Color = "#2a2e33"
	opts.PostColor = "#1a1d20"

	repA, err := WriteMeshFenceGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshFenceGLB A failed: %v", err)
	}
	repB, err := WriteMeshFenceGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshFenceGLB B failed: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Submeshes != repB.Submeshes {
		t.Fatalf("reports differ: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected at least 1 mesh in GLB")
	}
}

func TestMeshFenceInvalidOptions(t *testing.T) {
	base := DefaultMeshFenceOptions()
	cases := []struct {
		name string
		mut  func(*MeshFenceOptions)
	}{
		{"unknown style", func(o *MeshFenceOptions) { o.Style = "bamboo" }},
		{"zero length", func(o *MeshFenceOptions) { o.Length = 0 }},
		{"negative length", func(o *MeshFenceOptions) { o.Length = -2 }},
		{"nan length", func(o *MeshFenceOptions) { o.Length = math.NaN() }},
		{"zero height", func(o *MeshFenceOptions) { o.Height = 0 }},
		{"negative height", func(o *MeshFenceOptions) { o.Height = -1 }},
		{"segments zero", func(o *MeshFenceOptions) { o.Segments = 0 }},
		{"segments negative", func(o *MeshFenceOptions) { o.Segments = -1 }},
		{"segments too high", func(o *MeshFenceOptions) { o.Segments = 33 }},
		{"pickets too low", func(o *MeshFenceOptions) { o.Pickets = 1 }},
		{"pickets too high", func(o *MeshFenceOptions) { o.Pickets = 65 }},
		{"invalid color", func(o *MeshFenceOptions) { o.Color = "wood" }},
		{"invalid post color", func(o *MeshFenceOptions) { o.PostColor = "#123" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mut(&o)
			if _, _, err := BuildMeshFence(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshFenceGLB("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
