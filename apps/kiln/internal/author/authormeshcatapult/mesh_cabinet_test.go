package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCabinetAllStylesAndGrounding(t *testing.T) {
	styles := []string{"wardrobe", "locker", "filing", "apothecary", "cupboard"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCabinetOptions()
			opts.Style = style
			built, rep, err := BuildMeshCabinet(opts)
			if err != nil {
				t.Fatalf("BuildMeshCabinet(%s): %v", style, err)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Parts < 2 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
				t.Fatalf("%s: expected resolved positive dimensions, got (%g, %g, %g)", style, rep.Width, rep.Depth, rep.Height)
			}
			if len(rep.Materials) != 4 {
				t.Fatalf("expected 4 materials for %s, got %v", style, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded BoundsMin[1]==0, got %g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < rep.Height*0.95 {
				t.Fatalf("%s: expected BoundsMax[1] near %g, got %g", style, rep.Height, rep.BoundsMax[1])
			}
			if len(built.Drawables) != 2 {
				t.Fatalf("%s: expected 2 drawables (cabinet_body, cabinet_doors), got %d", style, len(built.Drawables))
			}

			// Verify unit normals and UV lengths on every part.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s: normal count mismatch (%d vs %d)", style, len(p.Mesh.Normals), len(p.Mesh.Positions))
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("%s: uv count mismatch (%d vs %d)", style, len(p.Mesh.UVs), len(p.Mesh.Positions))
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-4 {
							t.Fatalf("%s: vert %d normal not unit length: %g", style, i, l)
						}
					}
				}
			}

			// GLB round-trip verification via gltf.Load.
			outPath := filepath.Join(dir, style+".glb")
			wrep, err := WriteMeshCabinetGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshCabinetGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("expected output %q, got %q", outPath, wrep.Output)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Meshes) == 0 || len(g.Materials) != 4 {
				t.Fatalf("%s: unexpected glTF meshes=%d materials=%d", style, len(g.Meshes), len(g.Materials))
			}
		})
	}
}

func TestMeshCabinetOpenAngle(t *testing.T) {
	styles := []string{"wardrobe", "locker", "filing", "apothecary", "cupboard"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			closedOpts := DefaultMeshCabinetOptions()
			closedOpts.Style = style
			closedOpts.OpenAngle = 0
			_, closedRep, err := BuildMeshCabinet(closedOpts)
			if err != nil {
				t.Fatalf("closed %s: %v", style, err)
			}

			openOpts := closedOpts
			openOpts.OpenAngle = 75
			_, openRep, err := BuildMeshCabinet(openOpts)
			if err != nil {
				t.Fatalf("open %s: %v", style, err)
			}

			if math.Abs(openRep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: open cabinet must stay grounded at Y=0, got %g", style, openRep.BoundsMin[1])
			}
			if openRep.BoundsMax[2] <= closedRep.BoundsMax[2]+0.10 {
				t.Fatalf("%s: expected open (75 deg) BoundsMax[2] > closed + 0.10; closed=%g open=%g",
					style, closedRep.BoundsMax[2], openRep.BoundsMax[2])
			}
			if openRep.Triangles != closedRep.Triangles || openRep.Vertices != closedRep.Vertices {
				t.Fatalf("%s: open angle should transform doors/drawers without changing topology: closed=(%d,%d) open=(%d,%d)",
					style, closedRep.Vertices, closedRep.Triangles, openRep.Vertices, openRep.Triangles)
			}
		})
	}
}

func TestMeshCabinetDeterminismAndColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshCabinetOptions()
	opts.Style = "wardrobe"
	opts.Width = 1.25
	opts.Depth = 0.62
	opts.Height = 2.15
	opts.OpenAngle = 45
	opts.BodyColor = "#5a361e"
	opts.TrimColor = "#3c2212"
	opts.HandleColor = "#d4af37"
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshCabinetGLB(p1, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshCabinetGLB(p2, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	opts2 := opts
	opts2.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshCabinetGLB(p3, opts2); err != nil {
		t.Fatalf("write c: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to introduce subtle geometry variation")
	}
}

func TestMeshCabinetLockerBayScaling(t *testing.T) {
	single := DefaultMeshCabinetOptions()
	single.Style = "locker"
	single.Width = 0.42
	_, rep1, err := BuildMeshCabinet(single)
	if err != nil {
		t.Fatalf("single locker: %v", err)
	}

	triple := single
	triple.Width = 1.15
	_, rep3, err := BuildMeshCabinet(triple)
	if err != nil {
		t.Fatalf("triple locker: %v", err)
	}
	if rep3.Triangles <= rep1.Triangles*2 {
		t.Fatalf("expected 3-bay locker to have >2x triangles of 1-bay: 1-bay=%d 3-bay=%d", rep1.Triangles, rep3.Triangles)
	}
}

func TestMeshCabinetValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCabinetOptions)
	}{
		{"bad style", func(o *MeshCabinetOptions) { o.Style = "bookshelf" }},
		{"negative width", func(o *MeshCabinetOptions) { o.Width = -0.5 }},
		{"tiny width", func(o *MeshCabinetOptions) { o.Width = 0.01 }},
		{"huge depth", func(o *MeshCabinetOptions) { o.Depth = 80 }},
		{"nan height", func(o *MeshCabinetOptions) { o.Height = math.NaN() }},
		{"negative open angle", func(o *MeshCabinetOptions) { o.OpenAngle = -5 }},
		{"open angle over 120", func(o *MeshCabinetOptions) { o.OpenAngle = 125 }},
		{"bad body color", func(o *MeshCabinetOptions) { o.BodyColor = "brown" }},
		{"bad trim color", func(o *MeshCabinetOptions) { o.TrimColor = "#12345" }},
		{"bad handle color", func(o *MeshCabinetOptions) { o.HandleColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCabinetOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCabinet(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WriteMeshCabinetGLB("", DefaultMeshCabinetOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
