package gnmesh

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
)

// UV Unwrap's Method menu, as it numbers its items; Minimum Stretch (2) is not evaluated.
const (
	unwrapAngleBased = 0
	unwrapConformal  = 1
)

// uvIsland is one island UV Unwrap lays out: its faces and the UVs of their corners in turn, in metres before packing.
type uvIsland struct {
	faces []int32
	uv    [][2]float64
}

// uvUnwrap is UV Unwrap: the selected faces are cut into islands along the Seam edges, the edges where the selection ends and the edges that do not join exactly two selected faces; Angle Based lays each out from its ABF++ angles (sceneuvabf), falling back to LSCM where they do not converge, and Conformal by LSCM. With Fill Holes, every boundary loop of an island but its longest in 3D is closed by a fan to the loop's centroid while it is laid out, so a tube opens into a ring, as observed in Blender 5.2. Each island is turned so its smallest bounding rectangle is axis-aligned and the islands are placed in the unit square by PackUVIslands with Rotate on, so their placement shares that packer's gaps. As observed there, an island without a boundary, such as a closed mesh without seams, and every corner of an unselected face are at (0, 0, 0). Angle Based islands come within a fraction of a degree of Blender's; Blender's Conformal layouts are not an exact LSCM of the same triangles and come within about 2°, its filled holes are not filled the way kiln fills them, leaving a tube's corners up to about 8° off, and without Fill Holes it lays out an island with several boundaries in a shape of its own.
func uvUnwrap(x *gn.Exec) error {
	method, err := x.Single("Method", gn.TMenu)
	if err != nil {
		return err
	}
	abf := false
	switch mode := method.Int(0); mode {
	case unwrapAngleBased:
		abf = true
	case unwrapConformal:
	default:
		return fmt.Errorf("UV Unwrap method %d is not evaluated", mode)
	}
	margin, err := x.Single("Margin", gn.TFloat)
	if err != nil {
		return err
	}
	fill, err := x.Single("Fill Holes", gn.TBool)
	if err != nil {
		return err
	}
	fs, err := x.Fields(gn.TBool, "Selection", "Seam")
	if err != nil {
		return err
	}
	x.SetField("UV", gn.FromInput(gn.TVector, meshInput{t: gn.TVector, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		sel, err := c.On(gn.Face).EvalFull(fs[0])
		if err != nil {
			return nil, err
		}
		seam, err := c.On(gn.Edge).EvalFull(fs[1])
		if err != nil {
			return nil, err
		}
		m := t.m
		islands := unwrapIslands(t, sel, seam, fill.Bool(0), abf)
		faces := make([][][][2]float64, len(islands))
		for i, is := range islands {
			pts, _, _ := sceneuvpack.OrientMinRect(is.uv)
			for _, f := range is.faces {
				n := int(m.FaceOffsets[f+1] - m.FaceOffsets[f])
				faces[i] = append(faces[i], pts[:n])
				pts = pts[n:]
			}
		}
		packed := PackUVIslands(faces, PackOptions{Margin: float64(margin.Float(0)), Rotate: true, Max: [2]float64{1, 1}})
		out := gn.NewArray(gn.TVector, len(m.CornerVerts))
		for i, is := range islands {
			for j, f := range is.faces {
				for k, p := range packed[i][j] {
					out.SetVec(int(m.FaceOffsets[f])+k, gn.Vec3{X: float32(p[0]), Y: float32(p[1])})
				}
			}
		}
		return toContext(c, out, gn.Corner)
	}}))
	return nil
}

// unwrapIslands lays out each island of the faces sel selects, cut along the edges seam marks, in metres, leaving out the islands without a boundary.
func unwrapIslands(t *topo, sel, seam *gn.Array, fill, abf bool) []uvIsland {
	m := t.m
	nf := m.Faces()
	next := func(k int32) int32 {
		f := t.cornerFace[k]
		if k+1 == m.FaceOffsets[f+1] {
			return m.FaceOffsets[f]
		}
		return k + 1
	}
	// An edge joins the faces on it when it is no seam and exactly two selected faces share it; the corners of a vertex on either side of it are then one island vertex.
	faces := newUnion(nf)
	corners := newUnion(len(m.CornerVerts))
	for e, cs := range t.edgeCorners {
		if seam.Bool(e) {
			continue
		}
		var on []int32
		for _, k := range cs {
			if f := t.cornerFace[k]; sel.Bool(int(f)) && m.FaceOffsets[f+1]-m.FaceOffsets[f] >= 3 {
				on = append(on, k)
			}
		}
		if len(on) != 2 {
			continue
		}
		faces.join(t.cornerFace[on[0]], t.cornerFace[on[1]])
		a0, a1 := on[0], next(on[0])
		b0, b1 := on[1], next(on[1])
		if m.CornerVerts[a0] == m.CornerVerts[b1] {
			corners.join(a0, b1)
			corners.join(a1, b0)
		} else {
			corners.join(a0, b0)
			corners.join(a1, b1)
		}
	}
	bm := m.ToBlend()
	ps := positions(m)
	byRoot := map[int32]int{}
	var groups [][]int32
	for f := range nf {
		if !sel.Bool(f) || m.FaceOffsets[f+1]-m.FaceOffsets[f] < 3 {
			continue
		}
		r := faces.find(int32(f))
		g, ok := byRoot[r]
		if !ok {
			g = len(groups)
			byRoot[r] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], int32(f))
	}
	var out []uvIsland
	for _, g := range groups {
		if is, ok := unwrapIsland(m, unwrapTriangles(m, bm.Triangles), ps, corners, g, fill, abf); ok {
			out = append(out, is)
		}
	}
	return out
}

// unwrapTriangles cuts each face into the triangles UV Unwrap lays out: a quad on its 0-2 diagonal when that is shorter in 3D, in float32, and otherwise on its 1-3 one; other faces as drawn. Observed in Blender 5.2 by unwrapping quad meshes through the node and the same meshes triangulated each way: on a bent grid this split matches its Angle Based layout to 1e-7 where either fixed diagonal leaves it 0.3% to 0.6% off, and on a tube of isosceles trapezoids, whose diagonals are equally long, the 1-3 split comes within 0.24% where the 0-2 one is 3% off.
func unwrapTriangles(m *gn.Mesh, draw func(f int) [][3]int32) func(f int) [][3]int32 {
	ps := m.Positions()
	return func(f int) [][3]int32 {
		a := m.FaceOffsets[f]
		if m.FaceOffsets[f+1]-a != 4 {
			return draw(f)
		}
		dist := func(i, j int32) float32 {
			p, q := ps.Vec(int(m.CornerVerts[a+i])), ps.Vec(int(m.CornerVerts[a+j]))
			x, y, z := q.X-p.X, q.Y-p.Y, q.Z-p.Z
			// The conversions keep each product rounded to float32, so no architecture fuses them and equal diagonals stay equal.
			return float32(x*x) + float32(y*y) + float32(z*z)
		}
		if dist(0, 2) < dist(1, 3) {
			return [][3]int32{{a, a + 1, a + 2}, {a, a + 2, a + 3}}
		}
		return [][3]int32{{a, a + 1, a + 3}, {a + 1, a + 2, a + 3}}
	}
}

// unwrapIsland lays out the island of faces fs, its vertices the classes of corners, or reports false when it has no boundary.
func unwrapIsland(m *gn.Mesh, triangles func(f int) [][3]int32, ps [][3]float64, corners union, fs []int32, fill, abf bool) (uvIsland, bool) {
	local := map[int32]int{}
	var pos [][3]float64
	var is uvIsland
	var vertOf []int
	for _, f := range fs {
		for k := m.FaceOffsets[f]; k < m.FaceOffsets[f+1]; k++ {
			r := corners.find(k)
			v, ok := local[r]
			if !ok {
				v = len(pos)
				local[r] = v
				pos = append(pos, ps[m.CornerVerts[k]])
			}
			vertOf = append(vertOf, v)
		}
	}
	var tris [][3]int
	for _, f := range fs {
		for _, tr := range triangles(int(f)) {
			tris = append(tris, [3]int{local[corners.find(tr[0])], local[corners.find(tr[1])], local[corners.find(tr[2])]})
		}
	}
	loops := boundaryLoops(tris)
	if len(loops) == 0 {
		return uvIsland{}, false
	}
	if fill && len(loops) > 1 {
		keep, best := 0, -1.0
		for i, l := range loops {
			per := 0.0
			for j, v := range l {
				per += norm3(sub3(pos[l[(j+1)%len(l)]], pos[v]))
			}
			if per > best {
				keep, best = i, per
			}
		}
		for i, l := range loops {
			if i == keep {
				continue
			}
			var cen [3]float64
			for _, v := range l {
				for a := range 3 {
					cen[a] += pos[v][a] / float64(len(l))
				}
			}
			c := len(pos)
			pos = append(pos, cen)
			for j, v := range l {
				tris = append(tris, [3]int{l[(j+1)%len(l)], v, c})
			}
		}
	}
	uvs, _ := sceneuvabf.UnwrapDisk(pos, tris, abf)
	is.faces = fs
	is.uv = make([][2]float64, len(vertOf))
	for i, v := range vertOf {
		is.uv[i] = uvs[v]
	}
	return is, true
}

// boundaryLoops are the loops of the edges of tris that only one of them has, each in the direction its triangle runs it, in the order of the triangles.
func boundaryLoops(tris [][3]int) [][]int {
	count := map[[2]int]int{}
	for _, tr := range tris {
		for k := range 3 {
			a, b := tr[k], tr[(k+1)%3]
			count[[2]int{min(a, b), max(a, b)}]++
		}
	}
	var order [][2]int
	out := map[int][]int{}
	for _, tr := range tris {
		for k := range 3 {
			a, b := tr[k], tr[(k+1)%3]
			if count[[2]int{min(a, b), max(a, b)}] == 1 {
				order = append(order, [2]int{a, b})
				out[a] = append(out[a], b)
			}
		}
	}
	used := map[[2]int]bool{}
	var loops [][]int
	for _, e := range order {
		if used[e] {
			continue
		}
		var l []int
		for a, b := e[0], e[1]; !used[[2]int{a, b}]; {
			used[[2]int{a, b}] = true
			l = append(l, a)
			nb := -1
			for _, c := range out[b] {
				if !used[[2]int{b, c}] {
					nb = c
					break
				}
			}
			if nb < 0 {
				break
			}
			a, b = b, nb
		}
		loops = append(loops, l)
	}
	return loops
}

func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func norm3(a [3]float64) float64 { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }
