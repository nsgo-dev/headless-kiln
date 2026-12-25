// Package tilemap paints a 2D tile map with a tileset kiln tileset rendered: it lays out a terrain grid from a dungeon or cave plan, picks each cell's tile from its neighbours by the tileset's blob or Wang rules, merges the solid cells into collision rectangles, and writes the map as a Tiled map, an LDtk project, a Godot 4 scene and an NSGo Game scene.
package tilemap

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// Layer names. Ground and Walls are tile layers painting the open and the solid cells; Decor is an object layer of the plan's markers.
const (
	Ground = "ground"
	Walls  = "walls"
	Decor  = "decor"
)

// LayerNames lists the layers a map may hold, in the order they are drawn.
var LayerNames = []string{Ground, Walls, Decor}

// Cell is one cell of a tile layer: the tileset's local tile ID, or -1 when the cell is empty, and how the tile is flipped. The flips mean what Tiled's flip bits do: across the diagonal first, then horizontally, then vertically.
type Cell struct {
	Tile                int
	FlipH, FlipV, FlipD bool
}

// Empty reports whether the cell holds no tile.
func (c Cell) Empty() bool { return c.Tile < 0 }

// TileLayer is a tile layer of the map, Width by Height cells row by row from the top.
type TileLayer struct {
	Name  string
	Cells []Cell
}

// Marker is a point of interest of the plan, such as a door or the player's start, in pixels from the map's top-left corner. Name is an optional name the Tiled map gives its object in place of the kind, such as the room a door leads to. Cell is the plan cell it marks.
type Marker struct {
	Kind, Name string
	X, Y       float64
	Cell       [2]int
}

// Rect is a rectangle of whole collision cells.
type Rect struct{ X, Y, W, H int }

// Map is a tile map laid out from a plan with a tileset.
type Map struct {
	Tileset *Tileset
	Grid    Grid
	// Width and Height are the map's size in tiles.
	Width, Height int
	Layers        []TileLayer
	// Decor reports whether the map has the Decor object layer.
	Decor bool
	// Markers are in pixels of the map's frame, where cell 0,0's bounding box has its top-left corner at the origin, as Godot's TileMapLayer places cells.
	Markers []Marker
	// Solid marks the cells that block movement, SolidWidth by SolidHeight row by row; a collision cell is Unit tiles wide, 1, or ½ for a wang-corner tileset, whose tiles turn at their middle.
	Solid                   []bool
	SolidWidth, SolidHeight int
	Unit                    float64
	// Collision covers exactly the solid cells with shapes that do not overlap: rectangles of collision cells on an orthogonal or isometric map, rectangles of the diamond lattice (Grid.Lattice) from LatticeMin on a staggered one, and runs of hexagons one cell wide along a row (pointy tops) or a column (flat tops) on a hexagonal one.
	Collision  []Rect
	LatticeMin [2]int
	// Unmatched counts the cells of each tile layer whose neighbourhood no tile of the tileset fits; they are left empty.
	Unmatched map[string]int
	// Occluders maps a tile on the walls layer to its light occluder: the outline of its largest opaque island, in pixels from its cell's middle, set by TraceOccluders.
	Occluders map[int][][2]float64
}

// Options configure Build.
type Options struct {
	// Layers names the layers to make, from LayerNames.
	Layers []string
	// Seed picks among the tiles that fit a cell equally well.
	Seed int64
	// Flip lets every tile also stand flipped or turned, for each neighbourhood it then fits: more variety, and a full map from a tileset that draws only some neighbourhoods. Without it a cell takes only the tiles drawn for its neighbourhood. Tiles that are not square only flip horizontally, since turning a diamond or hexagon or standing it on its head does not keep its shape or its floor at the bottom.
	Flip bool
	// Grid lays the map out; the zero value is DefaultGrid of the tileset's shape.
	Grid Grid
}

// Build autotiles plan with ts. A blob, wang-edge or hex tileset paints one tile per plan cell, a wang-corner one a tile between every four plan cells, so its map is one tile narrower and shorter than the plan. A cell past the map's edge counts as the same terrain as the cell beside it, so terrain runs off the edge without a border; on a staggered map, where the cell beside one past the edge is not always the one looking at it, it counts as the terrain of the cell looking at it. On a staggered or hexagonal map a plan cell is the map cell of the same column and row, and a cell's neighbours are those its sides and corners touch.
func Build(ts *Tileset, plan *Plan, o Options) (*Map, error) {
	if len(o.Layers) == 0 {
		return nil, fmt.Errorf("tilemap: no layers")
	}
	for i, name := range o.Layers {
		if !slices.Contains(LayerNames, name) {
			return nil, fmt.Errorf("tilemap: unknown layer %q (want ground, walls or decor)", name)
		}
		if slices.Contains(o.Layers[:i], name) {
			return nil, fmt.Errorf("tilemap: layer %q named twice", name)
		}
	}
	g := o.Grid
	if g.Orientation == "" {
		g = DefaultGrid(ts.Shape)
	}
	if err := g.Check(ts); err != nil {
		return nil, err
	}
	m := &Map{Tileset: ts, Grid: g, Width: plan.Width, Height: plan.Height, Unit: 1, Unmatched: map[string]int{}}
	corner := ts.Layout == tileset.WangCorner
	if corner {
		m.Width, m.Height, m.Unit = plan.Width-1, plan.Height-1, 0.5
	}
	if m.Width < 1 || m.Height < 1 {
		return nil, fmt.Errorf("tilemap: a %dx%d plan leaves no tiles for a %s tileset", plan.Width, plan.Height, ts.Layout)
	}
	cands := ts.candidates(o.Flip)
	for li, name := range LayerNames {
		if !slices.Contains(o.Layers, name) {
			continue
		}
		if name == Decor {
			m.Decor = true
			continue
		}
		open := name == Ground
		in := func(a, b int) bool {
			x, y := a, b
			if !corner {
				x, y = g.Cell(a, b)
			}
			if g.Orientation == Staggered && (x < 0 || y < 0 || x >= plan.Width || y >= plan.Height) {
				// cellMask only looks past the edge from a cell of the terrain, as NSGo Game's edge mode extend does. The nearest plan cell may be another neighbour here, where on an orthogonal or isometric map it gives the same tiles.
				return true
			}
			x, y = min(max(x, 0), plan.Width-1), min(max(y, 0), plan.Height-1)
			return plan.Open[y*plan.Width+x] == open
		}
		rng := rand.New(rand.NewPCG(uint64(o.Seed), uint64(li)+0x7469_6c65))
		l := TileLayer{Name: name, Cells: make([]Cell, m.Width*m.Height)}
		for y := range m.Height {
			for x := range m.Width {
				a, b := x, y
				if !corner {
					a, b = g.Lattice(x, y)
				}
				mask, ok := cellMask(ts, in, a, b)
				c := Cell{Tile: -1}
				if ok {
					if cs := cands[mask]; len(cs) > 0 {
						c = cs[0]
						if len(cs) > 1 {
							c = cs[rng.IntN(len(cs))]
						}
					} else {
						m.Unmatched[name]++
					}
				}
				l.Cells[y*m.Width+x] = c
			}
		}
		m.Layers = append(m.Layers, l)
	}

	if corner {
		// A corner plan's cell is a tile's corner, so each tile's quarter takes the terrain of the corner it holds.
		m.SolidWidth, m.SolidHeight = 2*m.Width, 2*m.Height
		m.Solid = make([]bool, m.SolidWidth*m.SolidHeight)
		for j := range m.SolidHeight {
			for i := range m.SolidWidth {
				m.Solid[j*m.SolidWidth+i] = !plan.Open[(j+1)/2*plan.Width+(i+1)/2]
			}
		}
		for _, mk := range plan.Markers {
			p := m.latticePoint(float64(mk.X), float64(mk.Y))
			m.Markers = append(m.Markers, Marker{Kind: mk.Kind, Name: mk.Name, X: p[0], Y: p[1], Cell: [2]int{mk.X, mk.Y}})
		}
	} else {
		m.SolidWidth, m.SolidHeight = m.Width, m.Height
		m.Solid = make([]bool, len(plan.Open))
		for i, o := range plan.Open {
			m.Solid[i] = !o
		}
		for _, mk := range plan.Markers {
			p := m.Centre(mk.X, mk.Y)
			m.Markers = append(m.Markers, Marker{Kind: mk.Kind, Name: mk.Name, X: p[0], Y: p[1], Cell: [2]int{mk.X, mk.Y}})
		}
	}
	m.Collision = m.mergeSolid()
	return m, nil
}

// Blob neighbour offsets in image space (x right, y down), by tileset mask bit, clockwise from north.
var blobDirs = [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

// Wang-corner corner offsets from a tile's middle, by tileset corner bit: NE, SE, SW, NW.
var cornerDirs = [4][2]int{{1, -1}, {1, 1}, {-1, 1}, {-1, -1}}

// cellMask is the tileset mask of the cell at lattice point (a, b) given which lattice points are the layer's terrain, and false when the cell takes no tile: a blob, wang-edge or hex cell outside the terrain, or a wang-corner cell with no corner in it.
func cellMask(ts *Tileset, in func(a, b int) bool, a, b int) (int, bool) {
	switch ts.Layout {
	case tileset.WangCorner:
		// Tile (a, b) has the plan cells (a, b) to (a+1, b+1) at its corners.
		mask := 0
		for k, d := range cornerDirs {
			if in(a+(d[0]+1)/2, b+(d[1]+1)/2) {
				mask |= 1 << k
			}
		}
		return mask, mask != 0
	case Hex:
		if !in(a, b) {
			return 0, false
		}
		mask := 0
		for k, d := range hexDirs[ts.Shape] {
			if in(a+d[0], b+d[1]) {
				mask |= 1 << k
			}
		}
		return mask, true
	case tileset.WangEdge:
		if !in(a, b) {
			return 0, false
		}
		mask := 0
		for k := 0; k < 8; k += 2 {
			if in(a+blobDirs[k][0], b+blobDirs[k][1]) {
				mask |= 1 << k
			}
		}
		return mask, true
	default:
		if !in(a, b) {
			return 0, false
		}
		mask := 0
		for k, d := range blobDirs {
			if in(a+d[0], b+d[1]) {
				mask |= 1 << k
			}
		}
		return tileset.ReduceBlob(mask), true
	}
}

// transform applies a cell's flips to a lattice step d of a tile of shape s. A square tile's image runs along the lattice, so it flips across the diagonal, then horizontally, then vertically. Mirroring an iso tile's image left to right swaps the lattice's axes, and mirroring a hexagon's swaps its sides east and west.
func transform(s Shape, d [2]int, c Cell) [2]int {
	switch s {
	case Iso:
		if c.FlipH {
			d = [2]int{d[1], d[0]}
		}
		return d
	case HexPointy:
		if c.FlipH {
			d = [2]int{-d[0] - d[1], d[1]}
		}
		return d
	case HexFlat:
		if c.FlipH {
			d = [2]int{-d[0], d[1] + d[0]}
		}
		return d
	}
	if c.FlipD {
		d = [2]int{d[1], d[0]}
	}
	if c.FlipH {
		d[0] = -d[0]
	}
	if c.FlipV {
		d[1] = -d[1]
	}
	return d
}

// TransformMask is the mask a tile of shape s and layout l with the given mask fits once drawn with c's flips: the neighbour the tile shows in direction d shows in direction transform(d) instead.
func TransformMask(s Shape, l tileset.Layout, mask int, c Cell) int {
	dirs := blobDirs[:]
	switch {
	case l == tileset.WangCorner:
		dirs = cornerDirs[:]
	case l == Hex:
		h := hexDirs[s]
		dirs = h[:]
	}
	out := 0
	for k, d := range dirs {
		if mask&(1<<k) == 0 {
			continue
		}
		td := transform(s, d, c)
		out |= 1 << slices.Index(dirs, td)
	}
	return out
}

// flips lists the eight ways a square tile can be flipped and turned, the unflipped way first.
var flips = func() []Cell {
	var out []Cell
	for i := range 8 {
		out = append(out, Cell{FlipD: i&4 != 0, FlipH: i&1 != 0, FlipV: i&2 != 0})
	}
	return out
}()

// flipsOf lists the ways a tile of shape s can stand: all eight of a square's, and a mirror image left to right otherwise.
func flipsOf(s Shape) []Cell {
	if s == Square {
		return flips
	}
	return []Cell{{}, {FlipH: true}}
}
