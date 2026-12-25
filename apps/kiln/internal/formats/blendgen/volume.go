package blendgen

// Volume grids as Blender's volume objects read them from OpenVDB files and its Mesh to Volume, Volume Displace and Volume to Mesh modifiers make, move and mesh them. This file was written from the Blender manual (Modeling > Modifiers > Generate > Mesh to Volume and Volume to Mesh, Deform > Volume Displace) and from the grids, transforms and meshes Blender 5.2 evaluates for testdata/gen/make_volume.py and for probes of each setting through its Python API and bundled openvdb module, without reference to Blender's or OpenVDB's source code. NSGo Game's render3d reads the OpenVDB files.

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendvol"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Grid is a scalar volume grid, as package blendvol makes and meshes it.
type Grid = blendvol.Grid

// The modifiers' resolution modes, in DNA order, and Volume to Mesh's smooth shading flag.
const (
	meshToVolumeAmount = 0
	meshToVolumeSize   = 1

	volumeToMeshGrid   = 0
	volumeToMeshAmount = 1
	volumeToMeshSize   = 2

	volumeToMeshSmooth = 1
)

// VolumeGrid returns the grid called name of volume object v at scene frame f as its modifiers make it, and the transform from the grid's space into v's. The grid starts as the one in the volume's OpenVDB file, packed in the .blend or read through open by its path as Blender saved it (// standing for the .blend's directory), or in the file of a sequence it reads at f (blend.Volume.FileAt); a Mesh to Volume modifier replaces it with a density grid made from its mesh, and Volume Displace moves it. A volume without a file is empty, and so is a grid name Mesh to Volume does not make. Another modifier is an error naming it.
func VolumeGrid(v *blend.Object, name string, f float64, open func(path string) ([]byte, error)) (*Grid, blend.Mat4, error) {
	var g *Grid
	xf := blend.Identity()
	read := func() error {
		if g != nil {
			return nil
		}
		var err error
		g, xf, err = fileGrid(v.Volume, name, f, open)
		return err
	}
	for _, md := range v.Modifiers {
		if !md.Viewport {
			continue
		}
		var err error
		switch md.Kind {
		case "meshtovolume":
			xf = blend.Identity()
			if name != "density" {
				g = &Grid{VoxelSize: 1}
				continue
			}
			g, err = MeshToVolume(v, md)
		case "volumedisplace":
			if err = read(); err == nil {
				g, err = VolumeDisplace(v, md, g, xf)
			}
		default:
			err = fmt.Errorf("its %s modifier %q is not evaluated", md.Kind, md.Name)
		}
		if err != nil {
			return nil, xf, err
		}
	}
	if err := read(); err != nil {
		return nil, xf, err
	}
	return g, xf, nil
}

// fileGrid reads grid name of volume vol's OpenVDB file at frame f, empty when it has no file there.
func fileGrid(vol *blend.Volume, name string, f float64, open func(path string) ([]byte, error)) (*Grid, blend.Mat4, error) {
	empty := &Grid{VoxelSize: 1}
	if vol == nil {
		return empty, blend.Identity(), nil
	}
	data := vol.Packed
	if data == nil {
		p, ok := vol.FileAt(int(math.Floor(f)))
		if !ok || p == "" {
			return empty, blend.Identity(), nil
		}
		if open == nil {
			return nil, blend.Identity(), fmt.Errorf("its OpenVDB file %s is not read: files beside the .blend are not open to the import", p)
		}
		var err error
		if data, err = open(p); err != nil {
			return nil, blend.Identity(), fmt.Errorf("its OpenVDB file %s cannot be read: %w", p, err)
		}
	}
	g, xf, err := OpenVDBGrid(data, name)
	if err != nil {
		return nil, xf, fmt.Errorf("its OpenVDB file: %w", err)
	}
	return g, xf, nil
}

// OpenVDBGrid reads the scalar grid called name from an OpenVDB file, every voxel of the box around its active ones, with the file's background value outside it, and returns it with the transform from its space into the volume object's: the grid's own index-to-world transform, which places voxel (i, j, k) at its centre. A transform that scales evenly and moves keeps its scale as the grid's voxel size and its move as the transform; any other leaves the grid in index space.
func OpenVDBGrid(data []byte, name string) (*Grid, blend.Mat4, error) {
	f, err := render3d.LoadOpenVDBBytes(data)
	if err != nil {
		return nil, blend.Identity(), err
	}
	vg := f.Grid(name)
	if vg == nil {
		return nil, blend.Identity(), fmt.Errorf("it has no grid %q, only %s", name, strings.Join(f.GridNames(), ", "))
	}
	switch vg.ValueType {
	case render3d.OpenVDBFloat, render3d.OpenVDBHalfFloat, render3d.OpenVDBDouble:
	default:
		return nil, blend.Identity(), fmt.Errorf("its grid %q holds %s values, and only scalar grids are read", name, vg.ValueType)
	}
	ti := vg.TransformInfo
	if ti.Type == "NonlinearFrustumMap" {
		return nil, blend.Identity(), fmt.Errorf("its grid %q has a frustum transform, which is not evaluated", name)
	}
	var xf blend.Mat4
	for i, v := range ti.Matrix {
		xf[i] = float64(v)
	}
	g := &Grid{VoxelSize: 1, Outside: vg.Background()}
	if b := vg.Bounds(); !b.Empty {
		nx, ny, nz := b.Size()
		if err := blendvol.CheckVoxels([3]int{nx, ny, nz}); err != nil {
			return nil, xf, err
		}
		vals, size, err := vg.DensifyFloat32(&b)
		if err != nil {
			return nil, xf, err
		}
		g.Min, g.Size, g.Values = [3]int{int(b.Min.X), int(b.Min.Y), int(b.Min.Z)}, size, vals
	}
	if s := ti.VoxelSize[0]; s > 0 && xf[1] == 0 && xf[2] == 0 && xf[4] == 0 && xf[6] == 0 && xf[8] == 0 && xf[9] == 0 && xf[3] == 0 && xf[7] == 0 && xf[11] == 0 {
		even := true
		for _, d := range []float64{xf[0], xf[5], xf[10]} {
			even = even && math.Abs(d-s) <= 1e-6*s
		}
		if even {
			g.VoxelSize = s
			xf = blend.Mat4{0: 1, 5: 1, 10: 1, 12: xf[12], 13: xf[13], 14: xf[14], 15: 1}
		}
	}
	return g, xf, nil
}

// maxGrown is how many voxels VolumeDisplace grows a grid's box to at most, those of a box of 512 along each side, unless the box is within twice the grid's own along each side.
const maxGrown = 1 << 27

// VolumeDisplace is Blender's Volume Displace modifier on grid g of volume object v, xf taking g's space into v's: each voxel takes the grid's value, interpolated trilinearly, from where the texture pushes it from, the texture's colour less the mid level times the strength, in v's units, sampled at the voxel's centre in v's space, in world space or in the map object's space as the mapping sets. Voxels within the sample radius times the strength over twice the voxel size, rounded up, of the grid's non-background ones, along each axis, are kept; the rest take the background. Without a texture the grid is left as it is.
func VolumeDisplace(v *blend.Object, md blend.Modifier, g *Grid, xf blend.Mat4) (*Grid, error) {
	val := md.Value
	if !val.Get("texture").Valid() || len(g.Values) == 0 {
		return g, nil
	}
	strength := val.Float("strength")
	mid := val.Floats("texture_mid_level")
	if len(mid) < 3 {
		mid = []float64{0.5, 0.5, 0.5}
	}
	inv, ok := xf.Inverse()
	if !ok {
		return nil, errors.New("the grid's transform has no inverse")
	}
	// The reach along each axis, in voxels.
	var reach [3]int
	grown := 1.0
	for a := range 3 {
		var e vec3
		e[a] = 1
		vs := g.VoxelSize * len3(xf.Vector(e))
		if vs > 0 {
			r := math.Ceil(val.Float("texture_sample_radius") * math.Abs(strength) / (2 * vs))
			grown *= float64(g.Size[a]) + 2*r
			if !(grown <= float64(max(maxGrown, 8*len(g.Values)))) {
				return nil, fmt.Errorf("the texture sample radius %g grows the grid to more than %d voxels", val.Float("texture_sample_radius"), max(maxGrown, 8*len(g.Values)))
			}
			reach[a] = int(r)
		}
	}
	keep := g.Near(reach)
	var at []int
	var ps [][3]float32
	for i, k := range keep.Values {
		if k == 0 {
			continue
		}
		q := keep.Coord(i)
		p := xf.Point(vec3{float64(q[0]) * g.VoxelSize, float64(q[1]) * g.VoxelSize, float64(q[2]) * g.VoxelSize})
		at = append(at, i)
		ps = append(ps, [3]float32{float32(p[0]), float32(p[1]), float32(p[2])})
	}
	tex, err := blend.VolumeTexture(v, md, ps)
	if err != nil {
		return nil, err
	}
	out := &Grid{VoxelSize: g.VoxelSize, Min: keep.Min, Size: keep.Size, Values: make([]float32, len(keep.Values)), Outside: g.Outside}
	for i := range out.Values {
		out.Values[i] = g.Outside
	}
	for n, i := range at {
		q := keep.Coord(i)
		var d vec3
		for a := range 3 {
			d[a] = (float64(tex[n].RGBA[a]) - mid[a]) * strength
		}
		d = inv.Vector(d)
		out.Values[i] = g.Sample(vec3{float64(q[0])*g.VoxelSize - d[0], float64(q[1])*g.VoxelSize - d[1], float64(q[2])*g.VoxelSize - d[2]})
	}
	return out, nil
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
	g, err := blendvol.FogVolume(tris, val.Float("interior_band_width")/vs, float32(val.Float("density")))
	if err != nil {
		return nil, err
	}
	g.VoxelSize = vs
	return g, nil
}

// VolumeToMesh is Blender's Volume to Mesh modifier: the surface where the named grid of the modifier's volume object (VolumeGrid, at the modifier's scene frame) crosses the threshold, in place of the mesh, in the object's space. Each cell between eight voxel centres that the surface passes through gets a vertex at the mean of the points where it crosses the cell's edges, and each pair of neighbouring voxels on either side of it a quad between the four cells around them, facing out; Adaptivity merges the cells where the surface is flat into larger faces, as blendvol's AdaptiveSurface does. The grid is the volume's own, or resampled trilinearly at the modifier's voxel size, or at the largest extent of the grid's non-zero voxels over the voxel amount, which needs a grid that is scaled evenly. Faces are flat unless Smooth Shading is on.
func VolumeToMesh(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	val := md.Value
	vol := md.Objects["object"]
	if vol == nil {
		return &blend.Mesh{Name: m.Name, Materials: m.Materials}, nil
	}
	name := val.String("grid_name")
	if name == "" {
		name = "density"
	}
	g, gx, err := VolumeGrid(vol, name, frame(md), md.Open)
	if err != nil {
		return nil, fmt.Errorf("volume %s: %w", vol.Name, err)
	}
	mode := val.Int("resolution_mode")
	if mode != volumeToMeshGrid && gx != polymesh.Translate([3]float64{gx[12], gx[13], gx[14]}) {
		return nil, fmt.Errorf("volume %s: its grid %q is not scaled evenly, so it is not resampled", vol.Name, name)
	}
	switch mode {
	case volumeToMeshGrid:
	case volumeToMeshAmount:
		if n, ext := val.Int("voxel_amount"), g.Extent(); n > 0 && ext > 0 {
			if g, err = g.Resample(float64(ext) * g.VoxelSize / float64(n)); err != nil {
				return nil, err
			}
		}
	case volumeToMeshSize:
		if s := val.Float("voxel_size"); s > 0 {
			if g, err = g.Resample(s); err != nil {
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
	out := g.AdaptiveSurface(float32(val.Float("threshold")), val.Float("adaptivity"), inv.Mul(vol.World).Mul(gx))
	out.Name, out.Materials = m.Name, m.Materials
	if val.Int("flag")&volumeToMeshSmooth == 0 && out.Faces() > 0 {
		out.SharpFaces = make([]bool, out.Faces())
		for f := range out.SharpFaces {
			out.SharpFaces[f] = true
		}
	}
	return out, nil
}
