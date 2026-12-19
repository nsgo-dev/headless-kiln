package collision

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
	"slices"
)

// Column jitters keep scanlines off the mesh's edges and vertices, which are often on round coordinates, so a ray never crosses a shared edge twice or slips between two triangles.
const (
	jitterY = 1.2345678e-4
	jitterZ = 2.3456789e-4
)

// grid is a solid voxelization: voxel (i, j, k) has its centre at min + (i+0.5, j+0.5+jitterY, k+0.5+jitterZ)*cell and is inside when the mesh winds around that point.
type grid struct {
	min  cadcore.Vec3
	cell float64
	n    [3]int
	in   []bool
	// sum is the 3D prefix sum of in over (n+1)^3 corners, so any box of voxels counts in constant time.
	sum []int32
}

func (g *grid) idx(i, j, k int) int { return i + g.n[0]*(j+g.n[1]*k) }

func (g *grid) centre(i, j, k int) cadcore.Vec3 {
	return cadcore.Vec3{
		X: g.min.X + (float64(i)+0.5)*g.cell,
		Y: g.min.Y + (float64(j)+0.5+jitterY)*g.cell,
		Z: g.min.Z + (float64(k)+0.5+jitterZ)*g.cell,
	}
}

// plane returns the world coordinate of the voxel boundary k along axis a.
func (g *grid) plane(a, k int) float64 { return g.min.Axis(a) + float64(k)*g.cell }

func (g *grid) sumAt(i, j, k int) int32 {
	return g.sum[i+(g.n[0]+1)*(j+(g.n[1]+1)*k)]
}

// count returns the number of inside voxels with lo <= index < hi on every axis.
func (g *grid) count(lo, hi [3]int) int {
	if lo[0] >= hi[0] || lo[1] >= hi[1] || lo[2] >= hi[2] {
		return 0
	}
	s := g.sumAt(hi[0], hi[1], hi[2]) -
		g.sumAt(lo[0], hi[1], hi[2]) - g.sumAt(hi[0], lo[1], hi[2]) - g.sumAt(hi[0], hi[1], lo[2]) +
		g.sumAt(lo[0], lo[1], hi[2]) + g.sumAt(lo[0], hi[1], lo[2]) + g.sumAt(hi[0], lo[1], lo[2]) -
		g.sumAt(lo[0], lo[1], lo[2])
	return int(s)
}

func (g *grid) voxelVolume() float64 { return g.cell * g.cell * g.cell }

// voxelize fills a grid of cubic voxels covering bb, res voxels along its longest side, with the solid that tris enclose. A voxel is inside when the triangles crossing its row on either side of its centre do not cancel, so meshes made of several overlapping closed parts fill their union, and a row through a hole in an open mesh stays empty instead of filling to the end.
func voxelize(tris [][3]cadcore.Vec3, bb cadcore.BBox, res int) *grid {
	ext := bb.Max.Sub(bb.Min)
	longest := max(ext.X, ext.Y, ext.Z)
	g := &grid{cell: longest / float64(res)}
	if !(g.cell > 0) {
		g.cell = 1
	}
	centre := bb.Min.Add(bb.Max).Scale(0.5)
	for a := range 3 {
		g.n[a] = max(1, int(math.Ceil(ext.Axis(a)/g.cell-1e-9)))
		g.min.SetAxis(a, centre.Axis(a)-float64(g.n[a])*g.cell/2)
	}
	nx, ny, nz := g.n[0], g.n[1], g.n[2]
	g.in = make([]bool, nx*ny*nz)

	type crossing struct {
		x    float64
		sign int
	}
	cols := make([][]crossing, ny*nz)
	for _, t := range tris {
		a, b, c := t[0], t[1], t[2]
		d := (b.Y-a.Y)*(c.Z-a.Z) - (b.Z-a.Z)*(c.Y-a.Y)
		if d == 0 {
			continue
		}
		sign := 1
		if d < 0 {
			sign = -1
		}
		lo := func(v float64, axisMin, jit float64) int {
			return max(0, int(math.Ceil((v-axisMin)/g.cell-0.5-jit)))
		}
		hi := func(v float64, axisMin, jit float64, n int) int {
			return min(n-1, int(math.Floor((v-axisMin)/g.cell-0.5-jit)))
		}
		j0, j1 := lo(min(a.Y, b.Y, c.Y), g.min.Y, jitterY), hi(max(a.Y, b.Y, c.Y), g.min.Y, jitterY, ny)
		k0, k1 := lo(min(a.Z, b.Z, c.Z), g.min.Z, jitterZ), hi(max(a.Z, b.Z, c.Z), g.min.Z, jitterZ, nz)
		for k := k0; k <= k1; k++ {
			z := g.min.Z + (float64(k)+0.5+jitterZ)*g.cell
			for j := j0; j <= j1; j++ {
				y := g.min.Y + (float64(j)+0.5+jitterY)*g.cell
				// Barycentric weights of (y, z) in the triangle's projection.
				w0 := ((b.Y-y)*(c.Z-z) - (b.Z-z)*(c.Y-y)) / d
				w1 := ((c.Y-y)*(a.Z-z) - (c.Z-z)*(a.Y-y)) / d
				w2 := 1 - w0 - w1
				if w0 < 0 || w1 < 0 || w2 < 0 {
					continue
				}
				x := w0*a.X + w1*b.X + w2*c.X
				cols[j+ny*k] = append(cols[j+ny*k], crossing{x, sign})
			}
		}
	}
	for ci, cs := range cols {
		if len(cs) == 0 {
			continue
		}
		slices.SortFunc(cs, func(p, q crossing) int {
			if p.x != q.x {
				if p.x < q.x {
					return -1
				}
				return 1
			}
			return p.sign - q.sign
		})
		total := 0
		for _, c := range cs {
			total += c.sign
		}
		j, k := ci%ny, ci/ny
		left, ci2 := 0, 0
		for i := range nx {
			x := g.min.X + (float64(i)+0.5)*g.cell
			for ci2 < len(cs) && cs[ci2].x < x {
				left += cs[ci2].sign
				ci2++
			}
			// Crossings to the right wind with the outward normals' sign; those to the left against it.
			if left != 0 && total-left != 0 {
				g.in[g.idx(i, j, k)] = true
			}
		}
	}

	g.sum = make([]int32, (nx+1)*(ny+1)*(nz+1))
	sx, sy := nx+1, ny+1
	for k := 1; k <= nz; k++ {
		for j := 1; j <= ny; j++ {
			for i := 1; i <= nx; i++ {
				var v int32
				if g.in[g.idx(i-1, j-1, k-1)] {
					v = 1
				}
				at := func(a, b, c int) int32 { return g.sum[a+sx*(b+sy*c)] }
				g.sum[i+sx*(j+sy*k)] = v + at(i-1, j, k) + at(i, j-1, k) + at(i, j, k-1) -
					at(i-1, j-1, k) - at(i-1, j, k-1) - at(i, j-1, k-1) + at(i-1, j-1, k-1)
			}
		}
	}
	return g
}

// distanceTransform returns, for every voxel, the Euclidean distance in voxels from its centre to the centre of the nearest voxel where src is true (+Inf when src has none), by Felzenszwalb and Huttenlocher's separable lower-envelope transform.
func distanceTransform(src []bool, n [3]int) []float64 {
	const inf = 1e20
	d := make([]float64, len(src))
	for i, s := range src {
		if s {
			d[i] = 0
		} else {
			d[i] = inf
		}
	}
	maxN := max(n[0], n[1], n[2])
	f := make([]float64, maxN)
	out := make([]float64, maxN)
	v := make([]int, maxN)
	z := make([]float64, maxN+1)
	pass := func(m int, get func(int) int) {
		for q := range m {
			f[q] = d[get(q)]
		}
		k := 0
		v[0], z[0], z[1] = 0, -inf, inf
		for q := 1; q < m; q++ {
			var s float64
			for {
				p := v[k]
				s = ((f[q] + float64(q*q)) - (f[p] + float64(p*p))) / float64(2*q-2*p)
				if s <= z[k] && k > 0 {
					k--
					continue
				}
				break
			}
			k++
			v[k], z[k], z[k+1] = q, s, inf
		}
		k = 0
		for q := range m {
			for z[k+1] < float64(q) {
				k++
			}
			dq := float64(q - v[k])
			out[q] = dq*dq + f[v[k]]
		}
		for q := range m {
			d[get(q)] = out[q]
		}
	}
	nx, ny, nz := n[0], n[1], n[2]
	for k := range nz {
		for j := range ny {
			pass(nx, func(i int) int { return i + nx*(j+ny*k) })
		}
	}
	for k := range nz {
		for i := range nx {
			pass(ny, func(j int) int { return i + nx*(j+ny*k) })
		}
	}
	for j := range ny {
		for i := range nx {
			pass(nz, func(k int) int { return i + nx*(j+ny*k) })
		}
	}
	for i := range d {
		if d[i] >= inf/2 {
			d[i] = math.Inf(1)
		} else {
			d[i] = math.Sqrt(d[i])
		}
	}
	return d
}

// Close is the morphological closing of src, a grid of n voxels indexed i + n[0]*(j + n[1]*k), by a ball of radius voxels: it fills every gap and concavity the ball cannot enter, so two solid regions less than 2*radius apart are joined, and leaves the rest of src as it is. Voxels outside the grid count as empty, so pad the grid by more than radius to close regions at its edge.
func Close(src []bool, n [3]int, radius float64) []bool {
	near := distanceTransform(src, n)
	dilated := make([]bool, len(src))
	for i, d := range near {
		dilated[i] = d <= radius
	}
	outside := make([]bool, len(src))
	for i, d := range dilated {
		outside[i] = !d
	}
	far := distanceTransform(outside, n)
	out := make([]bool, len(src))
	for i, d := range far {
		out[i] = src[i] || d > radius
	}
	return out
}
