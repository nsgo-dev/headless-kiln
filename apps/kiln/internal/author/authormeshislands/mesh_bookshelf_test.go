package authormeshislands

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBookshelfAllStylesGroundedAndValid(t *testing.T) {
	styles := []string{"library", "tavern", "wizard", "industrial", "modern"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshBookshelfOptions()
			opts.Style = style
			built, rep, err := BuildMeshBookshelf(opts)
			if err != nil {
				t.Fatalf("BuildMeshBookshelf(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("expected style %q, got %q", style, rep.Style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Books == 0 {
				t.Fatalf("expected books placed for %s with default fill=%g", style, opts.Fill)
			}
			if rep.Materials < 4 {
				t.Fatalf("expected multi-material output (>=4) for filled %s, got %d", style, rep.Materials)
			}
			// Grounded at Y = 0.
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.95 || rep.BoundsMax[1] > opts.Height*1.05 {
				t.Fatalf("%s: expected BoundsMax[1] near %g, got %g", style, opts.Height, rep.BoundsMax[1])
			}

			// Verify unit normals, valid UVs, and outward winding across all parts.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d: mismatched attribute lengths pos=%d norm=%d uv=%d",
						style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("%s part %d normal %d not unit length: %g", style, pi, i, l)
					}
				}
				for i := 0; i+2 < len(m.Indices); i += 3 {
					p0 := m.Positions[m.Indices[i]]
					p1 := m.Positions[m.Indices[i+1]]
					p2 := m.Positions[m.Indices[i+2]]
					ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
					vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
					cx := uy*vz - uz*vy
					cy := uz*vx - ux*vz
					cz := ux*vy - uy*vx
					n := m.Normals[m.Indices[i]]
					dot := cx*float64(n.X) + cy*float64(n.Y) + cz*float64(n.Z)
					if dot <= 0 {
						t.Fatalf("%s part %d tri %d has inward winding (dot=%g)", style, pi, i/3, dot)
					}
				}
			}
		})
	}
}

func TestMeshBookshelfFillGrowth(t *testing.T) {
	emptyOpts := DefaultMeshBookshelfOptions()
	emptyOpts.Fill = 0
	_, emptyRep, err := BuildMeshBookshelf(emptyOpts)
	if err != nil {
		t.Fatalf("empty shelf: %v", err)
	}
	if emptyRep.Books != 0 {
		t.Fatalf("expected 0 books for fill=0, got %d", emptyRep.Books)
	}

	filledOpts := DefaultMeshBookshelfOptions()
	filledOpts.Fill = 0.8
	_, filledRep, err := BuildMeshBookshelf(filledOpts)
	if err != nil {
		t.Fatalf("filled shelf: %v", err)
	}
	if filledRep.Books <= 0 {
		t.Fatalf("expected books > 0 for fill=0.8, got %d", filledRep.Books)
	}
	if filledRep.Triangles <= emptyRep.Triangles {
		t.Fatalf("expected fill=0.8 triangles (%d) > fill=0 triangles (%d)", filledRep.Triangles, emptyRep.Triangles)
	}
	if filledRep.Materials <= emptyRep.Materials {
		t.Fatalf("expected fill=0.8 materials (%d) > fill=0 materials (%d)", filledRep.Materials, emptyRep.Materials)
	}
}

func TestMeshBookshelfShelvesScaling(t *testing.T) {
	lowOpts := DefaultMeshBookshelfOptions()
	lowOpts.Fill = 0
	lowOpts.Shelves = 2
	_, lowRep, err := BuildMeshBookshelf(lowOpts)
	if err != nil {
		t.Fatalf("shelves=2: %v", err)
	}

	highOpts := DefaultMeshBookshelfOptions()
	highOpts.Fill = 0
	highOpts.Shelves = 8
	_, highRep, err := BuildMeshBookshelf(highOpts)
	if err != nil {
		t.Fatalf("shelves=8: %v", err)
	}

	if highRep.Triangles <= lowRep.Triangles {
		t.Fatalf("expected shelves=8 triangles (%d) > shelves=2 triangles (%d)", highRep.Triangles, lowRep.Triangles)
	}
}

func TestMeshBookshelfDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "shelf1.glb")
	out2 := filepath.Join(dir, "shelf2.glb")
	out3 := filepath.Join(dir, "shelf3.glb")

	opts := DefaultMeshBookshelfOptions()
	opts.Style = "wizard"
	opts.Seed = 42

	rep1, err := WriteMeshBookshelfGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshBookshelfGLB 1: %v", err)
	}
	rep2, err := WriteMeshBookshelfGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshBookshelfGLB 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}
	if rep1.Triangles != rep2.Triangles || rep1.Books != rep2.Books {
		t.Fatalf("reports differ for identical seed: %+v vs %+v", rep1, rep2)
	}

	// Different seed should vary layout.
	opts.Seed = 99
	if _, err := WriteMeshBookshelfGLB(out3, opts); err != nil {
		t.Fatalf("WriteMeshBookshelfGLB 3: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read out3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different GLB output for different seed")
	}

	// Round-trip through gltf.Load.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s): %v", out1, err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected at least 1 mesh in loaded GLB")
	}
	if len(doc.Materials) < 4 {
		t.Fatalf("expected >= 4 materials in loaded GLB, got %d", len(doc.Materials))
	}
	primCount := 0
	for _, m := range doc.Meshes {
		for _, prim := range m.Primitives {
			primCount++
			for _, attr := range []string{"POSITION", "NORMAL", "TEXCOORD_0"} {
				if _, ok := prim.Attributes[attr]; !ok {
					t.Fatalf("GLB primitive missing attribute %s", attr)
				}
			}
		}
	}
	if primCount != rep1.Materials {
		t.Fatalf("expected %d primitives matching materials, got %d", rep1.Materials, primCount)
	}
}

func TestMeshBookshelfValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshBookshelfOptions)
	}{
		{"bad style", func(o *MeshBookshelfOptions) { o.Style = "baroque" }},
		{"width too small", func(o *MeshBookshelfOptions) { o.Width = 0.05 }},
		{"depth negative", func(o *MeshBookshelfOptions) { o.Depth = -0.3 }},
		{"height NaN", func(o *MeshBookshelfOptions) { o.Height = math.NaN() }},
		{"shelves too low", func(o *MeshBookshelfOptions) { o.Shelves = 1 }},
		{"shelves too high", func(o *MeshBookshelfOptions) { o.Shelves = 9 }},
		{"fill negative", func(o *MeshBookshelfOptions) { o.Fill = -0.1 }},
		{"fill above 1", func(o *MeshBookshelfOptions) { o.Fill = 1.2 }},
		{"bad wood color", func(o *MeshBookshelfOptions) { o.WoodColor = "brown" }},
		{"bad book color1", func(o *MeshBookshelfOptions) { o.BookColor1 = "#123" }},
		{"bad book color2", func(o *MeshBookshelfOptions) { o.BookColor2 = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBookshelfOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshBookshelf(opts); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBookshelfGLB("", DefaultMeshBookshelfOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
