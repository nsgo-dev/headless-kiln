package authorsolidify

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// weightCube is a unit cube centred on the origin with split faces, as glTF exports carry it.
func weightCube() render3d.Mesh {
	c := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5},
	}
	faces := []struct {
		v [4]int
		n math3d.Vec3
	}{
		{[4]int{0, 3, 2, 1}, math3d.Vec3{Z: -1}},
		{[4]int{4, 5, 6, 7}, math3d.Vec3{Z: 1}},
		{[4]int{0, 1, 5, 4}, math3d.Vec3{Y: -1}},
		{[4]int{3, 7, 6, 2}, math3d.Vec3{Y: 1}},
		{[4]int{0, 4, 7, 3}, math3d.Vec3{X: -1}},
		{[4]int{1, 2, 6, 5}, math3d.Vec3{X: 1}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		off := uint32(len(m.Positions))
		for _, ci := range f.v {
			m.Positions = append(m.Positions, c[ci])
			m.Normals = append(m.Normals, f.n)
		}
		m.Indices = append(m.Indices, off, off+1, off+2, off, off+2, off+3)
	}
	return m
}

// topFrontEdge is the cube's edge at y = z = 0.5.
func topFrontEdge(w float64) edgemarks.Edge {
	return edgemarks.Edge{A: [3]float64{-0.5, 0.5, 0.5}, B: [3]float64{0.5, 0.5, 0.5}, Mark: edgemarks.Mark{BevelWeight: w}}
}

func bevelWeighted(t *testing.T, marks []edgemarks.Edge) (render3d.Mesh, BevelReport) {
	t.Helper()
	m, rep, err := BevelMesh(weightCube(), BevelOptions{Width: 0.1, Segments: 1, AngleDeg: DefaultBevelAngleDeg, Weights: true, Marks: marks})
	if err != nil {
		t.Fatal(err)
	}
	return m, rep
}

func TestBevelWeightsTouchOnlyWeightedEdges(t *testing.T) {
	m, rep := bevelWeighted(t, []edgemarks.Edge{topFrontEdge(1), {A: [3]float64{-0.5, -0.5, -0.5}, B: [3]float64{0.5, -0.5, -0.5}, Mark: edgemarks.Mark{Crease: 1}}})
	if rep.BeveledEdges != 1 || rep.MarkedEdges != 2 {
		t.Fatalf("beveled %d edges with %d marked, want 1 and 2", rep.BeveledEdges, rep.MarkedEdges)
	}
	// Every vertex below or behind the cube's centre, away from the weighted edge, is still a cube corner.
	for _, p := range m.Positions {
		if p.Y >= 0 && p.Z >= 0 {
			continue
		}
		for _, c := range []float32{p.X, p.Y, p.Z} {
			if c != 0.5 && c != -0.5 {
				t.Fatalf("vertex %v away from the weighted edge moved", p)
			}
		}
	}
	// The chamfer cuts 0.1 into both faces along the weighted edge, and nowhere else.
	if !hasPos(m, math3d.Vec3{X: -0.5, Y: 0.5, Z: 0.4}) || !hasPos(m, math3d.Vec3{X: 0.5, Y: 0.4, Z: 0.5}) {
		t.Fatal("chamfer does not reach 0.1 into the faces of the weighted edge")
	}
	if !hasPos(m, math3d.Vec3{X: 0.5, Y: -0.5, Z: -0.5}) || !hasPos(m, math3d.Vec3{X: 0.5, Y: 0.5, Z: -0.5}) {
		t.Fatal("corners away from the weighted edge were cut")
	}
}

func TestBevelWeightsScaleWidth(t *testing.T) {
	m, rep := bevelWeighted(t, []edgemarks.Edge{topFrontEdge(0.5)})
	if rep.BeveledEdges != 1 {
		t.Fatalf("beveled %d edges, want 1", rep.BeveledEdges)
	}
	if !hasPos(m, math3d.Vec3{X: -0.5, Y: 0.5, Z: 0.45}) || !hasPos(m, math3d.Vec3{X: -0.5, Y: 0.45, Z: 0.5}) {
		t.Fatal("a weight of 0.5 does not bevel half the width")
	}
}

func TestBevelWeightsWithoutWeightsBevelNothing(t *testing.T) {
	m, rep := bevelWeighted(t, []edgemarks.Edge{{A: [3]float64{-0.5, 0.5, 0.5}, B: [3]float64{0.5, 0.5, 0.5}, Mark: edgemarks.Mark{Sharp: true}}})
	if rep.BeveledEdges != 0 || len(m.Indices) != len(weightCube().Indices) {
		t.Fatalf("beveled %d edges into %d triangles with no bevel weight, want none", rep.BeveledEdges, len(m.Indices)/3)
	}
}

func TestBevelWeightsDeterministic(t *testing.T) {
	marks := []edgemarks.Edge{topFrontEdge(1), {A: [3]float64{0.5, -0.5, 0.5}, B: [3]float64{0.5, 0.5, 0.5}, Mark: edgemarks.Mark{BevelWeight: 0.3}}}
	a, _ := bevelWeighted(t, marks)
	b, _ := bevelWeighted(t, marks)
	if !slices.Equal(a.Positions, b.Positions) || !slices.Equal(a.Indices, b.Indices) || !slices.Equal(a.Normals, b.Normals) {
		t.Fatal("weighted bevel differs between runs")
	}
}

func TestBevelWeightsNeedEdges(t *testing.T) {
	_, _, err := BevelMesh(weightCube(), BevelOptions{Width: 0.1, Weights: true, Affect: BevelAffectVertices})
	if err == nil {
		t.Fatal("weights with affect vertices was accepted")
	}
}

func hasPos(m render3d.Mesh, want math3d.Vec3) bool {
	for _, p := range m.Positions {
		if math.Abs(float64(p.X-want.X)) < 1e-5 && math.Abs(float64(p.Y-want.Y)) < 1e-5 && math.Abs(float64(p.Z-want.Z)) < 1e-5 {
			return true
		}
	}
	return false
}

func TestBevelWeightsStayClosed(t *testing.T) {
	edge := func(a, b [3]float64, w float64) edgemarks.Edge {
		return edgemarks.Edge{A: a, B: b, Mark: edgemarks.Mark{BevelWeight: w}}
	}
	ring := func(front float64) []edgemarks.Edge {
		return []edgemarks.Edge{
			edge([3]float64{-0.5, 0.5, 0.5}, [3]float64{0.5, 0.5, 0.5}, front),
			edge([3]float64{-0.5, 0.5, -0.5}, [3]float64{0.5, 0.5, -0.5}, 1),
			edge([3]float64{-0.5, 0.5, -0.5}, [3]float64{-0.5, 0.5, 0.5}, 1),
			edge([3]float64{0.5, 0.5, -0.5}, [3]float64{0.5, 0.5, 0.5}, 1),
		}
	}
	corner := []edgemarks.Edge{
		edge([3]float64{-0.5, 0.5, 0.5}, [3]float64{0.5, 0.5, 0.5}, 1),
		edge([3]float64{0.5, -0.5, 0.5}, [3]float64{0.5, 0.5, 0.5}, 0.3),
		edge([3]float64{0.5, 0.5, -0.5}, [3]float64{0.5, 0.5, 0.5}, 0.6),
	}
	// A hexagonal prism's top rim edge from corner 0 to 1 and its side edge at corner 1, so faces meet at 120 and 90 degrees with unequal widths.
	r0, r1 := prismCorner(0), prismCorner(1)
	prismMarks := []edgemarks.Edge{
		edge([3]float64{r0[0], 0.5, r0[1]}, [3]float64{r1[0], 0.5, r1[1]}, 1),
		edge([3]float64{r1[0], -0.5, r1[1]}, [3]float64{r1[0], 0.5, r1[1]}, 0.4),
	}
	// Half of the grid cube's top front edge, so the weighted run ends at a vertex where an unweighted edge continues it in line.
	half := []edgemarks.Edge{edge([3]float64{-0.5, 0.5, 0.5}, [3]float64{0, 0.5, 0.5}, 1)}
	for _, tc := range []struct {
		name  string
		mesh  func() render3d.Mesh
		marks []edgemarks.Edge
	}{
		{"single edge", weightCube, []edgemarks.Edge{topFrontEdge(1)}},
		{"edge and side", weightCube, []edgemarks.Edge{topFrontEdge(1), edge([3]float64{0.5, -0.5, 0.5}, [3]float64{0.5, 0.5, 0.5}, 0.3)}},
		{"even ring", weightCube, ring(1)},
		{"mixed ring", weightCube, ring(0.5)},
		{"mixed corner", weightCube, corner},
		{"prism rim and side", weightPrism, prismMarks},
		{"grid half edge", weightGridCube, half},
		{"grid half edge at half weight", weightGridCube, []edgemarks.Edge{edge([3]float64{-0.5, 0.5, 0.5}, [3]float64{0, 0.5, 0.5}, 0.5)}},
		{"grid full edge", weightGridCube, []edgemarks.Edge{topFrontEdge(1)}},
	} {
		for _, segs := range []int{1, 2, 3} {
			m, _, err := BevelMesh(tc.mesh(), BevelOptions{Width: 0.1, Segments: segs, AngleDeg: DefaultBevelAngleDeg, Weights: true, Marks: tc.marks})
			if err != nil {
				t.Fatal(err)
			}
			if open := openHalfEdges(m); open != 0 {
				t.Errorf("%s with %d segments: %d open half-edges, want a closed mesh", tc.name, segs, open)
			}
		}
	}
}

// weightGridCube is weightCube with every face split into 2x2 quads, so each edge of the cube has a vertex at its middle.
func weightGridCube() render3d.Mesh {
	src := weightCube()
	var m render3d.Mesh
	for f := 0; f+3 < len(src.Positions); f += 4 {
		c0, c1, c3 := src.Positions[f], src.Positions[f+1], src.Positions[f+3]
		at := func(s, t int) math3d.Vec3 {
			u, v := float32(s)/2, float32(t)/2
			return math3d.Vec3{
				X: c0.X + (c1.X-c0.X)*u + (c3.X-c0.X)*v,
				Y: c0.Y + (c1.Y-c0.Y)*u + (c3.Y-c0.Y)*v,
				Z: c0.Z + (c1.Z-c0.Z)*u + (c3.Z-c0.Z)*v,
			}
		}
		for t := range 2 {
			for s := range 2 {
				off := uint32(len(m.Positions))
				m.Positions = append(m.Positions, at(s, t), at(s+1, t), at(s+1, t+1), at(s, t+1))
				m.Normals = append(m.Normals, src.Normals[f], src.Normals[f], src.Normals[f], src.Normals[f])
				m.Indices = append(m.Indices, off, off+1, off+2, off, off+2, off+3)
			}
		}
	}
	return m
}

// prismCorner is corner i of weightPrism's hexagon in the XZ plane.
func prismCorner(i int) [2]float64 {
	a := float64(i) * math.Pi / 3
	return [2]float64{0.5 * math.Cos(a), 0.5 * math.Sin(a)}
}

// weightPrism is a hexagonal prism of height 1 centred on the origin with split faces and fan-triangulated caps.
func weightPrism() render3d.Mesh {
	var m render3d.Mesh
	tri := func(a, b, c math3d.Vec3) {
		off := uint32(len(m.Positions))
		m.Positions = append(m.Positions, a, b, c)
		m.Indices = append(m.Indices, off, off+1, off+2)
	}
	at := func(i int, y float32) math3d.Vec3 {
		c := prismCorner(i % 6)
		return math3d.Vec3{X: float32(c[0]), Y: y, Z: float32(c[1])}
	}
	for i := range 6 {
		tri(at(i, -0.5), at(i+1, 0.5), at(i+1, -0.5))
		tri(at(i, -0.5), at(i, 0.5), at(i+1, 0.5))
	}
	for i := 1; i < 5; i++ {
		tri(at(0, 0.5), at(i+1, 0.5), at(i, 0.5))
		tri(at(0, -0.5), at(i, -0.5), at(i+1, -0.5))
	}
	return m
}

// openHalfEdges counts the directed edges of m, its positions welded at 1e-4, that no opposite edge matches.
func openHalfEdges(m render3d.Mesh) int {
	ids := map[[3]int64]int{}
	weld := make([]int, len(m.Positions))
	for i, p := range m.Positions {
		k := [3]int64{int64(math.Round(float64(p.X) * 1e4)), int64(math.Round(float64(p.Y) * 1e4)), int64(math.Round(float64(p.Z) * 1e4))}
		id, ok := ids[k]
		if !ok {
			id = len(ids)
			ids[k] = id
		}
		weld[i] = id
	}
	half := map[[2]int]int{}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		for k := range 3 {
			a, b := weld[m.Indices[t+k]], weld[m.Indices[t+(k+1)%3]]
			if a != b {
				half[[2]int{a, b}]++
			}
		}
	}
	open := 0
	for e, n := range half {
		if d := n - half[[2]int{e[1], e[0]}]; d > 0 {
			open += d
		}
	}
	return open
}

func TestBevelWeightsEndAtRunEnd(t *testing.T) {
	half := []edgemarks.Edge{{A: [3]float64{-0.5, 0.5, 0.5}, B: [3]float64{0, 0.5, 0.5}, Mark: edgemarks.Mark{BevelWeight: 1}}}
	m, rep, err := BevelMesh(weightGridCube(), BevelOptions{Width: 0.1, Segments: 1, AngleDeg: DefaultBevelAngleDeg, Weights: true, Marks: half})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledEdges != 1 {
		t.Fatalf("beveled %d edges, want the weighted half", rep.BeveledEdges)
	}
	// The chamfer is full width at the weighted end, and the edge goes on unbevelled from the middle to the corner.
	for _, p := range []math3d.Vec3{{X: -0.5, Y: 0.5, Z: 0.4}, {X: -0.5, Y: 0.4, Z: 0.5}, {X: 0, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}} {
		if !hasPos(m, p) {
			t.Fatalf("no vertex at %v", p)
		}
	}
	for _, p := range m.Positions {
		if p.X > 1e-5 && p.Y > 0 && p.Y < 0.5-1e-5 && p.Z > 0 && p.Z < 0.5-1e-5 {
			t.Fatalf("chamfer vertex %v past the end of the weighted run", p)
		}
	}
}

func TestBevelByAngleReportsNoWeightedEdges(t *testing.T) {
	_, rep, err := BevelMesh(weightCube(), BevelOptions{Width: 0.1, Segments: 1, AngleDeg: DefaultBevelAngleDeg})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledEdges != 12 || rep.UnbeveledWeightedEdges != 0 {
		t.Fatalf("angle bevel beveled %d edges and reported %d unbevelled weighted ones, want 12 and 0", rep.BeveledEdges, rep.UnbeveledWeightedEdges)
	}
}

func TestBevelWeightsReportFlatEdges(t *testing.T) {
	diagonal := edgemarks.Edge{A: [3]float64{-0.5, 0.5, -0.5}, B: [3]float64{0.5, 0.5, 0.5}, Mark: edgemarks.Mark{BevelWeight: 1}}
	_, rep := bevelWeighted(t, []edgemarks.Edge{topFrontEdge(1), diagonal})
	if rep.BeveledEdges != 1 || rep.UnbeveledWeightedEdges != 1 {
		t.Fatalf("beveled %d edges and left %d weighted ones, want 1 and the flat diagonal", rep.BeveledEdges, rep.UnbeveledWeightedEdges)
	}
}
