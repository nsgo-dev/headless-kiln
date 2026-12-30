package authorsolidify

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// boredBlock is the outline, in X and -Z, raised to height h with round bores through it, each x, y, radius and sides. Its positions are rounded to six decimals, as a text file holds them. With needles every side of a bore is split on its wall alone, a quarter of the way along at one end of the bore and three quarters at the other, and a triangle of three corners in line fills the crack to the flat face, as booleans leave them.
func boredBlock(t *testing.T, outline []cadcore.Vec2, h float64, needles bool, bores ...[4]float64) render3d.Mesh {
	t.Helper()
	var m render3d.Mesh
	at := func(p cadcore.Vec2, y float64) uint32 {
		r := func(v float64) float32 { return float32(math.Round(v*1e6) / 1e6) }
		m.Positions = append(m.Positions, math3d.Vec3{X: r(p.X), Y: r(y), Z: r(-p.Y)})
		return uint32(len(m.Positions) - 1)
	}
	tri := func(a, b, c uint32) { m.Indices = append(m.Indices, a, b, c) }
	var holes [][]cadcore.Vec2
	for _, b := range bores {
		var hole []cadcore.Vec2
		for i := range int(b[3]) {
			s, c := math.Sincos(-2 * math.Pi * (float64(i) + 0.3) / b[3])
			hole = append(hole, cadcore.Vec2{X: b[0] + b[2]*c, Y: b[1] + b[2]*s})
		}
		holes = append(holes, hole)
	}
	tris, err := cadcore.TriangulatePolygon2D(outline, holes)
	if err != nil {
		t.Fatal(err)
	}
	all := slices.Concat(append([][]cadcore.Vec2{outline}, holes...)...)
	for _, k := range tris {
		tri(at(all[k[0]], h), at(all[k[1]], h), at(all[k[2]], h))
		tri(at(all[k[0]], 0), at(all[k[2]], 0), at(all[k[1]], 0))
	}
	for r, ring := range append([][]cadcore.Vec2{outline}, holes...) {
		for i, p := range ring {
			q := ring[(i+1)%len(ring)]
			if r == 0 || !needles {
				a, b, c, d := at(p, 0), at(q, 0), at(q, h), at(p, h)
				tri(a, b, c)
				tri(a, c, d)
				continue
			}
			from, to := p.Add(q.Sub(p).Scale(0.25)), p.Add(q.Sub(p).Scale(0.75))
			a, b, c, d := at(p, 0), at(q, 0), at(q, h), at(p, h)
			lo, hi := at(from, 0), at(to, h)
			tri(a, lo, d)
			tri(lo, hi, d)
			tri(lo, b, hi)
			tri(b, c, hi)
			tri(at(p, h), at(to, h), at(q, h))
			tri(at(q, 0), at(from, 0), at(p, 0))
		}
	}
	for i := 0; i < len(m.Indices); i += 3 {
		n, _ := authormeshchair.TriNormal64(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
		for range 3 {
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		}
	}
	// One vertex per triangle corner, as the normals are.
	flat := render3d.Mesh{Normals: m.Normals}
	for i, v := range m.Indices {
		flat.Positions = append(flat.Positions, m.Positions[v])
		flat.Indices = append(flat.Indices, uint32(i))
	}
	return flat
}

// assertCleanBevel fails unless m is closed with no edge of more than two triangles, no needle and no part passing through another.
func assertCleanBevel(t *testing.T, m render3d.Mesh) {
	t.Helper()
	if b, n := openEdges(m); b != 0 || n != 0 {
		t.Fatalf("%d open and %d non-manifold edges", b, n)
	}
	solid := cadcore.NewPolyMesh()
	for i := 0; i < len(m.Indices); i += 3 {
		var p [3][3]float64
		var vs []int
		for k := range 3 {
			q := m.Positions[m.Indices[i+k]]
			p[k] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
			vs = append(vs, solid.AddVert(cadcore.Vec3{X: p[k][0], Y: p[k][1], Z: p[k][2]}))
		}
		solid.AddFace(vs, "", false)
		a, b, c := vec3Sub64(p[1], p[0]), vec3Sub64(p[2], p[1]), vec3Sub64(p[0], p[2])
		if h := vec3Len64(authormeshchair.Cross64(a, b)) / max(vec3Len64(a), vec3Len64(b), vec3Len64(c)); !(h > 1e-6) {
			t.Fatalf("triangle %v is %g high", p, h)
		}
	}
	if n, at := solid.SelfIntersections(); n != 0 {
		t.Fatalf("%d self-intersections near %v", n, at)
	}
}

func testGear() []cadcore.Vec2 {
	var out []cadcore.Vec2
	for i := range 24 {
		for _, p := range [][2]float64{{-0.18, 1}, {-0.1, 1.25}, {0.1, 1.25}, {0.18, 1}} {
			s, c := math.Sincos(2 * math.Pi * (float64(i) + p[0]*1.2) / 24)
			out = append(out, cadcore.Vec2{X: p[1] * c, Y: p[1] * s})
		}
	}
	return out
}

func testBracket() []cadcore.Vec2 {
	return []cadcore.Vec2{{X: 0, Y: 0}, {X: 2, Y: 0}, {X: 2, Y: 0.6}, {X: 0.6, Y: 0.6}, {X: 0.6, Y: 2}, {X: 0, Y: 2}}
}

// TestBevelBoredBlocks bevels a gear with a bore and an L bracket with a hole, whose flat faces are fans of triangles about the holes. Where a boolean left needles along the bores the same solid must come out.
func TestBevelBoredBlocks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		outline []cadcore.Vec2
		h       float64
		bore    [4]float64
	}{
		{"gear", testGear(), 0.4, [4]float64{0, 0, 0.4, 48}},
		{"bracket", testBracket(), 0.5, [4]float64{1.4, 0.3, 0.18, 32}},
	} {
		for _, segs := range []int{1, 4} {
			t.Run(fmt.Sprintf("%s in %d segments", tc.name, segs), func(t *testing.T) {
				var volume [2]float64
				for i, needles := range []bool{false, true} {
					m := boredBlock(t, tc.outline, tc.h, needles, tc.bore)
					out, rep, err := BevelMesh(m, BevelOptions{Width: 0.03, Segments: segs, AngleDeg: DefaultBevelAngleDeg, ClampOverlap: true, WeightedNormals: true})
					if err != nil {
						t.Fatal(err)
					}
					if rep.ClampedWidth != 0 {
						t.Fatalf("needles %v: narrowed to %g", needles, rep.ClampedWidth)
					}
					assertCleanBevel(t, out)
					volume[i] = signedVolume(out)
					if off := signedVolume(m) - volume[i]; off < 0.003 || off > 0.03 {
						t.Fatalf("needles %v: the bevel took %g off", needles, off)
					}
				}
				if math.Abs(volume[0]-volume[1]) > 1e-5 {
					t.Fatalf("volume %g, with needles %g", volume[0], volume[1])
				}
			})
		}
	}
}

// TestBevelNarrowsOnlyWhereBevelsMeet bevels a plate with two holes 0.04 apart and one on its own: the first two take 0.018 of the 0.03 asked for, nine tenths of what has them touch, and the rest of the plate all of it.
func TestBevelNarrowsOnlyWhereBevelsMeet(t *testing.T) {
	plate := []cadcore.Vec2{{X: -1, Y: -0.5}, {X: 1, Y: -0.5}, {X: 1, Y: 0.5}, {X: -1, Y: 0.5}}
	bevel := func(bores ...[4]float64) (float64, BevelReport) {
		m := boredBlock(t, plate, 0.3, false, bores...)
		out, rep, err := BevelMesh(m, BevelOptions{Width: 0.03, Segments: 1, AngleDeg: DefaultBevelAngleDeg, ClampOverlap: true})
		if err != nil {
			t.Fatal(err)
		}
		assertCleanBevel(t, out)
		return signedVolume(m) - signedVolume(out), rep
	}
	lone, rep := bevel([4]float64{0.6, 0, 0.2, 32})
	if rep.ClampedWidth != 0 {
		t.Fatalf("one hole narrowed to %g", rep.ClampedWidth)
	}
	all, rep := bevel([4]float64{0.6, 0, 0.2, 32}, [4]float64{-0.6, 0, 0.1, 32}, [4]float64{-0.36, 0, 0.1, 32})
	if rep.ClampedWidth < 0.017 || rep.ClampedWidth > 0.0195 {
		t.Fatalf("two holes 0.04 apart narrowed to %g, want about 0.018", rep.ClampedWidth)
	}
	w := rep.ClampedWidth
	rim := 2 * 32 * 0.1 * math.Sin(math.Pi/32)
	want := lone + 4*(rim*w*w/2+32*math.Tan(math.Pi/32)*w*w*w/3)
	if math.Abs(all-want) > 1e-5 {
		t.Fatalf("the bevels took %g off, want %g", all, want)
	}
}

// TestBevelSlantedCylinder bevels the rims of a cylinder of 24 sides cut off at 30 degrees. Its sides meet at 15 degrees, so the edges between them stay, and each ends in two bevels that come in at different angles: the side with the longer edge must take the other's end.
func TestBevelSlantedCylinder(t *testing.T) {
	const sides, radius = 24, 0.3
	var m render3d.Mesh
	at := func(i int, y float64) math3d.Vec3 {
		s, c := math.Sincos(2 * math.Pi * float64(i%sides) / sides)
		return math3d.Vec3{X: float32(radius * c), Y: float32(y), Z: float32(-radius * s)}
	}
	top := func(i int) math3d.Vec3 {
		p := at(i, 0)
		p.Y = float32(0.5 + float64(p.X)*math.Tan(math.Pi/6))
		return p
	}
	tri := func(a, b, c math3d.Vec3) {
		n, _ := authormeshchair.TriNormal64(a, b, c)
		for _, p := range []math3d.Vec3{a, b, c} {
			m.Indices = append(m.Indices, uint32(len(m.Positions)))
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		}
	}
	for i := range sides {
		tri(at(i, 0), at(i+1, 0), top(i+1))
		tri(at(i, 0), top(i+1), top(i))
		if i > 0 && i < sides-1 {
			tri(top(0), top(i), top(i+1))
			tri(at(0, 0), at(i+1, 0), at(i, 0))
		}
	}
	for _, segs := range []int{1, 4} {
		out, rep, err := BevelMesh(m, BevelOptions{Width: 0.03, Segments: segs, AngleDeg: DefaultBevelAngleDeg, ClampOverlap: true})
		if err != nil {
			t.Fatal(err)
		}
		if rep.BeveledEdges != 2*sides || rep.ClampedWidth != 0 {
			t.Fatalf("%d segments: beveled %d edges, narrowed to %g, want %d in full", segs, rep.BeveledEdges, rep.ClampedWidth, 2*sides)
		}
		assertCleanBevel(t, out)
	}
}

// TestBevelStaysClosedBetweenTouchingHoles bevels two holes a hundredth of a millimetre apart: no bevel fits between them, and one narrowed to nothing would lose its faces to rounding.
func TestBevelStaysClosedBetweenTouchingHoles(t *testing.T) {
	plate := []cadcore.Vec2{{X: -1, Y: -0.5}, {X: 1, Y: -0.5}, {X: 1, Y: 0.5}, {X: -1, Y: 0.5}}
	m := boredBlock(t, plate, 0.3, false, [4]float64{-0.200005, 0, 0.2, 360}, [4]float64{0.200005, 0, 0.2, 360})
	out, rep, err := BevelMesh(m, BevelOptions{Width: 0.03, Segments: 4, AngleDeg: DefaultBevelAngleDeg, ClampOverlap: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ClampedWidth == 0 || rep.ClampedWidth > 1e-4 {
		t.Fatalf("narrowed to %g", rep.ClampedWidth)
	}
	if b, n := openEdges(out); b != 0 || n != 0 {
		t.Fatalf("%d open and %d non-manifold edges", b, n)
	}
}
