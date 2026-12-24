package gnvolume

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// errNoFiles is Import VDB's error where the evaluation cannot read files at all, so a volume Blender reads from a file is not silently empty.
var errNoFiles = errors.New("it reads an OpenVDB file, and files the node names cannot be read here")

// importVDB is the volume of the OpenVDB file the node's Path names, read by NSGo Game's render3d: a grid for each float, half float, integer, boolean or float vector grid in it, by its name and in the order of their names, as Blender lists them, each with its transform and background, its active voxels and the values of its inactive ones within the box around the active ones. A missing file gives no volume, as Blender gives with an error on the node; one render3d cannot decode is an error. Grids of double, 64-bit integer, double or integer vector and mask values are left out, as kiln's grid nodes hold no such types and Blender's float and vector grid nodes do not read them either.
//
// render3d does not say which voxels a file stores as tiles, so an active tile comes in as a block of active voxels, which Grid to Points lists one by one where Blender lists the tile once; inactive values beyond the active voxels' box are left out too.
func importVDB(x *gn.Exec) error {
	p, err := x.Single("Path", gn.TString)
	if err != nil {
		return err
	}
	path := p.Str(0)
	if path == "" {
		x.Set("Volume", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	if x.Env.Open == nil {
		return errNoFiles
	}
	data, err := x.Env.Open(path)
	if err != nil {
		x.Set("Volume", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	// A file render3d cannot read is an error rather than no volume, since Blender reads grid types render3d rejects, such as integer vectors and points.
	f, err := render3d.LoadOpenVDBBytes(data)
	if err != nil {
		return fmt.Errorf("its OpenVDB file %s cannot be read: %w", path, err)
	}
	vol := &gn.Volume{}
	for _, vg := range f.Grids {
		if vg == nil {
			continue
		}
		g, err := vdbGrid(vg)
		if err != nil {
			return fmt.Errorf("its OpenVDB file's grid %q: %w", vg.Name, err)
		}
		if g != nil {
			vol.Grids = append(vol.Grids, gn.NamedGrid{Name: vg.Name, Grid: g})
		}
	}
	slices.SortStableFunc(vol.Grids, func(a, b gn.NamedGrid) int { return cmp.Compare(a.Name, b.Name) })
	x.Set("Volume", gn.GeometryValue(&gn.Geometry{Volume: vol}))
	return nil
}

// vdbGrid returns OpenVDB grid vg as a grid of the type it holds, nil for a type kiln's grid nodes do not hold.
func vdbGrid(vg *render3d.OpenVDBGrid) (*gn.Grid, error) {
	var t gn.Type
	switch vg.ValueType {
	case render3d.OpenVDBFloat, render3d.OpenVDBHalfFloat:
		t = gn.TFloat
	case render3d.OpenVDBInt32:
		t = gn.TInt
	case render3d.OpenVDBBool:
		t = gn.TBool
	case render3d.OpenVDBVec3S:
		t = gn.TVector
	default:
		return nil, nil
	}
	if vg.TransformInfo.Type == "NonlinearFrustumMap" {
		return nil, errors.New("it has a frustum transform, which is not evaluated")
	}
	bg := vg.BackgroundVec3()
	background := gn.GridValue{float64(bg[0])}
	if t == gn.TVector {
		background = gn.GridValue{float64(bg[0]), float64(bg[1]), float64(bg[2])}
	}
	g := gn.NewGrid(t, background)
	if c, ok := vg.Metadata["class"].StringValue(); ok && c == "level set" {
		g.LevelSet = true
	}
	for i, v := range vg.TransformInfo.Matrix {
		g.Transform[i] = float64(v)
	}
	b := vg.Bounds()
	if b.Empty {
		return g, nil
	}
	nx, ny, nz := b.Size()
	if n := float64(nx) * float64(ny) * float64(nz); n > maxVoxels {
		return nil, fmt.Errorf("the box around its active voxels, %dx%dx%d, holds more than the %d voxels kiln reads", nx, ny, nz, maxVoxels)
	}
	var scalars []float32
	var vectors [][3]float32
	var err error
	if t == gn.TVector {
		vectors, _, err = vg.DensifyVec3(&b)
	} else {
		scalars, _, err = vg.DensifyFloat32(&b)
	}
	if err != nil {
		return nil, err
	}
	// The dense values run x fastest, from the box's lowest corner.
	n := 0
	for k := b.Min.Z; k <= b.Max.Z; k++ {
		for j := b.Min.Y; j <= b.Max.Y; j++ {
			for i := b.Min.X; i <= b.Max.X; i++ {
				var v gn.GridValue
				if t == gn.TVector {
					v = gn.GridValue{float64(vectors[n][0]), float64(vectors[n][1]), float64(vectors[n][2])}
				} else {
					v = gn.GridValue{float64(scalars[n])}
				}
				n++
				if on := vg.IsActive(i, j, k); on || v != background {
					g.Set([3]int32{i, j, k}, v, on)
				}
			}
		}
	}
	return g, nil
}
