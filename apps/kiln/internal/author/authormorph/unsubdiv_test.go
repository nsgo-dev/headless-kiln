package authormorph

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// unsubdivTestEdges counts how many triangles use each position-level edge.
func unsubdivTestEdges(t *testing.T, m render3d.Mesh) map[[2]authormeshdecimate.PdecPosKey]int {
	t.Helper()
	edges := map[[2]authormeshdecimate.PdecPosKey]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		for k := range 3 {
			a := authormeshdecimate.PdecQuantizePos(m.Positions[m.Indices[i+k]])
			b := authormeshdecimate.PdecQuantizePos(m.Positions[m.Indices[i+(k+1)%3]])
			if a == b {
				t.Fatalf("degenerate triangle %d", i/3)
			}
			if b.X < a.X || (b.X == a.X && (b.Y < a.Y || (b.Y == a.Y && b.Z < a.Z))) {
				a, b = b, a
			}
			edges[[2]authormeshdecimate.PdecPosKey{a, b}]++
		}
	}
	return edges
}

func unsubdivTestCheckWatertight(t *testing.T, m render3d.Mesh, wantBoundary int) {
	t.Helper()
	boundary := 0
	for e, n := range unsubdivTestEdges(t, m) {
		if n > 2 {
			t.Fatalf("non-manifold edge %v used %d times", e, n)
		}
		if n == 1 {
			boundary++
		}
	}
	if boundary != wantBoundary {
		t.Fatalf("boundary edges = %d, want %d", boundary, wantBoundary)
	}
}

func unsubdivTestHasVertex(m render3d.Mesh, p math3d.Vec3, uv math3d.Vec2) bool {
	for i, q := range m.Positions {
		if q == p && m.UVs[i] == uv {
			return true
		}
	}
	return false
}

func TestUnsubdivGridLevels(t *testing.T) {
	in := makePlanarTestGrid(4, 4, 0, 0, 1, 1)
	corners := [][2]float32{{0, 0}, {1, 0}, {0, 1}, {1, 1}}

	cases := []struct {
		iterations                int
		verts, tris, faces, bound int
	}{
		{1, 9, 8, 4, 8},
		{2, 4, 2, 1, 4},
		{5, 4, 2, 1, 4},
	}
	for _, tc := range cases {
		out, rep, err := UnsubdivMesh(in, UnsubdivOptions{Iterations: tc.iterations})
		if err != nil {
			t.Fatal(err)
		}
		if rep.VerticesBefore != 25 || rep.TrianglesBefore != 32 || rep.FacesBefore != 16 {
			t.Fatalf("iterations %d: unexpected before counts %+v", tc.iterations, rep)
		}
		if rep.VerticesAfter != tc.verts || rep.TrianglesAfter != tc.tris || rep.FacesAfter != tc.faces {
			t.Fatalf("iterations %d: got verts %d tris %d faces %d, want %d %d %d", tc.iterations, rep.VerticesAfter, rep.TrianglesAfter, rep.FacesAfter, tc.verts, tc.tris, tc.faces)
		}
		if want := min(tc.iterations, 2); rep.IterationsApplied != want {
			t.Fatalf("iterations %d: applied %d, want %d", tc.iterations, rep.IterationsApplied, want)
		}
		if len(out.Positions) != tc.verts || len(out.Indices) != tc.tris*3 {
			t.Fatalf("iterations %d: mesh has %d verts %d indices", tc.iterations, len(out.Positions), len(out.Indices))
		}
		unsubdivTestCheckWatertight(t, out, tc.bound)
		if area := planarTestTotalArea(out); math.Abs(area-1) > 1e-5 {
			t.Fatalf("iterations %d: area %v, want 1", tc.iterations, area)
		}
		for _, c := range corners {
			if !unsubdivTestHasVertex(out, math3d.Vec3{X: c[0], Z: c[1]}, math3d.Vec2{X: c[0], Y: c[1]}) {
				t.Fatalf("iterations %d: boundary corner %v moved or lost its UV", tc.iterations, c)
			}
		}
		// Kept vertices are original vertices of the coarser lattice: nothing moves.
		step := float32(0.5)
		if tc.iterations > 1 {
			step = 1
		}
		for _, p := range out.Positions {
			if math.Mod(float64(p.X/step), 1) != 0 || math.Mod(float64(p.Z/step), 1) != 0 || p.Y != 0 {
				t.Fatalf("iterations %d: vertex %v is off the coarse lattice", tc.iterations, p)
			}
		}
		for i := 0; i+2 < len(out.Indices); i += 3 {
			n, _ := authormeshchair.TriNormal64(out.Positions[out.Indices[i]], out.Positions[out.Indices[i+1]], out.Positions[out.Indices[i+2]])
			if n[1] < 0.99 {
				t.Fatalf("iterations %d: triangle %d flipped, normal %v", tc.iterations, i/3, n)
			}
		}
	}
}

func TestUnsubdivClosedCube(t *testing.T) {
	in := makePlanarTestSubdivCube(1, 4)
	out, rep, err := UnsubdivMesh(in, UnsubdivOptions{Iterations: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesBefore != 192 || rep.TrianglesAfter != 48 || rep.FacesAfter != 24 {
		t.Fatalf("unexpected report %+v", rep)
	}
	unsubdivTestCheckWatertight(t, out, 0)

	out, rep, err = UnsubdivMesh(in, UnsubdivOptions{Iterations: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesAfter != 12 || rep.FacesAfter != 6 || rep.IterationsApplied != 2 {
		t.Fatalf("unexpected report %+v", rep)
	}
	unsubdivTestCheckWatertight(t, out, 0)
	mn, mx := planarTestMeshBounds(out)
	if mn != [3]float64{-0.5, -0.5, -0.5} || mx != [3]float64{0.5, 0.5, 0.5} {
		t.Fatalf("bounds changed: %v %v", mn, mx)
	}
}

// A UV seam along a line of the coarse lattice survives: both UV copies of the seam vertices remain.
func TestUnsubdivKeepsUVSeam(t *testing.T) {
	in := makePlanarTestGrid(4, 4, 0, 0, 1, 1)
	split := map[uint32]uint32{}
	for i, p := range in.Positions {
		if p.X == 0.5 {
			split[uint32(i)] = uint32(len(in.Positions))
			in.Positions = append(in.Positions, p)
			in.Normals = append(in.Normals, in.Normals[i])
			in.UVs = append(in.UVs, math3d.Vec2{X: in.UVs[i].X + 10, Y: in.UVs[i].Y})
		}
	}
	for i := 0; i+2 < len(in.Indices); i += 3 {
		right := false
		for k := range 3 {
			if in.Positions[in.Indices[i+k]].X > 0.5 {
				right = true
			}
		}
		if !right {
			continue
		}
		for k := range 3 {
			if v, ok := split[in.Indices[i+k]]; ok {
				in.Indices[i+k] = v
			}
		}
	}

	out, rep, err := UnsubdivMesh(in, UnsubdivOptions{Iterations: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesAfter != 8 {
		t.Fatalf("unexpected report %+v", rep)
	}
	unsubdivTestCheckWatertight(t, out, 8)
	for _, z := range []float32{0, 0.5, 1} {
		p := math3d.Vec3{X: 0.5, Z: z}
		if !unsubdivTestHasVertex(out, p, math3d.Vec2{X: 0.5, Y: z}) || !unsubdivTestHasVertex(out, p, math3d.Vec2{X: 10.5, Y: z}) {
			t.Fatalf("seam vertex at %v lost a UV copy", p)
		}
	}
	for i := 0; i+2 < len(out.Indices); i += 3 {
		var left, right bool
		for k := range 3 {
			v := out.Indices[i+k]
			if out.Positions[v].X < 0.5 {
				left = true
			}
			if out.Positions[v].X > 0.5 {
				right = true
			}
		}
		if left && right {
			t.Fatalf("triangle %d crosses the seam", i/3)
		}
		for k := range 3 {
			v := out.Indices[i+k]
			if out.Positions[v].X == 0.5 && (right != (out.UVs[v].X > 5)) {
				t.Fatalf("triangle %d uses the wrong UV copy of a seam vertex", i/3)
			}
		}
	}
}

// makeUnsubdivTestDisk builds a triangle fan disk with a quad ring; with odd n its centre cannot pair into a valence-4 quad fan, so nothing in it is a subdivided grid.
func makeUnsubdivTestDisk(n int) render3d.Mesh {
	pos := []math3d.Vec3{{}}
	for ring := 1; ring <= 2; ring++ {
		for i := range n {
			a := 2 * math.Pi * float64(i) / float64(n)
			pos = append(pos, math3d.Vec3{X: float32(float64(ring) * math.Cos(a)), Z: float32(-float64(ring) * math.Sin(a))})
		}
	}
	var idx []uint32
	for i := range n {
		a, b := uint32(1+i), uint32(1+(i+1)%n)
		idx = append(idx, 0, a, b)
		oa, ob := a+uint32(n), b+uint32(n)
		idx = append(idx, a, oa, ob, a, ob, b)
	}
	nrm := make([]math3d.Vec3, len(pos))
	uv := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		nrm[i] = math3d.Vec3{Y: 1}
		uv[i] = math3d.Vec2{X: p.X, Y: p.Z}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

func TestUnsubdivLeavesIrregularMeshesUnchanged(t *testing.T) {
	meshes := map[string]render3d.Mesh{
		"disk":        makeUnsubdivTestDisk(7),
		"cube":        makePlanarTestSubdivCube(1, 1),
		"single-quad": makePlanarTestGrid(1, 1, 0, 0, 1, 1),
	}
	for _, name := range []string{"disk", "cube", "single-quad"} {
		in := meshes[name]
		out, rep, err := UnsubdivMesh(in, UnsubdivOptions{Iterations: 3})
		if err != nil {
			t.Fatal(err)
		}
		if rep.IterationsApplied != 0 || rep.DissolvedVertices != 0 {
			t.Fatalf("%s: unexpected report %+v", name, rep)
		}
		if !slices.Equal(out.Positions, in.Positions) || !slices.Equal(out.Indices, in.Indices) || !slices.Equal(out.UVs, in.UVs) {
			t.Fatalf("%s: mesh changed", name)
		}
	}
}

// An odd grid only partly matches the lattice: merged blocks keep the midpoints their unmerged neighbours use.
func TestUnsubdivPartialGridStaysWatertight(t *testing.T) {
	in := makePlanarTestGrid(3, 3, 0, 0, 1, 1)
	out, rep, err := UnsubdivMesh(in, UnsubdivOptions{Iterations: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesAfter >= rep.TrianglesBefore {
		t.Fatalf("expected a partial reduction, got %+v", rep)
	}
	unsubdivTestCheckWatertight(t, out, 10)
	if area := planarTestTotalArea(out); math.Abs(area-1) > 1e-5 {
		t.Fatalf("area %v, want 1", area)
	}
}

func TestUnsubdivDeterministic(t *testing.T) {
	in := makePlanarTestSubdivCube(1, 8)
	a, repA, err := UnsubdivMesh(in, UnsubdivOptions{Iterations: 2})
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		b, repB, err := UnsubdivMesh(in, UnsubdivOptions{Iterations: 2})
		if err != nil {
			t.Fatal(err)
		}
		if repA != repB || !reflect.DeepEqual(a, b) {
			t.Fatalf("non-deterministic result: %+v vs %+v", repA, repB)
		}
	}
	if repA.FacesAfter != 24 {
		t.Fatalf("8x8 cube faces after two levels = %d, want 24", repA.FacesAfter)
	}
}

func TestUnsubdivOptionErrors(t *testing.T) {
	for _, n := range []int{-1, MaxUnsubdivIterations + 1} {
		if _, _, err := UnsubdivMesh(makePlanarTestGrid(2, 2, 0, 0, 1, 1), UnsubdivOptions{Iterations: n}); err == nil {
			t.Fatalf("iterations %d: expected an error", n)
		}
	}
	if _, err := UnsubdivBuilt(nil, UnsubdivOptions{}); err == nil {
		t.Fatal("nil built: expected an error")
	}
}

// Two material parts meeting along x=0.5 keep every vertex of their shared border, so neither side opens a crack.
func TestUnsubdivBuiltKeepsMaterialBorder(t *testing.T) {
	grid := makePlanarTestGrid(4, 4, 0, 0, 1, 1)
	half := func(right bool) render3d.Mesh {
		m := grid
		m.Indices = nil
		for i := 0; i+2 < len(grid.Indices); i += 3 {
			var cx float32
			for k := range 3 {
				cx += grid.Positions[grid.Indices[i+k]].X
			}
			if (cx/3 > 0.5) == right {
				m.Indices = append(m.Indices, grid.Indices[i:i+3]...)
			}
		}
		return m
	}
	node := scene3d.NewNode("grid")
	root := scene3d.NewNode("root")
	root.AddChild(node)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grid": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "grid",
			Parts: []scenemodel.Part{
				{MeshID: 1, MaterialID: 1, Mesh: half(false), Material: scenemodel.Material{Name: "left"}},
				{MeshID: 2, MaterialID: 2, Mesh: half(true), Material: scenemodel.Material{Name: "right"}},
			},
		}},
	}
	rep, err := UnsubdivBuilt(b, UnsubdivOptions{Iterations: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Parts != 2 || rep.IterationsApplied != 1 || rep.TrianglesAfter >= rep.TrianglesBefore {
		t.Fatalf("unexpected report %+v", rep)
	}
	for _, part := range b.Drawables[0].Parts {
		var border []float32
		for _, idx := range part.Mesh.Indices {
			if p := part.Mesh.Positions[idx]; p.X == 0.5 && !slices.Contains(border, p.Z) {
				border = append(border, p.Z)
			}
		}
		slices.Sort(border)
		if !slices.Equal(border, []float32{0, 0.25, 0.5, 0.75, 1}) {
			t.Fatalf("part %s border vertices %v, want all five", part.Material.Name, border)
		}
		unsubdivTestCheckWatertight(t, part.Mesh, 8)
	}
}

// Unindexed parts, as a reloaded .glb without normals produces, still pin the border they share.
func TestUnsubdivSharedBordersUnindexedParts(t *testing.T) {
	grid := makePlanarTestGrid(4, 4, 0, 0, 1, 1)
	half := func(right bool) render3d.Mesh {
		var m render3d.Mesh
		for i := 0; i+2 < len(grid.Indices); i += 3 {
			var cx float32
			for k := range 3 {
				cx += grid.Positions[grid.Indices[i+k]].X
			}
			if (cx/3 > 0.5) == right {
				for k := range 3 {
					m.Positions = append(m.Positions, grid.Positions[grid.Indices[i+k]])
				}
			}
		}
		return m
	}
	pinned := unsubdivSharedBorders([]scenemodel.Part{{Mesh: half(false)}, {Mesh: half(true)}})
	var border []float32
	for _, p := range half(false).Positions {
		if p.X == 0.5 && pinned[authormeshdecimate.PdecQuantizePos(p)] && !slices.Contains(border, p.Z) {
			border = append(border, p.Z)
		}
	}
	slices.Sort(border)
	if !slices.Equal(border, []float32{0, 0.25, 0.5, 0.75, 1}) {
		t.Fatalf("pinned border %v, want all five shared positions", border)
	}
}
