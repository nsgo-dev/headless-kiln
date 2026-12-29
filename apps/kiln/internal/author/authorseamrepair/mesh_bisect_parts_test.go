package authorseamrepair

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bisectTestBox is the closed box from lo to hi, wound inside out when hollow, as the wall of a cavity is.
func bisectTestBox(lo, hi [3]float32, hollow bool) render3d.Mesh {
	m := makeBisectUnitCube()
	for i, p := range m.Positions {
		m.Positions[i] = math3d.Vec3{X: lo[0] + p.X*(hi[0]-lo[0]), Y: lo[1] + p.Y*(hi[1]-lo[1]), Z: lo[2] + p.Z*(hi[2]-lo[2])}
		if hollow {
			m.Normals[i] = m.Normals[i].Neg()
		}
	}
	if hollow {
		for i := 0; i < len(m.Indices); i += 3 {
			m.Indices[i+1], m.Indices[i+2] = m.Indices[i+2], m.Indices[i+1]
		}
	}
	return m
}

// bisectTestFaces takes the named triangles out of m into a mesh of their own.
func bisectTestFaces(m render3d.Mesh, tris ...int) render3d.Mesh {
	m.Indices = slices.Clone(m.Indices)
	var idx []uint32
	for _, t := range tris {
		idx = append(idx, m.Indices[3*t:3*t+3]...)
	}
	m.Indices = idx
	return m
}

// bisectTestModel has every mesh as a part of one object on node.
func bisectTestModel(node *scene3d.Node, meshes ...render3d.Mesh) *scenemodel.Built {
	d := &scenemodel.Drawable{Node: node, Object: "model"}
	for i, m := range meshes {
		sm := NewSeamMesh(m, nil, nil)
		bisectCompactSeamMesh(&sm)
		mesh, _, _ := sm.ToMesh()
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: mesh, MeshID: uint32(i), MaterialID: uint32(i)})
	}
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}, Meshes: len(meshes), Materials: len(meshes)}
}

// bisectTestSolid returns how many edges of b, in world space with all parts taken together, are not run through as often one way as the other, and the volume b encloses.
func bisectTestSolid(b *scenemodel.Built) (open int, volume float64) {
	var at []math3d.Vec3
	var tris [][3]int
	for _, d := range b.Drawables {
		world := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			base := len(at)
			for _, v := range p.Mesh.Positions {
				at = append(at, world.TransformPoint(v))
			}
			for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
				t := [3]int{base + int(p.Mesh.Indices[i]), base + int(p.Mesh.Indices[i+1]), base + int(p.Mesh.Indices[i+2])}
				if world.Det() < 0 {
					t[1], t[2] = t[2], t[1]
				}
				tris = append(tris, t)
			}
		}
	}
	place := hfillGroupPositions(at)
	edges := map[[2]uint32]int{}
	for _, t := range tris {
		volume += float64(at[t[0]].Dot(at[t[1]].Cross(at[t[2]]))) / 6
		for k := range 3 {
			x, y := place[t[k]], place[t[(k+1)%3]]
			edges[[2]uint32{x, y}]++
			edges[[2]uint32{y, x}]--
		}
	}
	for _, n := range edges {
		if n > 0 {
			open += n
		}
	}
	return open, volume
}

func bisectTestFlatArea(m render3d.Mesh, y float32) float64 {
	area := 0.0
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		if math.Abs(float64(a.Y-y)) < 1e-5 && math.Abs(float64(b.Y-y)) < 1e-5 && math.Abs(float64(c.Y-y)) < 1e-5 {
			area += float64(b.Sub(a).Cross(c.Sub(a)).Len()) / 2
		}
	}
	return area
}

// TestBisectClosesAcrossParts cuts closed models made of several parts, each with a material of its own: what is left is closed, and a part that lies on the side cut away is gone from the model.
func TestBisectClosesAcrossParts(t *testing.T) {
	cube := bisectTestBox([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, false)
	// The faces of the cube in pairs of triangles: +Z, -Z, +X, -X, +Y, -Y.
	faces := func() []render3d.Mesh {
		var out []render3d.Mesh
		for f := range 6 {
			out = append(out, bisectTestFaces(cube, 2*f, 2*f+1))
		}
		return out
	}
	turned := func(sx float32) *scene3d.Node {
		n := scene3d.NewNode("model")
		n.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 0.3, Z: -2}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 0.7), Scale: math3d.Vec3{X: sx, Y: 1, Z: 1}})
		return n
	}
	outer, cavity := bisectTestBox([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, false), bisectTestBox([3]float32{0.2, 0.2, 0.2}, [3]float32{0.8, 0.8, 0.8}, true)
	for _, tc := range []struct {
		name   string
		node   *scene3d.Node
		meshes []render3d.Mesh
		offset float64
		// parts and volume are what -keep inner, outer and both leave.
		parts  [3]int
		volume [3]float64
	}{
		{"a face per part", scene3d.NewNode("model"), faces(), 0.25, [3]int{5, 5, 6}, [3]float64{0.25, 0.75, 1}},
		{"a face per part, turned", turned(1), faces(), 0.25, [3]int{5, 5, 6}, [3]float64{0.25, 0.75, 1}},
		{"a face per part, mirrored", turned(-1), faces(), 0.25, [3]int{5, 5, 6}, [3]float64{0.25, 0.75, 1}},
		{"a hollow lined with another material", scene3d.NewNode("model"), []render3d.Mesh{outer, cavity}, 0.5, [3]int{2, 2, 2}, [3]float64{0.392, 0.392, 0.784}},
		{"a hollow, its lining first", scene3d.NewNode("model"), []render3d.Mesh{cavity, outer}, 0.5, [3]int{2, 2, 2}, [3]float64{0.392, 0.392, 0.784}},
		{"a box on a box, cut between them", scene3d.NewNode("model"), []render3d.Mesh{cube, bisectTestBox([3]float32{0.25, 1, 0.25}, [3]float32{0.75, 3, 0.75}, false)}, 1, [3]int{1, 1, 2}, [3]float64{1, 0.5, 1.5}},
		{"walls and a lid of another material, cut at the lid", scene3d.NewNode("model"), []render3d.Mesh{bisectTestFaces(cube, 0, 1, 2, 3, 4, 5, 6, 7, 10, 11), bisectTestFaces(cube, 8, 9), bisectTestBox([3]float32{0, 1, 0}, [3]float32{1, 2, 1}, false)}, 1, [3]int{2, 1, 3}, [3]float64{1, 1, 2}},
	} {
		for i, keep := range []BisectKeep{BisectKeepInner, BisectKeepOuter, BisectKeepBoth} {
			b := bisectTestModel(tc.node, tc.meshes...)
			if open, _ := bisectTestSolid(b); open != 0 {
				t.Fatalf("%s: the model has %d open edges before the cut", tc.name, open)
			}
			opts := DefaultBisectOptions()
			opts.Offset, opts.Keep = tc.offset, keep
			if _, err := BisectBuilt(b, opts); err != nil {
				t.Fatal(err)
			}
			open, volume := bisectTestSolid(b)
			if open != 0 || math.Abs(volume-tc.volume[i]) > 1e-4 {
				t.Errorf("%s, -keep %s: %d open edges and %.4f m3, want none and %.4f", tc.name, keep, open, volume, tc.volume[i])
			}
			if n := len(b.Drawables[0].Parts); n != tc.parts[i] || b.Meshes != n {
				t.Errorf("%s, -keep %s: %d parts and %d meshes are left, want %d", tc.name, keep, n, b.Meshes, tc.parts[i])
			}
		}
	}
}

// TestBisectCapsPartsApart holds that a part whose own outline closes is capped in its own material, though the part around it has a hole of the same outline, and that a flat sheet in the plane is left as it was.
func TestBisectCapsPartsApart(t *testing.T) {
	pipe := bisectTestBox([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, false)
	bore := bisectTestBox([3]float32{0.25, -1, 0.25}, [3]float32{0.75, 2, 0.75}, true)
	bore.Indices = bore.Indices[:24] // without its ends
	base := uint32(len(pipe.Positions))
	pipe.Positions, pipe.Normals, pipe.UVs = append(pipe.Positions, bore.Positions...), append(pipe.Normals, bore.Normals...), append(pipe.UVs, bore.UVs...)
	for _, i := range bore.Indices {
		pipe.Indices = append(pipe.Indices, base+i)
	}
	rod := bisectTestBox([3]float32{0.25, 0, 0.25}, [3]float32{0.75, 1, 0.75}, false)
	sheet := bisectTestFaces(bisectTestBox([3]float32{2, 0, 0}, [3]float32{3, 0.5, 1}, false), 8, 9)

	b := bisectTestModel(scene3d.NewNode("model"), pipe, rod, sheet)
	opts := DefaultBisectOptions()
	opts.Offset = 0.5
	rep, err := BisectBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{0.75, 0.25, 1} {
		if got := bisectTestFlatArea(b.Drawables[0].Parts[i].Mesh, 0.5); math.Abs(got-want) > 1e-5 {
			t.Errorf("part %d has %.4f m2 in the plane, want %.4f", i, got, want)
		}
	}
	// The cut crosses the diagonal of each side too, so every square outline has eight corners.
	if rep.CapTrianglesAdded != 16+6 {
		t.Errorf("%d cap triangles, want 16 round the pipe's hole and 6 on the rod", rep.CapTrianglesAdded)
	}
}

// TestMirrorBisectDropsEmptyParts mirrors a model with a part on the side -bisect discards, which leaves no empty part behind.
func TestMirrorBisectDropsEmptyParts(t *testing.T) {
	b := bisectTestModel(scene3d.NewNode("model"), bisectTestBox([3]float32{-2, 0, 0}, [3]float32{-1, 1, 1}, false), bisectTestBox([3]float32{-0.5, 0, 0}, [3]float32{1, 1, 1}, false))
	if _, err := MirrorBuilt(b, authormeshchair.MirrorOptions{Axis: authormeshchair.MirrorAxisX, Side: authormeshchair.MirrorSidePositive, Bisect: true, WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon}); err != nil {
		t.Fatal(err)
	}
	if n := len(b.Drawables[0].Parts); n != 1 || b.Meshes != 1 {
		t.Fatalf("%d parts and %d meshes are left, want 1", n, b.Meshes)
	}
	if open, volume := bisectTestSolid(b); open != 0 || math.Abs(volume-2) > 1e-4 {
		t.Errorf("%d open edges and %.4f m3, want none and 2", open, volume)
	}
}
