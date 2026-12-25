package gn

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Volume grids as geometry nodes pass them. A grid is sparse, laid out as Blender's OpenVDB grids are, which their nodes show: voxels in leaves of 8x8x8, and tiles that give one value to a whole block of 8, 128 or 4096 voxels a side. This file was written from the Blender manual (Geometry Nodes > Volume) and the grids Blender 5.2 evaluates for testdata/gen/volume/make_volume_fixtures.py, read back through Grid to Points, without reference to Blender's or OpenVDB's source code.

// GridValue is one value of a grid: a float, integer or boolean in its first channel, a vector in all three.
type GridValue [3]float64

// Grid is a sparse volume grid of a field type: float, integer, boolean or vector.
type Grid struct {
	Type Type
	// Transform places index space, voxel (i, j, k) at its centre, in the geometry's space, column by column as Mat4.
	Transform [16]float64
	// Background is the value of every voxel the grid does not hold.
	Background GridValue
	// LevelSet is set for a signed distance field, OpenVDB's level set class: Mesh to SDF Grid, Points to SDF Grid, SDF Grid Boolean and Import VDB of a level set make one, and the nodes that change a grid keep the class, while Field to Grid, function nodes of grids and the fog volume nodes make grids of none. The SDF Grid filters read no other grid.
	LevelSet bool
	leaves   map[[3]int32]*gridLeaf
	tiles    map[gridTile]tileValue
}

// The tile levels: a tile of level l covers TileExtent(l) voxels a side, from an origin that is a multiple of it.
const (
	leafLog    = 3
	leafVoxels = 1 << (3 * leafLog)
	leafMask   = 1<<leafLog - 1
	levelLog1  = leafLog + 4
	levelLog2  = levelLog1 + 5
	maxTileLvl = 3
)

// TileExtent is the voxels a side a tile of level l covers: 8, 128 or 4096.
func TileExtent(level int) int32 { return 1 << tileLog(level) }

func tileLog(level int) int {
	switch level {
	case 1:
		return leafLog
	case 2:
		return levelLog1
	}
	return levelLog2
}

type gridLeaf struct {
	v  [leafVoxels]GridValue
	on [leafVoxels]bool
}

type gridTile struct {
	origin [3]int32
	level  int
}

type tileValue struct {
	v  GridValue
	on bool
}

// NewGrid returns an empty grid of type t with the identity transform and background.
func NewGrid(t Type, background GridValue) *Grid {
	g := &Grid{Type: t, Background: background, leaves: map[[3]int32]*gridLeaf{}, tiles: map[gridTile]tileValue{}}
	g.Transform = [16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	return g
}

// Copy returns a copy of g that can be changed without changing g.
func (g *Grid) Copy() *Grid {
	out := *g
	out.leaves = make(map[[3]int32]*gridLeaf, len(g.leaves))
	for k, l := range g.leaves {
		c := *l
		out.leaves[k] = &c
	}
	out.tiles = make(map[gridTile]tileValue, len(g.tiles))
	for k, v := range g.tiles {
		out.tiles[k] = v
	}
	return &out
}

func align(c [3]int32, log int) [3]int32 {
	m := ^int32(1<<log - 1)
	return [3]int32{c[0] & m, c[1] & m, c[2] & m}
}

func leafOffset(c [3]int32) int {
	return int(c[0]&leafMask)<<(2*leafLog) | int(c[1]&leafMask)<<leafLog | int(c[2]&leafMask)
}

// tileAt returns the tile that covers voxel c, if any.
func (g *Grid) tileAt(c [3]int32) (gridTile, tileValue, bool) {
	for level := 1; level <= maxTileLvl; level++ {
		k := gridTile{align(c, tileLog(level)), level}
		if v, ok := g.tiles[k]; ok {
			return k, v, true
		}
	}
	return gridTile{}, tileValue{}, false
}

// Get returns the value of voxel c and whether it is active.
func (g *Grid) Get(c [3]int32) (GridValue, bool) {
	if l := g.leaves[align(c, leafLog)]; l != nil {
		o := leafOffset(c)
		return l.v[o], l.on[o]
	}
	if _, t, ok := g.tileAt(c); ok {
		return t.v, t.on
	}
	return g.Background, false
}

// Set sets voxel c to v, active or not, splitting a tile that covers it.
func (g *Grid) Set(c [3]int32, v GridValue, on bool) {
	l := g.leaf(c)
	o := leafOffset(c)
	l.v[o], l.on[o] = v, on
}

// leaf returns the leaf that holds voxel c, making it from the tile that covers c or of the background.
func (g *Grid) leaf(c [3]int32) *gridLeaf {
	key := align(c, leafLog)
	if l := g.leaves[key]; l != nil {
		return l
	}
	fill := tileValue{v: g.Background}
	if k, t, ok := g.tileAt(c); ok {
		fill = t
		g.splitTile(k, t, key)
	}
	l := &gridLeaf{}
	for i := range l.v {
		l.v[i], l.on[i] = fill.v, fill.on
	}
	g.leaves[key] = l
	return l
}

// splitTile replaces tile k by tiles of the level below, but the one holding leaf origin keep, which the caller makes a leaf.
func (g *Grid) splitTile(k gridTile, t tileValue, keep [3]int32) {
	delete(g.tiles, k)
	for level := k.level; level > 1; level-- {
		parent := align(keep, tileLog(level))
		step := TileExtent(level - 1)
		n := TileExtent(level) / step
		child := align(keep, tileLog(level-1))
		for i := range n {
			for j := range n {
				for kk := range n {
					o := [3]int32{parent[0] + i*step, parent[1] + j*step, parent[2] + kk*step}
					if o != child {
						g.tiles[gridTile{o, level - 1}] = t
					}
				}
			}
		}
	}
}

// SetTile makes the block of extent voxels a side, 8, 128 or 4096, at origin, a multiple of it, one tile, replacing the leaves and smaller tiles the grid held there.
func (g *Grid) SetTile(origin [3]int32, extent int32, v GridValue, on bool) {
	level := 1
	for TileExtent(level) < extent && level < maxTileLvl {
		level++
	}
	if level == 1 {
		delete(g.leaves, origin)
	} else {
		for k := range g.leaves {
			if align(k, tileLog(level)) == origin {
				delete(g.leaves, k)
			}
		}
		for k := range g.tiles {
			if k.level < level && align(k.origin, tileLog(level)) == origin {
				delete(g.tiles, k)
			}
		}
	}
	g.tiles[gridTile{origin, level}] = tileValue{v, on}
}

// Voxelize returns a copy of g whose active tiles are active voxels, an error when that would make more than max voxels.
func (g *Grid) Voxelize(max int) (*Grid, error) {
	out := g.Copy()
	n := 0
	for k, t := range g.tiles {
		if !t.on {
			continue
		}
		e := int(TileExtent(k.level))
		if n += e * e * e; n > max {
			return nil, fmt.Errorf("its tiles hold more than %d voxels", max)
		}
	}
	for k, t := range g.tiles {
		if !t.on {
			continue
		}
		delete(out.tiles, k)
		e := TileExtent(k.level)
		for x := k.origin[0]; x < k.origin[0]+e; x += 1 << leafLog {
			for y := k.origin[1]; y < k.origin[1]+e; y += 1 << leafLog {
				for z := k.origin[2]; z < k.origin[2]+e; z += 1 << leafLog {
					l := &gridLeaf{}
					for i := range l.v {
						l.v[i], l.on[i] = t.v, true
					}
					out.leaves[[3]int32{x, y, z}] = l
				}
			}
		}
	}
	return out, nil
}

// Prune replaces each leaf whose voxels all hold the same value and state by a tile, and each block of tiles alike by one tile of the level above, as Blender's grids are kept.
func (g *Grid) Prune() {
	for k, l := range g.leaves {
		v, on := l.v[0], l.on[0]
		same := true
		for i := 1; i < leafVoxels && same; i++ {
			same = l.v[i] == v && l.on[i] == on
		}
		if same {
			delete(g.leaves, k)
			g.tiles[gridTile{k, 1}] = tileValue{v, on}
		}
	}
	for level := 1; level < maxTileLvl; level++ {
		n := int(TileExtent(level+1) / TileExtent(level))
		count := map[[3]int32]int{}
		first := map[[3]int32]tileValue{}
		mixed := map[[3]int32]bool{}
		for k, t := range g.tiles {
			if k.level != level {
				continue
			}
			p := align(k.origin, tileLog(level+1))
			if f, ok := first[p]; !ok {
				first[p] = t
			} else if f != t {
				mixed[p] = true
			}
			count[p]++
		}
		for p, c := range count {
			if c != n*n*n || mixed[p] {
				continue
			}
			for k := range g.tiles {
				if k.level == level && align(k.origin, tileLog(level+1)) == p {
					delete(g.tiles, k)
				}
			}
			g.tiles[gridTile{p, level + 1}] = first[p]
		}
	}
	for k, t := range g.tiles {
		if !t.on && t.v == g.Background {
			delete(g.tiles, k)
		}
	}
	for k, l := range g.leaves {
		empty := true
		for i := range l.v {
			if l.on[i] || l.v[i] != g.Background {
				empty = false
				break
			}
		}
		if empty {
			delete(g.leaves, k)
		}
	}
}

// TreeOrder compares voxel coordinates in the order of the tree a grid is built on, which Grid to Points follows among its tiles and among its voxels and Distribute Points in Grid follows across both: by the block of 4096 voxels a side, then of 128, then the leaf, then the voxel in the leaf, each by x, then y, then z.
func TreeOrder(a, b [3]int32) int {
	for _, lg := range []int{levelLog2, levelLog1, leafLog, 0} {
		for k := range 3 {
			if c := cmp.Compare(a[k]>>lg, b[k]>>lg); c != 0 {
				return c
			}
		}
	}
	return 0
}

// GridItem is an active voxel or tile of a grid: its first voxel, how many voxels a side it covers (1 for a voxel) and its value.
type GridItem struct {
	Coord  [3]int32
	Extent int32
	Value  GridValue
}

// Active returns the grid's active tiles and then its active voxels, in Blender's order.
func (g *Grid) Active() []GridItem {
	var tiles []GridItem
	for k, t := range g.tiles {
		if t.on {
			tiles = append(tiles, GridItem{Coord: k.origin, Extent: TileExtent(k.level), Value: t.v})
		}
	}
	slices.SortFunc(tiles, func(a, b GridItem) int { return TreeOrder(a.Coord, b.Coord) })
	keys := make([][3]int32, 0, len(g.leaves))
	for k := range g.leaves {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, TreeOrder)
	out := tiles
	for _, k := range keys {
		l := g.leaves[k]
		for i := range l.v {
			if l.on[i] {
				c := [3]int32{k[0] + int32(i>>(2*leafLog)), k[1] + int32(i>>leafLog&leafMask), k[2] + int32(i&leafMask)}
				out = append(out, GridItem{Coord: c, Extent: 1, Value: l.v[i]})
			}
		}
	}
	return out
}

// Each calls leaf for every voxel the grid's leaves hold, active or not, and tile for every tile, each able to change the value it is given.
func (g *Grid) Each(leaf func(c [3]int32, v *GridValue, on bool), tile func(origin [3]int32, extent int32, v *GridValue, on bool)) {
	for k, l := range g.leaves {
		for i := range l.v {
			c := [3]int32{k[0] + int32(i>>(2*leafLog)), k[1] + int32(i>>leafLog&leafMask), k[2] + int32(i&leafMask)}
			leaf(c, &l.v[i], l.on[i])
		}
	}
	for k, t := range g.tiles {
		v := t.v
		tile(k.origin, TileExtent(k.level), &v, t.on)
		g.tiles[k] = tileValue{v, t.on}
	}
}

// IndexToObject places point p of index space in the grid's space.
func (g *Grid) IndexToObject(p [3]float64) [3]float64 {
	m := &g.Transform
	var out [3]float64
	for r := range 3 {
		out[r] = m[r]*p[0] + m[4+r]*p[1] + m[8+r]*p[2] + m[12+r]
	}
	return out
}

// ObjectToIndex is the inverse of IndexToObject, false when the transform has none.
func (g *Grid) ObjectToIndex() (func(p [3]float64) [3]float64, bool) {
	m := g.Transform
	if m[1] == 0 && m[2] == 0 && m[4] == 0 && m[6] == 0 && m[8] == 0 && m[9] == 0 && m[3] == 0 && m[7] == 0 && m[11] == 0 && m[15] == 1 {
		// A scale and translation is undone axis by axis, exactly where the voxel sizes divide evenly, as Blender's grids are sampled.
		if m[0] == 0 || m[5] == 0 || m[10] == 0 {
			return nil, false
		}
		return func(p [3]float64) [3]float64 {
			return [3]float64{(p[0] - m[12]) / m[0], (p[1] - m[13]) / m[5], (p[2] - m[14]) / m[10]}
		}, true
	}
	inv, ok := invertAffine(m)
	if !ok {
		return nil, false
	}
	return func(p [3]float64) [3]float64 {
		var out [3]float64
		for r := range 3 {
			out[r] = inv[r]*p[0] + inv[4+r]*p[1] + inv[8+r]*p[2] + inv[12+r]
		}
		return out
	}, true
}

// MulTransform returns grid transform t moved by m, m applied after it.
func MulTransform(m Mat4, t [16]float64) [16]float64 {
	var out [16]float64
	for c := range 4 {
		for r := range 4 {
			var v float64
			for k := range 4 {
				v += float64(m[k*4+r]) * t[c*4+k]
			}
			out[c*4+r] = v
		}
	}
	return out
}

// AffineDeterminant returns the determinant of the 3x3 part of m and whether m is affine, its last row 0, 0, 0, 1.
func AffineDeterminant(m [16]float64) (float64, bool) {
	affine := m[3] == 0 && m[7] == 0 && m[11] == 0 && m[15] == 1
	d := m[0]*(m[5]*m[10]-m[9]*m[6]) - m[4]*(m[1]*m[10]-m[9]*m[2]) + m[8]*(m[1]*m[6]-m[5]*m[2])
	return d, affine
}

// invertAffine inverts an affine matrix column by column, false when it is singular.
func invertAffine(m [16]float64) ([16]float64, bool) {
	d, _ := AffineDeterminant(m)
	if d == 0 || math.IsNaN(d) {
		return m, false
	}
	var out [16]float64
	out[0] = (m[5]*m[10] - m[9]*m[6]) / d
	out[4] = -(m[4]*m[10] - m[8]*m[6]) / d
	out[8] = (m[4]*m[9] - m[8]*m[5]) / d
	out[1] = -(m[1]*m[10] - m[9]*m[2]) / d
	out[5] = (m[0]*m[10] - m[8]*m[2]) / d
	out[9] = -(m[0]*m[9] - m[8]*m[1]) / d
	out[2] = (m[1]*m[6] - m[5]*m[2]) / d
	out[6] = -(m[0]*m[6] - m[4]*m[2]) / d
	out[10] = (m[0]*m[5] - m[4]*m[1]) / d
	for r := range 3 {
		out[12+r] = -(out[r]*m[12] + out[4+r]*m[13] + out[8+r]*m[14])
	}
	out[15] = 1
	return out, true
}

// GridTypeOf is the field type of a grid node's data type setting, numbered as its socket types are; false for a type grids do not hold.
func GridTypeOf(dataType int64) (Type, bool) {
	switch t := Type(dataType); t {
	case TFloat, TInt, TBool, TVector:
		return t, true
	}
	return TNone, false
}

// GridValueOf returns element i of a as a grid value.
func GridValueOf(a *Array, i int) GridValue {
	switch a.Type {
	case TFloat:
		return GridValue{float64(a.Float(i))}
	case TInt:
		return GridValue{float64(a.Int(i))}
	case TBool:
		if a.Bool(i) {
			return GridValue{1}
		}
		return GridValue{}
	case TVector:
		v := a.Vec(i)
		return GridValue{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	return GridValue{}
}

// SetGridValue stores grid value v of a grid of type t as element i of a, an array of type t.
func SetGridValue(a *Array, i int, t Type, v GridValue) {
	switch t {
	case TFloat:
		a.SetFloat(i, float32(v[0]))
	case TInt:
		a.SetInt(i, int32(v[0]))
	case TBool:
		a.SetBool(i, v[0] != 0)
	case TVector:
		a.SetVec(i, Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
	}
}

// GridSocketValue returns the value that is grid g of type t, nil for a grid socket with no grid.
func GridSocketValue(t Type, g *Grid) Value { return Value{Type: t, Grid: g} }

// NamedGrid is one grid of a volume and its name.
type NamedGrid struct {
	Name string
	Grid *Grid
}

// Volume is a volume component: its grids in order, each named.
type Volume struct {
	Grids []NamedGrid
	Attributes
}

func (v *Volume) Attrs() *Attributes { return &v.Attributes }
func (v *Volume) Size(Domain) int    { return 0 }
func (v *Volume) Adapt(a *Array, from, to Domain) (*Array, error) {
	return nil, fmt.Errorf("a volume has no %s domain", to)
}

// Copy returns a copy of v whose grid list can be changed; the grids themselves are shared, and replaced rather than changed.
func (v *Volume) Copy() *Volume {
	return &Volume{Grids: slices.Clone(v.Grids), Attributes: v.Attributes.Clone()}
}

// Grid returns the grid named name, false for none.
func (v *Volume) Grid(name string) (*Grid, bool) {
	if v == nil {
		return nil, false
	}
	for _, g := range v.Grids {
		if g.Name == name {
			return g.Grid, true
		}
	}
	return nil, false
}
