package authormeshdecimate

import (
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func qfTestBuilt(parts ...scenemodel.Part) *scenemodel.Built {
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("q"), Object: "q", Parts: parts}}}
}

func qfTestGrid(n int) render3d.Mesh {
	var m render3d.Mesh
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(x) / float32(n), Y: float32(z) / float32(n)})
		}
	}
	for z := range n {
		for x := range n {
			v00 := uint32(z*(n+1) + x)
			v10, v01 := v00+1, v00+uint32(n+1)
			v11 := v01 + 1
			m.Indices = append(m.Indices, v00, v01, v11, v00, v11, v10)
		}
	}
	return m
}

// qfTestSplitSquare is a unit square in XZ whose two triangles share no vertex, so the diagonal is split; uvShift moves the second triangle's UVs.
func qfTestSplitSquare(uvShift float32, n1 math3d.Vec3) render3d.Mesh {
	up := math3d.Vec3{Y: 1}
	return render3d.Mesh{
		Positions: []math3d.Vec3{{}, {Z: 1}, {X: 1, Z: 1}, {}, {X: 1, Z: 1}, {X: 1}},
		Normals:   []math3d.Vec3{up, up, up, n1, n1, n1},
		UVs:       []math3d.Vec2{{}, {Y: 1}, {X: 1, Y: 1}, {X: uvShift}, {X: 1 + uvShift, Y: 1}, {X: 1 + uvShift}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
	}
}

func TestQuadifyTwoTriangleSquare(t *testing.T) {
	b := qfTestBuilt(scenemodel.Part{Mesh: qfTestGrid(1)})
	rep, err := QuadifyBuilt(b, DefaultQuadifyOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesIn != 2 || rep.Quads != 1 || rep.TrianglesLeft != 0 || rep.Faces != 1 {
		t.Fatalf("report = %+v", rep)
	}
	p := &b.Drawables[0].Parts[0]
	if !slices.Equal(p.Mesh.Faces, []uint32{4}) {
		t.Fatalf("faces = %v", p.Mesh.Faces)
	}
	idx := p.Mesh.Indices
	quad := []uint32{idx[0], idx[5], idx[1], idx[2]}
	seen := map[uint32]bool{}
	for _, v := range quad {
		seen[v] = true
	}
	if len(seen) != 4 {
		t.Fatalf("quad corners %v are not four distinct vertices (indices %v)", quad, idx)
	}
	if !qfConvex([4]math3d.Vec3{p.Mesh.Positions[quad[0]], p.Mesh.Positions[quad[1]], p.Mesh.Positions[quad[2]], p.Mesh.Positions[quad[3]]}, [3]float64{0, 1, 0}) {
		t.Fatalf("quad loop %v is not a convex loop wound like the triangles", quad)
	}
}

func TestQuadifyGridBestFirstAndDeterministic(t *testing.T) {
	run := func() (QuadifyReport, []uint32) {
		b := qfTestBuilt(scenemodel.Part{Mesh: qfTestGrid(4)})
		rep, err := QuadifyBuilt(b, DefaultQuadifyOptions())
		if err != nil {
			t.Fatal(err)
		}
		return rep, b.Drawables[0].Parts[0].Mesh.Indices
	}
	rep, idx := run()
	if rep.TrianglesIn != 32 || rep.Quads != 16 || rep.TrianglesLeft != 0 {
		t.Fatalf("report = %+v", rep)
	}
	rep2, idx2 := run()
	if !reflect.DeepEqual(rep, rep2) || !reflect.DeepEqual(idx, idx2) {
		t.Fatal("quadify is not deterministic")
	}
}

func TestQuadifyFoldRespectsFaceAngle(t *testing.T) {
	// Two triangles folded 90 degrees along their shared edge (0,0,0)-(1,0,0).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Z: -1}, {X: 1, Y: 1}},
		Indices:   []uint32{0, 1, 2, 1, 0, 3},
	}
	b := qfTestBuilt(scenemodel.Part{Mesh: m})
	rep, err := QuadifyBuilt(b, DefaultQuadifyOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Quads != 0 || rep.Blocked.FaceAngle != 1 || rep.TrianglesLeft != 2 {
		t.Fatalf("fold joined at 40 degrees: %+v", rep)
	}
	opts := DefaultQuadifyOptions()
	opts.FaceAngleDeg = 100
	b = qfTestBuilt(scenemodel.Part{Mesh: m})
	rep, err = QuadifyBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Blocked.FaceAngle != 0 {
		t.Fatalf("fold still blocked by a 100 degree face angle: %+v", rep)
	}
}

func TestQuadifyDelimits(t *testing.T) {
	tilted := math3d.Vec3{X: 0.6, Y: 0.8}
	up := math3d.Vec3{Y: 1}
	cases := []struct {
		name    string
		mesh    render3d.Mesh
		set     func(*QuadifyOptions)
		blocked func(QuadifyBlocked) int
	}{
		{"seams", qfTestSplitSquare(0, up), func(o *QuadifyOptions) { o.CompareSeams = true }, func(b QuadifyBlocked) int { return b.Seams }},
		{"uvs", qfTestSplitSquare(0.5, up), func(o *QuadifyOptions) { o.CompareUVs = true }, func(b QuadifyBlocked) int { return b.UVs }},
		{"sharp", qfTestSplitSquare(0, tilted), func(o *QuadifyOptions) { o.CompareSharp = true }, func(b QuadifyBlocked) int { return b.Sharp }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rep, err := QuadifyBuilt(qfTestBuilt(scenemodel.Part{Mesh: c.mesh}), DefaultQuadifyOptions())
			if err != nil {
				t.Fatal(err)
			}
			if rep.Quads != 1 {
				t.Fatalf("without -%s: %+v", c.name, rep)
			}
			opts := DefaultQuadifyOptions()
			c.set(&opts)
			rep, err = QuadifyBuilt(qfTestBuilt(scenemodel.Part{Mesh: c.mesh}), opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Quads != 0 || c.blocked(rep.Blocked) != 1 {
				t.Fatalf("with -%s: %+v", c.name, rep)
			}
		})
	}
}

func TestQuadifyMaterialBoundary(t *testing.T) {
	sq := qfTestSplitSquare(0, math3d.Vec3{Y: 1})
	half := func(i int) render3d.Mesh {
		return render3d.Mesh{
			Positions: sq.Positions[3*i : 3*i+3],
			Normals:   sq.Normals[3*i : 3*i+3],
			UVs:       sq.UVs[3*i : 3*i+3],
			Indices:   []uint32{0, 1, 2},
		}
	}
	parts := func() []scenemodel.Part {
		return []scenemodel.Part{{Mesh: half(0), MaterialID: 1}, {Mesh: half(1), MaterialID: 2}}
	}

	opts := DefaultQuadifyOptions()
	opts.CompareMaterials = true
	b := qfTestBuilt(parts()...)
	rep, err := QuadifyBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Quads != 0 || rep.Blocked.Materials != 1 || len(b.Drawables[0].Parts) != 2 {
		t.Fatalf("with -materials: %+v", rep)
	}

	b = qfTestBuilt(parts()...)
	rep, err = QuadifyBuilt(b, DefaultQuadifyOptions())
	if err != nil {
		t.Fatal(err)
	}
	ps := b.Drawables[0].Parts
	if rep.Quads != 1 || rep.CrossPartJoins != 1 || len(ps) != 1 || ps[0].MaterialID != 1 {
		t.Fatalf("without -materials: %+v, %d parts", rep, len(ps))
	}
	if !slices.Equal(ps[0].Mesh.Faces, []uint32{4}) || len(ps[0].Mesh.Indices) != 6 || len(ps[0].Mesh.Positions) != 6 || len(ps[0].Mesh.UVs) != 6 {
		t.Fatalf("merged part: %+v", ps[0].Mesh)
	}
}

func TestQuadifyKeepsPolygons(t *testing.T) {
	// A pentagon of three triangles beside two loose ones, which make the only new quad.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 2, Y: 1}, {X: 1, Y: 2}, {Y: 2}, {X: -1}, {X: -1, Y: 2}},
		Indices:   []uint32{0, 4, 6, 0, 1, 2, 0, 2, 3, 0, 3, 4, 0, 6, 5},
		Faces:     []uint32{3, 5, 3},
	}
	b := qfTestBuilt(scenemodel.Part{Mesh: m})
	rep, err := QuadifyBuilt(b, DefaultQuadifyOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Kept != 1 || rep.TrianglesIn != 2 || rep.Quads != 1 || rep.TrianglesLeft != 0 || rep.Faces != 2 {
		t.Errorf("report = %+v", rep)
	}
	got := b.Drawables[0].Parts[0].Mesh
	if !slices.Equal(got.Faces, []uint32{5, 4}) || !slices.Equal(got.Indices[:9], m.Indices[3:12]) {
		t.Errorf("faces %v of %v, want the pentagon and a quad", got.Faces, got.Indices)
	}
}

func TestQuadifyRejectsBadAngles(t *testing.T) {
	for _, o := range []QuadifyOptions{{FaceAngleDeg: -1, ShapeAngleDeg: 40}, {FaceAngleDeg: 40, ShapeAngleDeg: 181}} {
		if _, err := QuadifyBuilt(qfTestBuilt(), o); err == nil {
			t.Fatalf("options %+v accepted", o)
		}
	}
}
