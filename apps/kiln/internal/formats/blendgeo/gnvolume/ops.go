package gnvolume

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The grid operations: Field to Grid and the Voxel Index input it evaluates fields with, the derivative nodes Grid Gradient, Divergence, Curl and Laplacian, Voxelize Grid and Clip Grid. Written from the Blender manual and the grids Blender 5.2 evaluates for testdata/gen/volume/make_volume_ops_fixtures.py, without reference to Blender's or OpenVDB's source code.

// The hidden attributes a grid's elements carry while Field to Grid evaluates its fields on them, which the Voxel Index input reads.
const (
	voxelX       = ".voxel_index_x"
	voxelY       = ".voxel_index_y"
	voxelZ       = ".voxel_index_z"
	voxelExtent  = ".voxel_extent"
	voxelTile    = ".voxel_is_tile"
	backgroundIx = math.MinInt32
)

// voxelInput reads one of the hidden voxel attributes, zero outside Field to Grid.
type voxelInput struct {
	name string
	t    gn.Type
}

func (v voxelInput) Eval(c *gn.Context) (*gn.Array, error) {
	if c.Comp != nil {
		if a := c.Comp.Attrs().Get(v.name); a != nil {
			return a.Data, nil
		}
	}
	return gn.NewArray(v.t, c.N), nil
}

// inputVoxelIndex gives the index of the voxel or tile a field is evaluated at, whether it is a tile and how many voxels a side it covers.
func inputVoxelIndex(x *gn.Exec) error {
	for _, o := range [...]struct {
		out, name string
		t         gn.Type
	}{{"X", voxelX, gn.TInt}, {"Y", voxelY, gn.TInt}, {"Z", voxelZ, gn.TInt}, {"Is Tile", voxelTile, gn.TBool}, {"Extent X", voxelExtent, gn.TInt}, {"Extent Y", voxelExtent, gn.TInt}, {"Extent Z", voxelExtent, gn.TInt}} {
		x.SetField(o.out, gn.FromInput(o.t, voxelInput{o.name, o.t}))
	}
	return nil
}

// fieldToGrid evaluates each item's field on the active voxels and tiles of the topology grid, making a grid of the item's type with the topology's transform: a voxel's field at its centre, a tile's once at the middle of its block, and the background as a tile of no extent at index -1/2 whose voxel index is the lowest integer.
func fieldToGrid(x *gn.Exec) error {
	topo, err := grid(x, "Topology")
	if err != nil {
		return err
	}
	// Each item is an input after Topology and the output at its place, both of the item's type.
	type item struct {
		in, out string
		t       gn.Type
	}
	var its []item
	for k, in := range x.Node.Inputs {
		if k == 0 || in.Type == gn.TNone || k-1 >= len(x.Node.Outputs) {
			continue
		}
		if _, ok := gn.GridTypeOf(int64(in.Type)); !ok {
			return fmt.Errorf("its item %q is a %s, which grids do not hold", in.Name, in.Type)
		}
		its = append(its, item{in.Identifier, x.Node.Outputs[k-1].Identifier, in.Type})
	}
	if topo == nil {
		for _, it := range its {
			setGrid(x, it.out, it.t, nil)
		}
		return nil
	}
	active := topo.Active()
	n := len(active) + 1
	pos := gn.NewArray(gn.TVector, n)
	ix, iy, iz, ext := gn.NewArray(gn.TInt, n), gn.NewArray(gn.TInt, n), gn.NewArray(gn.TInt, n), gn.NewArray(gn.TInt, n)
	tile := gn.NewArray(gn.TBool, n)
	for i, a := range active {
		h := float64(a.Extent-1) / 2
		p := topo.IndexToObject([3]float64{float64(a.Coord[0]) + h, float64(a.Coord[1]) + h, float64(a.Coord[2]) + h})
		pos.SetVec(i, gn.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		ix.SetInt(i, a.Coord[0])
		iy.SetInt(i, a.Coord[1])
		iz.SetInt(i, a.Coord[2])
		ext.SetInt(i, a.Extent)
		tile.SetBool(i, a.Extent > 1)
	}
	bg := n - 1
	p := topo.IndexToObject([3]float64{-0.5, -0.5, -0.5})
	pos.SetVec(bg, gn.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	ix.SetInt(bg, backgroundIx)
	iy.SetInt(bg, backgroundIx)
	iz.SetInt(bg, backgroundIx)
	tile.SetBool(bg, true)
	pc := &gn.PointCloud{}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	for name, a := range map[string]*gn.Array{voxelX: ix, voxelY: iy, voxelZ: iz, voxelExtent: ext, voxelTile: tile} {
		pc.Set(&gn.Attribute{Name: name, Domain: gn.Point, DataType: gn.DataTypeOf(a.Type), Data: a})
	}
	ctx := gn.NewContext(pc, gn.Point)
	for _, it := range its {
		f, err := x.Field(it.in, it.t)
		if err != nil {
			return err
		}
		vals, err := ctx.EvalFull(f)
		if err != nil {
			return fmt.Errorf("its item %s: %w", it.in, err)
		}
		g := gn.NewGrid(it.t, gn.GridValueOf(vals, bg))
		g.Transform = topo.Transform
		for i, a := range active {
			if a.Extent > 1 {
				g.SetTile(a.Coord, a.Extent, gn.GridValueOf(vals, i), true)
			} else {
				g.Set(a.Coord, gn.GridValueOf(vals, i), true)
			}
		}
		setGrid(x, it.out, it.t, g)
	}
	return nil
}

// errRotated is the error for a derivative of a grid whose transform rotates or shears it, which kiln does not evaluate.
var errRotated = errors.New("its grid's transform rotates or shears it, which kiln does not take derivatives over")

// derivative evaluates fn at each active voxel of the grid at key, its tiles taken as voxels, making a grid of type out with background zero and the input's transform. fn reads the input's values by voxel and gets the voxel size along each axis.
func derivative(x *gn.Exec, key string, out gn.Type, fn func(get func(c [3]int32) gn.GridValue, c [3]int32, size [3]float64) gn.GridValue) error {
	g, err := grid(x, key)
	if err != nil {
		return err
	}
	outKey := x.Node.Outputs[0].Identifier
	if g == nil {
		setGrid(x, outKey, out, nil)
		return nil
	}
	m := g.Transform
	if m[1] != 0 || m[2] != 0 || m[4] != 0 || m[6] != 0 || m[8] != 0 || m[9] != 0 {
		return errRotated
	}
	size := [3]float64{m[0], m[5], m[10]}
	v, err := g.Voxelize(maxVoxels)
	if err != nil {
		return err
	}
	get := func(c [3]int32) gn.GridValue {
		val, _ := v.Get(c)
		return val
	}
	res := gn.NewGrid(out, gn.GridValue{})
	res.Transform = g.Transform
	for _, a := range v.Active() {
		res.Set(a.Coord, fn(get, a.Coord, size), true)
	}
	setGrid(x, outKey, out, res)
	return nil
}

// step returns c moved by d along axis a.
func step(c [3]int32, a int, d int32) [3]int32 {
	c[a] += d
	return c
}

// central is the central difference of channel k along axis a.
func central(get func([3]int32) gn.GridValue, c [3]int32, a, k int, size [3]float64) float64 {
	return (get(step(c, a, 1))[k] - get(step(c, a, -1))[k]) / (2 * size[a])
}

func gridGradient(x *gn.Exec) error {
	return derivative(x, "Grid", gn.TVector, func(get func([3]int32) gn.GridValue, c [3]int32, size [3]float64) gn.GridValue {
		var out gn.GridValue
		for a := range 3 {
			out[a] = float64(float32(central(get, c, a, 0, size)))
		}
		return out
	})
}

func gridDivergence(x *gn.Exec) error {
	return derivative(x, "Grid", gn.TFloat, func(get func([3]int32) gn.GridValue, c [3]int32, size [3]float64) gn.GridValue {
		d := 0.0
		for a := range 3 {
			d += central(get, c, a, a, size)
		}
		return gn.GridValue{float64(float32(d))}
	})
}

func gridCurl(x *gn.Exec) error {
	return derivative(x, "Grid", gn.TVector, func(get func([3]int32) gn.GridValue, c [3]int32, size [3]float64) gn.GridValue {
		d := func(k, a int) float64 { return central(get, c, a, k, size) }
		return gn.GridValue{
			float64(float32(d(2, 1) - d(1, 2))),
			float64(float32(d(0, 2) - d(2, 0))),
			float64(float32(d(1, 0) - d(0, 1))),
		}
	})
}

func gridLaplacian(x *gn.Exec) error {
	return derivative(x, "Grid", gn.TFloat, func(get func([3]int32) gn.GridValue, c [3]int32, size [3]float64) gn.GridValue {
		f := get(c)[0]
		l := 0.0
		for a := range 3 {
			l += (get(step(c, a, 1))[0] + get(step(c, a, -1))[0] - 2*f) / (size[a] * size[a])
		}
		return gn.GridValue{float64(float32(l))}
	})
}

// gridVoxelize makes the grid's active tiles active voxels.
func gridVoxelize(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	if g == nil {
		setGrid(x, "Grid", t, nil)
		return nil
	}
	out, err := g.Voxelize(maxVoxels)
	if err != nil {
		return err
	}
	setGrid(x, "Grid", t, out)
	return nil
}

// gridClip keeps what the grid holds inside the box of voxels from Min to Max, both included, and drops the rest; a tile the box cuts keeps its voxels inside.
func gridClip(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	var lo, hi [3]int32
	for a, k := range []string{"X", "Y", "Z"} {
		mn, err := x.Single("Min "+k, gn.TInt)
		if err != nil {
			return err
		}
		mx, err := x.Single("Max "+k, gn.TInt)
		if err != nil {
			return err
		}
		lo[a], hi[a] = mn.I[0], mx.I[0]
	}
	if g == nil {
		setGrid(x, "Grid", t, nil)
		return nil
	}
	in := func(c [3]int32) bool {
		return c[0] >= lo[0] && c[0] <= hi[0] && c[1] >= lo[1] && c[1] <= hi[1] && c[2] >= lo[2] && c[2] <= hi[2]
	}
	out := gn.NewGrid(g.Type, g.Background)
	out.Transform = g.Transform
	var err2 error
	n := 0
	g.Each(func(c [3]int32, v *gn.GridValue, on bool) {
		if in(c) {
			out.Set(c, *v, on)
		}
	}, func(o [3]int32, e int32, v *gn.GridValue, on bool) {
		if in(o) && in([3]int32{o[0] + e - 1, o[1] + e - 1, o[2] + e - 1}) {
			out.SetTile(o, e, *v, on)
			return
		}
		for i := max(o[0], lo[0]); i <= min(o[0]+e-1, hi[0]); i++ {
			for j := max(o[1], lo[1]); j <= min(o[1]+e-1, hi[1]); j++ {
				for k := max(o[2], lo[2]); k <= min(o[2]+e-1, hi[2]); k++ {
					if n++; n > maxVoxels {
						err2 = fmt.Errorf("the tiles it cuts hold more than %d voxels", maxVoxels)
						return
					}
					out.Set([3]int32{i, j, k}, *v, on)
				}
			}
		}
	})
	if err2 != nil {
		return err2
	}
	setGrid(x, "Grid", t, out)
	return nil
}

// errOpenVDB is the error of Import VDB, which reads an OpenVDB file kiln cannot read until NSGo Game has an OpenVDB reader.
var errOpenVDB = errors.New("it reads an OpenVDB file, which kiln does not read yet (https://github.com/nsgo-dev/nsgo-game/issues/4791)")

func importVDB(*gn.Exec) error { return errOpenVDB }
