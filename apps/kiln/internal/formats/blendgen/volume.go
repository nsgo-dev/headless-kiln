package blendgen

// Volume grids as Blender's Mesh to Volume and Volume to Mesh modifiers make and mesh them. This file was written from the Blender manual (Modeling > Modifiers > Generate > Mesh to Volume and Volume to Mesh) and from the grids' transforms and the meshes Blender 5.2 evaluates for testdata/gen/make_volume.py, without reference to Blender's or OpenVDB's source code.

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Grid is a scalar volume grid in its volume object's space: a value at each voxel centre (i, j, k)·VoxelSize for i, j and k from Min up to Min + Size - 1, x fastest, and 0 everywhere else.
type Grid struct {
	VoxelSize float64
	Min, Size [3]int
	Values    []float32
}

// at returns the value at voxel (i, j, k), 0 outside the grid.
func (g *Grid) at(i, j, k int) float32 {
	i, j, k = i-g.Min[0], j-g.Min[1], k-g.Min[2]
	if i < 0 || j < 0 || k < 0 || i >= g.Size[0] || j >= g.Size[1] || k >= g.Size[2] {
		return 0
	}
	return g.Values[(k*g.Size[1]+j)*g.Size[0]+i]
}

// sample returns the grid's value at p, interpolated trilinearly between the voxel centres around it.
func (g *Grid) sample(p vec3) float32 {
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
			v += w * float64(g.at(c[0]+d[0], c[1]+d[1], c[2]+d[2]))
		}
	}
	return float32(v)
}

// The modifiers' resolution modes, in DNA order, and Volume to Mesh's smooth shading flag.
const (
	meshToVolumeAmount = 0
	meshToVolumeSize   = 1

	volumeToMeshGrid   = 0
	volumeToMeshAmount = 1
	volumeToMeshSize   = 2

	volumeToMeshSmooth = 1
)

// ErrOpenVDB is the error for a volume whose grids are read from an OpenVDB file, which kiln cannot read until NSGo Game has an OpenVDB reader (https://github.com/nsgo-dev/nsgo-game/issues/4791).
var ErrOpenVDB = errors.New("its grids come from an OpenVDB file, which kiln does not read yet (https://github.com/nsgo-dev/nsgo-game/issues/4791)")

// VolumeGrid returns the density grid of volume object v as its modifiers make it, in v's space: a Mesh to Volume modifier makes it from its mesh, replacing the volume's own grids. A volume without a file or modifiers is empty; one whose grid comes from its OpenVDB file is ErrOpenVDB, and another modifier, such as Volume Displace, an error naming it.
func VolumeGrid(v *blend.Object) (*Grid, error) {
	var g *Grid
	for _, md := range v.Modifiers {
		if !md.Viewport {
			continue
		}
		if md.Kind != "meshtovolume" {
			return nil, fmt.Errorf("its %s modifier %q is not evaluated", md.Kind, md.Name)
		}
		var err error
		if g, err = MeshToVolume(v, md); err != nil {
			return nil, err
		}
	}
	switch {
	case g != nil:
		return g, nil
	case v.Volume != nil && v.Volume.File == "" && !v.Volume.Packed:
		return &Grid{VoxelSize: 1}, nil
	}
	return nil, ErrOpenVDB
}

// MeshToVolume is Blender's Mesh to Volume modifier on volume object v: the fog volume of the mesh of the modifier's object, placed in v's space. Each voxel inside the mesh takes the density times its distance from the surface over the interior band width, up to the density, the band at least a voxel wide and, in a mesh thinner than it, as deep as the deepest voxel; voxels outside are 0. The voxel size is the modifier's, or the length of the diagonal of the mesh's own bounding box, turned into v's space, over the voxel amount. A voxel is inside when a ray from it crosses the surface an odd number of times, so the mesh should be closed. The object's mesh is taken without its modifiers.
func MeshToVolume(v *blend.Object, md blend.Modifier) (*Grid, error) {
	val := md.Value
	src := md.Objects["object"]
	if src == nil || src.Mesh == nil || len(src.Mesh.Positions) == 0 {
		return &Grid{VoxelSize: 1}, nil
	}
	inv, ok := v.World.Inverse()
	if !ok {
		return nil, errors.New("the volume's transform has no inverse")
	}
	xf := inv.Mul(src.World)
	m := src.Mesh
	pos := make([]vec3, len(m.Positions))
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, p := range m.Positions {
		pos[i] = xf.Point(f64(p))
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], float64(p[a])), max(hi[a], float64(p[a]))
		}
	}
	var vs float64
	switch val.Int("resolution_mode") {
	case meshToVolumeAmount:
		if n := val.Int("voxel_amount"); n > 0 {
			vs = len3(xf.Vector(sub3(hi, lo))) / float64(n)
		}
	case meshToVolumeSize:
		vs = val.Float("voxel_size")
	default:
		return nil, fmt.Errorf("resolution mode %d is not evaluated", val.Int("resolution_mode"))
	}
	if !(vs > 0) {
		return &Grid{VoxelSize: 1}, nil
	}
	// The grid is made in index space, voxel centres at whole numbers, with the mesh's positions there as single floats.
	for i, p := range pos {
		for a := range 3 {
			pos[i][a] = float64(float32(p[a] / vs))
		}
	}
	var tris [][3]vec3
	for f := range m.Faces() {
		for _, t := range m.Triangles(f) {
			tris = append(tris, [3]vec3{pos[m.CornerVerts[t[0]]], pos[m.CornerVerts[t[1]]], pos[m.CornerVerts[t[2]]]})
		}
	}
	g, err := fogVolume(tris, val.Float("interior_band_width")/vs, float32(val.Float("density")))
	if err != nil {
		return nil, err
	}
	g.VoxelSize = vs
	return g, nil
}

// fogVolume returns the fog volume of the closed surface tris in index space: density times the depth inside over band, in voxels, up to density, and 0 outside.
func fogVolume(tris [][3]vec3, band float64, density float32) (*Grid, error) {
	const vs = 1
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	g := &Grid{VoxelSize: vs}
	if len(tris) == 0 {
		return g, nil
	}
	for a := range 3 {
		g.Min[a] = int(math.Floor(lo[a] / vs))
		g.Size[a] = int(math.Ceil(hi[a]/vs)) - g.Min[a] + 1
	}
	if err := checkVoxels(g.Size); err != nil {
		return nil, err
	}
	nx, ny, nz := g.Size[0], g.Size[1], g.Size[2]
	g.Values = make([]float32, nx*ny*nz)
	centre := func(i, j, k int) vec3 {
		return vec3{float64(g.Min[0]+i) * vs, float64(g.Min[1]+j) * vs, float64(g.Min[2]+k) * vs}
	}
	// Inside: the crossings of each row of voxel centres along X with the triangles, nudged off edges and vertices.
	inside := make([]bool, len(g.Values))
	const nudgeY, nudgeZ = 1.234567e-7, 2.345678e-7
	rows := make([][]float64, ny*nz)
	for _, t := range tris {
		tlo, thi := vec3{min(t[0][1], t[1][1], t[2][1]), min(t[0][2], t[1][2], t[2][2])}, vec3{max(t[0][1], t[1][1], t[2][1]), max(t[0][2], t[1][2], t[2][2])}
		j0, j1 := max(0, int(math.Floor(tlo[0]/vs))-g.Min[1]), min(ny-1, int(math.Ceil(thi[0]/vs))-g.Min[1])
		k0, k1 := max(0, int(math.Floor(tlo[1]/vs))-g.Min[2]), min(nz-1, int(math.Ceil(thi[1]/vs))-g.Min[2])
		for k := k0; k <= k1; k++ {
			for j := j0; j <= j1; j++ {
				c := centre(0, j, k)
				y, z := c[1]+nudgeY*vs, c[2]+nudgeZ*vs
				if x, ok := rowCrossing(t, y, z); ok {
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
			x := float64(g.Min[0]+i) * vs
			n, _ := slices.BinarySearch(xs, x)
			inside[r*nx+i] = n%2 == 1
		}
	}
	// Depth: the distance to the nearest triangle, for the inside voxels within the band of one.
	depth := make([]float64, len(g.Values))
	for i := range depth {
		depth[i] = math.Inf(1)
	}
	for _, t := range tris {
		var r [2][3]int
		for a := range 3 {
			l, h := min(t[0][a], t[1][a], t[2][a])-band, max(t[0][a], t[1][a], t[2][a])+band
			r[0][a], r[1][a] = max(0, int(math.Floor(l/vs))-g.Min[a]), min(g.Size[a]-1, int(math.Ceil(h/vs))-g.Min[a])
		}
		for k := r[0][2]; k <= r[1][2]; k++ {
			for j := r[0][1]; j <= r[1][1]; j++ {
				for i := r[0][0]; i <= r[1][0]; i++ {
					n := (k*ny+j)*nx + i
					if !inside[n] {
						continue
					}
					if d := pointTriangle(centre(i, j, k), t); d < depth[n] {
						depth[n] = d
					}
				}
			}
		}
	}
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

// maxVoxels is the most voxels a grid kiln makes holds, about half a gigabyte as Mesh to Volume makes it.
const maxVoxels = 1 << 25

// checkVoxels is an error when a grid of size voxels would hold more than maxVoxels.
func checkVoxels(size [3]int) error {
	if n := float64(size[0]) * float64(size[1]) * float64(size[2]); n > maxVoxels {
		return fmt.Errorf("its grid of %dx%dx%d voxels is more than kiln makes, %d; raise the voxel size", size[0], size[1], size[2], maxVoxels)
	}
	return nil
}

// rowCrossing returns where the line through (y, z) along X crosses triangle t, and false when it misses it.
func rowCrossing(t [3]vec3, y, z float64) (float64, bool) {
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

// pointTriangle returns the distance from p to the nearest point of triangle t.
func pointTriangle(p vec3, t [3]vec3) float64 {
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

// VolumeToMesh is Blender's Volume to Mesh modifier: the surface where the density grid of the modifier's volume object crosses the threshold, in place of the mesh, in the object's space. Each cell between eight voxel centres that the surface passes through gets a vertex at the mean of the points where it crosses the cell's edges, and each pair of neighbouring voxels on either side of it a quad between the four cells around them, facing out. The grid is the volume's own, or resampled trilinearly at the modifier's voxel size, or at the largest extent of the grid's non-zero voxels over the voxel amount. Faces are flat unless Smooth Shading is on. Adaptivity, which merges faces where the surface is flat, is an error, and so is a grid named other than density, the only one Mesh to Volume makes.
func VolumeToMesh(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	val := md.Value
	vol := md.Objects["object"]
	if vol == nil {
		return &blend.Mesh{Name: m.Name, Materials: m.Materials}, nil
	}
	if a := val.Float("adaptivity"); a != 0 {
		return nil, fmt.Errorf("adaptivity %g is not evaluated", a)
	}
	if name := val.String("grid_name"); name != "density" {
		return nil, fmt.Errorf("grid %q is not evaluated; Mesh to Volume makes density", name)
	}
	g, err := VolumeGrid(vol)
	if err != nil {
		return nil, fmt.Errorf("volume %s: %w", vol.Name, err)
	}
	switch val.Int("resolution_mode") {
	case volumeToMeshGrid:
	case volumeToMeshAmount:
		if n, ext := val.Int("voxel_amount"), g.extent(); n > 0 && ext > 0 {
			if g, err = g.resample(float64(ext) * g.VoxelSize / float64(n)); err != nil {
				return nil, err
			}
		}
	case volumeToMeshSize:
		if s := val.Float("voxel_size"); s > 0 {
			if g, err = g.resample(s); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("resolution mode %d is not evaluated", val.Int("resolution_mode"))
	}
	inv, ok := o.World.Inverse()
	if !ok {
		return nil, errors.New("the object's transform has no inverse")
	}
	out := g.surface(float32(val.Float("threshold")), inv.Mul(vol.World))
	out.Name, out.Materials = m.Name, m.Materials
	if val.Int("flag")&volumeToMeshSmooth == 0 && out.Faces() > 0 {
		out.SharpFaces = make([]bool, out.Faces())
		for f := range out.SharpFaces {
			out.SharpFaces[f] = true
		}
	}
	return out, nil
}

// extent is the largest number of voxels the grid's non-zero voxels span along an axis, from the first centre to the last.
func (g *Grid) extent() int {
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

// resample returns the grid sampled trilinearly at voxel size vs over the same bounds.
func (g *Grid) resample(vs float64) (*Grid, error) {
	out := &Grid{VoxelSize: vs}
	if len(g.Values) == 0 {
		return out, nil
	}
	for a := range 3 {
		lo, hi := float64(g.Min[a])*g.VoxelSize, float64(g.Min[a]+g.Size[a]-1)*g.VoxelSize
		out.Min[a] = int(math.Floor(lo / vs))
		out.Size[a] = int(math.Ceil(hi/vs)) - out.Min[a] + 1
	}
	if err := checkVoxels(out.Size); err != nil {
		return nil, err
	}
	out.Values = make([]float32, out.Size[0]*out.Size[1]*out.Size[2])
	n := 0
	for k := range out.Size[2] {
		for j := range out.Size[1] {
			for i := range out.Size[0] {
				out.Values[n] = g.sample(vec3{float64(out.Min[0]+i) * vs, float64(out.Min[1]+j) * vs, float64(out.Min[2]+k) * vs})
				n++
			}
		}
	}
	return out, nil
}

// surface returns the mesh of the surface where the grid crosses iso, a voxel at iso counting as inside, placed by xf. A cell the surface passes through in more than one sheet, where inside corners meet only across a face's diagonal or the cell's own, gets a vertex for each sheet: inside corners are joined along the cell's edges, outside ones also across its faces.
func (g *Grid) surface(iso float32, xf blend.Mat4) *blend.Mesh {
	out := &blend.Mesh{}
	if len(g.Values) == 0 {
		return out
	}
	vs := g.VoxelSize
	in := func(i, j, k int) bool { return g.at(i, j, k) >= iso }
	// Cells are named by their lowest voxel and run one past the grid on every side, where the values are 0.
	lo, hi := [3]int{g.Min[0] - 1, g.Min[1] - 1, g.Min[2] - 1}, [3]int{g.Min[0] + g.Size[0], g.Min[1] + g.Size[1], g.Min[2] + g.Size[2]}
	type sheet struct {
		cell  [3]int
		sheet int
	}
	verts := map[sheet]int32{}
	// The twelve edges of a cell, by the corners they join, each corner numbered by its offset's bits x, y, z.
	edges := [12][2]int{{0, 1}, {2, 3}, {4, 5}, {6, 7}, {0, 2}, {1, 3}, {4, 6}, {5, 7}, {0, 4}, {1, 5}, {2, 6}, {3, 7}}
	// vertex returns the vertex of cell c on the sheet that crosses its edge between corners a and b.
	vertex := func(c [3]int, a, b int) int32 {
		var vals [8]float32
		var inside [8]bool
		for n := range 8 {
			vals[n] = g.at(c[0]+n&1, c[1]+n>>1&1, c[2]+n>>2&1)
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
		for _, e := range edges {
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
		p := xf.Point(scale3(sum, 1/float64(count)))
		out.Positions = append(out.Positions, [3]float32{float32(p[0]), float32(p[1]), float32(p[2])})
		verts[sheet{c, want}] = int32(len(out.Positions) - 1)
		return verts[sheet{c, want}]
	}
	// quad adds the face across the edge from voxel v to its neighbour along axis, between the four cells around the edge, facing from the inside voxel to the outside one.
	quad := func(v [3]int, axis int, flip bool) {
		u, w := (axis+1)%3, (axis+2)%3
		var q [4]int32
		for n, d := range [4][2]int{{1, 1}, {0, 1}, {0, 0}, {1, 0}} {
			c := v
			c[u] -= d[0]
			c[w] -= d[1]
			a := d[0]<<u | d[1]<<w
			q[n] = vertex(c, a, a|1<<axis)
		}
		if flip {
			q[1], q[3] = q[3], q[1]
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.CornerVerts = append(out.CornerVerts, q[:]...)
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
	if len(out.CornerVerts) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	return out
}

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
