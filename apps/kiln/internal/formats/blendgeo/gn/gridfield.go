package gn

import (
	"fmt"
	"math"
	"slices"
)

// Grids through function nodes. A grid linked to a function node's field input, such as Math, Map Range, Vector Math or Compare, makes the node's field outputs grids: the union of the active voxels and tiles of the grids it reads, with their transform, each active element the node evaluated there, a tile once at the middle of its block, and the background the node evaluated on the grids' backgrounds. A grid reads its value where it is active and its background elsewhere, and the inactive voxels of the result hold its background. Fields evaluate there as Field to Grid evaluates them, so Position is the voxel's centre and Voxel Index its index. Where one grid has a tile and another voxels inside it, the tile's leaf becomes voxels. The result is no level set, even of level sets. Grids of different transforms, which Blender leaves without a grid, are an error. This is how files saved from Blender 5.2 evaluate math on grids, observed for testdata/gen/volume/make_volume_math_fixtures.py without reference to Blender's or OpenVDB's source code.

// The hidden attributes the elements of a grid carry while fields are evaluated on them, which the Voxel Index input reads.
const (
	VoxelX      = ".voxel_index_x"
	VoxelY      = ".voxel_index_y"
	VoxelZ      = ".voxel_index_z"
	VoxelExtent = ".voxel_extent"
	VoxelTile   = ".voxel_is_tile"
	// VoxelBackground is the voxel index of the background element, the lowest integer.
	VoxelBackground = math.MinInt32
)

// VoxelContext returns the context fields are evaluated on over the active voxels and tiles of a grid with transform tr, one element each in order and a last for the background: a point at the centre of the voxel or of the tile's block, carrying the hidden voxel attributes, and for the background a tile of no extent at index -1/2 whose voxel index is VoxelBackground.
func VoxelContext(tr [16]float64, active []GridItem) *Context {
	n := len(active) + 1
	at := &Grid{Transform: tr}
	pos := NewArray(TVector, n)
	ix, iy, iz, ext := NewArray(TInt, n), NewArray(TInt, n), NewArray(TInt, n), NewArray(TInt, n)
	tile := NewArray(TBool, n)
	for i, a := range active {
		h := float64(a.Extent-1) / 2
		p := at.IndexToObject([3]float64{float64(a.Coord[0]) + h, float64(a.Coord[1]) + h, float64(a.Coord[2]) + h})
		pos.SetVec(i, Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		ix.SetInt(i, a.Coord[0])
		iy.SetInt(i, a.Coord[1])
		iz.SetInt(i, a.Coord[2])
		ext.SetInt(i, a.Extent)
		tile.SetBool(i, a.Extent > 1)
	}
	bg := n - 1
	p := at.IndexToObject([3]float64{-0.5, -0.5, -0.5})
	pos.SetVec(bg, Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	ix.SetInt(bg, VoxelBackground)
	iy.SetInt(bg, VoxelBackground)
	iz.SetInt(bg, VoxelBackground)
	tile.SetBool(bg, true)
	pc := &PointCloud{}
	pc.Set(&Attribute{Name: "position", Domain: Point, DataType: DFloat3, Data: pos})
	for name, a := range map[string]*Array{VoxelX: ix, VoxelY: iy, VoxelZ: iz, VoxelExtent: ext, VoxelTile: tile} {
		pc.Set(&Attribute{Name: name, Domain: Point, DataType: DataTypeOf(a.Type), Data: a})
	}
	return NewContext(pc, Point)
}

// GridFromValues returns the grid of type t with transform tr whose active voxels and tiles are active, each holding its element of vals, laid out as VoxelContext lays them out, the last the background.
func GridFromValues(t Type, tr [16]float64, active []GridItem, vals *Array) *Grid {
	g := NewGrid(t, GridValueOf(vals, len(active)))
	g.Transform = tr
	for i, a := range active {
		if a.Extent > 1 {
			g.SetTile(a.Coord, a.Extent, GridValueOf(vals, i), true)
		} else {
			g.Set(a.Coord, GridValueOf(vals, i), true)
		}
	}
	return g
}

// ConvertGrid returns grid g of type t as a grid of type to, each value converted as a link converts a field.
func ConvertGrid(g *Grid, from, to Type) *Grid {
	conv := func(v GridValue) GridValue {
		a := NewArray(from, 1)
		SetGridValue(a, 0, from, v)
		return GridValueOf(ConvertArray(a, to), 0)
	}
	out := g.Copy()
	out.Type = to
	out.LevelSet = g.LevelSet && to == TFloat
	out.Background = conv(g.Background)
	out.Each(func(_ [3]int32, v *GridValue, _ bool) { *v = conv(*v) }, func(_ [3]int32, _ int32, v *GridValue, _ bool) { *v = conv(*v) })
	return out
}

// gridInput is a grid read as a field, on a context VoxelContext makes; g is nil for a grid socket that holds no grid.
type gridInput struct {
	g   *Grid
	t   Type
	key string
}

func (gi gridInput) Eval(c *Context) (*Array, error) {
	var ix, iy, iz *Attribute
	if c.Comp != nil {
		at := c.Comp.Attrs()
		ix, iy, iz = at.Get(VoxelX), at.Get(VoxelY), at.Get(VoxelZ)
	}
	if ix == nil || iy == nil || iz == nil {
		return nil, fmt.Errorf("the input %s is a %s grid, which is read only voxel by voxel", gi.key, gi.t)
	}
	out := NewArray(gi.t, c.N)
	if gi.g == nil {
		return out, nil
	}
	for i := range c.N {
		v := gi.g.Background
		if x := ix.Data.Int(i); x != VoxelBackground {
			if got, on := gi.g.Get([3]int32{x, iy.Data.Int(i), iz.Data.Int(i)}); on {
				v = got
			}
		}
		SetGridValue(out, i, gi.t, v)
	}
	return out, nil
}

// gridRead is a grid a node read as a field, by its input.
type gridRead struct {
	key string
	g   *Grid
}

// gridField reads grid value v of input key as a field, making the node's field outputs grids.
func (x *Exec) gridField(key string, v Value) (*Field, error) {
	if _, ok := GridTypeOf(int64(v.Type)); !ok {
		return nil, fmt.Errorf("the input %s is a %s, which grids do not hold", key, v.Type)
	}
	for _, s := range x.Node.Inputs {
		if s.Type == TGeometry {
			return nil, fmt.Errorf("the input %s is a %s grid, not a field, and only function nodes read grids voxel by voxel", key, v.Type)
		}
	}
	for _, s := range x.Node.Outputs {
		if s.Type == TGeometry {
			return nil, fmt.Errorf("the input %s is a %s grid, not a field, and only function nodes read grids voxel by voxel", key, v.Type)
		}
	}
	x.grids = append(x.grids, gridRead{key, v.Grid})
	return FromInput(v.Type, gridInput{v.Grid, v.Type, key}), nil
}

// gridOutputs evaluates each field output of a node that read grids on the union of their active voxels and tiles, turning it into a grid; a grid socket that held no grid gives outputs of no grid.
func (x *Exec) gridOutputs() error {
	if x.lists {
		return fmt.Errorf("it reads both a list and the grid at its input %s, which kiln does not combine", x.grids[0].key)
	}
	var gs []gridRead
	for _, r := range x.grids {
		if r.g != nil {
			gs = append(gs, r)
		}
	}
	empty := len(gs) < len(x.grids)
	for _, r := range gs[min(1, len(gs)):] {
		if r.g.Transform != gs[0].g.Transform {
			return fmt.Errorf("the grids at its inputs %s and %s have different transforms, and kiln does not resample one to the other", gs[0].key, r.key)
		}
	}
	var active []GridItem
	var c *Context
	if !empty {
		active = unionTopology(gs).Active()
		c = VoxelContext(gs[0].g.Transform, active)
	}
	for s, v := range x.outs {
		if v.Field == nil || !v.Type.Data() {
			continue
		}
		if _, ok := GridTypeOf(int64(v.Type)); !ok || empty {
			// A grid of a type grids do not hold is no grid either.
			x.outs[s] = GridSocketValue(v.Type, nil)
			continue
		}
		a, err := c.EvalFull(v.Field)
		if err != nil {
			return err
		}
		x.outs[s] = GridSocketValue(v.Type, GridFromValues(v.Type, gs[0].g.Transform, active, a))
	}
	return nil
}

// unionTopology returns a grid active where any of the grids is: their tiles, larger first, each but where a larger one covers it, then their voxels, which make voxels of the leaf of any tile they fall in.
func unionTopology(gs []gridRead) *Grid {
	out := NewGrid(TBool, GridValue{})
	var tiles, voxels []GridItem
	for _, r := range gs {
		for _, a := range r.g.Active() {
			if a.Extent > 1 {
				tiles = append(tiles, a)
			} else {
				voxels = append(voxels, a)
			}
		}
	}
	slices.SortStableFunc(tiles, func(a, b GridItem) int { return int(b.Extent - a.Extent) })
	for _, a := range tiles {
		if _, on := out.Get(a.Coord); !on {
			out.SetTile(a.Coord, a.Extent, GridValue{1}, true)
		}
	}
	for _, a := range voxels {
		out.Set(a.Coord, GridValue{1}, true)
	}
	return out
}
