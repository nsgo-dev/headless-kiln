package authormeshdecimate

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// markCube is a welded unit cube centred on the origin.
func markCube() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5},
	}
	idx := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{Positions: pos, Indices: idx}
}

// markCubeEdges marks the cube's 12 edges with m.
func markCubeEdges(m edgemarks.Mark) []edgemarks.Edge {
	var out []edgemarks.Edge
	for _, a := range markCube().Positions {
		for _, b := range markCube().Positions {
			pa := [3]float64{float64(a.X), float64(a.Y), float64(a.Z)}
			pb := [3]float64{float64(b.X), float64(b.Y), float64(b.Z)}
			diff := 0
			for k := range 3 {
				if pa[k] != pb[k] {
					diff++
				}
			}
			if diff == 1 {
				out = append(out, edgemarks.Edge{A: pa, B: pb, Mark: m})
			}
		}
	}
	return edgemarks.Canonical(out)
}

func subdivMarked(t *testing.T, scheme SubdivScheme, levels int, marks []edgemarks.Edge) (render3d.Mesh, SubdivReport, []edgemarks.Edge) {
	t.Helper()
	// On the limit surface a semi-sharp crease has run out at every level; before it, Catmull-Clark's first levels are still fully sharp.
	opts := SubdivOptions{Scheme: scheme, Levels: levels, CreaseAngleDeg: 180, Marks: marks, Limit: scheme == SubdivCatmull}
	if err := opts.Normalize(); err != nil {
		t.Fatal(err)
	}
	sm := authorseamrepair.NewSeamMesh(markCube(), nil, nil)
	rep, out, err := subdivSeamMesh(&sm, opts, edgeMarkCoord(math3d.Mat4Identity()), nil)
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := sm.ToMesh()
	return m, rep, out
}

func maxRadius(m render3d.Mesh) float64 {
	r := 0.0
	for _, p := range m.Positions {
		r = max(r, math.Sqrt(float64(p.X*p.X+p.Y*p.Y+p.Z*p.Z)))
	}
	return r
}

func TestSubdivFullCreaseKeepsCube(t *testing.T) {
	for _, scheme := range []SubdivScheme{SubdivCatmull, SubdivLoop} {
		m, rep, out := subdivMarked(t, scheme, 3, markCubeEdges(edgemarks.Mark{Crease: 1}))
		if rep.MarkedEdges != 12 || rep.CreaseEdgeCount != 12 {
			t.Fatalf("%s: marked %d creased %d edges, want 12 and 12", scheme, rep.MarkedEdges, rep.CreaseEdgeCount)
		}
		for _, p := range m.Positions {
			if d := max(math.Abs(float64(p.X)), math.Abs(float64(p.Y)), math.Abs(float64(p.Z))); math.Abs(d-0.5) > 1e-6 {
				t.Fatalf("%s: vertex %v left the cube's surface (Chebyshev radius %v)", scheme, p, d)
			}
		}
		if r := maxRadius(m); math.Abs(r-math.Sqrt(3)/2) > 1e-6 {
			t.Fatalf("%s: corners moved: max radius %v", scheme, r)
		}
		// Each of the 12 edges splits in two per level.
		if want := 12 * 8; len(out) != want {
			t.Fatalf("%s: carried %d marks, want %d", scheme, len(out), want)
		}
	}
}

func TestSubdivHalfCreaseLandsBetween(t *testing.T) {
	for _, scheme := range []SubdivScheme{SubdivCatmull, SubdivLoop} {
		for _, levels := range []int{1, 3} {
			smooth, _, _ := subdivMarked(t, scheme, levels, nil)
			half, _, _ := subdivMarked(t, scheme, levels, markCubeEdges(edgemarks.Mark{Crease: 0.5}))
			full, _, _ := subdivMarked(t, scheme, levels, markCubeEdges(edgemarks.Mark{Crease: 1}))
			rs, rh, rf := maxRadius(smooth), maxRadius(half), maxRadius(full)
			if !(rs+1e-3 < rh && rh+1e-3 < rf) {
				t.Fatalf("%s levels %d: corner radius smooth %v, half crease %v, full crease %v; want half strictly between", scheme, levels, rs, rh, rf)
			}
		}
	}
}

func TestSubdivMarksDeterministic(t *testing.T) {
	marks := markCubeEdges(edgemarks.Mark{Crease: 0.5})
	marks[0].Sharp = true
	marks[3].BevelWeight = 0.25
	a, _, ma := subdivMarked(t, SubdivCatmull, 2, marks)
	b, _, mb := subdivMarked(t, SubdivCatmull, 2, marks)
	if !slices.Equal(a.Positions, b.Positions) || !slices.Equal(a.Indices, b.Indices) || !slices.Equal(ma, mb) {
		t.Fatal("subdivision with edge marks differs between runs")
	}
	sharp, weighted := 0, 0
	for _, e := range ma {
		if e.Sharp {
			sharp++
		}
		if e.BevelWeight == 0.25 {
			weighted++
		}
	}
	// Two levels split each marked edge into four.
	if sharp != 4 || weighted != 4 {
		t.Fatalf("carried %d sharp and %d weighted child edges, want 4 and 4", sharp, weighted)
	}
}

func TestSubdivWithoutMarksUnchanged(t *testing.T) {
	// A crease from -crease-angle is a crease of 1, so marking the same edges with crease 1 must give the same surface.
	opts := SubdivOptions{Scheme: SubdivCatmull, Levels: 2, CreaseAngleDeg: 30, Limit: true}
	byAngle, _, err := SubdivMesh(markCube(), opts)
	if err != nil {
		t.Fatal(err)
	}
	byMark, _, _ := subdivMarked(t, SubdivCatmull, 2, markCubeEdges(edgemarks.Mark{Crease: 1}))
	// -crease-angle also splits normals along the creases, so compare the distinct positions.
	if a, b := distinctPositions(byAngle), distinctPositions(byMark); !slices.Equal(a, b) {
		t.Fatalf("crease 1 marks subdivide differently from the same edges creased by angle: %d and %d distinct positions", len(a), len(b))
	}
}

func distinctPositions(m render3d.Mesh) []math3d.Vec3 {
	out := slices.Clone(m.Positions)
	slices.SortFunc(out, func(a, b math3d.Vec3) int {
		return slices.Compare([]float32{a.X, a.Y, a.Z}, []float32{b.X, b.Y, b.Z})
	})
	return slices.Compact(out)
}
