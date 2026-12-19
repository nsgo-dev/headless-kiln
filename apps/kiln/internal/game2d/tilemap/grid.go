package tilemap

import (
	"fmt"
	"slices"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// Orientation is how a map lays its cells out, named as Tiled's map orientation.
type Orientation string

const (
	// Orthogonal lays square cells out in rows.
	Orthogonal Orientation = "orthogonal"
	// Isometric lays 2:1 diamonds out in a diamond, x running down-right and y down-left.
	Isometric Orientation = "isometric"
	// Staggered lays 2:1 diamonds out in a rectangle, every other row (or column) shifted by half a tile.
	Staggered Orientation = "staggered"
	// Hexagonal lays hexagons out, every other row (pointy tops) or column (flat tops) shifted by half a tile.
	Hexagonal Orientation = "hexagonal"
)

// Orientations lists the orientations in the order the command documents them.
var Orientations = []Orientation{Orthogonal, Isometric, Staggered, Hexagonal}

// Stagger axes and indices of staggered and hexagonal maps, as Tiled names them: axis y shifts rows sideways, x shifts columns down; index odd shifts the odd rows or columns, even the even ones.
const (
	AxisX = "x"
	AxisY = "y"
	Odd   = "odd"
	Even  = "even"
)

// Hex is the layout of a hexagonal tileset: each tile is drawn for which of its six sides border the terrain, bit k for the k-th side clockwise from the one at or just right of north (north-east for pointy tops, north for flat tops). kiln tileset does not render it; a tileset of it comes from its .json metadata.
const Hex tileset.Layout = "hex"

// Shape is the shape of a tileset's cells, which fixes the orientations a map may lay them out in.
type Shape string

const (
	// Square tiles are seen from above, for orthogonal maps.
	Square Shape = "square"
	// Iso tiles draw a 2:1 floor diamond along the bottom of their cell, for isometric and staggered maps.
	Iso Shape = "iso"
	// HexPointy and HexFlat tiles are hexagons with a corner or a side on top, for hexagonal maps staggered along y and x.
	HexPointy Shape = "hex-pointy"
	HexFlat   Shape = "hex-flat"
)

// Grid is a map's cell layout.
type Grid struct {
	Orientation Orientation
	// StaggerAxis (AxisX or AxisY) and StaggerIndex (Odd or Even) shift the rows or columns of a staggered or hexagonal map.
	StaggerAxis, StaggerIndex string
}

// DefaultGrid is the grid a tileset of shape s lays out by default: orthogonal for square tiles, isometric for iso tiles, and hexagonal shifting the odd rows (pointy tops) or columns (flat tops) for hexagons.
func DefaultGrid(s Shape) Grid {
	switch s {
	case Iso:
		return Grid{Orientation: Isometric}
	case HexPointy:
		return Grid{Orientation: Hexagonal, StaggerAxis: AxisY, StaggerIndex: Odd}
	case HexFlat:
		return Grid{Orientation: Hexagonal, StaggerAxis: AxisX, StaggerIndex: Odd}
	}
	return Grid{Orientation: Orthogonal}
}

// Staggers reports whether the grid shifts every other row or column.
func (g Grid) Staggers() bool { return g.Orientation == Staggered || g.Orientation == Hexagonal }

// Check reports whether ts's tiles fit the grid: square tiles orthogonal maps, iso tiles isometric and staggered maps (wang-corner ones isometric only, their tiles sitting between four plan cells), and hexagons hexagonal maps staggered along the axis their shape needs.
func (g Grid) Check(ts *Tileset) error {
	if !slices.Contains(Orientations, g.Orientation) {
		return fmt.Errorf("tilemap: unknown orientation %q (want orthogonal, isometric, staggered or hexagonal)", g.Orientation)
	}
	if g.Staggers() {
		if g.StaggerAxis != AxisX && g.StaggerAxis != AxisY {
			return fmt.Errorf("tilemap: stagger axis %q (want x or y)", g.StaggerAxis)
		}
		if g.StaggerIndex != Odd && g.StaggerIndex != Even {
			return fmt.Errorf("tilemap: stagger index %q (want odd or even)", g.StaggerIndex)
		}
	}
	want := map[Orientation][]Shape{Orthogonal: {Square}, Isometric: {Iso}, Staggered: {Iso}, Hexagonal: {HexPointy, HexFlat}}[g.Orientation]
	if !slices.Contains(want, ts.Shape) {
		return fmt.Errorf("tilemap: %s maps take %s tiles, and %s has %s ones", g.Orientation, want[0], ts.Path, ts.Shape)
	}
	switch {
	case g.Orientation == Staggered && ts.Layout == tileset.WangCorner:
		return fmt.Errorf("tilemap: a wang-corner tileset's tiles sit between four plan cells, which a staggered map has no grid for; use an isometric map or a blob or wang-edge tileset")
	case g.Orientation == Hexagonal && (ts.Shape == HexPointy) != (g.StaggerAxis == AxisY):
		return fmt.Errorf("tilemap: %s tiles need a hexagonal map staggered along %s", ts.Shape, map[bool]string{true: AxisY, false: AxisX}[ts.Shape == HexPointy])
	}
	return nil
}

// shift is how many half cells row or column k of a staggered grid lies from its unshifted place in lattice terms: the odd ones by +1 under index odd, by -1 under index even, so every cell lands on the lattice.
func (g Grid) shift(k int) int {
	if g.StaggerIndex == Even {
		return -(k & 1)
	}
	return k & 1
}

// gameMap is an NSGo Game map of the grid's layout, whose offset and axial conversions place hexagons as Tiled does.
func (g Grid) gameMap() gametilemap.Tilemap {
	m := gametilemap.Tilemap{Orientation: gametilemap.OrientationHexagonal}
	if g.StaggerAxis == AxisX {
		m.StaggerAxis = gametilemap.StaggerX
	}
	if g.StaggerIndex == Even {
		m.StaggerIndex = gametilemap.StaggerEven
	}
	return m
}

// Lattice is map cell (x, y) on the grid's lattice, where a cell's neighbours lie the same steps away wherever it is: the cell itself on an orthogonal or isometric map, the isometric (diamond) coordinates of a staggered map's cell, and the axial coordinates of a hexagonal map's cell. Cell converts back.
func (g Grid) Lattice(x, y int) (a, b int) {
	switch g.Orientation {
	case Staggered:
		// In half tiles a diamond lattice cell (a, b) has its middle a-b across and a+b down.
		if g.StaggerAxis == AxisX {
			across, down := x, 2*y+g.shift(x)
			return (down + across) / 2, (down - across) / 2
		}
		across, down := 2*x+g.shift(y), y
		return (down + across) / 2, (down - across) / 2
	case Hexagonal:
		m := g.gameMap()
		return m.OffsetToAxial(x, y)
	}
	return x, y
}

// Cell is the map cell at lattice point (a, b), undoing Lattice.
func (g Grid) Cell(a, b int) (x, y int) {
	switch g.Orientation {
	case Staggered:
		across, down := a-b, a+b
		if g.StaggerAxis == AxisX {
			return across, (down - g.shift(across)) / 2
		}
		return (across - g.shift(down)) / 2, down
	case Hexagonal:
		m := g.gameMap()
		return m.AxialToOffset(a, b)
	}
	return a, b
}

// hexDirs are the axial steps to a hexagon's six neighbours by Hex mask bit: north-east, east, south-east, south-west, west and north-west of a pointy-topped hexagon; north, north-east, south-east, south, south-west and north-west of a flat-topped one.
var hexDirs = map[Shape][6][2]int{
	HexPointy: {{1, -1}, {1, 0}, {0, 1}, {-1, 1}, {-1, 0}, {0, -1}},
	HexFlat:   {{0, -1}, {1, -1}, {1, 0}, {0, 1}, {-1, 1}, {-1, 0}},
}

// latticeSteps are the steps to a cell's neighbours across its sides on the lattice, paired so step d^1 undoes step d: east and west, south and north on a square or diamond lattice, and the three opposite pairs of a hexagon's sides.
func latticeSteps(s Shape) [][2]int {
	if h, ok := hexDirs[s]; ok {
		return [][2]int{h[0], h[3], h[1], h[4], h[2], h[5]}
	}
	return [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
}
