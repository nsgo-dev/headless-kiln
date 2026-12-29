package authormeshchest

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshChestAllStylesAndGrounding(t *testing.T) {
	styles := []string{"treasure", "pirate", "coffer", "footlocker", "scifi"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshChestOptions()
			opts.Style = style
			built, rep, err := BuildMeshChest(opts)
			if err != nil {
				t.Fatalf("BuildMeshChest(%s): %v", style, err)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Parts < 2 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if len(rep.Materials) != 3 {
				t.Fatalf("expected 3 materials for %s, got %v", style, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded BoundsMin[1]==0, got %g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s: expected BoundsMax[1] near %g, got %g", style, opts.Height, rep.BoundsMax[1])
			}
			if len(built.Drawables) != 2 {
				t.Fatalf("%s: expected 2 drawables (chest_base, chest_lid), got %d", style, len(built.Drawables))
			}

			// Verify unit normals and UV lengths on every part.
			foundEmissive := false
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
					if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
						foundEmissive = true
					}
				}
			}
			if style == "scifi" && !foundEmissive {
				t.Fatalf("scifi style should include an emissive lock/status strip material")
			}

			// GLB round-trip verification via gltf.Load.
			outPath := filepath.Join(dir, style+".glb")
			wrep, err := WriteMeshChestGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshChestGLB(%s): %v", style, err)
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
			if len(g.Meshes) == 0 || len(g.Materials) != 3 {
				t.Fatalf("%s: unexpected glTF meshes=%d materials=%d", style, len(g.Meshes), len(g.Materials))
			}
		})
	}
}

func TestMeshChestOpenAngle(t *testing.T) {
	closedOpts := DefaultMeshChestOptions()
	closedOpts.Style = "treasure"
	closedOpts.OpenAngle = 0
	_, closedRep, err := BuildMeshChest(closedOpts)
	if err != nil {
		t.Fatalf("closed chest: %v", err)
	}

	openOpts := closedOpts
	openOpts.OpenAngle = 75
	_, openRep, err := BuildMeshChest(openOpts)
	if err != nil {
		t.Fatalf("open chest: %v", err)
	}

	if math.Abs(openRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("open chest must stay grounded at Y=0, got %g", openRep.BoundsMin[1])
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.15 {
		t.Fatalf("expected open chest (75 deg) height > closed height + 0.15; closed=%g open=%g",
			closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}
	if openRep.Triangles != closedRep.Triangles || openRep.Vertices != closedRep.Vertices {
		t.Fatalf("open angle should rotate lid without changing topology: closed=(%d,%d) open=(%d,%d)",
			closedRep.Vertices, closedRep.Triangles, openRep.Vertices, openRep.Triangles)
	}
}

func TestMeshChestHollowToggle(t *testing.T) {
	hollowOpts := DefaultMeshChestOptions()
	hollowOpts.Hollow = true
	_, hollowRep, err := BuildMeshChest(hollowOpts)
	if err != nil {
		t.Fatalf("hollow: %v", err)
	}

	solidOpts := hollowOpts
	solidOpts.Hollow = false
	_, solidRep, err := BuildMeshChest(solidOpts)
	if err != nil {
		t.Fatalf("solid: %v", err)
	}

	if hollowRep.Triangles <= solidRep.Triangles {
		t.Fatalf("expected hollow chest to have more triangles than solid: hollow=%d solid=%d",
			hollowRep.Triangles, solidRep.Triangles)
	}
}

func TestMeshChestDeterminismAndColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshChestOptions()
	opts.Style = "pirate"
	opts.OpenAngle = 35
	opts.BodyColor = "#553311"
	opts.TrimColor = "#222222"
	opts.LockColor = "#ffaa00"
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshChestGLB(p1, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshChestGLB(p2, opts); err != nil {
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

	// Different seed produces valid, slightly varied GLB.
	opts2 := opts
	opts2.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshChestGLB(p3, opts2); err != nil {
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

func TestMeshChestValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshChestOptions)
	}{
		{"bad style", func(o *MeshChestOptions) { o.Style = "barrel" }},
		{"zero width", func(o *MeshChestOptions) { o.Width = 0 }},
		{"negative depth", func(o *MeshChestOptions) { o.Depth = -0.5 }},
		{"tiny height", func(o *MeshChestOptions) { o.Height = 0.01 }},
		{"nan width", func(o *MeshChestOptions) { o.Width = math.NaN() }},
		{"negative open angle", func(o *MeshChestOptions) { o.OpenAngle = -5 }},
		{"open angle over 120", func(o *MeshChestOptions) { o.OpenAngle = 125 }},
		{"bad body color", func(o *MeshChestOptions) { o.BodyColor = "red" }},
		{"bad trim color", func(o *MeshChestOptions) { o.TrimColor = "#12345" }},
		{"bad lock color", func(o *MeshChestOptions) { o.LockColor = "#gggggg" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultMeshChestOptions()
			tc.mod(&o)
			if _, _, err := BuildMeshChest(o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WriteMeshChestGLB("", DefaultMeshChestOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

// TestMeshChestWholeWatertight checks what kiln check -require-whole-watertight does: with every mesh of a chest welded together, each edge has two triangles that run along it in opposite directions, closed or open.
func TestMeshChestWholeWatertight(t *testing.T) {
	for _, style := range []string{"treasure", "pirate", "coffer", "footlocker", "scifi"} {
		for _, hollow := range []bool{true, false} {
			for _, angle := range []float64{0, 75} {
				t.Run(fmt.Sprintf("%s hollow=%v open=%g", style, hollow, angle), func(t *testing.T) {
					opts := DefaultMeshChestOptions()
					opts.Style, opts.Hollow, opts.OpenAngle = style, hollow, angle
					built, _, err := BuildMeshChest(opts)
					if err != nil {
						t.Fatal(err)
					}
					top := scenetopology.AnalyzeModel(built)
					if !top.Watertight || !top.Manifold || top.DegenerateTriangles > 0 {
						t.Errorf("boundary=%d non-manifold=%d inconsistent=%d degenerate=%d of %d triangles", top.BoundaryEdges, top.NonManifoldEdges, top.InconsistentEdges, top.DegenerateTriangles, top.Triangles)
					}
				})
			}
		}
	}
}

// TestPyramidalLidRecessStaysInside checks that the recess of a hollow lid with sloped sides narrows with them instead of coming out through the slopes.
func TestPyramidalLidRecessStaysInside(t *testing.T) {
	const w, d, h, inset = 0.8, 0.45, 0.2, 0.24
	var b mchsBuilder
	b.addPyramidalLid(0, 0, 0, w, d, h, inset, true, 0.04)
	for _, p := range b.pos {
		slope := 1 - 2*inset*float64(p.Y)/h
		if math.Abs(float64(p.X)) > w*0.5*slope+1e-6 || math.Abs(float64(p.Z)) > d*0.5*slope+1e-6 {
			t.Errorf("vertex %v lies outside the lid's slopes", p)
		}
	}
}
