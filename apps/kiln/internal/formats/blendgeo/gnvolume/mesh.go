package gnvolume

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendvol"
)

// The volume meshing nodes: Grid to Mesh and Volume to Mesh, and Mesh to Volume and Mesh to Density Grid, which make fog volumes. They share package blendvol's grid with the Mesh to Volume, Volume to Mesh and Remesh modifiers. Written from the Blender manual and the meshes Blender 5.2 evaluates for testdata/gen/volume/make_volume_mesh_fixtures.py, without reference to Blender's or OpenVDB's source code.

// The Resolution Mode menus of Volume to Mesh, and of Mesh to Volume.
const (
	volumeToMeshGrid   = 0
	volumeToMeshAmount = 1
	volumeToMeshSize   = 2

	meshToVolumeAmount = 0
	meshToVolumeSize   = 1
)

// dense returns float grid g in its index space, voxel size 1: the box of its leaves and tiles, each voxel holding its value, and the background beyond.
func dense(g *gn.Grid) (*blendvol.Grid, error) {
	lo := [3]int{math.MaxInt, math.MaxInt, math.MaxInt}
	hi := [3]int{math.MinInt, math.MinInt, math.MinInt}
	grow := func(c [3]int32, e int32) {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], int(c[a])), max(hi[a], int(c[a]+e-1))
		}
	}
	g.Each(func(c [3]int32, _ *gn.GridValue, _ bool) { grow(c, 1) }, func(o [3]int32, e int32, _ *gn.GridValue, _ bool) { grow(o, e) })
	out := &blendvol.Grid{VoxelSize: 1, Outside: float32(g.Background[0])}
	if lo[0] > hi[0] {
		return out, nil
	}
	for a := range 3 {
		out.Min[a], out.Size[a] = lo[a], hi[a]-lo[a]+1
	}
	if err := blendvol.CheckVoxels(out.Size); err != nil {
		return nil, err
	}
	// The gaps between the leaves and tiles hold the background too, which is above 0 for an SDF grid.
	out.Values = slices.Repeat([]float32{out.Outside}, out.Size[0]*out.Size[1]*out.Size[2])
	set := func(c [3]int32, v float64) {
		i, j, k := int(c[0])-out.Min[0], int(c[1])-out.Min[1], int(c[2])-out.Min[2]
		out.Values[(k*out.Size[1]+j)*out.Size[0]+i] = float32(v)
	}
	g.Each(func(c [3]int32, v *gn.GridValue, _ bool) { set(c, v[0]) }, func(o [3]int32, e int32, v *gn.GridValue, _ bool) {
		for i := range e {
			for j := range e {
				for k := range e {
					set([3]int32{o[0] + i, o[1] + j, o[2] + k}, v[0])
				}
			}
		}
	})
	return out, nil
}

// resampled returns float grid g sampled trilinearly at voxels vs apart in its object space, its transform's axes scaled to vs, over the box its leaves and tiles cover, and its background beyond; and the transform that places the samples.
func resampled(g *gn.Grid, vs float64) (*blendvol.Grid, blend.Mat4, error) {
	m := g.Transform
	for a := range 3 {
		l := math.Sqrt(m[4*a]*m[4*a] + m[4*a+1]*m[4*a+1] + m[4*a+2]*m[4*a+2])
		for r := range 3 {
			m[4*a+r] *= vs / l
		}
	}
	d, err := dense(g)
	if err != nil {
		return nil, blend.Mat4(m), err
	}
	out := &blendvol.Grid{VoxelSize: 1, Outside: d.Outside}
	toIndex, ok := g.ObjectToIndex()
	target := gn.NewGrid(gn.TFloat, gn.GridValue{})
	target.Transform = m
	fromObject, ok2 := target.ObjectToIndex()
	if !ok || !ok2 || len(d.Values) == 0 {
		return out, blend.Mat4(m), nil
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for n := range 8 {
		var c [3]float64
		for a := range 3 {
			c[a] = float64(d.Min[a])
			if n>>a&1 == 1 {
				c[a] += float64(d.Size[a] - 1)
			}
		}
		p := fromObject(g.IndexToObject(c))
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	for a := range 3 {
		out.Min[a] = int(math.Floor(lo[a] + 1e-9))
		out.Size[a] = int(math.Ceil(hi[a]-1e-9)) - out.Min[a] + 1
	}
	if err := blendvol.CheckVoxels(out.Size); err != nil {
		return nil, blend.Mat4(m), err
	}
	out.Values = make([]float32, out.Size[0]*out.Size[1]*out.Size[2])
	n := 0
	for k := range out.Size[2] {
		for j := range out.Size[1] {
			for i := range out.Size[0] {
				p := toIndex(target.IndexToObject([3]float64{float64(out.Min[0] + i), float64(out.Min[1] + j), float64(out.Min[2] + k)}))
				out.Values[n] = float32(trilinear(g, p)[0])
				n++
			}
		}
	}
	return out, blend.Mat4(m), nil
}

// activeExtent is the largest span of g's active voxels and tiles along an axis of its object space, from the first voxel centre to the last.
func activeExtent(g *gn.Grid) float64 {
	lo := [3]int32{math.MaxInt32, math.MaxInt32, math.MaxInt32}
	hi := [3]int32{math.MinInt32, math.MinInt32, math.MinInt32}
	for _, a := range g.Active() {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], a.Coord[k]), max(hi[k], a.Coord[k]+a.Extent-1)
		}
	}
	ext := 0.0
	for k := range 3 {
		if lo[k] > hi[k] {
			return 0
		}
		m := g.Transform
		size := math.Sqrt(m[4*k]*m[4*k] + m[4*k+1]*m[4*k+1] + m[4*k+2]*m[4*k+2])
		ext = max(ext, float64(hi[k]-lo[k])*size)
	}
	return ext
}

// meshOf returns the mesh of the surfaces ms, one after another, each face flat shaded.
func meshOf(ms []*blend.Mesh) *gn.Mesh {
	out := &gn.Mesh{FaceOffsets: []int32{0}}
	var pos []gn.Vec3
	seen := map[[2]int32]bool{}
	for _, m := range ms {
		base := int32(len(pos))
		for _, p := range m.Positions {
			pos = append(pos, gn.Vec3{X: p[0], Y: p[1], Z: p[2]})
		}
		for f := 0; f+1 < len(m.FaceOffsets); f++ {
			a, b := m.FaceOffsets[f], m.FaceOffsets[f+1]
			for c := a; c < b; c++ {
				v, w := base+m.CornerVerts[c], base+m.CornerVerts[a+(c-a+1)%(b-a)]
				out.CornerVerts = append(out.CornerVerts, v)
				if k := blend.EdgeKey(v, w); !seen[k] {
					seen[k] = true
					out.Edges = append(out.Edges, [2]int32{v, w})
				}
			}
			out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		}
	}
	p := gn.NewArray(gn.TVector, len(pos))
	for i, v := range pos {
		p.SetVec(i, v)
	}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: p})
	if faces := len(out.FaceOffsets) - 1; faces > 0 {
		sharp := gn.NewArray(gn.TBool, faces)
		for f := range sharp.B {
			sharp.B[f] = true
		}
		out.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sharp})
	}
	return out
}

// surfaceOf is the surface of float grid g at iso, in its object space, facing its lower values, or its higher ones for an SDF grid, which is negative inside.
func surfaceOf(g *gn.Grid, iso float32) (*blend.Mesh, error) {
	d, err := dense(g)
	if err != nil {
		return nil, err
	}
	m := d.Surface(iso, blend.Mat4(g.Transform))
	if g.LevelSet {
		for f := range m.Faces() {
			slices.Reverse(m.CornerVerts[m.FaceOffsets[f]+1 : m.FaceOffsets[f+1]])
		}
	}
	return m, nil
}

// adaptivity reads the Adaptivity input, which only 0 is evaluated for.
func adaptivity(x *gn.Exec) error {
	a, err := x.Single("Adaptivity", gn.TFloat)
	if err != nil {
		return err
	}
	if a.F[0] != 0 {
		return fmt.Errorf("adaptivity %g is not evaluated", a.F[0])
	}
	return nil
}

// gridToMesh is the surface where the float grid crosses Threshold, a voxel at it counting as inside: a vertex in each cell between eight voxel centres the surface passes through, at the mean of the points where it crosses the cell's edges, and a quad across each pair of neighbouring voxels on either side, facing out: away from the higher values of a density and from the lower ones of an SDF grid. Every face is flat.
func gridToMesh(x *gn.Exec) error {
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	th, err := x.Single("Threshold", gn.TFloat)
	if err != nil {
		return err
	}
	if err := adaptivity(x); err != nil {
		return err
	}
	var ms []*blend.Mesh
	if g != nil {
		m, err := surfaceOf(g, th.F[0])
		if err != nil {
			return err
		}
		ms = append(ms, m)
	}
	x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: meshOf(ms)}))
	return nil
}

// volumeToMesh meshes every float grid of the volume as Grid to Mesh does, one after another: on the grid itself, or resampled at Voxel Size, or at the largest extent of its active voxels over Voxel Amount. The resampled grid is no SDF grid, so its surface faces its lower values whatever the grid was, as in Blender.
func volumeToMesh(x *gn.Exec) error {
	geo, err := x.Geometry("Volume")
	if err != nil {
		return err
	}
	mode, err := x.Single("Resolution Mode", gn.TMenu)
	if err != nil {
		return err
	}
	size, err := x.Single("Voxel Size", gn.TFloat)
	if err != nil {
		return err
	}
	amount, err := x.Single("Voxel Amount", gn.TFloat)
	if err != nil {
		return err
	}
	th, err := x.Single("Threshold", gn.TFloat)
	if err != nil {
		return err
	}
	if err := adaptivity(x); err != nil {
		return err
	}
	var ms []*blend.Mesh
	if geo != nil && geo.Volume != nil {
		for _, ng := range geo.Volume.Grids {
			g := ng.Grid
			if g == nil || g.Type != gn.TFloat {
				continue
			}
			vs := 0.0
			switch mode.I[0] {
			case volumeToMeshGrid:
			case volumeToMeshAmount:
				if n := float64(amount.F[0]); n > 0 {
					vs = activeExtent(g) / n
				}
			case volumeToMeshSize:
				vs = float64(size.F[0])
			default:
				return fmt.Errorf("resolution mode %d is not evaluated", mode.I[0])
			}
			var m *blend.Mesh
			if vs > 0 {
				d, xf, err := resampled(g, vs)
				if err != nil {
					return err
				}
				m = d.Surface(th.F[0], xf)
			} else if m, err = surfaceOf(g, th.F[0]); err != nil {
				return err
			}
			ms = append(ms, m)
		}
	}
	x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: meshOf(ms)}))
	return nil
}

// fog is the fog volume of mesh m at voxel size vs as Mesh to Volume makes it: each voxel inside takes the density times its depth over band, up to the density, and the voxels outside are inactive at 0, blocks alike kept as tiles. Its transform scales index space by vs.
func fog(m *gn.Mesh, vs, band float64, density float32) (*gn.Grid, error) {
	out := gn.NewGrid(gn.TFloat, gn.GridValue{})
	out.Transform = [16]float64{vs, 0, 0, 0, 0, vs, 0, 0, 0, 0, vs, 0, 0, 0, 0, 1}
	if m == nil || m.Verts() == 0 || !(vs > 0) {
		return out, nil
	}
	d, err := blendvol.FogVolume(indexTriangles(m, vs), band/vs, density)
	if err != nil {
		return nil, err
	}
	n := 0
	for k := range d.Size[2] {
		for j := range d.Size[1] {
			for i := range d.Size[0] {
				if v := d.Values[n]; v != 0 {
					out.Set([3]int32{int32(d.Min[0] + i), int32(d.Min[1] + j), int32(d.Min[2] + k)}, gn.GridValue{float64(v)}, true)
				}
				n++
			}
		}
	}
	out.Prune()
	return out, nil
}

// indexTriangles returns m's faces as triangles in the index space of voxel size vs, each corner rounded to float32 as Blender places it.
func indexTriangles(m *gn.Mesh, vs float64) [][3][3]float64 {
	ps := m.Positions()
	bm := &blend.Mesh{FaceOffsets: m.FaceOffsets, CornerVerts: m.CornerVerts, Positions: make([][3]float32, m.Verts())}
	pos := make([][3]float64, m.Verts())
	for i := range pos {
		v := ps.Vec(i)
		bm.Positions[i] = [3]float32{v.X, v.Y, v.Z}
		pos[i] = [3]float64{float64(float32(float64(v.X) / vs)), float64(float32(float64(v.Y) / vs)), float64(float32(float64(v.Z) / vs))}
	}
	var tris [][3][3]float64
	for f := range bm.Faces() {
		for _, t := range bm.Triangles(f) {
			tris = append(tris, [3][3]float64{pos[bm.CornerVerts[t[0]]], pos[bm.CornerVerts[t[1]]], pos[bm.CornerVerts[t[2]]]})
		}
	}
	return tris
}

// meshBounds returns the diagonal of the box around m's positions, 0 for no mesh.
func meshBounds(m *gn.Mesh) float64 {
	if m == nil || m.Verts() == 0 {
		return 0
	}
	ps := m.Positions()
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range m.Verts() {
		v := ps.Vec(i)
		for a, c := range [3]float32{v.X, v.Y, v.Z} {
			lo[a], hi[a] = min(lo[a], float64(c)), max(hi[a], float64(c))
		}
	}
	d := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	return math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
}

// meshToVolume is a volume of one grid, density, the fog volume of the mesh, at Voxel Size or the diagonal of the mesh's bounds over Voxel Amount, ramping over Interior Band Width.
func meshToVolume(x *gn.Exec) error {
	geo, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	vals := map[string]*gn.Array{}
	for _, k := range []string{"Density", "Voxel Size", "Voxel Amount", "Interior Band Width"} {
		if vals[k], err = x.Single(k, gn.TFloat); err != nil {
			return err
		}
	}
	mode, err := x.Single("Resolution Mode", gn.TMenu)
	if err != nil {
		return err
	}
	var m *gn.Mesh
	if geo != nil {
		m = geo.Mesh
	}
	var vs float64
	switch mode.I[0] {
	case meshToVolumeAmount:
		if n := float64(vals["Voxel Amount"].F[0]); n > 0 {
			vs = meshBounds(m) / n
		}
	case meshToVolumeSize:
		vs = float64(vals["Voxel Size"].F[0])
	default:
		return fmt.Errorf("resolution mode %d is not evaluated", mode.I[0])
	}
	g, err := fog(m, vs, float64(vals["Interior Band Width"].F[0]), vals["Density"].F[0])
	if err != nil {
		return err
	}
	x.Set("Volume", gn.GeometryValue(&gn.Geometry{Volume: &gn.Volume{Grids: []gn.NamedGrid{{Name: "density", Grid: g}}}}))
	return nil
}

// meshToDensityGrid is the fog volume of the mesh as a grid, at Voxel Size, ramping over Gradient Width.
func meshToDensityGrid(x *gn.Exec) error {
	geo, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	vals := map[string]*gn.Array{}
	for _, k := range []string{"Density", "Voxel Size", "Gradient Width"} {
		if vals[k], err = x.Single(k, gn.TFloat); err != nil {
			return err
		}
	}
	var m *gn.Mesh
	if geo != nil {
		m = geo.Mesh
	}
	g, err := fog(m, float64(vals["Voxel Size"].F[0]), float64(vals["Gradient Width"].F[0]), vals["Density"].F[0])
	if err != nil {
		return err
	}
	setGrid(x, "Density Grid", gn.TFloat, g)
	return nil
}
