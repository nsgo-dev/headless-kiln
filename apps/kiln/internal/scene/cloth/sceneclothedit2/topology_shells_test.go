package sceneclothedit2

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// cubeMesh appends to m a closed, outward-wound axis-aligned cube of edge size centred on c.
func cubeMesh(m render3d.Mesh, c [3]float32, size float32) render3d.Mesh {
	h := size / 2
	base := uint32(len(m.Positions))
	for k := range 8 {
		x, y, z := c[0]-h, c[1]-h, c[2]-h
		if k&1 != 0 {
			x = c[0] + h
		}
		if k&2 != 0 {
			y = c[1] + h
		}
		if k&4 != 0 {
			z = c[2] + h
		}
		m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y, Z: z})
	}
	quads := [][4]uint32{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}}
	for _, q := range quads {
		m.Indices = append(m.Indices, base+q[0], base+q[1], base+q[2], base+q[0], base+q[2], base+q[3])
	}
	return m
}

// TestTopologyShells checks that AnalyzeTopology counts the connected shells of an object: one for a cube, two for two disjoint cubes listed largest first and, at equal size, in vertex order, each with its triangles, bounds and centroid.
func TestTopologyShells(t *testing.T) {
	one := AnalyzeTopology(WrapSculptAsScene("box", []scenemodel.Part{{Mesh: cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1)}}))["box"]
	if one.Shells != 1 || len(one.ShellList) != 1 || one.ShellList[0].Triangles != 12 || !one.Watertight {
		t.Fatalf("one cube: %+v, want one watertight shell of 12 triangles", one)
	}
	if s := one.ShellList[0]; s.Bounds != (scenecore4.Box{Min: scenecore2.Vec{-0.5, -0.5, -0.5}, Max: scenecore2.Vec{0.5, 0.5, 0.5}}) || s.Centroid != (scenecore2.Vec{0, 0, 0}) {
		t.Errorf("one cube shell = %+v", s)
	}

	m := cubeMesh(render3d.Mesh{}, [3]float32{3, 0, 0}, 1)
	m = cubeMesh(m, [3]float32{0, 0, 0}, 2)
	two := AnalyzeTopology(WrapSculptAsScene("pair", []scenemodel.Part{{Mesh: m}}))["pair"]
	if two.Shells != 2 || len(two.ShellList) != 2 || !two.Watertight {
		t.Fatalf("two cubes: %+v, want two shells, watertight", two)
	}
	// Equal triangle counts: the shell holding the lowest vertex index, the cube at x=3, comes first.
	if a := two.ShellList[0]; a.Triangles != 12 || a.Centroid != (scenecore2.Vec{3, 0, 0}) || a.Bounds.Max != (scenecore2.Vec{3.5, 0.5, 0.5}) {
		t.Errorf("first shell = %+v, want the cube at x=3", a)
	}
	if b := two.ShellList[1]; b.Triangles != 12 || b.Centroid != (scenecore2.Vec{0, 0, 0}) || b.Bounds.Min != (scenecore2.Vec{-1, -1, -1}) {
		t.Errorf("second shell = %+v, want the cube at the origin", b)
	}

	// A cube subdivided into more triangles sorts before a smaller count.
	m3 := cubeMesh(render3d.Mesh{}, [3]float32{3, 0, 0}, 1)
	big := cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1)
	big.Indices = append(big.Indices, big.Indices...)
	off := uint32(len(m3.Positions))
	m3.Positions = append(m3.Positions, big.Positions...)
	for _, i := range big.Indices {
		m3.Indices = append(m3.Indices, off+i)
	}
	three := AnalyzeTopology(WrapSculptAsScene("sorted", []scenemodel.Part{{Mesh: m3}}))["sorted"]
	if three.Shells != 2 || three.ShellList[0].Triangles != 24 || three.ShellList[1].Triangles != 12 {
		t.Errorf("shells = %+v, want the 24-triangle shell first", three.ShellList)
	}
}
