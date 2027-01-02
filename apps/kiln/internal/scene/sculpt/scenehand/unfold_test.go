package scenehand

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestUnfold lays a folded sheet flat: a corner pulled over its neighbour, and a diagonal turned the wrong way in a quad that is not convex, leave triangles that look down.
func TestUnfold(t *testing.T) {
	const n = 6
	for _, pull := range []math3d.Vec3{{X: 1.4}, {X: 1.2, Y: 1.3}, {X: -1.3, Y: .2}} {
		var m render3d.Mesh
		for y := range n {
			for x := range n {
				m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y)})
				m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			}
		}
		at := func(x, y int) uint32 { return uint32(y*n + x) }
		for y := range n - 1 {
			for x := range n - 1 {
				m.Indices = append(m.Indices, at(x, y), at(x+1, y), at(x+1, y+1), at(x, y), at(x+1, y+1), at(x, y+1))
			}
		}
		m.Positions[at(2, 2)] = m.Positions[at(2, 2)].Add(pull)
		down := func(m render3d.Mesh) (folds int, area float32) {
			for i := 0; i < len(m.Indices); i += 3 {
				a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
				z := b.Sub(a).Cross(c.Sub(a)).Z
				area += z / 2
				if z <= 0 {
					folds++
				}
			}
			return folds, area
		}
		before, _ := down(m)
		got := Unfold(m)
		after, area := down(got)
		if before == 0 || after != 0 {
			t.Errorf("pulled by %v: %d folded triangles of %d, want 0", pull, after, before)
		}
		if area < (n-1)*(n-1)-1e-3 || area > (n-1)*(n-1)+1e-3 {
			t.Errorf("pulled by %v: the sheet covers %g, want %d", pull, area, (n-1)*(n-1))
		}
		again := Unfold(got)
		if len(again.Indices) != len(got.Indices) {
			t.Errorf("pulled by %v: mending a flat sheet changes it", pull)
		}
	}
}

// TestUnfoldCrease gives the bottom of a narrow crease the normal of one of its sides: the other side must not stay dark.
func TestUnfoldCrease(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {Z: 1}, {X: 1, Y: 2, Z: .5}, {X: -1, Y: 2, Z: .5}},
		Normals:   []math3d.Vec3{{X: -.9, Y: .44}, {X: -.9, Y: .44}, {X: -.9, Y: .44}, {X: .9, Y: .44}},
		Indices:   []uint32{0, 1, 2, 1, 0, 3},
	}
	given := m.Normals[0]
	if Unfold(m); m.Normals[0] != given {
		t.Error("the mesh it was given changed")
	}
	u := unfolding{m: m, tris: [][3]uint32{{0, 1, 2}, {1, 0, 3}}}
	u.settle()
	for _, tri := range u.tris {
		if c := u.lies(tri); c < .4 {
			t.Errorf("triangle %v lies %.2f along its normals", tri, c)
		}
	}
}
