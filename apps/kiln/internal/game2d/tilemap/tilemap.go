// Package tilemap paints a 2D tile map with a tileset kiln tileset rendered: it lays out a terrain grid from a dungeon or cave plan, picks each cell's tile from its neighbours by the tileset's blob or Wang rules, merges the solid cells into collision rectangles, and writes the map as a Tiled map, a Godot 4 scene and an NSGo Game scene.
package tilemap

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/game2d/tileset"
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

// Marker is a point of interest of the plan, such as a door or the player's start, in pixels from the map's top-left corner.
type Marker struct {
	Kind string
	X, Y float64
}

// Rect is a rectangle of whole collision cells.
type Rect struct{ X, Y, W, H int }

// Map is a tile map laid out from a plan with a tileset.
type Map struct {
	Tileset *Tileset
	// Width and Height are the map's size in tiles.
	Width, Height int
	Layers        []TileLayer
	// Decor reports whether the map has the Decor object layer.
	Decor   bool
	Markers []Marker
	// Solid marks the cells that block movement, SolidWidth by SolidHeight row by row; a collision cell is Unit tiles wide, 1, or ½ for a wang-corner tileset, whose tiles turn at their middle.
	Solid                   []bool
	SolidWidth, SolidHeight int
	Unit                    float64
	// Collision covers exactly the solid cells with rectangles that do not overlap.
	Collision []Rect
	// Unmatched counts the cells of each tile layer whose neighbourhood no tile of the tileset fits; they are left empty.
	Unmatched map[string]int
}

// Options configure Build.
type Options struct {
	// Layers names the layers to make, from LayerNames.
	Layers []string
	// Seed picks among the tiles that fit a cell equally well.
	Seed int64
	// Flip lets every tile also stand flipped or turned, for each neighbourhood it then fits: more variety, and a full map from a tileset that draws only some neighbourhoods. Without it a cell takes only the tiles drawn for its neighbourhood.
	Flip bool
}

// Build autotiles plan with ts. A blob or wang-edge tileset paints one tile per plan cell, a wang-corner one a tile between every four plan cells, so its map is one tile narrower and shorter than the plan. A cell past the map's edge counts as the same terrain as the cell beside it, so terrain runs off the edge without a border.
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
	m := &Map{Tileset: ts, Width: plan.Width, Height: plan.Height, Unit: 1, Unmatched: map[string]int{}}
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
		in := func(x, y int) bool {
			x, y = min(max(x, 0), plan.Width-1), min(max(y, 0), plan.Height-1)
			return plan.Open[y*plan.Width+x] == open
		}
		rng := rand.New(rand.NewPCG(uint64(o.Seed), uint64(li)+0x7469_6c65))
		l := TileLayer{Name: name, Cells: make([]Cell, m.Width*m.Height)}
		for y := range m.Height {
			for x := range m.Width {
				mask, ok := cellMask(ts.Layout, in, x, y)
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

	tw, th := float64(ts.TileWidth), float64(ts.TileHeight)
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
			m.Markers = append(m.Markers, Marker{Kind: mk.Kind, X: float64(mk.X) * tw, Y: float64(mk.Y) * th})
		}
	} else {
		m.SolidWidth, m.SolidHeight = m.Width, m.Height
		m.Solid = make([]bool, len(plan.Open))
		for i, o := range plan.Open {
			m.Solid[i] = !o
		}
		for _, mk := range plan.Markers {
			m.Markers = append(m.Markers, Marker{Kind: mk.Kind, X: (float64(mk.X) + 0.5) * tw, Y: (float64(mk.Y) + 0.5) * th})
		}
	}
	m.Collision = MergeRects(m.Solid, m.SolidWidth, m.SolidHeight)
	return m, nil
}

// Blob neighbour offsets in image space (x right, y down), by tileset mask bit, clockwise from north.
var blobDirs = [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

// Wang-corner corner offsets from a tile's middle, by tileset corner bit: NE, SE, SW, NW.
var cornerDirs = [4][2]int{{1, -1}, {1, 1}, {-1, 1}, {-1, -1}}

// cellMask is the tileset mask of map cell (x, y) given which plan cells are the layer's terrain, and false when the cell takes no tile: a blob or wang-edge cell outside the terrain, or a wang-corner cell with no corner in it.
func cellMask(l tileset.Layout, in func(x, y int) bool, x, y int) (int, bool) {
	switch l {
	case tileset.WangCorner:
		// Tile (x, y) has the plan cells (x, y) to (x+1, y+1) at its corners.
		mask := 0
		for k, d := range cornerDirs {
			if in(x+(d[0]+1)/2, y+(d[1]+1)/2) {
				mask |= 1 << k
			}
		}
		return mask, mask != 0
	case tileset.WangEdge:
		if !in(x, y) {
			return 0, false
		}
		mask := 0
		for k := 0; k < 8; k += 2 {
			if in(x+blobDirs[k][0], y+blobDirs[k][1]) {
				mask |= 1 << k
			}
		}
		return mask, true
	default:
		if !in(x, y) {
			return 0, false
		}
		mask := 0
		for k, d := range blobDirs {
			if in(x+d[0], y+d[1]) {
				mask |= 1 << k
			}
		}
		return tileset.ReduceBlob(mask), true
	}
}

// transform applies a cell's flips to an image-space offset: across the diagonal, then horizontally, then vertically.
func transform(d [2]int, c Cell) [2]int {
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

// TransformMask is the mask a tile of layout l with the given mask fits once drawn with c's flips: the neighbour the tile shows in direction d shows in direction transform(d) instead.
func TransformMask(l tileset.Layout, mask int, c Cell) int {
	dirs := blobDirs[:]
	if l == tileset.WangCorner {
		dirs = cornerDirs[:]
	}
	out := 0
	for k, d := range dirs {
		if mask&(1<<k) == 0 {
			continue
		}
		td := transform(d, c)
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
