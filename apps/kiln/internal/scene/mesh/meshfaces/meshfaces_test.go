package meshfaces

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func points(xy ...float32) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(xy)/2)
	for i := range out {
		out[i] = math3d.Vec3{X: xy[2*i], Y: xy[2*i+1]}
	}
	return out
}

// house is a quad, the triangle on top of it and a pentagon beside them.
func house() render3d.Mesh {
	m := render3d.Mesh{Positions: points(0, 0, 2, 0, 2, 2, 0, 2, 1, 3, 4, 0, 5, 1, 4, 2)}
	var b Builder
	at := Positions(m.Positions)
	b.Face([]uint32{0, 1, 2, 3}, at)
	b.Face([]uint32{3, 2, 4}, at)
	b.Face([]uint32{1, 5, 6, 7, 2}, at)
	b.Into(&m)
	return m
}

func area(m *render3d.Mesh) (sum float64) {
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
		sum += float64(b.Sub(a).Cross(c.Sub(a)).Z) / 2
	}
	return sum
}

func TestReadGivesTheOutlines(t *testing.T) {
	m := house()
	if want := []uint32{4, 3, 5}; !slices.Equal(m.Faces, want) || !slices.Equal(Read(&m).Counts(), want) {
		t.Fatalf("faces %v, read back as %v, want %v", m.Faces, Read(&m).Counts(), want)
	}
	want := [][]uint32{{0, 1, 2, 3}, {3, 2, 4}, {1, 5, 6, 7, 2}}
	for i, c := range List(&m) {
		if !slices.Equal(c, want[i]) {
			t.Errorf("face %d has corners %v, want %v", i, c, want[i])
		}
	}

	// Flat shading gives every triangle vertices of its own; the corners are the same places.
	flat := render3d.Mesh{Faces: m.Faces}
	for _, v := range m.Indices {
		flat.Positions = append(flat.Positions, m.Positions[v])
	}
	if got := Read(&flat).Counts(); !slices.Equal(got, m.Faces) {
		t.Errorf("without shared vertices the faces read as %v, want %v", got, m.Faces)
	}
}

// TestPolygonsSplitTheSameEachTime splits polygons as the file readers do, reads the outline back and splits that again: a quad keeps its diagonal and a polygon its first corner however often it goes through a file.
func TestPolygonsSplitTheSameEachTime(t *testing.T) {
	for name, pts := range map[string][]math3d.Vec3{
		"square":               points(0, 0, 2, 0, 2, 2, 0, 2),
		"bent quad":            {{}, {X: 2}, {X: 2, Y: 2, Z: 0.5}, {Y: 2}},
		"dart in corner 0":     points(1, 1, 0, 4, 0, 0, 3, 0),
		"dart in corner 1":     points(0, 0, 1, 1, 3, 0, 0, 4),
		"dart in corner 2":     points(0, 4, 0, 0, 1, 1, 3, 0),
		"pentagon":             points(0, 0, 2, 0, 3, 2, 1, 3, -1, 2),
		"pentagon with a flat": points(0, 0, 1, 0, 2, 0, 2, 2, 0, 2),
	} {
		for split, f := range map[string]func([][3]float64) [][3]int{"clipper": polymesh.Triangulate, "edit": Split} {
			cut := func(corners []uint32) render3d.Mesh {
				at := Positions(pts)
				ps := make([][3]float64, len(corners))
				for i, c := range corners {
					ps[i] = at(c)
				}
				m := render3d.Mesh{Positions: pts, Faces: []uint32{uint32(len(corners))}}
				for _, tri := range f(ps) {
					m.Indices = append(m.Indices, corners[tri[0]], corners[tri[1]], corners[tri[2]])
				}
				return m
			}
			corners := make([]uint32, len(pts))
			for i := range corners {
				corners[i] = uint32(i)
			}
			first := cut(corners)
			faces := List(&first)
			if len(faces) != 1 {
				t.Errorf("%s: %s: %v is not one polygon", split, name, first.Indices)
				continue
			}
			if again := cut(faces[0]); !slices.Equal(again.Indices, first.Indices) {
				t.Errorf("%s: %s: split as %v, and as %v the next time", split, name, first.Indices, again.Indices)
			}
		}
	}
}

func TestReadDropsPolygonsThatAreNotThere(t *testing.T) {
	m := house()
	// The triangles in an order that puts no two of a polygon next to each other where its count is.
	old := slices.Clone(m.Indices)
	for i, tri := range []int{3, 0, 2, 4, 1, 5} {
		copy(m.Indices[3*i:3*i+3], old[3*tri:])
	}
	if f := Read(&m); f.Polygons != 0 || f.Len() != 6 {
		t.Errorf("%d polygons in %d faces, want six triangles", f.Polygons, f.Len())
	}
	m.Faces = []uint32{4, 4}
	if c := Read(&m).Counts(); c != nil {
		t.Errorf("faces that do not add up read as %v, want none", c)
	}
}

func TestSplitFillsTheOutline(t *testing.T) {
	for _, tc := range []struct {
		name string
		pts  []math3d.Vec3
		area float64
	}{
		{"square", points(0, 0, 1, 0, 1, 1, 0, 1), 1},
		{"arrow", points(0, 0, 2, 1, 0, 2, 0.5, 1), 1.5},
		{"arrow from its notch", points(0.5, 1, 0, 0, 2, 1, 0, 2), 1.5},
		{"corner on an edge", points(0, 0, 1, 0, 2, 0, 0, 2), 2},
		{"L", points(0, 0, 2, 0, 2, 1, 1, 1, 1, 2, 0, 2), 3},
	} {
		m := render3d.Mesh{Positions: tc.pts}
		corners := make([]uint32, len(tc.pts))
		for i := range corners {
			corners[i] = uint32(i)
		}
		var b Builder
		b.Face(corners, Positions(m.Positions))
		b.Into(&m)
		if got := area(&m); math.Abs(got-tc.area) > 1e-6 {
			t.Errorf("%s: area %v, want %v", tc.name, got, tc.area)
		}
		for i := 0; i < len(m.Indices); i += 3 {
			one := render3d.Mesh{Positions: m.Positions, Indices: m.Indices[i : i+3]}
			if area(&one) <= 0 {
				t.Errorf("%s: triangle %v is flat or turned over", tc.name, one.Indices)
			}
		}
		if got := Read(&m).Counts(); !slices.Equal(got, []uint32{uint32(len(corners))}) {
			t.Errorf("%s: reads as %v", tc.name, got)
		}
	}
}

func TestPickKeepsWhatIsLeftOfAPolygon(t *testing.T) {
	counts := []uint32{4, 3, 5}
	for _, tc := range []struct {
		picked []int
		want   []uint32
	}{
		{[]int{0, 1, 2, 3, 4, 5}, counts},
		{[]int{0, 2, 3, 4, 5}, []uint32{3, 3, 5}},
		{[]int{0, 1, 4, 5}, []uint32{4, 4}},
		{[]int{0, 2, 5}, nil},
	} {
		if got := Pick(counts, 6, tc.picked); !slices.Equal(got, tc.want) {
			t.Errorf("Pick(%v) = %v, want %v", tc.picked, got, tc.want)
		}
	}
	if got := Pick(nil, 6, []int{0, 1}); got != nil {
		t.Errorf("a mesh without polygons gets %v", got)
	}
}

func TestCarryFindsPolygonsAgain(t *testing.T) {
	src := house()
	// The triangles in another order, turned, and each with vertices of its own.
	out := render3d.Mesh{}
	for _, tri := range []int{5, 1, 2, 3, 0, 4} {
		for k := range 3 {
			out.Indices = append(out.Indices, uint32(len(out.Positions)))
			out.Positions = append(out.Positions, src.Positions[src.Indices[3*tri+(k+tri)%3]])
		}
	}
	Carry(&out, &src)
	f := Read(&out)
	if got := slices.Sorted(slices.Values(f.Counts())); !slices.Equal(got, []uint32{3, 4, 5}) {
		t.Fatalf("faces %v, want a triangle, a quad and a pentagon", out.Faces)
	}
	if math.Abs(area(&out)-area(&src)) > 1e-6 {
		t.Errorf("area %v, want %v", area(&out), area(&src))
	}

	lost := render3d.Mesh{Positions: src.Positions, Indices: src.Indices[3:]}
	Carry(&lost, &src)
	if want := []uint32{3, 3, 5}; !slices.Equal(lost.Faces, want) {
		t.Errorf("without a triangle of the quad the faces are %v, want %v", lost.Faces, want)
	}
}

func TestRejoinTakesOutTheDiagonal(t *testing.T) {
	// A square cut across by a line that also crosses its diagonal, at vertex 6. Each half was two triangles and the cut left three of each.
	pos := points(0, 0, 2, 0, 2, 2, 0, 2, 0, 1, 2, 1, 1, 1)
	cuts := []Cut{
		{Tri: [3]uint32{0, 1, 5}, Piece: 0}, {Tri: [3]uint32{0, 5, 6}, Piece: 0},
		{Tri: [3]uint32{0, 6, 4}, Piece: 1},
		{Tri: [3]uint32{6, 5, 2}, Piece: 2},
		{Tri: [3]uint32{6, 2, 3}, Piece: 3}, {Tri: [3]uint32{6, 3, 4}, Piece: 3},
	}
	// The two sides of the cut are faces of their own.
	for i := range cuts {
		cuts[i].Face = int32(i / 3)
	}
	m := render3d.Mesh{Positions: pos}
	tris, counts, from := Rejoin(cuts, pos, func(v uint32) bool { return v == 6 })
	for _, tri := range tris {
		m.Indices = append(m.Indices, tri[:]...)
	}
	m.Faces = counts
	if !slices.Equal(counts, []uint32{4, 4}) || len(from) != len(tris) {
		t.Fatalf("faces %v from %v, want two quads", counts, from)
	}
	if got := area(&m); math.Abs(got-4) > 1e-6 {
		t.Errorf("area %v, want 4", got)
	}
}

func TestInsideMarksTheDiagonals(t *testing.T) {
	m := house()
	inner := 0
	for _, mask := range Inside(&m) {
		for k := range 3 {
			inner += int(mask >> k & 1)
		}
	}
	// One diagonal in the quad and two in the pentagon, each seen from both sides.
	if inner != 6 {
		t.Errorf("%d edges of triangles are inside polygons, want 6", inner)
	}
}

func TestWrittenFindsTheQuadsOfABuilder(t *testing.T) {
	// Two cells of a grid split each way, a hexagon as a fan from a corner and a cap as one round its centre.
	m := render3d.Mesh{Positions: points(0, 0, 1, 0, 2, 0, 0, 1, 1, 1, 2, 1)}
	m.Indices = []uint32{0, 1, 4, 0, 4, 3, 1, 2, 4, 4, 2, 5}
	ring := func(x float64) uint32 {
		base := uint32(len(m.Positions))
		for i := range 6 {
			s, c := math.Sincos(float64(i) * math.Pi / 3)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x + c), Y: float32(s)})
		}
		return base
	}
	b := ring(5)
	for i := uint32(1); i < 5; i++ {
		m.Indices = append(m.Indices, b, b+i, b+i+1)
	}
	b = ring(9)
	m.Positions = append(m.Positions, math3d.Vec3{X: 9})
	for i := range uint32(6) {
		m.Indices = append(m.Indices, b+6, b+i, b+(i+1)%6)
	}
	want := []uint32{4, 4, 6, 3, 3, 3, 3, 3, 3}
	if got := Written(&m); !slices.Equal(got, want) {
		t.Errorf("faces %v, want %v", got, want)
	}
	m.Faces = Written(&m)
	if got := Read(&m).Counts(); !slices.Equal(got, want) {
		t.Errorf("read back as %v, want %v", got, want)
	}

	// The triangles of an octahedron share edges one after the other too, but none is a quad's.
	o := render3d.Mesh{Positions: []math3d.Vec3{{X: 1}, {Y: 1}, {X: -1}, {Y: -1}, {Z: 1}, {Z: -1}}}
	o.Indices = []uint32{0, 1, 4, 1, 2, 4, 2, 3, 4, 3, 0, 4, 1, 0, 5, 2, 1, 5, 3, 2, 5, 0, 3, 5}
	if got := Written(&o); got != nil {
		t.Errorf("an octahedron gets the faces %v", got)
	}
}

func TestReadEndsAFaceAtASeam(t *testing.T) {
	// A quad with corners of its own for each triangle, as flat shading leaves it.
	m := render3d.Mesh{Positions: points(0, 0, 1, 0, 1, 1, 0, 0, 1, 1, 0, 1), UVs: make([]math3d.Vec2, 6), Faces: []uint32{4}}
	if n := Read(&m).Polygons; n != 1 {
		t.Fatalf("%d polygons with one UV at each corner, want 1", n)
	}
	m.UVs[4].X = 0.5
	if n := Read(&m).Polygons; n != 0 {
		t.Fatalf("%d polygons across a texture seam, want none", n)
	}
}
