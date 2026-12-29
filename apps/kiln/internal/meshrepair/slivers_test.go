package meshrepair

import (
	"math"
	"slices"
	"testing"
)

// closedEdges reports whether every edge of tris has one triangle on each side.
func closedEdges(tris [][3]int32) bool {
	n := map[[2]int32]int{}
	for _, t := range tris {
		for k := range 3 {
			n[[2]int32{t[k], t[(k+1)%3]}]++
		}
	}
	for e, c := range n {
		if c != 1 || n[[2]int32{e[1], e[0]}] != 1 {
			return false
		}
	}
	return true
}

// TestDissolveKeepsTheSurfaceClosed gives a closed tetrahedron a point on one of its edges, which leaves a triangle without area beside it, and another point a hair from a corner. The slivers must go, with the surface still closed, its volume the tetrahedron's and no triangle left without area; dropping them instead opens it. The point on the edge splits it where more than three triangles meet at it, and goes where only three do.
func TestDissolveKeepsTheSurfaceClosed(t *testing.T) {
	pos := [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0.4, 0, 0}, {1e-10, 1e-10, 0}, {0.5, 0.3, 0}, {0.2, 0.3, 0}}
	// Face 0-1-3 keeps its edge 0-1 whole, and the triangle 0-4-1 fills the slit up to the edge's point 4, which the face 0-2-1 has; point 5 is next to corner 0.
	rest := [][3]int32{{5, 4, 0}, {0, 4, 1}, {0, 2, 5}, {0, 1, 3}, {1, 2, 3}, {2, 0, 3}}
	for _, c := range []struct {
		name   string
		face   [][3]int32
		splits bool
	}{
		{"a crowded point", [][3]int32{{5, 2, 7}, {2, 6, 7}, {2, 1, 6}, {1, 4, 6}, {4, 7, 6}, {4, 5, 7}}, true},
		{"a point of three triangles", [][3]int32{{2, 1, 5}, {5, 1, 4}}, false},
	} {
		tris := append(slices.Clone(rest), c.face...)
		if !closedEdges(tris) {
			t.Fatalf("%s: the test's own surface is open", c.name)
		}
		verts := make([][3]int32, len(tris))
		next := int32(0)
		for i := range tris {
			// Every triangle has corners of its own, as with flat shading.
			verts[i] = [3]int32{next, next + 1, next + 2}
			next += 3
		}
		splits := 0
		s := &Slivers{Pos: pos, Tris: tris, Verts: verts, MinArea: 1e-10, Split: func(a, b int32, f float64, p int32) int32 {
			splits++
			if math.Abs(f-0.4) > 1e-9 && math.Abs(f-0.6) > 1e-9 {
				t.Errorf("%s: point %d splits its edge at %g, want 0.4 from one end", c.name, p, f)
			}
			next++
			return next - 1
		}}
		r := s.Dissolve()
		if !closedEdges(r.Tris) {
			t.Fatalf("%s: the surface is open: %v", c.name, r.Tris)
		}
		if r.Kept != 0 || r.Removed == 0 || (splits > 0) != c.splits {
			t.Errorf("%s: removed %d, kept %d, split %d; want every sliver gone and an edge split: %v", c.name, r.Removed, r.Kept, splits, c.splits)
		}
		vol := 0.0
		for _, p := range r.Tris {
			vol += signedVolume(pos[p[0]], pos[p[1]], pos[p[2]])
			if a := length(cross(sub(pos[p[1]], pos[p[0]]), sub(pos[p[2]], pos[p[0]]))) / 2; a < 1e-10 {
				t.Errorf("%s: triangle %v has area %g", c.name, p, a)
			}
		}
		if want := signedVolume(pos[0], pos[2], pos[1]) + signedVolume(pos[0], pos[1], pos[3]) + signedVolume(pos[1], pos[2], pos[3]) + signedVolume(pos[2], pos[0], pos[3]); math.Abs(vol-want) > 1e-5*math.Abs(want) {
			t.Errorf("%s: volume %g, want %g", c.name, vol, want)
		}
	}
}

// TestDissolveAtAnOpenEdge drops a triangle without area on the rim of an open sheet, and keeps it when the rim goes on in another mesh.
func TestDissolveAtAnOpenEdge(t *testing.T) {
	pos := [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0.5, 0, 0}}
	tris := [][3]int32{{0, 1, 2}, {0, 3, 1}}
	split := func(a, b int32, f float64, p int32) int32 { return p }
	open := (&Slivers{Pos: pos, Tris: tris, Verts: tris, MinArea: 1e-10, Split: split}).Dissolve()
	if len(open.Tris) != 1 || open.Removed != 1 || open.Kept != 0 {
		t.Errorf("open sheet: %+v, want the sliver on its rim dropped", open)
	}
	// The sliver's neighbour is in another mesh too, so there is nothing to fold it into.
	alone := &Slivers{Pos: pos, Tris: tris[1:], Verts: tris[1:], MinArea: 1e-10, Split: split}
	if r := alone.Dissolve(); len(r.Tris) != 0 || r.Removed != 1 {
		t.Errorf("a sliver on its own: %+v, want it dropped", r)
	}
	alone.Border = func(a, b int32) bool { return true }
	if r := alone.Dissolve(); len(r.Tris) != 1 || r.Kept != 1 {
		t.Errorf("a sliver between other meshes: %+v, want it kept", r)
	}
}
