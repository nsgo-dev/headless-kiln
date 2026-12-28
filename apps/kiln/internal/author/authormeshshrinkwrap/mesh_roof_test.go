package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRoofAllStyles(t *testing.T) {
	styles := []string{"gable", "hip", "shed", "pagoda", "dome"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshRoofOptions()
			opts.Style = style
			opts.Width = 4.0
			opts.Depth = 4.0
			opts.Height = 1.8
			opts.Overhang = 0.3
			opts.Thickness = 0.12
			opts.Trim = true

			built, rep, err := BuildMeshRoof(opts)
			if err != nil {
				t.Fatalf("BuildMeshRoof(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Submeshes != 2 {
				t.Fatalf("submeshes = %d, want 2 (roof + trim)", rep.Submeshes)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want ~0 (grounded)", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height-1e-4 {
				t.Fatalf("BoundsMax[1] = %v, want >= Height (%v)", rep.BoundsMax[1], opts.Height)
			}
			halfW := opts.Width * 0.5
			if rep.BoundsMax[0] <= halfW+1e-4 || rep.BoundsMin[0] >= -halfW-1e-4 {
				t.Fatalf("overhang did not expand X bounds beyond ±%v: [%v, %v]", halfW, rep.BoundsMin[0], rep.BoundsMax[0])
			}
			halfD := opts.Depth * 0.5
			if rep.BoundsMax[2] <= halfD+1e-4 || rep.BoundsMin[2] >= -halfD-1e-4 {
				t.Fatalf("overhang did not expand Z bounds beyond ±%v: [%v, %v]", halfD, rep.BoundsMin[2], rep.BoundsMax[2])
			}

			// Verify material names and mesh validity (unit normals, in-range indices, finite coords).
			parts := built.Drawables[0].Parts
			if len(parts) != 2 || parts[0].Material.Name != "roof" || parts[1].Material.Name != "trim" {
				t.Fatalf("unexpected parts/materials: len=%d", len(parts))
			}
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute mismatch: pos=%d norm=%d uv=%d", pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d vertex %d non-unit normal (%v,%v,%v) len=%v", pi, i, n.X, n.Y, n.Z, l)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index %d out of range [0,%d)", pi, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshRoofRectangularAndNoTrim(t *testing.T) {
	// Test rectangular footprints for hip and pagoda in both orientations (Width > Depth and Depth > Width),
	// plus Trim=false producing exactly 1 submesh.
	cases := []struct {
		name  string
		style string
		w, d  float64
		trim  bool
	}{
		{"hip_wide", "hip", 6.0, 3.5, true},
		{"hip_deep", "hip", 3.5, 6.0, false},
		{"pagoda_wide", "pagoda", 6.0, 3.5, true},
		{"pagoda_deep", "pagoda", 3.5, 6.0, false},
		{"gable_notrim", "gable", 5.0, 3.0, false},
		{"shed_zero_overhang", "shed", 4.0, 3.0, false},
		{"dome_elliptical_notrim", "dome", 5.0, 3.0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRoofOptions()
			opts.Style = tc.style
			opts.Width = tc.w
			opts.Depth = tc.d
			opts.Trim = tc.trim
			if tc.name == "shed_zero_overhang" {
				opts.Overhang = 0
			}
			_, rep, err := BuildMeshRoof(opts)
			if err != nil {
				t.Fatalf("BuildMeshRoof(%s): %v", tc.name, err)
			}
			wantSub := 1
			if tc.trim {
				wantSub = 2
			}
			if rep.Submeshes != wantSub {
				t.Fatalf("submeshes = %d, want %d", rep.Submeshes, wantSub)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want ~0", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height-1e-4 {
				t.Fatalf("BoundsMax[1] = %v, want >= %v", rep.BoundsMax[1], opts.Height)
			}
		})
	}
}

func TestMeshRoofUVScale(t *testing.T) {
	opts1 := DefaultMeshRoofOptions()
	opts1.UVScale = 1.0
	b1, _, err := BuildMeshRoof(opts1)
	if err != nil {
		t.Fatalf("opts1: %v", err)
	}

	opts2 := opts1
	opts2.UVScale = 2.0
	b2, _, err := BuildMeshRoof(opts2)
	if err != nil {
		t.Fatalf("opts2: %v", err)
	}

	uv1 := b1.Drawables[0].Parts[0].Mesh.UVs
	uv2 := b2.Drawables[0].Parts[0].Mesh.UVs
	idx := b1.Drawables[0].Parts[0].Mesh.Indices
	if len(uv1) != len(uv2) {
		t.Fatalf("uv length mismatch: %d vs %d", len(uv1), len(uv2))
	}
	// Turning a face's UVs the right way round moves them by whole repeats of the texture, so the scale is that of the steps along its edges.
	for i := range idx {
		a, b := idx[i], idx[i/3*3+(i+1)%3]
		d1, d2 := uv1[b].Sub(uv1[a]), uv2[b].Sub(uv2[a])
		if math.Abs(float64(d2.X-2*d1.X)) > 1e-4 || math.Abs(float64(d2.Y-2*d1.Y)) > 1e-4 {
			t.Fatalf("edge %d-%d steps %v in UV, want 2x %v", a, b, d2, d1)
		}
	}
}

func TestMeshRoofDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "roof1.glb")
	out2 := filepath.Join(dir, "roof2.glb")

	opts := DefaultMeshRoofOptions()
	opts.Style = "pagoda"
	opts.Width = 5.0
	opts.Depth = 4.0
	opts.Height = 2.2
	opts.Overhang = 0.4
	opts.Trim = true

	rep1, err := WriteMeshRoofGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshRoofGLB(1): %v", err)
	}
	rep2, err := WriteMeshRoofGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshRoofGLB(2): %v", err)
	}

	data1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	data2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(data1, data2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles || rep1.Submeshes != 2 {
		t.Fatalf("report mismatch: %+v vs %+v", rep1, rep2)
	}

	g, err := gltf.Load(data1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("materials = %d, want 2", len(g.Materials))
	}
	if g.Materials[0].Name != "roof" || g.Materials[1].Name != "trim" {
		t.Fatalf("unexpected material names: %q, %q", g.Materials[0].Name, g.Materials[1].Name)
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected at least 1 mesh in GLB")
	}
}

func TestMeshRoofInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshRoofOptions)
	}{
		{"unknown_style", func(o *MeshRoofOptions) { o.Style = "mansard" }},
		{"zero_width", func(o *MeshRoofOptions) { o.Width = 0 }},
		{"neg_width", func(o *MeshRoofOptions) { o.Width = -2 }},
		{"zero_depth", func(o *MeshRoofOptions) { o.Depth = 0 }},
		{"zero_height", func(o *MeshRoofOptions) { o.Height = 0 }},
		{"neg_height", func(o *MeshRoofOptions) { o.Height = -1 }},
		{"neg_overhang", func(o *MeshRoofOptions) { o.Overhang = -0.1 }},
		{"zero_thickness", func(o *MeshRoofOptions) { o.Thickness = 0 }},
		{"zero_uv_scale", func(o *MeshRoofOptions) { o.UVScale = 0 }},
		{"bad_color", func(o *MeshRoofOptions) { o.Color = "red" }},
		{"bad_trim_color", func(o *MeshRoofOptions) { o.TrimColor = "#12345" }},
		{"nan_width", func(o *MeshRoofOptions) { o.Width = math.NaN() }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRoofOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshRoof(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRoofGLB("", DefaultMeshRoofOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
