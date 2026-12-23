// Package blendvol holds the dense scalar volume grids Blender's volume modifiers and Remesh make and mesh: the fog volume of a closed mesh, trilinear resampling, and the surface where a grid crosses a value. Written from the Blender manual (Modeling > Modifiers > Generate > Mesh to Volume, Volume to Mesh and Remesh) and the grids and meshes Blender 5.2 evaluates for blendgen's fixtures, without reference to Blender's or OpenVDB's source code.
package blendvol

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

type vec3 = [3]float64

func add3(a, b vec3) vec3           { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub3(a, b vec3) vec3           { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale3(a vec3, s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }
func dot3(a, b vec3) float64        { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func len3(a vec3) float64           { return math.Sqrt(dot3(a, a)) }

func cross3(a, b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// Grid is a scalar volume grid in its volume object's space: a value at each voxel centre (i, j, k)·VoxelSize for i, j and k from Min up to Min + Size - 1, x fastest, and Outside everywhere else.
type Grid struct {
	VoxelSize float64
	Min, Size [3]int
	Values    []float32
	// Outside is the value of every voxel beyond the grid's box, 0 for the modifiers' grids.
	Outside float32
}

// At returns the value at voxel (i, j, k), Outside beyond the grid's box.
func (g *Grid) At(i, j, k int) float32 {
	i, j, k = i-g.Min[0], j-g.Min[1], k-g.Min[2]
	if i < 0 || j < 0 || k < 0 || i >= g.Size[0] || j >= g.Size[1] || k >= g.Size[2] {
		return g.Outside
	}
	return g.Values[(k*g.Size[1]+j)*g.Size[0]+i]
}

// Sample returns the grid's value at p, interpolated trilinearly between the voxel centres around it.
func (g *Grid) Sample(p vec3) float32 {
	var c [3]int
	var t [3]float64
	for a := range 3 {
		x := p[a] / g.VoxelSize
		f := math.Floor(x)
		c[a], t[a] = int(f), x-f
	}
	var v float64
	for n := range 8 {
		w := 1.0
		var d [3]int
		for a := range 3 {
			if n>>a&1 == 1 {
				d[a], w = 1, w*t[a]
			} else {
				w *= 1 - t[a]
			}
		}
		if w != 0 {
			v += w * float64(g.At(c[0]+d[0], c[1]+d[1], c[2]+d[2]))
		}
	}
	return float32(v)
}

// FogVolume returns the fog volume of the closed surface tris in index space: density times the depth inside over band, in voxels, up to density, and 0 outside.
func FogVolume(tris [][3]vec3, band float64, density float32) (*Grid, error) {
	g, err := boxAround(tris, 0)
	if err != nil || len(tris) == 0 {
		return g, err
	}
	g.Values = make([]float32, g.Size[0]*g.Size[1]*g.Size[2])
	inside := insideVoxels(g, tris)
	depth := nearestDistance(g, tris, band, inside)
	const vs = 1
	// The density ramps up over the band, at least a voxel wide, or over the depth of the deepest voxel when the mesh is thinner.
	band = max(band, vs)
	deepest := 0.0
	for n, d := range depth {
		if inside[n] {
			deepest = max(deepest, min(d, band))
		}
	}
	for n := range g.Values {
		if inside[n] {
			g.Values[n] = density * float32(min(1, depth[n]/deepest))
		}
	}
	return g, nil
}

// SignedDistance returns the signed distance from each voxel centre within band of the closed surface tris, in index space, to its nearest triangle, negative inside, over the voxels within band of tris' bounds; a voxel beyond band holds -band inside and band outside, and near reports which voxels are within it. An open surface has no inside, so its distances are all positive.
func SignedDistance(tris [][3]vec3, band float64) (g *Grid, near []bool, err error) {
	if g, err = boxAround(tris, band); err != nil || len(tris) == 0 {
		return g, nil, err
	}
	n := g.Size[0] * g.Size[1] * g.Size[2]
	g.Values = make([]float32, n)
	inside := insideVoxels(g, tris)
	dist := nearestDistance(g, tris, band, nil)
	near = make([]bool, n)
	for i, d := range dist {
		near[i] = d < band
		v := float32(min(d, band))
		if inside[i] {
			v = -v
		}
		g.Values[i] = v
	}
	return g, near, nil
}

// boxAround returns a grid of voxel size 1, without values, over the voxel centres within pad of tris' bounds.
func boxAround(tris [][3]vec3, pad float64) (*Grid, error) {
	g := &Grid{VoxelSize: 1}
	if len(tris) == 0 {
		return g, nil
	}
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	for a := range 3 {
		g.Min[a] = int(math.Floor(lo[a] - pad))
		g.Size[a] = int(math.Ceil(hi[a]+pad)) - g.Min[a] + 1
	}
	return g, CheckVoxels(g.Size)
}

// centre is the position of voxel (i, j, k) of g, counted from g.Min, in index space.
func (g *Grid) centre(i, j, k int) vec3 {
	return vec3{float64(g.Min[0] + i), float64(g.Min[1] + j), float64(g.Min[2] + k)}
}

// insideVoxels reports which voxel centres of g, a grid of voxel size 1, are inside the closed surface tris: those beyond an odd number of the surface's crossings of their row along X, the rows nudged off edges and vertices.
func insideVoxels(g *Grid, tris [][3]vec3) []bool {
	nx, ny, nz := g.Size[0], g.Size[1], g.Size[2]
	inside := make([]bool, nx*ny*nz)
	const nudgeY, nudgeZ = 1.234567e-7, 2.345678e-7
	rows := make([][]float64, ny*nz)
	for _, t := range tris {
		tlo, thi := vec3{min(t[0][1], t[1][1], t[2][1]), min(t[0][2], t[1][2], t[2][2])}, vec3{max(t[0][1], t[1][1], t[2][1]), max(t[0][2], t[1][2], t[2][2])}
		j0, j1 := max(0, int(math.Floor(tlo[0]))-g.Min[1]), min(ny-1, int(math.Ceil(thi[0]))-g.Min[1])
		k0, k1 := max(0, int(math.Floor(tlo[1]))-g.Min[2]), min(nz-1, int(math.Ceil(thi[1]))-g.Min[2])
		for k := k0; k <= k1; k++ {
			for j := j0; j <= j1; j++ {
				c := g.centre(0, j, k)
				if x, ok := RowCrossing(t, c[1]+nudgeY, c[2]+nudgeZ); ok {
					rows[k*ny+j] = append(rows[k*ny+j], x)
				}
			}
		}
	}
	for r, xs := range rows {
		if len(xs) < 2 {
			continue
		}
		slices.Sort(xs)
		for i := range nx {
			n, _ := slices.BinarySearch(xs, float64(g.Min[0]+i))
			inside[r*nx+i] = n%2 == 1
		}
	}
	return inside
}

// nearestDistance returns the distance from each voxel centre of g, a grid of voxel size 1, to the nearest of tris within band of it, +Inf beyond; with want, only the voxels it holds are measured.
func nearestDistance(g *Grid, tris [][3]vec3, band float64, want []bool) []float64 {
	nx, ny := g.Size[0], g.Size[1]
	dist := make([]float64, nx*ny*g.Size[2])
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	for _, t := range tris {
		var r [2][3]int
		for a := range 3 {
			l, h := min(t[0][a], t[1][a], t[2][a])-band, max(t[0][a], t[1][a], t[2][a])+band
			r[0][a], r[1][a] = max(0, int(math.Floor(l))-g.Min[a]), min(g.Size[a]-1, int(math.Ceil(h))-g.Min[a])
		}
		for k := r[0][2]; k <= r[1][2]; k++ {
			for j := r[0][1]; j <= r[1][1]; j++ {
				for i := r[0][0]; i <= r[1][0]; i++ {
					n := (k*ny+j)*nx + i
					if want != nil && !want[n] {
						continue
					}
					if d := PointTriangle(g.centre(i, j, k), t); d < dist[n] {
						dist[n] = d
					}
				}
			}
		}
	}
	return dist
}

// MaxVoxels is the most voxels a grid kiln makes holds, about half a gigabyte as Mesh to Volume makes it.
const MaxVoxels = 1 << 25

// CheckVoxels is an error when a grid of size voxels would hold more than MaxVoxels.
func CheckVoxels(size [3]int) error {
	if n := float64(size[0]) * float64(size[1]) * float64(size[2]); n > MaxVoxels {
		return fmt.Errorf("its grid of %dx%dx%d voxels is more than kiln makes, %d; raise the voxel size", size[0], size[1], size[2], MaxVoxels)
	}
	return nil
}

// RowCrossing returns where the line through (y, z) along X crosses triangle t, and false when it misses it.
func RowCrossing(t [3]vec3, y, z float64) (float64, bool) {
	var w [3]float64
	for e := range 3 {
		a, b := t[(e+1)%3], t[(e+2)%3]
		w[e] = (b[1]-a[1])*(z-a[2]) - (b[2]-a[2])*(y-a[1])
	}
	if !(w[0] >= 0 && w[1] >= 0 && w[2] >= 0) && !(w[0] <= 0 && w[1] <= 0 && w[2] <= 0) {
		return 0, false
	}
	s := w[0] + w[1] + w[2]
	if s == 0 {
		return 0, false
	}
	return (w[0]*t[0][0] + w[1]*t[1][0] + w[2]*t[2][0]) / s, true
}

// PointTriangle returns the distance from p to the nearest point of triangle t.
func PointTriangle(p vec3, t [3]vec3) float64 {
	a, b, c := t[0], t[1], t[2]
	ab, ac, ap := sub3(b, a), sub3(c, a), sub3(p, a)
	d1, d2 := dot3(ab, ap), dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return len3(ap)
	}
	bp := sub3(p, b)
	d3, d4 := dot3(ab, bp), dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return len3(bp)
	}
	if vc := d1*d4 - d3*d2; vc <= 0 && d1 >= 0 && d3 <= 0 {
		return len3(sub3(p, add3(a, scale3(ab, d1/(d1-d3)))))
	}
	cp := sub3(p, c)
	d5, d6 := dot3(ab, cp), dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return len3(cp)
	}
	if vb := d5*d2 - d1*d6; vb <= 0 && d2 >= 0 && d6 <= 0 {
		return len3(sub3(p, add3(a, scale3(ac, d2/(d2-d6)))))
	}
	if va := d3*d6 - d5*d4; va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return len3(sub3(p, add3(b, scale3(sub3(c, b), (d4-d3)/((d4-d3)+(d5-d6))))))
	}
	n := cross3(ab, ac)
	l := len3(n)
	if l == 0 {
		return len3(ap)
	}
	return math.Abs(dot3(ap, n)) / l
}

// Coord returns the voxel the n-th of the grid's values is at.
func (g *Grid) Coord(n int) [3]int {
	return [3]int{g.Min[0] + n%g.Size[0], g.Min[1] + n/g.Size[0]%g.Size[1], g.Min[2] + n/(g.Size[0]*g.Size[1])}
}

// Near returns a grid of 1 at each voxel within reach[a] voxels along each axis a of one of g's voxels whose value is not Outside, its box g's grown by reach, and 0 elsewhere.
func (g *Grid) Near(reach [3]int) *Grid {
	out := &Grid{VoxelSize: g.VoxelSize}
	for a := range 3 {
		out.Min[a], out.Size[a] = g.Min[a]-reach[a], g.Size[a]+2*reach[a]
	}
	if len(g.Values) == 0 {
		out.Size = [3]int{}
		return out
	}
	out.Values = make([]float32, out.Size[0]*out.Size[1]*out.Size[2])
	for n := range out.Values {
		c := out.Coord(n)
		if g.At(c[0], c[1], c[2]) != g.Outside {
			out.Values[n] = 1
		}
	}
	// A box of reach about each voxel is the same as reach along each axis in turn.
	stride := [3]int{1, out.Size[0], out.Size[0] * out.Size[1]}
	line := make([]float32, max(out.Size[0], out.Size[1], out.Size[2]))
	for a := range 3 {
		r := reach[a]
		if r == 0 {
			continue
		}
		for n := range out.Values {
			c := out.Coord(n)
			if c[a] != out.Min[a] {
				continue
			}
			for i := range out.Size[a] {
				line[i] = out.Values[n+i*stride[a]]
			}
			last := -1 << 30
			for i := range out.Size[a] {
				if line[i] != 0 {
					last = i
				}
				if i-last <= r {
					out.Values[n+i*stride[a]] = 1
				}
			}
			last = 1 << 30
			for i := out.Size[a] - 1; i >= 0; i-- {
				if line[i] != 0 {
					last = i
				}
				if last-i <= r {
					out.Values[n+i*stride[a]] = 1
				}
			}
		}
	}
	return out
}

// Extent is the largest number of voxels the grid's non-zero voxels span along an axis, from the first centre to the last.
func (g *Grid) Extent() int {
	lo, hi := g.Size, [3]int{-1, -1, -1}
	n := 0
	for k := range g.Size[2] {
		for j := range g.Size[1] {
			for i := range g.Size[0] {
				if g.Values[n] != 0 {
					c := [3]int{i, j, k}
					for a := range 3 {
						lo[a], hi[a] = min(lo[a], c[a]), max(hi[a], c[a])
					}
				}
				n++
			}
		}
	}
	return max(0, hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
}

// Resample returns the grid sampled trilinearly at voxel size vs over the same bounds.
func (g *Grid) Resample(vs float64) (*Grid, error) {
	out := &Grid{VoxelSize: vs, Outside: g.Outside}
	if len(g.Values) == 0 {
		return out, nil
	}
	for a := range 3 {
		lo, hi := float64(g.Min[a])*g.VoxelSize, float64(g.Min[a]+g.Size[a]-1)*g.VoxelSize
		out.Min[a] = int(math.Floor(lo / vs))
		out.Size[a] = int(math.Ceil(hi/vs)) - out.Min[a] + 1
	}
	if err := CheckVoxels(out.Size); err != nil {
		return nil, err
	}
	out.Values = make([]float32, out.Size[0]*out.Size[1]*out.Size[2])
	n := 0
	for k := range out.Size[2] {
		for j := range out.Size[1] {
			for i := range out.Size[0] {
				out.Values[n] = g.Sample(vec3{float64(out.Min[0]+i) * vs, float64(out.Min[1]+j) * vs, float64(out.Min[2]+k) * vs})
				n++
			}
		}
	}
	return out, nil
}

// Surface returns the mesh of the surface where the grid crosses iso, a voxel at iso counting as inside, placed by xf. A cell the surface passes through in more than one sheet, where inside corners meet only across a face's diagonal or the cell's own, gets a vertex for each sheet: inside corners are joined along the cell's edges, outside ones also across its faces.
func (g *Grid) Surface(iso float32, xf blend.Mat4) *blend.Mesh {
	return g.dual(iso).mesh(xf)
}

// dualMesh is the surface Surface makes, before it is placed: a vertex for each sheet of each cell the surface passes through, in the grid's space, and a quad for each edge between voxels on either side of it.
type dualMesh struct {
	points []vec3
	// cells holds the cell of each vertex, named by its lowest voxel.
	cells [][3]int
	quads [][4]int32
}

// mesh places the surface by xf.
func (d *dualMesh) mesh(xf blend.Mat4) *blend.Mesh {
	out := &blend.Mesh{}
	for _, p := range d.points {
		q := xf.Point(p)
		out.Positions = append(out.Positions, [3]float32{float32(q[0]), float32(q[1]), float32(q[2])})
	}
	for _, q := range d.quads {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.CornerVerts = append(out.CornerVerts, q[:]...)
	}
	if len(out.CornerVerts) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	return out
}

// dual returns the surface where the grid crosses iso, unplaced.
func (g *Grid) dual(iso float32) *dualMesh {
	d := &dualMesh{}
	if len(g.Values) == 0 {
		return d
	}
	vs := g.VoxelSize
	in := func(i, j, k int) bool { return g.At(i, j, k) >= iso }
	// Cells are named by their lowest voxel and run one past the grid on every side, where the values are 0.
	lo, hi := [3]int{g.Min[0] - 1, g.Min[1] - 1, g.Min[2] - 1}, [3]int{g.Min[0] + g.Size[0], g.Min[1] + g.Size[1], g.Min[2] + g.Size[2]}
	type sheet struct {
		cell  [3]int
		sheet int
	}
	verts := map[sheet]int32{}
	// vertex returns the vertex of cell c on the sheet that crosses its edge between corners a and b.
	vertex := func(c [3]int, a, b int) int32 {
		var vals [8]float32
		var inside [8]bool
		for n := range 8 {
			vals[n] = g.At(c[0]+n&1, c[1]+n>>1&1, c[2]+n>>2&1)
			inside[n] = vals[n] >= iso
		}
		label := cornerSheets(inside)
		id := func(a, b int) int {
			if !inside[a] {
				a, b = b, a
			}
			return label[a]*8 + label[b]
		}
		want := id(a, b)
		if v, ok := verts[sheet{c, want}]; ok {
			return v
		}
		var sum vec3
		count := 0
		for _, e := range cellEdges {
			a, b := e[0], e[1]
			if inside[a] == inside[b] || id(a, b) != want {
				continue
			}
			pa := vec3{float64(c[0]+a&1) * vs, float64(c[1]+a>>1&1) * vs, float64(c[2]+a>>2&1) * vs}
			pb := vec3{float64(c[0]+b&1) * vs, float64(c[1]+b>>1&1) * vs, float64(c[2]+b>>2&1) * vs}
			t := float64((iso - vals[a]) / (vals[b] - vals[a]))
			sum = add3(sum, add3(pa, scale3(sub3(pb, pa), t)))
			count++
		}
		d.points = append(d.points, scale3(sum, 1/float64(count)))
		d.cells = append(d.cells, c)
		verts[sheet{c, want}] = int32(len(d.points) - 1)
		return verts[sheet{c, want}]
	}
	// quad adds the face across the edge from voxel v to its neighbour along axis, between the four cells around the edge, facing from the inside voxel to the outside one.
	quad := func(v [3]int, axis int, flip bool) {
		u, w := (axis+1)%3, (axis+2)%3
		var q [4]int32
		for n, dd := range [4][2]int{{1, 1}, {0, 1}, {0, 0}, {1, 0}} {
			c := v
			c[u] -= dd[0]
			c[w] -= dd[1]
			a := dd[0]<<u | dd[1]<<w
			q[n] = vertex(c, a, a|1<<axis)
		}
		if flip {
			q[1], q[3] = q[3], q[1]
		}
		d.quads = append(d.quads, q)
	}
	for k := lo[2]; k <= hi[2]; k++ {
		for j := lo[1]; j <= hi[1]; j++ {
			for i := lo[0]; i <= hi[0]; i++ {
				here := in(i, j, k)
				for axis, next := range [3][3]int{{i + 1, j, k}, {i, j + 1, k}, {i, j, k + 1}} {
					if next[axis] <= hi[axis] && here != in(next[0], next[1], next[2]) {
						quad([3]int{i, j, k}, axis, !here)
					}
				}
			}
		}
	}
	return d
}

// cellEdges are the twelve edges of a cell, by the corners they join, each corner numbered by its offset's bits x, y, z.
var cellEdges = [12][2]int{{0, 1}, {2, 3}, {4, 5}, {6, 7}, {0, 2}, {1, 3}, {4, 6}, {5, 7}, {0, 4}, {1, 5}, {2, 6}, {3, 7}}

// cornerSheets labels the corners of a cell by the part of the cell they lie in: inside corners joined along the cell's edges, outside ones along its edges and across its faces. The sheet crossing an edge is named by the labels of its two corners.
func cornerSheets(inside [8]bool) [8]int {
	var label [8]int
	for n := range label {
		label[n] = -1
	}
	next := 0
	for n := range 8 {
		if label[n] >= 0 {
			continue
		}
		label[n] = next
		stack := []int{n}
		for len(stack) > 0 {
			a := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for b := range 8 {
				bits := bitsSet(a ^ b)
				if label[b] < 0 && inside[b] == inside[a] && (bits == 1 || bits == 2 && !inside[a]) {
					label[b] = next
					stack = append(stack, b)
				}
			}
		}
		next++
	}
	return label
}

func bitsSet(x int) int { return x&1 + x>>1&1 + x>>2&1 }
