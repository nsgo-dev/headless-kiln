package authormeshchair

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// qrmTestIcosphere returns a unit icosphere subdivided sub times, with shared vertices.
func qrmTestIcosphere(sub int) render3d.Mesh {
	t := (1 + math.Sqrt(5)) / 2
	vs := [][3]float64{{-1, t, 0}, {1, t, 0}, {-1, -t, 0}, {1, -t, 0}, {0, -1, t}, {0, 1, t}, {0, -1, -t}, {0, 1, -t}, {t, 0, -1}, {t, 0, 1}, {-t, 0, -1}, {-t, 0, 1}}
	fs := [][3]int{{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11}, {1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8}, {3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9}, {4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1}}
	for i := range vs {
		vs[i] = qrmNormalizeOr(vs[i], vs[i])
	}
	for range sub {
		mid := map[[2]int]int{}
		m := func(a, b int) int {
			k := qrmKey(a, b)
			if i, ok := mid[k]; ok {
				return i
			}
			vs = append(vs, qrmNormalizeOr(qrmAdd(vs[a], vs[b]), vs[a]))
			mid[k] = len(vs) - 1
			return len(vs) - 1
		}
		var next [][3]int
		for _, f := range fs {
			ab, bc, ca := m(f[0], f[1]), m(f[1], f[2]), m(f[2], f[0])
			next = append(next, [3]int{f[0], ab, ca}, [3]int{f[1], bc, ab}, [3]int{f[2], ca, bc}, [3]int{ab, bc, ca})
		}
		fs = next
	}
	var mesh render3d.Mesh
	for _, v := range vs {
		mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
	}
	for _, f := range fs {
		mesh.Indices = append(mesh.Indices, uint32(f[0]), uint32(f[1]), uint32(f[2]))
	}
	return mesh
}

// qrmTestCube returns a unit cube centred on the origin with split vertices per face, as glTF exporters write it.
func qrmTestCube() render3d.Mesh {
	c := []math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}}
	faces := [][4]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {3, 7, 6, 2}, {0, 4, 7, 3}, {1, 2, 6, 5}}
	var m render3d.Mesh
	for _, f := range faces {
		off := uint32(len(m.Positions))
		for _, ci := range f {
			m.Positions = append(m.Positions, c[ci])
		}
		m.Indices = append(m.Indices, off, off+1, off+2, off, off+2, off+3)
	}
	return m
}

// qrmTestTopology welds m by position and returns its boundary and non-manifold edge counts and whether every edge pairs opposite directions.
func qrmTestTopology(t *testing.T, m render3d.Mesh) (boundary, nonManifold int, oriented bool) {
	t.Helper()
	ids := BuildPositionIDs(m.Positions)
	dir := map[[2]uint32]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		for k := range 3 {
			a, b := ids[m.Indices[i+k]], ids[m.Indices[i+(k+1)%3]]
			if a == b {
				t.Fatalf("degenerate triangle %d", i/3)
			}
			dir[[2]uint32{a, b}]++
		}
	}
	oriented = true
	for e, c := range dir {
		r := dir[[2]uint32{e[1], e[0]}]
		if c > 1 {
			oriented = false
		}
		switch {
		case r == 0:
			boundary++
		case c+r > 2:
			nonManifold++
		}
	}
	return boundary, nonManifold / 2, oriented
}

func TestQuadRemeshSphereMostlyQuadsClosedNearTarget(t *testing.T) {
	opts := DefaultQuadRemeshOptions()
	opts.Faces = 500
	out, rep, err := QuadRemeshMesh(qrmTestIcosphere(3), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("report %+v", rep)
	if rep.Faces < 350 || rep.Faces > 650 {
		t.Errorf("faces %d, want within 30%% of 500", rep.Faces)
	}
	if rep.QuadRatio <= 0.9 {
		t.Errorf("quad ratio %.3f, want > 0.9", rep.QuadRatio)
	}
	quads := 0
	for _, n := range out.Faces {
		if n == 4 {
			quads++
		}
	}
	if quads != rep.Quads || len(out.Faces) != rep.Faces || len(out.Indices) != 3*(2*rep.Quads+rep.Triangles) {
		t.Fatalf("quads %d report %d indices %d", quads, rep.Quads, len(out.Indices))
	}
	if b, nm, ok := qrmTestTopology(t, out); b != 0 || nm != 0 || !ok || rep.BoundaryEdges != 0 {
		t.Errorf("boundary %d non-manifold %d oriented %v report boundary %d, want a closed oriented manifold", b, nm, ok, rep.BoundaryEdges)
	}
	if rep.MaxDistance > 0.25*rep.EdgeLength {
		t.Errorf("max distance %g over a quarter of the edge length %g", rep.MaxDistance, rep.EdgeLength)
	}
	for i, p := range out.Positions {
		if r := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)); math.Abs(r-1) > 0.01 {
			t.Fatalf("vertex %d at radius %g, want on the unit sphere", i, r)
		}
	}
	// Faces face outward like the input.
	for i := 0; i+2 < len(out.Indices); i += 3 {
		a, b, c := out.Positions[out.Indices[i]], out.Positions[out.Indices[i+1]], out.Positions[out.Indices[i+2]]
		n := b.Sub(a).Cross(c.Sub(a))
		if n.Dot(a.Add(b).Add(c)) <= 0 {
			t.Fatalf("triangle %d faces inward", i/3)
		}
	}
	if rep.Valence[4] < rep.Vertices/2 {
		t.Errorf("valence histogram %v, want mostly valence 4", rep.Valence)
	}
}

func TestQuadRemeshCubePreserveSharpKeepsEdges(t *testing.T) {
	opts := DefaultQuadRemeshOptions()
	opts.Faces = 150
	opts.PreserveSharp = true
	out, rep, err := QuadRemeshMesh(qrmTestCube(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("report %+v", rep)
	if rep.SharpEdges != 12 {
		t.Errorf("sharp edges %d, want 12", rep.SharpEdges)
	}
	if b, nm, ok := qrmTestTopology(t, out); b != 0 || nm != 0 || !ok {
		t.Errorf("boundary %d non-manifold %d oriented %v, want a closed oriented manifold", b, nm, ok)
	}
	if rep.QuadRatio < 0.9 {
		t.Errorf("quad ratio %.3f, want >= 0.9", rep.QuadRatio)
	}
	const tol = 1e-4
	// Every corner is a vertex.
	for _, c := range [][3]float64{{-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1}, {-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}} {
		found := slices.ContainsFunc(out.Positions, func(p math3d.Vec3) bool {
			return math.Abs(float64(p.X)-c[0]/2) < tol && math.Abs(float64(p.Y)-c[1]/2) < tol && math.Abs(float64(p.Z)-c[2]/2) < tol
		})
		if !found {
			t.Errorf("no vertex at corner %v", c)
		}
	}
	// Every edge carries a chain of vertices no farther apart than twice the edge length.
	for axis := range 3 {
		for _, s := range [][2]float64{{-0.5, -0.5}, {-0.5, 0.5}, {0.5, -0.5}, {0.5, 0.5}} {
			var along []float64
			for _, p := range out.Positions {
				c := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
				u, v := c[(axis+1)%3], c[(axis+2)%3]
				if math.Abs(u-s[0]) < tol && math.Abs(v-s[1]) < tol {
					along = append(along, c[axis])
				}
			}
			slices.Sort(along)
			if len(along) < 3 || along[0] > -0.5+tol || along[len(along)-1] < 0.5-tol {
				t.Errorf("edge axis %d at %v has vertices %v, want a chain from corner to corner", axis, s, along)
				continue
			}
			for i := 1; i < len(along); i++ {
				if along[i]-along[i-1] > 2*rep.EdgeLength {
					t.Errorf("edge axis %d at %v has a gap %g in %v", axis, s, along[i]-along[i-1], along)
				}
			}
		}
	}
	// Nothing leaves the cube's surface.
	for i, p := range out.Positions {
		m := max(math.Abs(float64(p.X)), math.Abs(float64(p.Y)), math.Abs(float64(p.Z)))
		if math.Abs(m-0.5) > 1e-4 {
			t.Fatalf("vertex %d %v is off the cube surface", i, p)
		}
	}
	if rep.MaxDistanceToInput > 1e-4 {
		t.Errorf("max distance to input %g", rep.MaxDistanceToInput)
	}
}

func TestQuadRemeshDeterministicPerSeed(t *testing.T) {
	opts := DefaultQuadRemeshOptions()
	opts.Faces = 120
	opts.Seed = 7
	a, ra, err := QuadRemeshMesh(qrmTestIcosphere(2), opts)
	if err != nil {
		t.Fatal(err)
	}
	b, rb, err := QuadRemeshMesh(qrmTestIcosphere(2), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Positions, b.Positions) || !slices.Equal(a.Indices, b.Indices) || ra.Faces != rb.Faces {
		t.Fatal("same seed gave different meshes")
	}
}

func TestQuadRemeshOpenPlaneKeepsBoundary(t *testing.T) {
	// A 1x1 plane in XZ, 8x8 cells, facing +Y.
	var m render3d.Mesh
	const n = 8
	for j := 0; j <= n; j++ {
		for i := 0; i <= n; i++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(i)/n - 0.5, Z: float32(j)/n - 0.5})
		}
	}
	for j := range n {
		for i := range n {
			a := uint32(j*(n+1) + i)
			b, c, d := a+1, a+n+2, a+n+1
			m.Indices = append(m.Indices, a, d, c, a, c, b)
		}
	}
	opts := DefaultQuadRemeshOptions()
	opts.Faces = 36
	out, rep, err := QuadRemeshMesh(m, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("report %+v", rep)
	if rep.QuadRatio < 0.9 || rep.BoundaryEdges == 0 || rep.MaxDistance > 0.5*rep.EdgeLength {
		t.Errorf("report %+v, want an open mostly-quad plane", rep)
	}
	for i, p := range out.Positions {
		if math.Abs(float64(p.Y)) > 1e-6 || math.Abs(float64(p.X)) > 0.5+1e-6 || math.Abs(float64(p.Z)) > 0.5+1e-6 {
			t.Fatalf("vertex %d %v left the plane", i, p)
		}
	}
	if _, nm, ok := qrmTestTopology(t, out); nm != 0 || !ok {
		t.Errorf("non-manifold %d oriented %v", nm, ok)
	}
}

func TestQuadRemeshOptionErrors(t *testing.T) {
	cube := qrmTestCube()
	for _, o := range []QuadRemeshOptions{
		{Faces: 2},
		{Faces: MaxQuadRemeshFaces + 1},
		{EdgeLength: -1},
		{EdgeLength: math.NaN()},
		{EdgeLength: 1e-5},
		{Faces: 100, Smooth: -1},
		{Faces: 100, SharpAngleDeg: 180},
	} {
		if _, _, err := QuadRemeshMesh(cube, o); err == nil {
			t.Errorf("options %+v: want an error", o)
		}
	}
}
