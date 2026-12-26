package bedrock

import (
	"image"
	"math"
)

// voxelGrid is a bone's surface as solid voxels of edge cell, on a lattice of multiples of cell so neighbouring bones' cubes line up.
type voxelGrid struct {
	origin Vec3
	cell   float64
	dims   [3]int
	occ    []bool
	// color is each surface voxel's linear colour, taken from the triangle nearest its centre.
	color []([4]float64)
	dist  []float64
}

type voxelBox struct{ lo, hi [3]int }

func (g *voxelGrid) idx(i, j, k int) int { return i + g.dims[0]*(j+g.dims[1]*k) }

func (g *voxelGrid) in(i, j, k int) bool {
	return i >= 0 && j >= 0 && k >= 0 && i < g.dims[0] && j < g.dims[1] && k < g.dims[2]
}

func (g *voxelGrid) solid(c [3]int) bool {
	return g.in(c[0], c[1], c[2]) && g.occ[g.idx(c[0], c[1], c[2])]
}

func (g *voxelGrid) corner(c [3]int) Vec3 {
	return round4v(Vec3{g.origin[0] + float64(c[0])*g.cell, g.origin[1] + float64(c[1])*g.cell, g.origin[2] + float64(c[2])*g.cell})
}

// flatness is the extent along an axis, in voxels, up to which a triangle lies flat on it: well above the rounding of a turned face and below what inset moves it by.
const flatness = 1e-5

// inset returns t's corners moved a little against its normal: a face lying on a lattice plane belongs to the voxels behind it, not to those on both sides.
func inset(t *Tri, cell float64) [3]Vec3 {
	nrm := cross(sub(t.P[1], t.P[0]), sub(t.P[2], t.P[0]))
	l := length(nrm)
	if l == 0 {
		return t.P
	}
	in := scale(nrm, -cell*1e-4/l)
	return [3]Vec3{add(t.P[0], in), add(t.P[1], in), add(t.P[2], in)}
}

// voxelize marks the voxels tris pass through, fills what they enclose and colours the surface.
func voxelize(tris []Tri, cell float64, tex []*image.NRGBA) *voxelGrid {
	lo := Vec3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := Vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t.P {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
		// The voxels behind a face flat on an axis may lie past every corner, as those under a floor do.
		in := inset(&t, cell)
		for a := range 3 {
			if max(t.P[0][a], t.P[1][a], t.P[2][a])-min(t.P[0][a], t.P[1][a], t.P[2][a]) <= flatness*cell {
				lo[a], hi[a] = min(lo[a], in[0][a]), max(hi[a], in[0][a])
			}
		}
	}
	g := &voxelGrid{cell: cell}
	for a := range 3 {
		g.origin[a] = math.Floor(lo[a]/cell+1e-9) * cell
		g.dims[a] = max(1, int(math.Ceil((hi[a]-g.origin[a])/cell-1e-9)))
	}
	n := g.dims[0] * g.dims[1] * g.dims[2]
	g.occ = make([]bool, n)
	g.color = make([][4]float64, n)
	g.dist = make([]float64, n)
	for i := range g.dist {
		g.dist[i] = math.Inf(1)
	}
	surface := make([]bool, n)
	half := cell / 2
	for ti := range tris {
		t := &tris[ti]
		p := inset(t, cell)
		var c0, c1 [3]int
		for a := range 3 {
			mn, mx := min(p[0][a], p[1][a], p[2][a]), max(p[0][a], p[1][a], p[2][a])
			c0[a] = max(0, int(math.Floor((mn-g.origin[a])/cell)))
			c1[a] = min(g.dims[a]-1, int(math.Floor((mx-g.origin[a])/cell)))
		}
		for k := c0[2]; k <= c1[2]; k++ {
			for j := c0[1]; j <= c1[1]; j++ {
				for i := c0[0]; i <= c1[0]; i++ {
					ctr := Vec3{g.origin[0] + (float64(i)+0.5)*cell, g.origin[1] + (float64(j)+0.5)*cell, g.origin[2] + (float64(k)+0.5)*cell}
					if !triBoxOverlap(p, ctr, half) {
						continue
					}
					id := g.idx(i, j, k)
					w := closestOnTri(ctr, t.P[0], t.P[1], t.P[2])
					d := sub(baryPoint(&t.P, w), ctr)
					if dd := dot(d, d); dd < g.dist[id] {
						g.dist[id] = dd
						g.color[id] = t.color(tex, w)
					}
					surface[id] = true
				}
			}
		}
	}
	// Flood the outside from the border; whatever it cannot reach is inside.
	outside := make([]bool, n)
	var stack [][3]int
	push := func(i, j, k int) {
		if !g.in(i, j, k) {
			return
		}
		id := g.idx(i, j, k)
		if surface[id] || outside[id] {
			return
		}
		outside[id] = true
		stack = append(stack, [3]int{i, j, k})
	}
	for k := range g.dims[2] {
		for j := range g.dims[1] {
			for i := range g.dims[0] {
				if i == 0 || j == 0 || k == 0 || i == g.dims[0]-1 || j == g.dims[1]-1 || k == g.dims[2]-1 {
					push(i, j, k)
				}
			}
		}
	}
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		push(c[0]-1, c[1], c[2])
		push(c[0]+1, c[1], c[2])
		push(c[0], c[1]-1, c[2])
		push(c[0], c[1]+1, c[2])
		push(c[0], c[1], c[2]-1)
		push(c[0], c[1], c[2]+1)
	}
	for i := range g.occ {
		g.occ[i] = !outside[i]
	}
	return g
}

// boxes merges the solid voxels greedily into boxes: from each voxel not yet covered, in x, then y, then z order, as far along x as the run goes, then y and z as far as whole rows and slabs stay solid and uncovered.
func (g *voxelGrid) boxes() []voxelBox {
	used := make([]bool, len(g.occ))
	free := func(i, j, k int) bool { id := g.idx(i, j, k); return g.occ[id] && !used[id] }
	var out []voxelBox
	for k := range g.dims[2] {
		for j := range g.dims[1] {
			for i := range g.dims[0] {
				if !free(i, j, k) {
					continue
				}
				x1 := i + 1
				for x1 < g.dims[0] && free(x1, j, k) {
					x1++
				}
				y1 := j + 1
			rows:
				for y1 < g.dims[1] {
					for x := i; x < x1; x++ {
						if !free(x, y1, k) {
							break rows
						}
					}
					y1++
				}
				z1 := k + 1
			slabs:
				for z1 < g.dims[2] {
					for y := j; y < y1; y++ {
						for x := i; x < x1; x++ {
							if !free(x, y, z1) {
								break slabs
							}
						}
					}
					z1++
				}
				for z := k; z < z1; z++ {
					for y := j; y < y1; y++ {
						for x := i; x < x1; x++ {
							used[g.idx(x, y, z)] = true
						}
					}
				}
				out = append(out, voxelBox{lo: [3]int{i, j, k}, hi: [3]int{x1, y1, z1}})
			}
		}
	}
	return out
}

// faceHidden reports whether every voxel beyond face f of b is solid, so the face never shows.
func (g *voxelGrid) faceHidden(b voxelBox, f int) bool {
	fn := faceNormal[f]
	lo, hi := b.lo, b.hi
	if fn.sign > 0 {
		lo[fn.axis], hi[fn.axis] = b.hi[fn.axis], b.hi[fn.axis]+1
	} else {
		lo[fn.axis], hi[fn.axis] = b.lo[fn.axis]-1, b.lo[fn.axis]
	}
	for k := lo[2]; k < hi[2]; k++ {
		for j := lo[1]; j < hi[1]; j++ {
			for i := lo[0]; i < hi[0]; i++ {
				if !g.solid([3]int{i, j, k}) {
					return false
				}
			}
		}
	}
	return true
}

// colorAt is the colour of the voxel behind point p of face f, or of the surface voxel nearest it.
func (g *voxelGrid) colorAt(p Vec3, f int) [4]float64 {
	fn := faceNormal[f]
	p[fn.axis] -= float64(fn.sign) * g.cell / 2
	var c [3]int
	for a := range 3 {
		c[a] = min(max(int(math.Floor((p[a]-g.origin[a])/g.cell)), 0), g.dims[a]-1)
	}
	if id := g.idx(c[0], c[1], c[2]); g.occ[id] && !math.IsInf(g.dist[id], 1) {
		return g.color[id]
	}
	// An enclosed voxel showing on a face: take the nearest surface voxel's colour.
	best, bd := [4]float64{1, 1, 1, 1}, math.MaxInt
	for k := range g.dims[2] {
		for j := range g.dims[1] {
			for i := range g.dims[0] {
				id := g.idx(i, j, k)
				if math.IsInf(g.dist[id], 1) {
					continue
				}
				d := (i-c[0])*(i-c[0]) + (j-c[1])*(j-c[1]) + (k-c[2])*(k-c[2])
				if d < bd {
					best, bd = g.color[id], d
				}
			}
		}
	}
	return best
}

// triBoxOverlap is Akenine-Möller's separating axis test of a triangle against the cube of half edge h around c.
func triBoxOverlap(tri [3]Vec3, c Vec3, h float64) bool {
	v := [3]Vec3{sub(tri[0], c), sub(tri[1], c), sub(tri[2], c)}
	e := [3]Vec3{sub(v[1], v[0]), sub(v[2], v[1]), sub(v[0], v[2])}
	for a := range 3 {
		if min(v[0][a], v[1][a], v[2][a]) > h || max(v[0][a], v[1][a], v[2][a]) < -h {
			return false
		}
	}
	n := cross(e[0], e[1])
	if r, s := h*(math.Abs(n[0])+math.Abs(n[1])+math.Abs(n[2])), dot(n, v[0]); math.Abs(s) > r {
		return false
	}
	for _, ed := range e {
		for a := range 3 {
			var axis Vec3
			axis[a] = 1
			ax := cross(axis, ed)
			p0, p1, p2 := dot(ax, v[0]), dot(ax, v[1]), dot(ax, v[2])
			r := h * (math.Abs(ax[0]) + math.Abs(ax[1]) + math.Abs(ax[2]))
			if min(p0, p1, p2) > r || max(p0, p1, p2) < -r {
				return false
			}
		}
	}
	return true
}
