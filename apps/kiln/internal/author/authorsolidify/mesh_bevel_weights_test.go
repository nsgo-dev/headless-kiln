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
