package authornormal

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func vertexBevelOpts(width float64, segs int) authorsolidify.BevelOptions {
	return authorsolidify.BevelOptions{Width: width, Segments: segs, AngleDeg: 30, ClampOverlap: true, WeightedNormals: true, Affect: authorsolidify.BevelAffectVertices}
}

func uniquePositions(m render3d.Mesh) int {
	n := 0
	for _, id := range authormeshchair.BuildPositionIDs(m.Positions) {
		n = max(n, int(id)+1)
	}
	return n
}

func meshArea(m render3d.Mesh) float64 {
	var a float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a += authormeshchair.TriArea64(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
	}
	return a
}

func TestParseBevelAffect(t *testing.T) {
	for in, want := range map[string]authorsolidify.BevelAffect{"": authorsolidify.BevelAffectEdges, "edges": authorsolidify.BevelAffectEdges, " Vertices ": authorsolidify.BevelAffectVertices} {
		if got, err := authorsolidify.ParseBevelAffect(in); err != nil || got != want {
			t.Fatalf("ParseBevelAffect(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := authorsolidify.ParseBevelAffect("faces"); err == nil {
		t.Fatal("ParseBevelAffect(faces) succeeded")
	}
	if _, _, err := authorsolidify.BevelMesh(makeSharpTestCube(1), authorsolidify.BevelOptions{Width: 0.1, Affect: "faces"}); err == nil {
		t.Fatal("BevelMesh accepted an unknown affect")
	}
}

func TestVertexBevelCubeChamfer(t *testing.T) {
	const w = 0.1
	out, rep, err := authorsolidify.BevelMesh(makeSharpTestCube(1), vertexBevelOpts(w, 1))
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledVertices != 8 || rep.BeveledEdges != 0 || rep.BeveledCorners != 0 || rep.ClampedWidth != 0 {
		t.Fatalf("report = %+v, want 8 beveled vertices only", rep)
	}
	// Six octagons (6 triangles each) and eight corner triangles.
	if rep.After.Triangles != 44 {
		t.Fatalf("triangles = %d, want 44", rep.After.Triangles)
	}
	if n := uniquePositions(out); n != 24 {
		t.Fatalf("unique positions = %d, want 24 (three cuts per corner)", n)
	}
	if b, nm := meshPosManifoldStats(out); b != 0 || nm != 0 {
		t.Fatalf("not watertight: boundary=%d nonManifold=%d", b, nm)
	}
	want := 1 - 8*w*w*w/6
	if vol := bevelSignedVolume(out); math.Abs(vol-want) > 1e-5 {
		t.Fatalf("volume = %v, want %v", vol, want)
	}
	// Every vertex is a cut point: on a cube edge, exactly w from its nearest corner.
	for i, p := range out.Positions {
		c := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		atEdge, off := 0, 0.0
		for k := range 3 {
			if math.Abs(math.Abs(c[k])-0.5) < 1e-6 {
				atEdge++
			} else {
				off = 0.5 - math.Abs(c[k])
			}
		}
		if atEdge != 2 || math.Abs(off-w) > 1e-6 {
			t.Fatalf("vertex %d at %v is not a cut %v along a cube edge", i, c, w)
		}
	}
}

func TestVertexBevelClampMakesCuboctahedron(t *testing.T) {
	out, rep, err := authorsolidify.BevelMesh(makeSharpTestCube(1), vertexBevelOpts(5, 1))
	if err != nil {
		t.Fatal(err)
	}
	if rep.ClampedWidth != 0.5 {
		t.Fatalf("clamped width = %v, want 0.5", rep.ClampedWidth)
	}
	if n := uniquePositions(out); n != 12 {
		t.Fatalf("unique positions = %d, want the 12 cube edge midpoints", n)
	}
	if b, nm := meshPosManifoldStats(out); b != 0 || nm != 0 {
		t.Fatalf("not watertight: boundary=%d nonManifold=%d", b, nm)
	}
	if vol := bevelSignedVolume(out); math.Abs(vol-5.0/6) > 1e-5 {
		t.Fatalf("volume = %v, want 5/6", vol)
	}
}

func TestVertexBevelCubeRounded(t *testing.T) {
	const w = 0.1
	chamfer, _, err := authorsolidify.BevelMesh(makeSharpTestCube(1), vertexBevelOpts(w, 1))
	if err != nil {
		t.Fatal(err)
	}
	out, rep, err := authorsolidify.BevelMesh(makeSharpTestCube(1), vertexBevelOpts(w, 3))
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledVertices != 8 {
		t.Fatalf("beveled vertices = %d, want 8", rep.BeveledVertices)
	}
	if b, nm := meshPosManifoldStats(out); b != 0 || nm != 0 {
		t.Fatalf("not watertight: boundary=%d nonManifold=%d", b, nm)
	}
	if vol := bevelSignedVolume(out); vol <= bevelSignedVolume(chamfer) || vol >= 1 {
		t.Fatalf("rounded volume %v not between chamfer %v and 1", vol, bevelSignedVolume(chamfer))
	}
	// On the +Z face, the corner arc at (0.5, 0.5) is a circle of radius w around (0.4, 0.4).
	arc := 0
	for _, p := range out.Positions {
		if math.Abs(float64(p.Z)-0.5) > 1e-6 || float64(p.X) <= 0.4+1e-6 || float64(p.Y) <= 0.4+1e-6 {
			continue
		}
		arc++
		if d := math.Hypot(float64(p.X)-0.4, float64(p.Y)-0.4); math.Abs(d-w) > 1e-6 {
			t.Fatalf("arc point %v is %v from the arc centre, want %v", p, d, w)
		}
	}
	if arc == 0 {
		t.Fatal("no arc points on the +Z face corner")
	}
}

func TestVertexBevelFlatPanel(t *testing.T) {
	const w = 0.2
	panel := makeFlatTestQuad(2, 1)
	checkUV := func(t *testing.T, m render3d.Mesh) {
		t.Helper()
		for i, p := range m.Positions {
			u, v := (float64(p.X)+1)/2, float64(p.Z)+0.5
			if math.Abs(float64(m.UVs[i].X)-u) > 1e-6 || math.Abs(float64(m.UVs[i].Y)-v) > 1e-6 {
				t.Fatalf("vertex %d at %v has UV %v, want (%v, %v)", i, p, m.UVs[i], u, v)
			}
			if p.Y != 0 {
				t.Fatalf("vertex %d left the panel plane: %v", i, p)
			}
		}
	}

	out, rep, err := authorsolidify.BevelMesh(panel, vertexBevelOpts(w, 1))
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledVertices != 4 || rep.After.Triangles != 6 || uniquePositions(out) != 8 {
		t.Fatalf("octagon: report %+v, %d positions", rep, uniquePositions(out))
	}
	if b, nm := meshPosManifoldStats(out); b != 8 || nm != 0 {
		t.Fatalf("octagon outline: boundary=%d nonManifold=%d, want 8 and 0", b, nm)
	}
	if a := meshArea(out); math.Abs(a-(2-4*w*w/2)) > 1e-6 {
		t.Fatalf("octagon area = %v, want %v", a, 2-4*w*w/2)
	}
	checkUV(t, out)

	round, rep, err := authorsolidify.BevelMesh(panel, vertexBevelOpts(w, 4))
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledVertices != 4 || uniquePositions(round) != 20 {
		t.Fatalf("rounded: report %+v, %d positions, want 4 corners of 5 arc points", rep, uniquePositions(round))
	}
	if b, nm := meshPosManifoldStats(round); b != 20 || nm != 0 {
		t.Fatalf("rounded outline: boundary=%d nonManifold=%d, want 20 and 0", b, nm)
	}
	exact := 2 - (4-math.Pi)*w*w
	if a := meshArea(round); a <= 2-2*w*w || a >= exact {
		t.Fatalf("rounded area = %v, want between the octagon and the exact rounded rectangle %v", a, exact)
	}
	// Arc points sit on circles of radius w centred w in from each corner.
	for _, p := range round.Positions {
		x, z := math.Abs(float64(p.X)), math.Abs(float64(p.Z))
		if x > 1-w+1e-6 && z > 0.5-w+1e-6 {
			if d := math.Hypot(x-(1-w), z-(0.5-w)); math.Abs(d-w) > 1e-6 {
				t.Fatalf("arc point %v is %v from its centre, want %v", p, d, w)
			}
		}
	}
	checkUV(t, round)
}

func TestVertexBevelKeepsStraightBoundaryVertices(t *testing.T) {
	// Two coplanar quads side by side: the shared edge's endpoints are straight boundary vertices.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Z: -0.5}, {X: -1, Z: 0.5}, {X: 0, Z: 0.5}, {X: 0, Z: -0.5}, {X: 1, Z: 0.5}, {X: 1, Z: -0.5},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3, 3, 2, 4, 3, 4, 5},
	}
	out, rep, err := authorsolidify.BevelMesh(m, vertexBevelOpts(0.1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledVertices != 4 {
		t.Fatalf("beveled vertices = %d, want the 4 outer corners", rep.BeveledVertices)
	}
	for _, mid := range []math3d.Vec3{{Z: 0.5}, {Z: -0.5}} {
		found := false
		for _, p := range out.Positions {
			found = found || p == mid
		}
		if !found {
			t.Fatalf("straight boundary vertex %v was moved", mid)
		}
	}
}

func TestVertexBevelOpenBox(t *testing.T) {
	cube := makeSharpTestCube(1)
	cube.Indices = append(cube.Indices[:6:6], cube.Indices[12:]...) // drop the +Z face
	out, rep, err := authorsolidify.BevelMesh(cube, vertexBevelOpts(0.1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledVertices != 8 {
		t.Fatalf("beveled vertices = %d, want 8", rep.BeveledVertices)
	}
	// The rim stays a single open loop, now with a chord across each of its four corners.
	if b, nm := meshPosManifoldStats(out); b != 8 || nm != 0 {
		t.Fatalf("open box: boundary=%d nonManifold=%d, want 8 and 0", b, nm)
	}
}

func TestVertexBevelDeterminism(t *testing.T) {
	for _, segs := range []int{1, 3} {
		a, repA, err := authorsolidify.BevelMesh(makeSharpTestCube(1), vertexBevelOpts(0.15, segs))
		if err != nil {
			t.Fatal(err)
		}
		b, repB, _ := authorsolidify.BevelMesh(makeSharpTestCube(1), vertexBevelOpts(0.15, segs))
		if repA != repB || len(a.Positions) != len(b.Positions) || len(a.Indices) != len(b.Indices) {
			t.Fatalf("segments %d: runs differ: %+v vs %+v", segs, repA, repB)
		}
		for i := range a.Positions {
			if a.Positions[i] != b.Positions[i] || a.Normals[i] != b.Normals[i] || a.UVs[i] != b.UVs[i] {
				t.Fatalf("segments %d: vertex %d differs", segs, i)
			}
		}
		for i := range a.Indices {
			if a.Indices[i] != b.Indices[i] {
				t.Fatalf("segments %d: index %d differs", segs, i)
			}
		}
	}
}
