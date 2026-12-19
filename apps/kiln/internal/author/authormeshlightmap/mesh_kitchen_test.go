package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshKitchenAllStyles(t *testing.T) {
	dir := t.TempDir()

	for _, style := range MeshKitchenStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshKitchenOptions()
			opts.Style = style

			built, rep, err := BuildMeshKitchen(opts)
			if err != nil {
				t.Fatalf("BuildMeshKitchen(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("got style %q, want %q", rep.Style, style)
			}
			if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
				t.Fatalf("expected resolved positive dimensions for %s, got W=%v D=%v H=%v", style, rep.Width, rep.Depth, rep.Height)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height-1e-3 {
				t.Fatalf("style %s shorter than expected height %v: boundsMax=%v", style, rep.Height, rep.BoundsMax)
			}
			if !slices.Contains(rep.Materials, "kitchen_body") || !slices.Contains(rep.Materials, "kitchen_metal") {
				t.Fatalf("style %s missing core body/metal materials: %v", style, rep.Materials)
			}

			// Verify unit normals, finite UVs, and valid triangle indices across all parts.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh counts in part %s", p.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) {
						t.Fatalf("normals count %d != positions count %d", len(m.Normals), len(m.Positions))
					}
					if len(m.UVs) != len(m.Positions) {
						t.Fatalf("uvs count %d != positions count %d", len(m.UVs), len(m.Positions))
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s: %v (len=%v)", i, p.Material.Name, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %d in %s: %v", i, p.Material.Name, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range (%d)", idx, len(m.Positions))
						}
					}
				}
			}

			// GLB write and gltf.Load round-trip.
			outPath := filepath.Join(dir, style+".glb")
			wRep, err := WriteMeshKitchenGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshKitchenGLB(%s): %v", style, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("got output %q, want %q", wRep.Output, outPath)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Meshes) == 0 || len(g.Materials) == 0 {
				t.Fatalf("loaded glb for %s missing meshes/materials", style)
			}
		})
	}
}

func TestMeshKitchenDimensionOverrides(t *testing.T) {
	opts := DefaultMeshKitchenOptions()
	opts.Style = MeshKitchenStyleIsland
	opts.Width = 2.40
	opts.Depth = 1.15
	opts.Height = 0.98

	_, rep, err := BuildMeshKitchen(opts)
	if err != nil {
		t.Fatalf("BuildMeshKitchen(island custom dims): %v", err)
	}
	if rep.Width != 2.40 || rep.Depth != 1.15 || rep.Height != 0.98 {
		t.Fatalf("unexpected resolved dims: %+v", rep)
	}
	spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
	spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
	spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
	if math.Abs(spanX-2.40) > 0.15 {
		t.Fatalf("expected X span near 2.40, got %.3f", spanX)
	}
	if math.Abs(spanY-0.98) > 0.02 {
		t.Fatalf("expected Y span near 0.98, got %.3f", spanY)
	}
	if math.Abs(spanZ-1.15) > 0.10 {
		t.Fatalf("expected Z span near 1.15, got %.3f", spanZ)
	}
}

func TestMeshKitchenDeterministic(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshKitchenOptions()
	opts.Style = MeshKitchenStyleCounter
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshKitchenGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshKitchenGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}

	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read first: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
}

func TestMeshKitchenValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshKitchenOptions)
	}{
		{"bad style", func(o *MeshKitchenOptions) { o.Style = "dishwasher" }},
		{"neg width", func(o *MeshKitchenOptions) { o.Width = -1 }},
		{"neg depth", func(o *MeshKitchenOptions) { o.Depth = -0.5 }},
		{"neg height", func(o *MeshKitchenOptions) { o.Height = -0.2 }},
		{"nan width", func(o *MeshKitchenOptions) { o.Width = math.NaN() }},
		{"inf height", func(o *MeshKitchenOptions) { o.Height = math.Inf(1) }},
		{"bad body color", func(o *MeshKitchenOptions) { o.BodyColor = "white" }},
		{"bad top color", func(o *MeshKitchenOptions) { o.TopColor = "#12345" }},
		{"bad metal color", func(o *MeshKitchenOptions) { o.MetalColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshKitchenOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshKitchen(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshKitchenGLB("", DefaultMeshKitchenOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
