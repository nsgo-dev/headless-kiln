package sceneuvpack

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// uvTestQuad appends a quad of its own four vertices to m.
func uvTestQuad(m *render3d.Mesh, ps [4]math3d.Vec3, uvs [4]math3d.Vec2) {
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions, ps[:]...)
	m.UVs = append(m.UVs, uvs[:]...)
	m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
}

// uvTestCube appends a unit cube at x to m whose faces share no vertices, as flat shading splits them: with cross, its UVs are the usual unfolded cross of six squares, otherwise every face takes the whole texture.
func uvTestCube(m *render3d.Mesh, x float32, cross bool) {
	at := func(i, j, k int) math3d.Vec3 { return math3d.Vec3{X: x + float32(i), Y: float32(j), Z: float32(k)} }
	faces := [6]struct {
		ps   [4]math3d.Vec3
		u, v float32
	}{
		// A strip of four sides, with the top above the second and the bottom below it.
		{[4]math3d.Vec3{at(0, 0, 0), at(0, 0, 1), at(0, 1, 1), at(0, 1, 0)}, 0, 1},
		{[4]math3d.Vec3{at(0, 0, 1), at(1, 0, 1), at(1, 1, 1), at(0, 1, 1)}, 1, 1},
		{[4]math3d.Vec3{at(1, 0, 1), at(1, 0, 0), at(1, 1, 0), at(1, 1, 1)}, 2, 1},
		{[4]math3d.Vec3{at(1, 0, 0), at(0, 0, 0), at(0, 1, 0), at(1, 1, 0)}, 3, 1},
		{[4]math3d.Vec3{at(0, 1, 1), at(1, 1, 1), at(1, 1, 0), at(0, 1, 0)}, 1, 2},
		{[4]math3d.Vec3{at(0, 0, 0), at(1, 0, 0), at(1, 0, 1), at(0, 0, 1)}, 1, 0},
	}
	for _, f := range faces {
		s := float32(0.25)
		if !cross {
			f.u, f.v, s = 0, 0, 1
		}
		uvTestQuad(m, f.ps, [4]math3d.Vec2{{X: f.u * s, Y: f.v * s}, {X: (f.u + 1) * s, Y: f.v * s}, {X: (f.u + 1) * s, Y: (f.v + 1) * s}, {X: f.u * s, Y: (f.v + 1) * s}})
	}
}

func uvTestPositions(m *render3d.Mesh) [][3]float64 {
	out := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		out[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	return out
}

func uvTestPack(t *testing.T, m *render3d.Mesh, opts UVPackOptions) (*render3d.Mesh, UVPackReport) {
	t.Helper()
	out := cloneUVMeshes([]*render3d.Mesh{m})
	rep, err := PackUVCharts(out, [][][3]float64{uvTestPositions(m)}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out[0], rep
}

// TestPackSeparatesStackedIslands packs one mesh of three cubes with the same UVs: each cube is an island of its own, its faces joined along the edges its UVs keep, and none overlaps another.
func TestPackSeparatesStackedIslands(t *testing.T) {
	m := &render3d.Mesh{}
	for i := range 3 {
		uvTestCube(m, float32(2*i), true)
	}
	packed, rep := uvTestPack(t, m, UVPackOptions{Size: 512, Margin: 4})
	if rep.Charts != 3 {
		t.Errorf("packed %d charts, want one for each of the 3 cubes", rep.Charts)
	}
	if n := OverlappingTriangles(packed.UVs, packed.Indices); n != 0 {
		t.Errorf("%d triangles still overlap after packing", n)
	}
	if n := OverlappingTriangles(m.UVs, m.Indices); n != 24 {
		t.Errorf("%d triangles of the stacked cubes overlap, want the 24 of the second and third", n)
	}
	// Merging keeps them stacked.
	merged, rep := uvTestPack(t, m, UVPackOptions{Size: 512, Margin: 4, MergeOverlapping: true})
	if rep.Charts != 1 || rep.MergedIslands != 2 {
		t.Errorf("merging packed %d charts with %d merged, want 1 and 2", rep.Charts, rep.MergedIslands)
	}
	for v := range 24 {
		if merged.UVs[v] != merged.UVs[v+24] || merged.UVs[v] != merged.UVs[v+48] {
			t.Fatalf("merging moved vertex %d of the cubes apart", v)
		}
	}
	// Faces that each take the whole texture share corners of the mesh and the texture, but no edge.
	box := &render3d.Mesh{}
	uvTestCube(box, 0, false)
	packed, rep = uvTestPack(t, box, UVPackOptions{Size: 512, Margin: 4})
	if n := OverlappingTriangles(packed.UVs, packed.Indices); rep.Charts != 6 || n != 0 {
		t.Errorf("a cube with every face over the whole texture packed to %d charts with %d triangles overlapping, want 6 and 0", rep.Charts, n)
	}
}

// TestPackMovesFlatTrianglesWithTheirIsland keeps a triangle without UV area on the island whose corner it sits on, rather than give it a place of its own.
func TestPackMovesFlatTrianglesWithTheirIsland(t *testing.T) {
	m := &render3d.Mesh{}
	uvTestQuad(m, [4]math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}}, [4]math3d.Vec2{{}, {X: 0.5}, {X: 0.5, Y: 0.5}, {Y: 0.5}})
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{Z: 5}, math3d.Vec3{X: 1, Z: 5}, math3d.Vec3{Y: 1, Z: 5})
	m.UVs = append(m.UVs, m.UVs[2], m.UVs[2], m.UVs[2])
	m.Indices = append(m.Indices, base, base+1, base+2)
	packed, rep := uvTestPack(t, m, UVPackOptions{Size: 256, Margin: 2})
	if rep.Charts != 1 || packed.UVs[base] != packed.UVs[2] {
		t.Errorf("packed %d charts with the flat triangle at %v, want 1 and the quad's corner %v", rep.Charts, packed.UVs[base], packed.UVs[2])
	}
}

// TestPackAgainKeepsCoverage packs squares beside a sliver, a triangle whose UV area is rounding: its areas ask for hundreds of times the scale its edges do, and at that scale it would take most of the atlas from the squares.
func TestPackAgainKeepsCoverage(t *testing.T) {
	m := &render3d.Mesh{}
	const n = 8
	for i := range n * n {
		x, y := float32(i%n), float32(i/n)
		uvTestQuad(m, [4]math3d.Vec3{{X: 2 * x, Y: 2 * y}, {X: 2*x + 1, Y: 2 * y}, {X: 2*x + 1, Y: 2*y + 1}, {X: 2 * x, Y: 2*y + 1}},
			[4]math3d.Vec2{{X: x / n, Y: y / n}, {X: (x + 0.9) / n, Y: y / n}, {X: (x + 0.9) / n, Y: (y + 0.9) / n}, {X: x / n, Y: (y + 0.9) / n}})
	}
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{Z: 9}, math3d.Vec3{X: 0.5, Z: 9}, math3d.Vec3{X: 1, Y: 0.001, Z: 9})
	m.UVs = append(m.UVs, math3d.Vec2{X: 0.95, Y: 0.95}, math3d.Vec2{X: 0.97, Y: 0.95}, math3d.Vec2{X: 0.99, Y: 0.95 + 6e-8})
	m.Indices = append(m.Indices, base, base+1, base+2)

	before := 0.0
	for tri := range triangleCount(len(m.UVs), m.Indices) {
		v := triangleAt(m.Indices, tri)
		before += uvTriArea(m.UVs[v[0]], m.UVs[v[1]], m.UVs[v[2]])
	}
	first, rep := uvTestPack(t, m, UVPackOptions{Size: 1024, Margin: 4})
	if rep.Coverage < 0.98*before {
		t.Errorf("packing a layout that covered %.4f covers %.4f", before, rep.Coverage)
	}
	_, again := uvTestPack(t, first, UVPackOptions{Size: 1024, Margin: 4})
	if math.Abs(again.Coverage-rep.Coverage) > 0.02*rep.Coverage {
		t.Errorf("packing again took the coverage from %.4f to %.4f", rep.Coverage, again.Coverage)
	}
}

// TestPackAgainNeverLosesCoverage packs rectangles of many sizes over and over: the packer alone would lose up to a few percent on some rounds, and a round that finds nothing better keeps the layout.
func TestPackAgainNeverLosesCoverage(t *testing.T) {
	for _, n := range []int{12, 40, 90, 160} {
		m := &render3d.Mesh{}
		rng := rand.New(rand.NewPCG(uint64(n), 1))
		for i := range n {
			w, h, x := 0.2+2*rng.Float32(), 0.2+rng.Float32(), float32(4*i)
			uvTestQuad(m, [4]math3d.Vec3{{X: x}, {X: x + w}, {X: x + w, Y: h}, {X: x, Y: h}}, [4]math3d.Vec2{{}, {X: w}, {X: w, Y: h}, {Y: h}})
		}
		opts := UVPackOptions{Size: 512, Margin: 2}
		packed, rep := uvTestPack(t, m, opts)
		for round := range 6 {
			next, again := uvTestPack(t, packed, opts)
			if again.Coverage < 0.99*rep.Coverage {
				t.Errorf("%d rectangles: round %d took the coverage from %.4f to %.4f", n, round+2, rep.Coverage, again.Coverage)
			}
			if k := OverlappingTriangles(next.UVs, next.Indices); k != 0 || again.Charts != n {
				t.Errorf("%d rectangles: round %d packed %d charts with %d triangles overlapping", n, round+2, again.Charts, k)
			}
			packed, rep = next, again
		}
		// A wider margin does not hold in the old layout, so it is packed anew.
		opts.Margin = 16
		_, wide := uvTestPack(t, packed, opts)
		if wide.Coverage >= rep.Coverage {
			t.Errorf("%d rectangles: a wider margin kept the coverage %.4f of the narrow one", n, wide.Coverage)
		}
	}
}

func TestOverlappingTriangles(t *testing.T) {
	// A strip folded back over itself along a shared edge.
	uvs := []math3d.Vec2{{}, {X: 0.5}, {X: 0.5, Y: 0.5}, {Y: 0.5}, {X: 0.1}, {X: 0.1, Y: 0.5}}
	strip := []uint32{0, 1, 2, 0, 2, 3}
	if n := OverlappingTriangles(uvs, strip); n != 0 {
		t.Errorf("%d triangles of a flat strip overlap, want 0", n)
	}
	if n := OverlappingTriangles(uvs, append(strip, 1, 4, 5, 1, 5, 2)); n != 2 {
		t.Errorf("%d triangles of a folded strip overlap, want 2", n)
	}
	// A quad a thousandth as wide on top of the strip, and one beside it, both listed first: only the one on top counts, and not the triangle under it.
	small := append([]math3d.Vec2{}, uvs...)
	for _, x := range []float32{0.3, 0.7} {
		small = append(small, math3d.Vec2{X: x, Y: 0.1}, math3d.Vec2{X: x + 0.001, Y: 0.1}, math3d.Vec2{X: x + 0.001, Y: 0.101}, math3d.Vec2{X: x, Y: 0.101})
	}
	if n := OverlappingTriangles(small, append([]uint32{6, 7, 8, 6, 8, 9, 10, 11, 12, 10, 12, 13}, strip...)); n != 2 {
		t.Errorf("%d triangles overlap with a small quad on the strip and one beside it, want 2", n)
	}
	if n := OverlappingTriangles(nil, nil); n != 0 {
		t.Errorf("%d triangles of no list overlap", n)
	}
}
