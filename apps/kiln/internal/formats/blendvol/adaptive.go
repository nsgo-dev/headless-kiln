package blendvol

// Adaptive meshing as Blender's Remesh modifier meshes a voxel remesh with Adaptivity. Written from the topology safety conditions of octree simplification in Ju, Losasso, Schaefer and Warren, "Dual Contouring of Hermite Data" (SIGGRAPH 2002), and from the meshes the openvdb Python module bundled with Blender 5.2 returns from FloatGrid.convertToPolygons, driven as a black box, without reference to Blender's or OpenVDB's source code.

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// adaptiveLeaf is the size, in cells, of the aligned blocks merging never crosses: OpenVDB's leaf nodes.
const adaptiveLeaf = 8

// adaptiveFlat is how short, in the grid's units, a voxel's central difference is when it has no direction, so that its cells merge only at Adaptivity 1.
const adaptiveFlat = 1e-7

// AdaptiveSurface returns Surface's mesh with the vertices of neighbouring cells merged where the surface is flat enough, as adaptivity, from 0 to 1, allows. Cells merge in aligned blocks of 2, 4 and 8 cells along each axis, never across a multiple of 8, each block only when its eight half-size blocks have merged, and a block's cells take one vertex at the mean of their own. A block merges when its corners, at its size apart, cross the surface the way its cells do: no face of the block has only diagonal corners alike, the corners make one sheet, and the voxel halfway along each edge of the block, at the centre of each face and at its centre is on the side of one of the corners it lies between, as Ju et al. simplify an octree. Below Adaptivity 1 it must also be flat: the central differences of the grid at the lowest voxel of each of its cells, as directions, must all be within 1 − adaptivity of one another as dot products, and one too short to have a direction is within none. A cell with more than one sheet merges with nothing. Each quad of Surface then joins the vertices of the four cells around it, a triangle where two are one vertex and nothing where fewer than three are left. OpenVDB also moves the vertices of some triangles that face the other way, by up to a voxel; these keep their mean.
func (g *Grid) AdaptiveSurface(iso float32, adaptivity float64, xf blend.Mat4) *blend.Mesh {
	d := g.dual(iso)
	if !(adaptivity > 0) || len(d.points) == 0 {
		return d.mesh(xf)
	}
	in := func(v [3]int) bool { return g.At(v[0], v[1], v[2]) >= iso }
	cellVerts := map[[3]int][]int32{}
	for v, c := range d.cells {
		cellVerts[c] = append(cellVerts[c], int32(v))
	}
	// The cells of each leaf, leaves and cells in the order of their first vertex.
	leaves := map[[3]int][][3]int{}
	var order [][3]int
	for v, c := range d.cells {
		if cellVerts[c][0] != int32(v) {
			continue
		}
		l := [3]int{floorTo(c[0], adaptiveLeaf), floorTo(c[1], adaptiveLeaf), floorTo(c[2], adaptiveLeaf)}
		if _, ok := leaves[l]; !ok {
			order = append(order, l)
		}
		leaves[l] = append(leaves[l], c)
	}
	normals := map[[3]int]vec3{}
	normal := func(c [3]int) vec3 {
		if n, ok := normals[c]; ok {
			return n
		}
		var n vec3
		for a := range 3 {
			p, m := c, c
			p[a]++
			m[a]--
			n[a] = float64(g.At(p[0], p[1], p[2])-g.At(m[0], m[1], m[2])) / 2
		}
		if l := len3(n); l > adaptiveFlat {
			n = scale3(n, 1/l)
		} else {
			n = vec3{}
		}
		normals[c] = n
		return n
	}
	flat := func(cells [][3]int) bool {
		if adaptivity >= 1 {
			return true
		}
		ns := make([]vec3, len(cells))
		for i, c := range cells {
			ns[i] = normal(c)
		}
		for i := range ns {
			for j := i + 1; j < len(ns); j++ {
				if dot3(ns[i], ns[j]) < 1-adaptivity {
					return false
				}
			}
		}
		return true
	}
	region := make([]int32, len(d.points))
	var points []vec3
	// emit makes the cells' vertices one, at their mean.
	emit := func(cells [][3]int) {
		var sum vec3
		n := 0
		for _, c := range cells {
			for _, v := range cellVerts[c] {
				sum = add3(sum, d.points[v])
				region[v] = int32(len(points))
				n++
			}
		}
		points = append(points, scale3(sum, 1/float64(n)))
	}
	// merge reports whether the cells of the block of size s at b, those listed, make one vertex, giving the vertices of those that do not theirs.
	var merge func(b [3]int, s int, cells [][3]int) bool
	merge = func(b [3]int, s int, cells [][3]int) bool {
		if len(cells) == 0 {
			return true
		}
		if s == 1 {
			if len(cellVerts[cells[0]]) == 1 {
				return true
			}
			for _, v := range cellVerts[cells[0]] {
				region[v] = int32(len(points))
				points = append(points, d.points[v])
			}
			return false
		}
		h := s / 2
		var kids [8][][3]int
		for _, c := range cells {
			n := 0
			for a := range 3 {
				if c[a] >= b[a]+h {
					n |= 1 << a
				}
			}
			kids[n] = append(kids[n], c)
		}
		var whole [8]bool
		all := true
		for n := range 8 {
			kb := b
			for a := range 3 {
				kb[a] += h * (n >> a & 1)
			}
			whole[n] = merge(kb, h, kids[n])
			all = all && whole[n]
		}
		if all && blockSafe(in, b, s) && flat(cells) {
			return true
		}
		for n := range 8 {
			if whole[n] && len(kids[n]) > 0 {
				emit(kids[n])
			}
		}
		return false
	}
	for _, l := range order {
		cells := leaves[l]
		if merge(l, adaptiveLeaf, cells) {
			emit(cells)
		}
	}
	out := &blend.Mesh{}
	for _, p := range points {
		q := xf.Point(p)
		out.Positions = append(out.Positions, [3]float32{float32(q[0]), float32(q[1]), float32(q[2])})
	}
	for _, q := range d.quads {
		var f [4]int32
		n := 0
		for _, v := range q {
			r := region[v]
			dup := false
			for _, x := range f[:n] {
				dup = dup || x == r
			}
			if !dup {
				f[n] = r
				n++
			}
		}
		if n < 3 {
			continue
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.CornerVerts = append(out.CornerVerts, f[:n]...)
	}
	if len(out.CornerVerts) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	return out
}

// blockSafe reports whether the block of s cells along each axis from voxel b, with in telling each voxel's side, crosses the surface at its corners as its cells do.
func blockSafe(in func([3]int) bool, b [3]int, s int) bool {
	h := s / 2
	at := func(x, y, z int) bool { return in([3]int{b[0] + x*h, b[1] + y*h, b[2] + z*h}) }
	// Positions in the block are counted in half blocks, 0 to 2, a corner's from its number's bits.
	bit := func(n, a int) int { return n >> a & 1 }
	var corner [8]bool
	for n := range 8 {
		corner[n] = at(2*bit(n, 0), 2*bit(n, 1), 2*bit(n, 2))
	}
	// No face with only its diagonal corners alike.
	for a := range 3 {
		for side := range 2 {
			var f []int
			for n := range 8 {
				if bit(n, a) == side {
					f = append(f, n)
				}
			}
			if corner[f[0]] == corner[f[3]] && corner[f[1]] == corner[f[2]] && corner[f[0]] != corner[f[1]] {
				return false
			}
		}
	}
	// One sheet.
	label := cornerSheets(corner)
	sheet := -1
	for _, e := range cellEdges {
		a, c := e[0], e[1]
		if corner[a] == corner[c] {
			continue
		}
		if !corner[a] {
			a, c = c, a
		}
		if id := label[a]*8 + label[c]; sheet < 0 {
			sheet = id
		} else if id != sheet {
			return false
		}
	}
	// The voxels halfway along the edges, at the faces' centres and at the centre each on the side of a corner around them.
	for x := range 3 {
		for y := range 3 {
			for z := range 3 {
				mid := [3]int{x, y, z}
				if x != 1 && y != 1 && z != 1 {
					continue
				}
				v := at(x, y, z)
				ok := false
				for n := range 8 {
					near := true
					for a := range 3 {
						near = near && (mid[a] == 1 || mid[a] == 2*bit(n, a))
					}
					ok = ok || near && corner[n] == v
				}
				if !ok {
					return false
				}
			}
		}
	}
	return true
}

// floorTo rounds x down to a multiple of n.
func floorTo(x, n int) int {
	return int(math.Floor(float64(x)/float64(n))) * n
}
