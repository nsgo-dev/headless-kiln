package scenemesh

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestKeepTrianglesCarriesVertexData holds keepTriangles to keeping, for the vertices the triangles left use, every attribute and joint influence of them and nothing of the others.
func TestKeepTrianglesCarriesVertexData(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {X: 5}, {X: 6}, {X: 5, Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}, {X: 0.5}, {X: 0.6}, {X: 0.5, Y: 1}},
		Normals:   make([]math3d.Vec3, 6),
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
	}
	vc := []math3d.Vec4{{X: 0}, {X: 1}, {X: 2}, {X: 3}, {X: 4}, {X: 5}}
	skin := &scenemodel.PartSkin{Joints: make([][4]uint16, 6), Weights: make([]math3d.Vec4, 6)}
	for i := range 6 {
		skin.Joints[i] = [4]uint16{uint16(i)}
		skin.Weights[i] = math3d.Vec4{X: 1}
	}
	out, ovc, oskin, ok := KeepTriangles(m, vc, skin, []bool{true, false})
	if !ok || len(out.Positions) != 3 || len(out.Indices) != 3 {
		t.Fatalf("kept %d vertices, %d indices", len(out.Positions), len(out.Indices))
	}
	for i, idx := range out.Indices {
		src := 3 + i
		if out.Positions[idx] != m.Positions[src] || out.UVs[idx] != m.UVs[src] || ovc[idx].X != float32(src) || oskin.Joints[idx][0] != uint16(src) {
			t.Errorf("corner %d does not carry source vertex %d", i, src)
		}
	}
	if _, _, _, ok := KeepTriangles(m, nil, nil, []bool{true, true}); ok {
		t.Error("dropping every triangle left a mesh")
	}
}

// TestSurfaceBVHQueries checks the crossings, any-hit and closest queries of surfaceBVH on a unit cube.
func TestSurfaceBVHQueries(t *testing.T) {
	c := func(x, y, z float64) [3]float64 { return [3]float64{x, y, z} }
	v := [8][3]float64{c(0, 0, 0), c(1, 0, 0), c(1, 1, 0), c(0, 1, 0), c(0, 0, 1), c(1, 0, 1), c(1, 1, 1), c(0, 1, 1)}
	quads := [][4]int{{0, 1, 2, 3}, {4, 5, 6, 7}, {0, 1, 5, 4}, {2, 3, 7, 6}, {0, 3, 7, 4}, {1, 2, 6, 5}}
	var tris [][3][3]float64
	for _, q := range quads {
		tris = append(tris, [3][3]float64{v[q[0]], v[q[1]], v[q[2]]}, [3][3]float64{v[q[0]], v[q[2]], v[q[3]]})
	}
	b := scenecore8.NewSurfaceBVH(tris)
	if n := b.Crossings(c(0.5, 0.4, 0.3), InsideDirs[0]); n%2 != 1 {
		t.Errorf("a ray from inside crosses %d faces, want an odd count", n)
	}
	if n := b.Crossings(c(2, 0.4, 0.3), InsideDirs[0]); n%2 != 0 {
		t.Errorf("a ray from outside crosses %d faces, want an even count", n)
	}
	if !b.AnyHit(c(0.5, 0.5, 0.5), c(0, 1, 0), 0, 10, -1) || b.AnyHit(c(0.5, 2, 0.5), c(0, 1, 0), 0, 10, -1) {
		t.Error("anyHit misreads the cube")
	}
	if _, d := b.Closest(c(0.5, 0.5, 3), nil); math.Abs(d-2) > 1e-9 {
		t.Errorf("distance %g, want 2", d)
	}
	top := func(ti int32) bool { return ti == 2 || ti == 3 }
	if ti, d := b.Closest(c(0.5, 0.5, -1), top); (ti != 2 && ti != 3) || math.Abs(d-2) > 1e-9 {
		t.Errorf("closest top face triangle %d at %g, want triangle 2 or 3 at 2", ti, d)
	}
}

// TestReprojectUVsStaysInChart holds reprojectUVs to giving every triangle of a decimated two-chart strip the UVs of the one chart under it, at the UVs the source has there.
func TestReprojectUVsStaysInChart(t *testing.T) {
	// A 1 x 8 strip of quads along X, its left half mapped to u in [0, 0.4] and its right half to [0.6, 1], split at x = 4.
	var src render3d.Mesh
	uOf := func(x float64, right bool) float32 {
		if right {
			return float32(0.6 + 0.4*(x-4)/4)
		}
		return float32(0.4 * x / 4)
	}
	add := func(x, y float64, right bool) uint32 {
		src.Positions = append(src.Positions, math3d.Vec3{X: float32(x), Y: float32(y)})
		src.UVs = append(src.UVs, math3d.Vec2{X: uOf(x, right), Y: float32(y)})
		src.Normals = append(src.Normals, math3d.Vec3{Z: 1})
		return uint32(len(src.Positions) - 1)
	}
	for q := range 8 {
		right := q >= 4
		x := float64(q)
		a, b, c, d := add(x, 0, right), add(x+1, 0, right), add(x+1, 1, right), add(x, 1, right)
		src.Indices = append(src.Indices, a, b, c, a, c, d)
	}
	// The decimated strip: two quads, one per half, without UVs.
	dec := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0}, {X: 3.9}, {X: 3.9, Y: 1}, {Y: 1}, {X: 4.1}, {X: 8}, {X: 8, Y: 1}, {X: 4.1, Y: 1}},
		Normals:   make([]math3d.Vec3, 8),
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	out, srcIdx := ReprojectUVs(src, dec)
	if len(srcIdx) != len(out.Positions) || len(out.UVs) != len(out.Positions) {
		t.Fatalf("%d vertices, %d UVs, %d source indices", len(out.Positions), len(out.UVs), len(srcIdx))
	}
	for i := 0; i < len(out.Indices); i += 3 {
		right := out.Positions[out.Indices[i]].X > 4
		for k := range 3 {
			p := out.Positions[out.Indices[i+k]]
			uv := out.UVs[out.Indices[i+k]]
			if want := uOf(float64(p.X), right); math.Abs(float64(uv.X-want)) > 1e-4 || math.Abs(float64(uv.Y-p.Y)) > 1e-4 {
				t.Errorf("corner at %v has UV %v, want (%g, %g)", p, uv, want, p.Y)
			}
		}
	}
}

// TestDropDuplicatesKeepsBackFaces holds dropDuplicates to dropping a triangle repeated in the same winding, however its corners are rotated, and keeping its twin wound the other way, the back of a two-sided sheet.
func TestDropDuplicatesKeepsBackFaces(t *testing.T) {
	tris := []*cleanTri{
		{v: [3]int32{1, 2, 3}},
		{v: [3]int32{1, 3, 2}}, // the back face
		{v: [3]int32{2, 3, 1}}, // the front again, rotated
		{v: [3]int32{3, 2, 1}}, // the back again, rotated
		{v: [3]int32{4, 4, 5}}, // degenerate
	}
	var rep CleanupReport
	dropDuplicates(tris, &rep)
	want := []bool{false, false, true, true, true}
	for i, tr := range tris {
		if tr.drop != want[i] {
			t.Errorf("triangle %d %v: drop %v, want %v", i, tr.v, tr.drop, want[i])
		}
	}
	if rep.DuplicateTriangles != 2 || rep.DegenerateTriangles != 1 {
		t.Errorf("report %+v, want 2 duplicates and 1 degenerate", rep)
	}
}

// TestReprojectUVsMatchesFacing holds reprojectUVs to giving each triangle the chart of the source surface facing its way: two sheets 3 mm apart back to back, each its own chart, decimated so each has moved nearer the other's layer, as a skirt ruffle's two sides or a cuff over an arm do at a LOD budget. Per-vertex data expanded through srcIdx must follow each vertex.
func TestReprojectUVsMatchesFacing(t *testing.T) {
	// The front sheet at z = 0 facing +Z maps to u in [0, 0.4]; the back sheet at z = -0.003 facing -Z to u in [0.6, 1].
	var src render3d.Mesh
	add := func(m *render3d.Mesh, x, y, z float32) uint32 {
		m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y, Z: z})
		m.Normals = append(m.Normals, math3d.Vec3{})
		return uint32(len(m.Positions) - 1)
	}
	for _, back := range []bool{false, true} {
		z, u0 := float32(0), float32(0)
		if back {
			z, u0 = -0.003, 0.6
		}
		for q := range 4 {
			x := float32(q) * 0.25
			a, b, c, d := add(&src, x, 0, z), add(&src, x+0.25, 0, z), add(&src, x+0.25, 1, z), add(&src, x, 1, z)
			for _, v := range []float32{x, x + 0.25, x + 0.25, x} {
				src.UVs = append(src.UVs, math3d.Vec2{X: u0 + 0.4*v})
			}
			src.UVs[c].Y, src.UVs[d].Y = 1, 1
			if back {
				src.Indices = append(src.Indices, a, c, b, a, d, c)
			} else {
				src.Indices = append(src.Indices, a, b, c, a, c, d)
			}
		}
	}
	// Decimated: the front sheet sank to z = -0.002, nearer the back sheet, and the back sheet rose to z = -0.001, nearer the front one.
	var dec render3d.Mesh
	f := [4]uint32{add(&dec, 0, 0, -0.002), add(&dec, 1, 0, -0.002), add(&dec, 1, 1, -0.002), add(&dec, 0, 1, -0.002)}
	b := [4]uint32{add(&dec, 0, 0, -0.001), add(&dec, 1, 0, -0.001), add(&dec, 1, 1, -0.001), add(&dec, 0, 1, -0.001)}
	dec.Indices = []uint32{f[0], f[1], f[2], f[0], f[2], f[3], b[0], b[2], b[1], b[0], b[3], b[2]}
	vc := make([]math3d.Vec4, len(dec.Positions))
	skin := &scenemodel.PartSkin{Joints: make([][4]uint16, len(dec.Positions)), Weights: make([]math3d.Vec4, len(dec.Positions))}
	for i, p := range dec.Positions {
		vc[i] = math3d.Vec4{X: p.X, Y: p.Y, Z: p.Z, W: 1}
		skin.Joints[i] = [4]uint16{uint16(i)}
		skin.Weights[i] = math3d.Vec4{X: 1}
	}
	out, srcIdx := ReprojectUVs(src, dec)
	outVC := ExpandVec4(vc, srcIdx, len(dec.Positions))
	outSkin := ExpandSkin(skin, srcIdx)
	for i := 0; i < len(out.Indices); i += 3 {
		backSide := i >= 6
		for k := range 3 {
			v := out.Indices[i+k]
			p, uv := out.Positions[v], out.UVs[v]
			want := 0.4 * p.X
			if backSide {
				want += 0.6
			}
			if math.Abs(float64(uv.X-want)) > 1e-4 {
				t.Errorf("triangle %d corner %v has u %g, want %g (the %s sheet's chart)", i/3, p, uv.X, want, map[bool]string{false: "front", true: "back"}[backSide])
			}
			if outVC[v] != (math3d.Vec4{X: p.X, Y: p.Y, Z: p.Z, W: 1}) {
				t.Errorf("vertex %d at %v carries colour %v", v, p, outVC[v])
			}
			if j := outSkin.Joints[v][0]; dec.Positions[j] != p {
				t.Errorf("vertex %d at %v carries the influence of vertex %d at %v", v, p, j, dec.Positions[j])
			}
		}
	}
}
