package blendgen

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendvol"
)

// The Remesh modifier's octree modes and its Remove Disconnected flag as Blender saves them.
const (
	OctreeBlocks             = 0
	OctreeSmooth             = 1
	OctreeSharp              = 2
	remeshRemoveDisconnected = 1
)

// remeshMaxScale is the largest scale Blender lets the Remesh modifier keep.
const remeshMaxScale = 0.99

// remeshSharpCut is the least eigenvalue of a cell's normal matrix, the sum of its normals' outer products, that Sharp mode solves along; the directions of smaller ones keep the mass point's position.
const remeshSharpCut = 0.1

// remeshNudge is how far, in cells, each line of the grid that finds where the surface crosses it is moved along the two other axes, in increasing order, so that it passes through no edge or vertex of the mesh.
var remeshNudge = [2]float64{1.234567e-7, 2.345678e-7}

// remeshShift is how far, in cells, Blender's grid sits beyond the centred one along each axis, as its output shows where the mesh has faces or vertices in the grid's planes, such as a sphere centred on it: there it takes the faces on the far side of each plane.
const remeshShift = 1e-5

// remeshCrossing is where a line of the grid crosses a triangle: its coordinate along the line and the triangle's index.
type remeshCrossing struct {
	at  float64
	tri int
}

// remeshCell gathers the crossings on a cell's edges: their sum and count for the mass point, and the sums of the outer products of their normals and of each normal times its offset along itself for Sharp's least squares.
type remeshCell struct {
	sum vec3
	n   int
	nn  [3][3]float64
	nb  vec3
}

func (c *remeshCell) add(p, n vec3) {
	c.sum = add3(c.sum, p)
	c.n++
	d := dot3(n, p)
	for i := range 3 {
		for j := range 3 {
			c.nn[i][j] += n[i] * n[j]
		}
		c.nb[i] += n[i] * d
	}
}

// RemeshOctree is the Remesh modifier's Blocks, Smooth and Sharp modes, mode OctreeBlocks, OctreeSmooth or OctreeSharp, dual contouring as Ju, Losasso, Schaefer and Warren describe it in "Dual Contouring of Hermite Data" (2002) on a uniform grid. The grid is a cube 2^depth cells wide, the mesh's largest extent divided by scale, centred on its bounds but for remeshShift. A grid corner is inside when the row along X from it crosses the triangles an odd number of times beyond it; each grid edge whose ends differ gets a quad joining the vertices of its four cells, facing out. The crossing on an edge is the first triangle's among those it crosses, and a cell's points are those on its twelve edges, whether their ends differ or not. Blocks puts each vertex at its cell's centre, Smooth at the mean of its points, and Sharp at the point nearest that mean that best fits the planes through the points along their faces' normals, solved only along the directions in which the normals' outer products sum to at least remeshSharpCut, or at that mean when the point is more than sharpness cells outside its cell along any axis. Vertices come in the octree's order, faces by their first cell. Remove Disconnected then drops each piece whose face count plus one is below removeBelow times the largest piece's; a removeBelow of 0 keeps them all.
func RemeshOctree(m *blend.Mesh, mode, depth int64, scale, sharpness, removeBelow float64) (*blend.Mesh, error) {
	if depth < 1 || depth > 24 {
		return nil, fmt.Errorf("octree depth %d is not evaluated", depth)
	}
	if !(scale > 0) {
		return nil, fmt.Errorf("scale %g is not evaluated", scale)
	}
	var tris [][3]vec3
	var normals []vec3
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for f := range m.Faces() {
		for _, t := range m.Triangles(f) {
			tri := [3]vec3{f64(m.Positions[m.CornerVerts[t[0]]]), f64(m.Positions[m.CornerVerts[t[1]]]), f64(m.Positions[m.CornerVerts[t[2]]])}
			tris = append(tris, tri)
			normals = append(normals, norm3(cross3(sub3(tri[1], tri[0]), sub3(tri[2], tri[0]))))
			for _, p := range tri {
				for a := range 3 {
					lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
				}
			}
		}
	}
	out := &blend.Mesh{}
	if len(tris) == 0 {
		return out, nil
	}
	size := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	if !(size > 0) {
		return out, nil
	}
	cells := 1 << depth
	width := size / min(scale, remeshMaxScale)
	h := width / float64(cells)
	var origin vec3
	for a := range 3 {
		origin[a] = (lo[a]+hi[a])/2 - width/2 + remeshShift*h
	}
	// The triangles in grid space, where corners are at whole coordinates.
	for n, t := range tris {
		for c := range 3 {
			tris[n][c] = scale3(sub3(t[c], origin), 1/h)
		}
	}
	// lines holds the crossings of every line along each axis, rows those along X sorted for deciding inside.
	rows := map[[2]int][]float64{}
	lines := [3]map[[2]int][]remeshCrossing{{}, {}, {}}
	count := 0
	for ti, t := range tris {
		for a := range 3 {
			u, v := (a+1)%3, (a+2)%3
			if u > v {
				u, v = v, u
			}
			perm := [3]vec3{{t[0][a], t[0][u], t[0][v]}, {t[1][a], t[1][u], t[1][v]}, {t[2][a], t[2][u], t[2][v]}}
			u0, u1 := max(0, int(math.Floor(min(perm[0][1], perm[1][1], perm[2][1])))), min(cells, int(math.Ceil(max(perm[0][1], perm[1][1], perm[2][1]))))
			v0, v1 := max(0, int(math.Floor(min(perm[0][2], perm[1][2], perm[2][2])))), min(cells, int(math.Ceil(max(perm[0][2], perm[1][2], perm[2][2]))))
			if count += (u1 - u0 + 1) * (v1 - v0 + 1); count > blendvol.MaxVoxels {
				return nil, fmt.Errorf("octree depth %d runs more lines of the grid through the mesh than kiln evaluates, %d; lower it", depth, blendvol.MaxVoxels)
			}
			for j := u0; j <= u1; j++ {
				for k := v0; k <= v1; k++ {
					if x, ok := blendvol.RowCrossing(perm, float64(j)+remeshNudge[0], float64(k)+remeshNudge[1]); ok {
						lines[a][[2]int{j, k}] = append(lines[a][[2]int{j, k}], remeshCrossing{x, ti})
						if a == 0 {
							rows[[2]int{j, k}] = append(rows[[2]int{j, k}], x)
						}
					}
				}
			}
		}
	}
	for _, xs := range rows {
		slices.Sort(xs)
	}
	inside := func(p [3]int) bool {
		xs := rows[[2]int{p[1], p[2]}]
		n, _ := slices.BinarySearchFunc(xs, float64(p[0]), func(x, i float64) int {
			if x > i {
				return 1
			}
			return -1
		})
		return (len(xs)-n)%2 == 1
	}
	// Each grid edge the surface crosses: the cells around it take the crossing, and a quad joins them where its ends differ.
	type edge struct {
		axis   int
		corner [3]int
		in     bool
	}
	type extra struct {
		axis   int
		corner [3]int
		p, n   vec3
	}
	var quads []edge
	var extras []extra
	acc := map[[3]int]*remeshCell{}
	around := func(axis int, corner [3]int) [4][3]int {
		u, v := (axis+1)%3, (axis+2)%3
		if u > v {
			u, v = v, u
		}
		var cs [4][3]int
		// From the lowest cell, counterclockwise in the two other axes.
		for n, d := range [4][2]int{{1, 1}, {0, 1}, {0, 0}, {1, 0}} {
			c := corner
			c[u] -= d[0]
			c[v] -= d[1]
			cs[n] = c
		}
		return cs
	}
	for a := range 3 {
		u, v := (a+1)%3, (a+2)%3
		if u > v {
			u, v = v, u
		}
		keys := make([][2]int, 0, len(lines[a]))
		for k := range lines[a] {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(x, y [2]int) int { return cmp.Or(cmp.Compare(x[0], y[0]), cmp.Compare(x[1], y[1])) })
		for _, key := range keys {
			hits := lines[a][key]
			slices.SortStableFunc(hits, func(x, y remeshCrossing) int { return cmp.Or(cmp.Compare(x.at, y.at), cmp.Compare(x.tri, y.tri)) })
			// The edges with a crossing in them, or within rounding of their ends.
			var segs []int
			for _, c := range hits {
				segs = append(segs, int(math.Ceil(c.at))-1)
				if r := math.Round(c.at); math.Abs(c.at-r) < 1e-6 {
					segs = append(segs, int(r)-1, int(r))
				}
			}
			slices.Sort(segs)
			segs = slices.Compact(segs)
			for _, s := range segs {
				if s < 0 || s >= cells {
					continue
				}
				var c0, c1 [3]int
				c0[a], c0[u], c0[v] = s, key[0], key[1]
				c1 = c0
				c1[a]++
				in0, in1 := inside(c0), inside(c1)
				best := -1
				for n, c := range hits {
					if c.at > float64(s) && c.at <= float64(s+1) && (best < 0 || c.tri < hits[best].tri) {
						best = n
					}
				}
				if best < 0 {
					if in0 == in1 {
						continue
					}
					// A crossing just past an end, where rounding put it.
					for n, c := range hits {
						d := min(math.Abs(c.at-float64(s)), math.Abs(c.at-float64(s+1)))
						if best < 0 || d < min(math.Abs(hits[best].at-float64(s)), math.Abs(hits[best].at-float64(s+1))) {
							best = n
						}
					}
				}
				hit := hits[best]
				p := vec3{float64(c0[0]), float64(c0[1]), float64(c0[2])}
				p[a] = min(max(hit.at, float64(s)), float64(s+1))
				if in0 == in1 {
					extras = append(extras, extra{a, c0, p, normals[hit.tri]})
					continue
				}
				quads = append(quads, edge{a, c0, in0})
				for _, c := range around(a, c0) {
					if acc[c] == nil {
						acc[c] = &remeshCell{}
					}
					acc[c].add(p, normals[hit.tri])
				}
			}
		}
	}
	for _, e := range extras {
		for _, c := range around(e.axis, e.corner) {
			if acc[c] != nil {
				acc[c].add(e.p, e.n)
			}
		}
	}
	order := make([][3]int, 0, len(acc))
	for c := range acc {
		order = append(order, c)
	}
	slices.SortFunc(order, mortonCompare)
	index := make(map[[3]int]int32, len(order))
	for n, c := range order {
		index[c] = int32(n)
		var p vec3
		switch mode {
		case OctreeBlocks:
			p = vec3{float64(c[0]) + 0.5, float64(c[1]) + 0.5, float64(c[2]) + 0.5}
		case OctreeSmooth:
			p = scale3(acc[c].sum, 1/float64(acc[c].n))
		default:
			p = acc[c].sharp(c, sharpness)
		}
		p = add3(origin, scale3(p, h))
		out.Positions = append(out.Positions, [3]float32{float32(p[0]), float32(p[1]), float32(p[2])})
	}
	slices.SortStableFunc(quads, func(x, y edge) int {
		return cmp.Or(mortonCompare(around(x.axis, x.corner)[0], around(y.axis, y.corner)[0]), cmp.Compare(x.axis, y.axis))
	})
	for _, e := range quads {
		cs := around(e.axis, e.corner)
		q := [4]int32{index[cs[0]], index[cs[1]], index[cs[2]], index[cs[3]]}
		// q runs from the lowest cell counterclockwise about +axis for X and Z and about -axis for Y, the two other axes in increasing order not being right-handed with Y. Blender starts each face facing -axis at its lowest cell and lists one facing +axis the other way round from its last.
		if e.axis != 1 {
			q[1], q[3] = q[3], q[1]
		}
		if e.in {
			q[0], q[1], q[2], q[3] = q[3], q[2], q[1], q[0]
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.CornerVerts = append(out.CornerVerts, q[:]...)
	}
	if len(out.CornerVerts) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	if removeBelow > 0 {
		out = remeshKeepPieces(out, removeBelow)
	}
	return out, nil
}

// sharp is the point nearest the cell's mass point that best fits the planes through its points, solved along the eigenvectors of its normal matrix whose eigenvalues are at least remeshSharpCut, or the mass point when that point lies more than sharpness cells outside its cell along any axis, as Blender's Sharpness does.
func (c *remeshCell) sharp(cell [3]int, sharpness float64) vec3 {
	mp := scale3(c.sum, 1/float64(c.n))
	var r vec3
	for i := range 3 {
		r[i] = c.nb[i] - dot3(c.nn[i], mp)
	}
	vals, vecs := symEigen3(c.nn)
	p := mp
	for k := range 3 {
		if vals[k] >= remeshSharpCut {
			p = add3(p, scale3(vecs[k], dot3(vecs[k], r)/vals[k]))
		}
	}
	for a := range 3 {
		if lo := float64(cell[a]); p[a] < lo-sharpness || p[a] > lo+1+sharpness {
			return mp
		}
	}
	return p
}

// symEigen3 returns the eigenvalues and unit eigenvectors of the symmetric matrix m, by Jacobi rotations.
func symEigen3(m [3][3]float64) ([3]float64, [3]vec3) {
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 50 {
		off := m[0][1]*m[0][1] + m[0][2]*m[0][2] + m[1][2]*m[1][2]
		if off < 1e-30 {
			break
		}
		for _, pq := range [3][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			if m[p][q] == 0 {
				continue
			}
			theta := (m[q][q] - m[p][p]) / (2 * m[p][q])
			t := math.Copysign(1, theta) / (math.Abs(theta) + math.Sqrt(theta*theta+1))
			c := 1 / math.Sqrt(t*t+1)
			s := t * c
			for k := range 3 {
				mkp, mkq := m[k][p], m[k][q]
				m[k][p], m[k][q] = c*mkp-s*mkq, s*mkp+c*mkq
			}
			for k := range 3 {
				mpk, mqk := m[p][k], m[q][k]
				m[p][k], m[q][k] = c*mpk-s*mqk, s*mpk+c*mqk
			}
			for k := range 3 {
				vkp, vkq := v[k][p], v[k][q]
				v[k][p], v[k][q] = c*vkp-s*vkq, s*vkp+c*vkq
			}
		}
	}
	var vecs [3]vec3
	for k := range 3 {
		vecs[k] = vec3{v[0][k], v[1][k], v[2][k]}
	}
	return [3]float64{m[0][0], m[1][1], m[2][2]}, vecs
}

// mortonCompare orders cells as an octree visits them: by the highest bit in which they differ, X's before Y's before Z's at each level.
func mortonCompare(a, b [3]int) int {
	axis, top := -1, -1
	for i := range 3 {
		if d := uint(a[i] ^ b[i]); d != 0 {
			if t := bits.Len(d); t > top {
				axis, top = i, t
			}
		}
	}
	if axis < 0 {
		return 0
	}
	return cmp.Compare(a[axis], b[axis])
}

// remeshKeepPieces keeps the pieces of m, joined through shared vertices, whose face count plus one is at least below times the largest piece's face count, with their vertices and faces in order.
func remeshKeepPieces(m *blend.Mesh, below float64) *blend.Mesh {
	parent := make([]int32, len(m.Positions))
	for i := range parent {
		parent[i] = int32(i)
	}
	var find func(int32) int32
	find = func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a + 1; c < b; c++ {
			if x, y := find(m.CornerVerts[a]), find(m.CornerVerts[c]); x != y {
				parent[x] = y
			}
		}
	}
	faces := map[int32]int{}
	largest := 0
	for f := range m.Faces() {
		a, _ := m.Face(f)
		r := find(m.CornerVerts[a])
		faces[r]++
		largest = max(largest, faces[r])
	}
	keep := func(v int32) bool { return float64(faces[find(v)]+1) >= below*float64(largest) }
	out := &blend.Mesh{}
	remap := make([]int32, len(m.Positions))
	for v, p := range m.Positions {
		remap[v] = -1
		if keep(int32(v)) {
			remap[v] = int32(len(out.Positions))
			out.Positions = append(out.Positions, p)
		}
	}
	for f := range m.Faces() {
		a, b := m.Face(f)
		if !keep(m.CornerVerts[a]) {
			continue
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		for _, v := range m.CornerVerts[a:b] {
			out.CornerVerts = append(out.CornerVerts, remap[v])
		}
	}
	if len(out.CornerVerts) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	return out
}
