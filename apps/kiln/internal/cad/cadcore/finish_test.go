package cadcore

import (
	"math"
	"testing"
)

// finishCases are parts of several kinds as ops leave them.
func finishCases(t *testing.T) map[string]*PolyMesh {
	t.Helper()
	must := func(m *PolyMesh, err error) *PolyMesh {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	moved := func(m *PolyMesh, x, y, z float64) *PolyMesh { m.Translate(Vec3{x, y, z}); return m }
	plate := must(Box(80, 8, 60))
	plate = must(Boolean(plate, moved(must(Box(80, 60, 8)), 0, 26, -26), BoolUnion))
	plate = must(Boolean(plate, moved(must(Cylinder(5, 30, 48)), 20, 0, 10), BoolSubtract))
	housing := must(Box(120, 40, 80))
	housing = must(Boolean(housing, moved(must(Box(90, 20, 40)), 0, 20, -6), BoolSubtract))
	housing = must(Boolean(housing, moved(must(Cylinder(9, 60, 40)), 30, 0, 25), BoolUnion))
	// Faces of two materials that lie in one plane meet along a line that ends partway along the part's edges.
	joint := must(Box(80, 8, 60))
	for i := range joint.Faces {
		joint.Faces[i].Material = "steel"
	}
	joint = must(Boolean(joint, moved(must(Box(80, 60, 8)), 0, 26, -26), BoolUnion))
	// Notches and an arch that end just beside the lines between the facets of a curved wall.
	rook := must(Cylinder(25, 50, 72))
	for _, deg := range []float64{0, 45, 90, 135} {
		notch := must(Box(6, 12, 60))
		notch.Transform(Mat4RotateY(deg * math.Pi / 180))
		rook = must(Boolean(rook, moved(notch, 0, 25, 0), BoolSubtract))
	}
	rook = must(Boolean(rook, moved(must(Box(12, 20, 30)), 0, -20, 20), BoolSubtract))
	arch := must(Cylinder(6, 30, 40))
	arch.Transform(Mat4RotateX(math.Pi / 2))
	rook = must(Boolean(rook, moved(arch, 0, -10, 20), BoolSubtract))
	// A hole through a curved wall and a round dimple, whose rims lie in no plane or on a sphere.
	pin := must(Cylinder(12, 60, 48))
	hole := must(Cylinder(4, 60, 32))
	hole.Transform(Mat4RotateX(math.Pi / 2))
	pin = must(Boolean(pin, hole, BoolSubtract))
	pin = must(Boolean(pin, moved(must(Sphere(6, 24, 16)), 0, 33, 0), BoolSubtract))
	// A tray whose walls an op rounded and hollowed, its rims running round the bevels' facets.
	tray := must(Box(80, 30, 50))
	tray, _, err := Bevel(tray, BevelOptions{Edges: EdgeSelector{Kind: "vertical"}, Width: 9, Segments: 4})
	if err != nil {
		t.Fatal(err)
	}
	tray = must(Boolean(tray, moved(must(Box(60, 30, 30)), 0, 5, 0), BoolSubtract))
	return map[string]*PolyMesh{
		"tray":    tray,
		"joint":   joint,
		"rook":    rook,
		"pin":     pin,
		"box":     must(Box(2, 1, 3)),
		"hex":     must(Cylinder(9, 6, 6)),
		"can":     must(Cylinder(1, 3, 40)),
		"cone":    must(Cone(2, 0, 3, 32)),
		"ring":    must(Pipe(3, 2, 1, 48)),
		"slot":    must(Extrude2D([]Vec2{{-2, -1}, {2, -1}, {2.7, -0.7}, {3, 0}, {2.7, 0.7}, {2, 1}, {-2, 1}}, nil, 0.5)),
		"bracket": plate,
		"housing": housing,
	}
}

// TestFinish holds finished parts to a sound solid of nearly the same volume inside the same bounds, with no real edge left.
func TestFinish(t *testing.T) {
	for name, m := range finishCases(t) {
		t.Run(name, func(t *testing.T) {
			size, widest := m.SizeForEdges()
			before := m.CheckTopology()
			for _, segs := range []int{1, 2, 3} {
				out, res := Finish(m, min(0.02*size, widest), 0.001, segs)
				rep := out.CheckTopology()
				if !rep.Watertight || rep.OrientationErrors > 0 || rep.Genus != before.Genus || rep.Shells != 1 {
					t.Fatalf("%d segments: topology %+v", segs, rep)
				}
				if n, at := out.SelfIntersections(); n > 0 {
					t.Errorf("%d segments: %d crossings near %v", segs, n, at)
				}
				if res.Edges == 0 || len(res.Skipped) > 0 {
					t.Errorf("%d segments: %+v", segs, res)
				}
				if rep.Volume < 0.95*before.Volume || rep.Volume > 1.02*before.Volume {
					t.Errorf("%d segments: volume %g of %g", segs, rep.Volume, before.Volume)
				}
				// Only a corner that stands out, such as a cone's point or a hexagon's, gives way.
				tol := 1e-6 * size
				if name == "hex" || name == "slot" || name == "cone" || name == "rook" {
					tol = 0.05 * size
				}
				if a, b := m.Bounds(), out.Bounds(); a.Max.Sub(b.Max).Len() > tol || a.Min.Sub(b.Min).Len() > tol {
					t.Errorf("%d segments: bounds %v of %v", segs, b, a)
				}
				again, _ := Finish(m, min(0.02*size, widest), 0.001, segs)
				if len(again.Verts) != len(out.Verts) || again.Verts[len(again.Verts)-1] != out.Verts[len(out.Verts)-1] {
					t.Errorf("%d segments: a second run differs", segs)
				}
			}
			if m.Finished {
				t.Error("Finish changed its input")
			}
		})
	}
}

// TestFinishFar asks for a width no edge has room for: Finish narrows it and never fails.
func TestFinishFar(t *testing.T) {
	box, _ := Box(1, 1, 1)
	out, res := Finish(box, 2, 1, 2)
	if rep := out.CheckTopology(); !rep.Watertight || rep.Volume < 0.5 || res.Edges != 12 || len(res.Skipped) > 0 {
		t.Errorf("%+v, %+v", res, rep)
	}
}

// TestFinishedNormals checks the shading of a finished cylinder and box: flat faces keep their own normals to the edge of the bevel, a cylinder's wall points away from its axis, and the normals run on across each bevel without a step.
func TestFinishedNormals(t *testing.T) {
	can, err := Cylinder(1, 2, 16)
	if err != nil {
		t.Fatal(err)
	}
	box, _ := Box(2, 2, 2)
	for name, m := range map[string]*PolyMesh{"can": can, "box": box} {
		for _, segs := range []int{1, 2} {
			out, _ := Finish(m, 0.1, 1, segs)
			mesh := out.Triangulate("")[0].Mesh
			at := map[[3]float32][3]float32{}
			for i, p := range mesh.Positions {
				n := mesh.Normals[i]
				k, v := [3]float32{p.X, p.Y, p.Z}, [3]float32{n.X, n.Y, n.Z}
				if o, ok := at[k]; ok && o[0]*v[0]+o[1]*v[1]+o[2]*v[2] < 0.999 {
					t.Fatalf("%s: two normals %v and %v at %v", name, o, v, k)
				}
				at[k] = v
				if name == "can" && math.Abs(float64(p.Y)) < 0.91 && math.Abs(math.Hypot(float64(n.X), float64(n.Z))-1) > 1e-3 {
					t.Errorf("wall normal %v at %v", v, k)
				}
				if name == "box" && math.Abs(float64(p.X)) > 0.9999 && math.Abs(float64(n.X)) < 0.9999 {
					t.Errorf("face normal %v at %v", v, k)
				}
			}
		}
	}
}

// TestFinishMaterials checks that where a boss and a bore of a second material meet the body, every face of the bevel round them has that material, corners included.
func TestFinishMaterials(t *testing.T) {
	body, _ := Box(1, 1, 1)
	boss, _ := Box(0.4, 0.4, 2)
	bore, _ := Cylinder(0.3, 2, 24)
	body.SetDefaultMaterial("red")
	boss.SetDefaultMaterial("green")
	bore.SetDefaultMaterial("green")
	m, err := Boolean(body, bore, BoolSubtract)
	if err == nil {
		m, err = Boolean(m, boss, BoolUnion)
	}
	if err != nil {
		t.Fatal(err)
	}
	out, res := Finish(m, 0.02, 1, 2)
	if len(res.Skipped) > 0 {
		t.Fatal(res)
	}
	n := 0
	for fi, f := range out.Faces {
		if f.Tag != finishTag {
			continue
		}
		c := out.faceCentroid(fi)
		boss := math.Max(math.Abs(c.X), math.Abs(c.Y)) < 0.25
		bore := math.Hypot(c.X, c.Z) < 0.35
		if want := map[bool]string{true: "green", false: "red"}[boss || bore]; f.Material != want {
			t.Errorf("a bevel face at %v is %s", c, f.Material)
		}
		n++
	}
	if n == 0 {
		t.Error("no bevels")
	}
}

// TestFinishedFolds checks that faces meeting at a small angle keep their crease where they are flat by design, a low roof's and a raised panel's, and lose it where they are the facets of a round end.
func TestFinishedFolds(t *testing.T) {
	roof, err := Extrude2D([]Vec2{{-2, 0}, {2, 0}, {2, 1}, {0, 1.3}, {-2, 1}}, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	panel, _ := Box(4, 1, 3)
	panel, err = Inset(panel, InsetOptions{Faces: FaceSelector{Kind: "top"}, Amount: 0.5, Depth: 0.1})
	if err != nil {
		t.Fatal(err)
	}
	var arc []Vec2
	for i := range 13 {
		arc = append(arc, polar(1, math.Pi*(float64(i)/12-0.5)))
	}
	slot, err := Extrude2D(append(arc, Vec2{-2, 1}, Vec2{-2, -1}), nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		m       *PolyMesh
		creases bool
	}{{"roof", roof, true}, {"panel", panel, true}, {"slot", slot, false}} {
		out, _ := Finish(tc.m, 0.02, 1, 2)
		mesh := out.Triangulate("")[0].Mesh
		at := map[[3]float32][3]float32{}
		creased := false
		for i, p := range mesh.Positions {
			n := mesh.Normals[i]
			k, v := [3]float32{p.X, p.Y, p.Z}, [3]float32{n.X, n.Y, n.Z}
			if o, ok := at[k]; ok && o[0]*v[0]+o[1]*v[1]+o[2]*v[2] < 0.999 {
				creased = true
			}
			at[k] = v
		}
		if creased != tc.creases {
			t.Errorf("%s: creases %v, want %v", tc.name, creased, tc.creases)
		}
	}
}

// TestFinishKeepsOwnBevels checks that an edge the part already bevels is left as it is.
func TestFinishKeepsOwnBevels(t *testing.T) {
	box, _ := Box(2, 2, 2)
	own, _, err := Bevel(box, BevelOptions{Edges: EdgeSelector{Kind: "vertical"}, Width: 0.3, Segments: 1})
	if err != nil {
		t.Fatal(err)
	}
	// The top and bottom outlines have four long edges and four across the corners the bevels cut; the bevels' own eight edges stay.
	if out, res := Finish(own, 0.05, 1, 1); res.Edges != 16 || len(res.Skipped) > 0 || !out.CheckTopology().Watertight {
		t.Errorf("%+v, want 16 edges bevelled", res)
	}
}
