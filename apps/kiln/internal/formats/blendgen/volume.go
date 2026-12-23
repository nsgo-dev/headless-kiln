package blendgen

// Volume grids as Blender's Mesh to Volume and Volume to Mesh modifiers make and mesh them. This file was written from the Blender manual (Modeling > Modifiers > Generate > Mesh to Volume and Volume to Mesh) and from the grids' transforms and the meshes Blender 5.2 evaluates for testdata/gen/make_volume.py, without reference to Blender's or OpenVDB's source code.

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendvol"
)

// Grid is a scalar volume grid in its volume object's space, as package blendvol makes and meshes it.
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
	g, err := blendvol.FogVolume(tris, val.Float("interior_band_width")/vs, float32(val.Float("density")))
	if err != nil {
		return nil, err
	}
	g.VoxelSize = vs
	return g, nil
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
	out := g.Surface(float32(val.Float("threshold")), inv.Mul(vol.World))
	out.Name, out.Materials = m.Name, m.Materials
	if val.Int("flag")&volumeToMeshSmooth == 0 && out.Faces() > 0 {
		out.SharpFaces = make([]bool, out.Faces())
		for f := range out.SharpFaces {
			out.SharpFaces[f] = true
		}
	}
	return out, nil
}
