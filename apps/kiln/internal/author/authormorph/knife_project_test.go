package authormorph

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// knpTestGrid is an n x n quad grid over [0,1]^2 at z=0 facing +z, with UV = (x, y).
func knpTestGrid(n int) render3d.Mesh {
	var m render3d.Mesh
	for j := 0; j <= n; j++ {
		for i := 0; i <= n; i++ {
			x, y := float32(i)/float32(n), float32(j)/float32(n)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: x, Y: y})
		}
	}
	at := func(i, j int) uint32 { return uint32(j*(n+1) + i) }
	for j := range n {
		for i := range n {
			m.Indices = append(m.Indices, at(i, j), at(i+1, j), at(i+1, j+1), at(i, j), at(i+1, j+1), at(i, j+1))
		}
	}
	return m
}

// knpTestCube is a unit cube centred on the origin with split, flat-shaded faces.
func knpTestCube() render3d.Mesh {
	var m render3d.Mesh
	faces := [][4][3]float32{
		{{-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}},
		{{1, -1, -1}, {-1, -1, -1}, {-1, 1, -1}, {1, 1, -1}},
		{{1, -1, 1}, {1, -1, -1}, {1, 1, -1}, {1, 1, 1}},
		{{-1, -1, -1}, {-1, -1, 1}, {-1, 1, 1}, {-1, 1, -1}},
		{{-1, 1, 1}, {1, 1, 1}, {1, 1, -1}, {-1, 1, -1}},
		{{-1, -1, -1}, {1, -1, -1}, {1, -1, 1}, {-1, -1, 1}},
	}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		var v [4]math3d.Vec3
		for k, c := range f {
			v[k] = math3d.Vec3{X: c[0] / 2, Y: c[1] / 2, Z: c[2] / 2}
			m.Positions = append(m.Positions, v[k])
		}
		n, _ := authormeshchair.TriNormal64(v[0], v[1], v[2])
		for range 4 {
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func knpTestBuilt(m render3d.Mesh) *scenemodel.Built {
	node := scene3d.NewNode("knife")
	node.LocalBounds = m.Bounds()
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: node, Object: "knife", Parts: []scenemodel.Part{{Mesh: m}}}}}
}

func knpTestArea(m render3d.Mesh) float64 {
	var a float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		_, ar := authormeshchair.TriNormal64(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
		a += ar
	}
	return a
}

// knpTestEdges welds by exact position and returns the length of the boundary (edges used once) and how many edges are used more than twice or twice in the same direction.
func knpTestEdges(t *testing.T, m render3d.Mesh) (boundary float64, bad int) {
	t.Helper()
	type key [2]math3d.Vec3
	dir := map[key]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		for k := range 3 {
			a, b := m.Positions[m.Indices[i+k]], m.Positions[m.Indices[i+(k+1)%3]]
			if a == b {
				t.Fatalf("degenerate edge in triangle %d", i/3)
			}
			dir[key{a, b}]++
		}
	}
	for k, n := range dir {
		back := dir[key{k[1], k[0]}]
		switch {
		case n > 1 || back > 1:
			bad++
		case back == 0:
			boundary += math.Sqrt(authormeshchair.Vec3DistSq64(k[0], k[1]))
		}
	}
	return boundary, bad
}

func knpTestCheckValid(t *testing.T, m render3d.Mesh) {
	t.Helper()
	for i := 0; i+2 < len(m.Indices); i += 3 {
		_, ar := authormeshchair.TriNormal64(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
		// Outline points just outside the snap radius of an edge leave slivers this small, but never degenerate ones.
		if ar <= 1e-13 {
			t.Fatalf("triangle %d has area %g", i/3, ar)
		}
		if ar < 1e-8 {
			continue
		}
		n, _ := authormeshchair.TriNormal64(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
		ref := m.Normals[m.Indices[i]]
		if n[0]*float64(ref.X)+n[1]*float64(ref.Y)+n[2]*float64(ref.Z) < 0.99 {
			t.Fatalf("triangle %d flipped: face normal %v, vertex normal %v", i/3, n, ref)
		}
	}
	used := make([]bool, len(m.Positions))
	for _, i := range m.Indices {
		used[i] = true
	}
	for i, u := range used {
		if !u {
			t.Fatalf("vertex %d is unused", i)
		}
	}
}

func knpTestRun(t *testing.T, m render3d.Mesh, opts KnifeProjectOptions) (render3d.Mesh, KnifeProjectReport) {
	t.Helper()
	b := knpTestBuilt(m)
	rep, err := KnifeProjectBuilt(b, opts)
	if err != nil {
		t.Fatalf("KnifeProjectBuilt: %v", err)
	}
	if rep.Unresolved != 0 {
		t.Fatalf("unresolved faces: %+v", rep)
	}
	out := b.Drawables[0].Parts[0].Mesh
	knpTestCheckValid(t, out)
	return out, rep
}

func knpTestNear(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-5 {
		t.Fatalf("%s = %.7f, want %.7f", what, got, want)
	}
}

func TestKnifeProjectSquareOnGrid(t *testing.T) {
	sq := [][2]float64{{0.13, 0.21}, {0.71, 0.17}, {0.77, 0.64}, {0.19, 0.83}}
	area := math.Abs(knpArea(sq))
	var perim float64
	for i := range sq {
		perim += knpDist2(sq[i], sq[(i+1)%len(sq)])
	}
	grid := knpTestGrid(4)

	all, rep := knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{sq}})
	knpTestNear(t, "area", knpTestArea(all), 1)
	bnd, bad := knpTestEdges(t, all)
	if bad != 0 {
		t.Fatalf("%d non-manifold edges", bad)
	}
	knpTestNear(t, "boundary", bnd, 4)
	if rep.FacesCut == 0 || rep.EdgePoints == 0 || rep.TrianglesAfter <= rep.TrianglesBefore {
		t.Fatalf("nothing cut: %+v", rep)
	}
	// Every outline corner is a mesh vertex and UVs still follow the planar mapping.
	for _, c := range sq {
		found := false
		for _, p := range all.Positions {
			if math.Abs(float64(p.X)-c[0]) < 1e-6 && math.Abs(float64(p.Y)-c[1]) < 1e-6 {
				found = true
			}
		}
		if !found {
			t.Fatalf("outline corner %v is not a vertex", c)
		}
	}
	for i, p := range all.Positions {
		if uv := all.UVs[i]; math.Abs(float64(uv.X-p.X)) > 1e-6 || math.Abs(float64(uv.Y-p.Y)) > 1e-6 {
			t.Fatalf("vertex %d at %v has uv %v", i, p, uv)
		}
	}

	hole, rep := knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{sq}, Keep: KnifeKeepOutside})
	knpTestNear(t, "hole area", knpTestArea(hole), 1-area)
	bnd, bad = knpTestEdges(t, hole)
	if bad != 0 {
		t.Fatalf("%d non-manifold edges", bad)
	}
	knpTestNear(t, "hole boundary", bnd, 4+perim)
	if rep.Removed == 0 || rep.Removed != rep.InsideTriangles {
		t.Fatalf("removed %d of %d inside triangles", rep.Removed, rep.InsideTriangles)
	}

	piece, _ := knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{sq}, Keep: KnifeKeepInside})
	knpTestNear(t, "piece area", knpTestArea(piece), area)
	bnd, _ = knpTestEdges(t, piece)
	knpTestNear(t, "piece boundary", bnd, perim)
}

func TestKnifeProjectGridAlignedAndConcave(t *testing.T) {
	grid := knpTestGrid(4)
	// Corners on grid vertices and sides along grid lines and diagonals.
	aligned := [][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.75, 0.75}, {0.25, 0.75}}
	piece, _ := knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{aligned}, Keep: KnifeKeepInside})
	knpTestNear(t, "aligned area", knpTestArea(piece), 0.25)
	if len(piece.Indices)/3 != 8 {
		t.Fatalf("aligned cut made %d triangles, want the 8 untouched ones", len(piece.Indices)/3)
	}
	diag := [][2]float64{{0, 0}, {1, 1}, {0, 1}}
	piece, _ = knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{diag}, Keep: KnifeKeepInside})
	knpTestNear(t, "diagonal area", knpTestArea(piece), 0.5)

	// A concave star crossing grid vertices and edges at outline points.
	var star [][2]float64
	for i := range 10 {
		r := 0.45
		if i%2 == 1 {
			r = 0.2
		}
		a := float64(i) * math.Pi / 5
		star = append(star, [2]float64{0.5 + r*math.Cos(a), 0.5 + r*math.Sin(a)})
	}
	hole, _ := knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{star}, Keep: KnifeKeepOutside})
	knpTestNear(t, "star hole area", knpTestArea(hole), 1-math.Abs(knpArea(star)))
	if _, bad := knpTestEdges(t, hole); bad != 0 {
		t.Fatalf("%d non-manifold edges", bad)
	}
}

func TestKnifeProjectInsideOneTriangle(t *testing.T) {
	quad := knpTestGrid(1)
	// A small window and an island inside it, both within the lower triangle.
	window := [][2]float64{{0.5, 0.1}, {0.8, 0.1}, {0.8, 0.35}, {0.5, 0.35}}
	island := [][2]float64{{0.6, 0.15}, {0.7, 0.15}, {0.65, 0.3}}
	ring := math.Abs(knpArea(window)) - math.Abs(knpArea(island))

	hole, rep := knpTestRun(t, quad, KnifeProjectOptions{Outlines: [][][2]float64{window, island}, Keep: KnifeKeepOutside})
	knpTestNear(t, "area", knpTestArea(hole), 1-ring)
	bnd, bad := knpTestEdges(t, hole)
	if bad != 0 {
		t.Fatalf("%d non-manifold edges", bad)
	}
	knpTestNear(t, "boundary", bnd, 4+1.1+0.1+2*math.Hypot(0.05, 0.15))
	if rep.EdgePoints != 0 || rep.FacesCut != 1 {
		t.Fatalf("report %+v", rep)
	}
	piece, _ := knpTestRun(t, quad, KnifeProjectOptions{Outlines: [][][2]float64{window, island}, Keep: KnifeKeepInside})
	knpTestNear(t, "ring area", knpTestArea(piece), ring)
}

func TestKnifeProjectCubeFrontAndThrough(t *testing.T) {
	circle := make([][2]float64, 12)
	for i := range circle {
		a := float64(i) * 2 * math.Pi / 12
		circle[i] = [2]float64{0.3 * math.Cos(a), 0.3 * math.Sin(a)}
	}
	disc := math.Abs(knpArea(circle))

	front, rep := knpTestRun(t, knpTestCube(), KnifeProjectOptions{Outlines: [][][2]float64{circle}})
	knpTestNear(t, "area", knpTestArea(front), 6)
	if bnd, bad := knpTestEdges(t, front); bad != 0 || bnd > 1e-9 {
		t.Fatalf("cube not watertight: boundary %g, %d bad edges", bnd, bad)
	}
	frontCut := rep.FacesCut

	hole, rep := knpTestRun(t, knpTestCube(), KnifeProjectOptions{Outlines: [][][2]float64{circle}, Keep: KnifeKeepOutside})
	knpTestNear(t, "front hole area", knpTestArea(hole), 6-disc)
	through, trep := knpTestRun(t, knpTestCube(), KnifeProjectOptions{Outlines: [][][2]float64{circle}, Through: true, Keep: KnifeKeepOutside})
	knpTestNear(t, "through hole area", knpTestArea(through), 6-2*disc)
	if trep.FacesCut != 2*frontCut || rep.FacesCut != frontCut {
		t.Fatalf("faces cut: front %d, through %d", frontCut, trep.FacesCut)
	}
	back, _ := knpTestRun(t, knpTestCube(), KnifeProjectOptions{Outlines: [][][2]float64{circle}, Axis: "-z", Keep: KnifeKeepInside})
	knpTestNear(t, "back piece area", knpTestArea(back), disc)
	for _, p := range back.Positions {
		if p.Z != -0.5 {
			t.Fatalf("-z kept a vertex at z=%v", p.Z)
		}
	}

	// A side outline runs off the +x face, so the faces it borders take the edge points too.
	side := [][2]float64{{-0.2, -0.7}, {0.2, -0.7}, {0.2, 0.7}, {-0.2, 0.7}}
	out, _ := knpTestRun(t, knpTestCube(), KnifeProjectOptions{Outlines: [][][2]float64{side}, Axis: "+x"})
	if bnd, bad := knpTestEdges(t, out); bad != 0 || bnd > 1e-9 {
		t.Fatalf("side cut not watertight: boundary %g, %d bad edges", bnd, bad)
	}
}

func TestKnifeProjectDeterministicAndMorphs(t *testing.T) {
	sq := [][2]float64{{0.13, 0.21}, {0.71, 0.17}, {0.77, 0.64}, {0.19, 0.83}}
	run := func() *scenemodel.Built {
		b := knpTestBuilt(knpTestGrid(3))
		d := b.Drawables[0]
		lift := make([]math3d.Vec3, len(d.Parts[0].Mesh.Positions))
		for i, p := range d.Parts[0].Mesh.Positions {
			lift[i] = math3d.Vec3{Z: p.X}
		}
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "lift", Positions: lift}}); err != nil {
			t.Fatal(err)
		}
		if _, err := KnifeProjectBuilt(b, KnifeProjectOptions{Outlines: [][][2]float64{sq}, Keep: KnifeKeepOutside}); err != nil {
			t.Fatal(err)
		}
		return b
	}
	a, b := run(), run()
	ma, mb := a.Drawables[0].Parts[0].Mesh, b.Drawables[0].Parts[0].Mesh
	if !reflect.DeepEqual(ma.Positions, mb.Positions) || !reflect.DeepEqual(ma.Indices, mb.Indices) || !reflect.DeepEqual(ma.UVs, mb.UVs) {
		t.Fatal("two runs differ")
	}
	targets := a.Drawables[0].MorphTargets(0)
	if len(targets) != 1 || len(targets[0].Positions) != len(ma.Positions) {
		t.Fatalf("morph target not extended: %d deltas for %d vertices", len(targets[0].Positions), len(ma.Positions))
	}
	for i, p := range ma.Positions {
		if d := targets[0].Positions[i]; math.Abs(float64(d.Z-p.X)) > 1e-6 {
			t.Fatalf("vertex %d at x=%v has morph delta %v", i, p.X, d)
		}
	}
}

func TestKnifeProjectRejects(t *testing.T) {
	cases := []struct {
		opts KnifeProjectOptions
		want string
	}{
		{KnifeProjectOptions{}, "no outline"},
		{KnifeProjectOptions{Outlines: [][][2]float64{{{0, 0}, {1, 0}}}}, "at least 3"},
		{KnifeProjectOptions{Outlines: [][][2]float64{{{0.1, 0.1}, {0.9, 0.9}, {0.9, 0.1}, {0.1, 0.9}}}}, "crosses itself"},
		{KnifeProjectOptions{Outlines: [][][2]float64{{{0.1, 0.1}, {0.6, 0.1}, {0.6, 0.6}}, {{0.4, 0.2}, {0.9, 0.2}, {0.9, 0.7}}}}, "cross"},
		{KnifeProjectOptions{Outlines: [][][2]float64{{{2, 2}, {3, 2}, {3, 3}}}}, "no face"},
		{KnifeProjectOptions{Outlines: [][][2]float64{{{0.1, 0.1}, {0.6, 0.1}, {0.6, 0.6}}}, Axis: "w"}, "unknown axis"},
		{KnifeProjectOptions{Outlines: [][][2]float64{{{0.1, 0.1}, {0.6, 0.1}, {0.6, 0.6}}}, Keep: "some"}, "unknown keep"},
	}
	for _, c := range cases {
		_, err := KnifeProjectBuilt(knpTestBuilt(knpTestGrid(2)), c.opts)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: got %v, want %q", c.opts, err, c.want)
		}
	}
}

func TestKnifeProjectRandomOutlines(t *testing.T) {
	grid := knpTestGrid(5)
	rng := uint64(1)
	next := func() float64 {
		rng = rng*6364136223846793005 + 1442695040888963407
		return float64(rng>>11) / (1 << 53)
	}
	for trial := range 400 {
		n := 3 + int(next()*9)
		cx, cy := 0.2+0.6*next(), 0.2+0.6*next()
		var l [][2]float64
		for i := range n {
			a := (float64(i) + 0.8*next()) * 2 * math.Pi / float64(n)
			r := 0.05 + 0.5*next()
			x, y := cx+r*math.Cos(a), cy+r*math.Sin(a)
			// Every other trial lands points on a 0.1 lattice, so many hit grid vertices and edges exactly.
			if trial%2 == 1 {
				x, y = math.Round(x*10)/10, math.Round(y*10)/10
			}
			l = append(l, [2]float64{x, y})
		}
		if knpCheckSimple([][][2]float64{l}, 1e-9) != nil || math.Abs(knpArea(l)) < 1e-6 {
			continue
		}
		// The part of the outline over the unit square is what gets removed.
		before := knpTestArea(grid)
		b := knpTestBuilt(grid)
		rep, err := KnifeProjectBuilt(b, KnifeProjectOptions{Outlines: [][][2]float64{l}, Keep: KnifeKeepOutside})
		if err != nil {
			if strings.Contains(err.Error(), "no face") {
				continue
			}
			t.Fatalf("trial %d %v: %v", trial, l, err)
		}
		if rep.Unresolved != 0 {
			t.Fatalf("trial %d %v: %d unresolved", trial, l, rep.Unresolved)
		}
		out := b.Drawables[0].Parts[0].Mesh
		knpTestCheckValid(t, out)
		if _, bad := knpTestEdges(t, out); bad != 0 {
			t.Fatalf("trial %d %v: %d non-manifold edges", trial, l, bad)
		}
		kept, _ := knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{l}, Keep: KnifeKeepInside})
		knpTestNear(t, "split area", knpTestArea(out)+knpTestArea(kept), before)
		all, _ := knpTestRun(t, grid, KnifeProjectOptions{Outlines: [][][2]float64{l}})
		if bnd, bad := knpTestEdges(t, all); bad != 0 || math.Abs(bnd-4) > 1e-5 {
			t.Fatalf("trial %d %v: boundary %g, %d bad edges", trial, l, bnd, bad)
		}
	}
}
