package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCartAllStyles(t *testing.T) {
	dir := t.TempDir()

	for _, style := range MeshCartStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCartOptions()
			opts.Style = style

			built, rep, err := BuildMeshCart(opts)
			if err != nil {
				t.Fatalf("BuildMeshCart(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("got style %q, want %q", rep.Style, style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.4 {
				t.Fatalf("style %s unexpectedly flat: boundsMax=%v", style, rep.BoundsMax)
			}

			// Verify unit normals, UVs, and valid indices across all parts.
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
			wRep, err := WriteMeshCartGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshCartGLB(%s): %v", style, err)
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

func TestMeshCartWagonCanopyToggle(t *testing.T) {
	withOpts := DefaultMeshCartOptions()
	withOpts.Style = MeshCartStyleWagon
	withOpts.Canopy = true

	withoutOpts := withOpts
	withoutOpts.Canopy = false

	_, repWith, err := BuildMeshCart(withOpts)
	if err != nil {
		t.Fatalf("wagon with canopy: %v", err)
	}
	_, repWithout, err := BuildMeshCart(withoutOpts)
	if err != nil {
		t.Fatalf("wagon without canopy: %v", err)
	}

	if !repWith.Canopy || !slices.Contains(repWith.Materials, "cart_canopy") {
		t.Fatalf("expected canopy material when canopy=true, got %+v", repWith)
	}
	if repWithout.Canopy || slices.Contains(repWithout.Materials, "cart_canopy") {
		t.Fatalf("expected no canopy material when canopy=false, got %+v", repWithout)
	}
	if repWith.Triangles <= repWithout.Triangles {
		t.Fatalf("expected canopy=true tris (%d) > canopy=false tris (%d)", repWith.Triangles, repWithout.Triangles)
	}
}

func TestMeshCartSpokesVariation(t *testing.T) {
	opts6 := DefaultMeshCartOptions()
	opts6.Style = MeshCartStyleHandcart
	opts6.Spokes = 6

	opts12 := opts6
	opts12.Spokes = 12

	_, rep6, err := BuildMeshCart(opts6)
	if err != nil {
		t.Fatalf("spokes=6: %v", err)
	}
	_, rep12, err := BuildMeshCart(opts12)
	if err != nil {
		t.Fatalf("spokes=12: %v", err)
	}
	if rep12.Triangles <= rep6.Triangles {
		t.Fatalf("expected 12 spokes (%d tris) > 6 spokes (%d tris)", rep12.Triangles, rep6.Triangles)
	}
}

func TestMeshCartDeterministic(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshCartOptions()
	opts.Style = MeshCartStyleWagon
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshCartGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshCartGLB(p2, opts); err != nil {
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

func TestMeshCartValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshCartOptions)
	}{
		{"bad style", func(o *MeshCartOptions) { o.Style = "chariot" }},
		{"zero length", func(o *MeshCartOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshCartOptions) { o.Width = -1 }},
		{"nan wheel radius", func(o *MeshCartOptions) { o.WheelRadius = math.NaN() }},
		{"inf length", func(o *MeshCartOptions) { o.Length = math.Inf(1) }},
		{"too few spokes", func(o *MeshCartOptions) { o.Spokes = 2 }},
		{"too many spokes", func(o *MeshCartOptions) { o.Spokes = 33 }},
		{"bad wood color", func(o *MeshCartOptions) { o.WoodColor = "oak" }},
		{"bad metal color", func(o *MeshCartOptions) { o.MetalColor = "#12345" }},
		{"bad canopy color", func(o *MeshCartOptions) { o.CanopyColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCartOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshCart(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCartGLB("", DefaultMeshCartOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
